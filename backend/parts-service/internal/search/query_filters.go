package search

import (
	"strconv"
	"strings"

	"parts-service/internal/catalog"
	"parts-service/internal/domain"
)

type fieldValue struct {
	field string
	value string
}

// buildQueryFilters строит структурированные фильтры по параметрам инвентаря.
func buildQueryFilters(params domain.InventoryQueryParams) []esClause {
	filter := make([]esClause, 0, 16)

	appendCategoryFilter(&filter, params.Category)
	appendPhotoFilter(&filter, params.HasPhoto)
	appendStatusFilter(&filter, params.Status)
	appendConditionFilter(&filter, params.Condition)
	appendDefectFilter(&filter, params.Defect)

	// Коды деталей: точное совпадение (без регистра и пробелов) + нормализованная форма без разделителей (без .text edge_ngram).
	for _, item := range []fieldValue{
		{"number", params.Number},
		{"oem_code", params.OEMCode},
		{"manufacturer_code", params.ManufacturerCode},
	} {
		appendPartCodeFilter(&filter, item.field, item.value)
	}

	// КПП и привод: точные синонимы + пробельные префиксы + латинско-кириллические омоглифы (AКПП/MКПП, РОБОТ/DSG, Задний 2WD, 4WD).
	appendKeywordSynonymFilter(&filter, "transmission", params.Transmission, catalog.ExpandTransmissionSynonyms, catalog.ExpandTransmissionPrefixes)
	appendKeywordSynonymFilter(&filter, "drive", params.Drive, catalog.ExpandDriveSynonyms, catalog.ExpandDrivePrefixes)

	// Код поставщика: строгое точное совпадение (case-insensitive + Trim).
	appendExactKeywordFilter(&filter, "supplier_code", params.SupplierCode)

	// Вариативные и свободные текстовые поля: .keyword + .text + .ngram + escaped *wildcard*.
	for _, item := range []fieldValue{
		{"brand", params.Brand},
		{"model", params.Model},
		{"car_release_date", params.CarReleaseDate},
		{"car_release_period", params.CarReleasePeriod},
		{"color", params.Color},
		{"location", params.Location},
		{"address", params.Address},
		{"transmission_model", params.TransmissionModel},
		{"salesman", params.Salesman},
		{"body_brand", params.BodyBrand},
		{"engine_brand", params.EngineBrand},
		{"manufacturer", params.Manufacturer},
		{"vin", params.VIN},
		{"wear_percentage", params.WearPercentage},
		{"season", params.Season},
		{"diameter", params.Diameter},
		{"width", params.Width},
		{"profile", params.Profile},
		{"tire_quantity", params.TireQuantity},
		{"drilling", params.Drilling},
		{"offset", params.Offset},
		{"center_hole_diameter", params.CenterHoleDiameter},
		{"tire_model", params.TireModel},
	} {
		appendFlexibleTextFilter(&filter, item.field, item.value)
	}

	appendFloatRangeFilter(&filter, "price", params.MinPrice, params.MaxPrice)
	appendIntRangeFilter(&filter, "quantity", params.MinQuantity, params.MaxQuantity)

	appendExactSynonymFilter(&filter, "front_rear", params.FrontRear, catalog.ExpandFrontRearSynonyms)
	appendExactSynonymFilter(&filter, "left_right", params.LeftRight, catalog.ExpandLeftRightSynonyms)
	appendExactSynonymFilter(&filter, "top_bottom", params.TopBottom, catalog.ExpandTopBottomSynonyms)

	return filter
}

func appendCategoryFilter(filter *[]esClause, category string) {
	trimmed := strings.TrimSpace(category)
	if trimmed == "" {
		return
	}
	variants := catalog.ExpandCategorySynonyms(trimmed)
	should := make([]esClause, 0, len(variants)*4)
	for _, v := range variants {
		clean := strings.TrimSpace(v)
		if clean == "" {
			continue
		}
		should = append(should,
			esTermCI("category", clean),
			esMatchOperator("category.text", clean, "and"),
			esMatchOperator("category.ngram", clean, "and"),
			esWildcardCI("category", "*"+escapeWildcardTerm(strings.ToLower(clean))+"*"),
		)
	}
	if len(should) > 0 {
		*filter = append(*filter, esShouldMin(should, 1))
	}
}

func appendPhotoFilter(filter *[]esClause, hasPhoto string) {
	switch strings.ToLower(strings.TrimSpace(hasPhoto)) {
	case "with":
		*filter = append(*filter, esExists("photos"))
	case "without":
		*filter = append(*filter, esBool(nil, nil, nil, []esClause{esExists("photos")}, 0))
	}
}

func appendStatusFilter(filter *[]esClause, status string) {
	normalized := strings.ToLower(strings.TrimSpace(status))
	if normalized == "" {
		return
	}
	active := normalized == "true" || normalized == "active" || normalized == "1" || normalized == "yes" || normalized == "on"
	*filter = append(*filter, esTerm("status", active))
}

func appendPartCodeFilter(filter *[]esClause, field, value string) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return
	}
	should := []esClause{
		esTermCI(field, trimmed),
	}
	if clean := CleanPartNumber(trimmed); clean != "" {
		should = append(should, esTermCI(field+".normalized", clean))
	}
	*filter = append(*filter, esShouldMin(should, 1))
}

