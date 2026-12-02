package search

import (
	"strconv"
	"strings"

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

	for _, item := range []fieldValue{
		{"brand", params.Brand},
		{"model", params.Model},
		{"car_release_date", params.CarReleaseDate},
		{"car_release_period", params.CarReleasePeriod},
	} {
		appendFlexibleTextFilter(&filter, item.field, item.value)
	}

	for _, item := range []fieldValue{
		{"number", params.Number},
		{"oem_code", params.OEMCode},
		{"manufacturer_code", params.ManufacturerCode},
	} {
		appendPartCodeFilter(&filter, item.field, item.value)
	}

	for _, item := range []fieldValue{
		{"location.text", params.Location},
		{"address.text", params.Address},
		{"salesman.text", params.Salesman},
		{"body_brand.text", params.BodyBrand},
		{"engine_brand.text", params.EngineBrand},
		{"condition", params.Condition},
		{"manufacturer.text", params.Manufacturer},
		{"defect", params.Defect},
		{"color.text", params.Color},
	} {
		if item.value != "" {
			filter = append(filter, esMatch(item.field, item.value))
		}
	}

	for _, item := range []fieldValue{
		{"vin", params.VIN},
		{"transmission", params.Transmission},
		{"drive", params.Drive},
		{"supplier_code", params.SupplierCode},
		{"transmission_model", params.TransmissionModel},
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
		appendKeywordOrTextFilter(&filter, item.field, item.value)
	}

	appendFloatRangeFilter(&filter, "price", params.MinPrice, params.MaxPrice)
	appendIntRangeFilter(&filter, "quantity", params.MinQuantity, params.MaxQuantity)

	appendSynonymFilter(&filter, "front_rear", params.FrontRear, ExpandFrontRearSynonyms)
	appendSynonymFilter(&filter, "left_right", params.LeftRight, ExpandLeftRightSynonyms)
	appendSynonymFilter(&filter, "top_bottom", params.TopBottom, ExpandTopBottomSynonyms)

	return filter
}

func appendCategoryFilter(filter *[]esClause, category string) {
	if category == "" {
		return
	}
	variants := ExpandCategorySynonyms(category)
	should := make([]esClause, 0, len(variants)*4)
	for _, v := range variants {
		should = append(should,
			esTermCI("category", v),
			esMatch("category.text", v),
			esMatch("category.ngram", v),
			esWildcardCI("category", "*"+strings.ToLower(v)+"*"),
		)
	}
	*filter = append(*filter, esShouldMin(should, 1))
}

func appendPhotoFilter(filter *[]esClause, hasPhoto string) {
	switch hasPhoto {
	case "with":
		*filter = append(*filter, esExists("photos"))
	case "without":
		*filter = append(*filter, esBool(nil, nil, nil, []esClause{esExists("photos")}, 0))
	}
}

func appendStatusFilter(filter *[]esClause, status string) {
	if status == "" {
		return
	}
	normalized := strings.ToLower(strings.TrimSpace(status))
	active := normalized == "true" || normalized == "active" || normalized == "1" || normalized == "yes" || normalized == "on"
	*filter = append(*filter, esTerm("status", active))
}

func appendFlexibleTextFilter(filter *[]esClause, field, value string) {
	if value == "" {
		return
	}
	*filter = append(*filter, esShouldMin([]esClause{
		esTermCI(field, value),
		esMatch(field+".text", value),
		esMatch(field+".ngram", value),
		esWildcardCI(field, "*"+strings.ToLower(value)+"*"),
	}, 1))
}

func appendKeywordOrTextFilter(filter *[]esClause, field, value string) {
	if value == "" {
		return
	}
	*filter = append(*filter, esShouldMin([]esClause{
		esTermCI(field, value),
		esMatch(field+".text", value),
	}, 1))
}

func appendPartCodeFilter(filter *[]esClause, field, value string) {
	if value == "" {
		return
	}
	should := []esClause{
		esTermCI(field, value),
		esTermCI(field+".normalized", value),
	}
	if clean := CleanPartNumber(value); clean != "" && clean != value {
		should = append(should,
			esTermCI(field, clean),
			esTermCI(field+".normalized", clean),
		)
	}
	should = append(should, esMatchOperator(field+".text", value, "AND"))
	*filter = append(*filter, esShouldMin(should, 1))
}

func appendSynonymFilter(filter *[]esClause, field, value string, expand func(string) []string) {
	if value == "" {
		return
	}
	synonyms := expand(value)
	should := make([]esClause, 0, len(synonyms)+1)
	should = append(should, esTerms(field, synonyms))
	for _, syn := range synonyms {
		should = append(should, esMatch(field+".text", syn))
	}
	*filter = append(*filter, esShouldMin(should, 1))
}

func appendFloatRangeFilter(filter *[]esClause, field, minRaw, maxRaw string) {
	bounds := esClause{}
	if minRaw != "" {
		if minVal, err := strconv.ParseFloat(minRaw, 64); err == nil {
			bounds["gte"] = minVal
		}
	}
	if maxRaw != "" {
		if maxVal, err := strconv.ParseFloat(maxRaw, 64); err == nil {
			bounds["lte"] = maxVal
		}
	}
	if len(bounds) > 0 {
		*filter = append(*filter, esRange(field, bounds))
	}
}

func appendIntRangeFilter(filter *[]esClause, field, minRaw, maxRaw string) {
	bounds := esClause{}
	if minRaw != "" {
		if minVal, err := strconv.Atoi(minRaw); err == nil {
			bounds["gte"] = minVal
		}
	}
	if maxRaw != "" {
		if maxVal, err := strconv.Atoi(maxRaw); err == nil {
			bounds["lte"] = maxVal
		}
	}
	if len(bounds) > 0 {
		*filter = append(*filter, esRange(field, bounds))
	}
}