func appendConditionFilter(filter *[]esClause, value string) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return
	}
	synonyms := catalog.ExpandConditionSynonyms(trimmed)
	seen := make(map[string]struct{}, len(synonyms))
	should := make([]esClause, 0, len(synonyms)*2)
	for _, syn := range synonyms {
		clean := strings.TrimSpace(syn)
		if clean == "" {
			continue
		}
		lower := strings.ToLower(clean)
		if _, exists := seen[lower]; exists {
			continue
		}
		seen[lower] = struct{}{}
		should = append(should, esTermCI("condition", clean))
		// Для коротких форм "бу" / "б у" не ставим *wildcard*, чтобы исключить ложные совпадения на произвольных словах.
		if lower != "бу" && lower != "б у" {
			should = append(should, esWildcardCI("condition", "*"+escapeWildcardTerm(lower)+"*"))
		}
	}
	if len(should) > 0 {
		*filter = append(*filter, esShouldMin(should, 1))
	}
}

func appendDefectFilter(filter *[]esClause, value string) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return
	}
	*filter = append(*filter, esShouldMin([]esClause{
		esTermCI("defect.keyword", trimmed),
		esMatchOperator("defect", trimmed, "and"),
		esMatchOperator("defect.ngram", trimmed, "and"),
		esWildcardCI("defect.keyword", "*"+escapeWildcardTerm(strings.ToLower(trimmed))+"*"),
	}, 1))
}

func appendFlexibleTextFilter(filter *[]esClause, field, value string) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return
	}
	*filter = append(*filter, esShouldMin([]esClause{
		esTermCI(field, trimmed),
		esMatchOperator(field+".text", trimmed, "and"),
		esMatchOperator(field+".ngram", trimmed, "and"),
		esWildcardCI(field, "*"+escapeWildcardTerm(strings.ToLower(trimmed))+"*"),
	}, 1))
}

func appendExactKeywordFilter(filter *[]esClause, field, value string) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return
	}
	*filter = append(*filter, esTermCI(field, trimmed))
}

func appendExactSynonymFilter(filter *[]esClause, field, value string, expand func(string) []string) {
	appendKeywordSynonymFilter(filter, field, value, expand, nil)
}

func appendKeywordSynonymFilter(
	filter *[]esClause,
	field, value string,
	expandSynonyms func(string) []string,
	expandPrefixes func(string) []string,
) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return
	}
	synonyms := expandSynonyms(trimmed)
	var prefixes []string
	if expandPrefixes != nil {
		prefixes = expandPrefixes(trimmed)
	}

	seen := make(map[string]struct{}, len(synonyms))
	should := make([]esClause, 0, len(synonyms)+len(prefixes))
	for _, syn := range synonyms {
		clean := strings.TrimSpace(syn)
		if clean == "" {
			continue
		}
		lower := strings.ToLower(clean)
		if _, exists := seen[lower]; exists {
			continue
		}
		seen[lower] = struct{}{}
		should = append(should, esTermCI(field, clean))
	}

	seenPrefix := make(map[string]struct{}, len(prefixes))
	for _, p := range prefixes {
		lower := strings.ToLower(p)
		if lower == "" {
			continue
		}
		if _, exists := seenPrefix[lower]; exists {
			continue
		}
		seenPrefix[lower] = struct{}{}
		should = append(should, esClause{
			"prefix": esClause{
				field: esClause{
					"value":            lower,
					"case_insensitive": true,
				},
			},
		})
	}

	if len(should) == 1 {
		*filter = append(*filter, should[0])
		return
	}
	if len(should) > 0 {
		*filter = append(*filter, esShouldMin(should, 1))
	}
}

func appendFloatRangeFilter(filter *[]esClause, field, minRaw, maxRaw string) {
	bounds := esClause{}
	if minTrimmed := strings.TrimSpace(minRaw); minTrimmed != "" {
		if minVal, err := strconv.ParseFloat(minTrimmed, 64); err == nil {
			bounds["gte"] = minVal
		}
	}
	if maxTrimmed := strings.TrimSpace(maxRaw); maxTrimmed != "" {
		if maxVal, err := strconv.ParseFloat(maxTrimmed, 64); err == nil {
			bounds["lte"] = maxVal
		}
	}
	if len(bounds) > 0 {
		*filter = append(*filter, esRange(field, bounds))
	}
}

func appendIntRangeFilter(filter *[]esClause, field, minRaw, maxRaw string) {
	bounds := esClause{}
	if minTrimmed := strings.TrimSpace(minRaw); minTrimmed != "" {
		if minVal, err := strconv.Atoi(minTrimmed); err == nil {
			bounds["gte"] = minVal
		}
	}
	if maxTrimmed := strings.TrimSpace(maxRaw); maxTrimmed != "" {
		if maxVal, err := strconv.Atoi(maxTrimmed); err == nil {
			bounds["lte"] = maxVal
		}
	}
	if len(bounds) > 0 {
		*filter = append(*filter, esRange(field, bounds))
	}
}
