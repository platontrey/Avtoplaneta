package search

import (
	"fmt"
	"regexp"
	"strings"
)

// multiSearchSplitRegex делит мультизапрос по разделителям:
// "бампер, фара; капот | крыло", "фара левая или фара правая", "bumper OR headlight".
var multiSearchSplitRegex = regexp.MustCompile(`(?i)(?:\s+(?:или|or)\s+|[,\n\r;|]+)`)

// SplitMultiSearchQuery разбивает строку поиска на отдельные фрагменты при мультипоиске.
func SplitMultiSearchQuery(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}

	parts := multiSearchSplitRegex.Split(trimmed, -1)
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		if clean := strings.TrimSpace(p); clean != "" {
			result = append(result, clean)
		}
	}
	return result
}

type weightedField struct {
	field string
	boost float64
}

type fieldSpec struct {
	name          string
	baseBoost     int
	textBoost     int
	ngramBoost    int
	normBoost     int
	prefixBoost   int
	wildcardBoost float64
}

func (f fieldSpec) weighted(name string, boost int) string {
	return fmt.Sprintf("%s^%d", name, boost)
}

var searchFieldSpecs = []fieldSpec{
	{name: "name", baseBoost: 10, ngramBoost: 5, prefixBoost: 10, wildcardBoost: 18.0},
	{name: "brand", baseBoost: 4, textBoost: 4, ngramBoost: 3, prefixBoost: 8, wildcardBoost: 6.0},
	{name: "model", baseBoost: 4, textBoost: 4, ngramBoost: 3, prefixBoost: 8, wildcardBoost: 6.0},
	{name: "body_brand", baseBoost: 3, textBoost: 3, ngramBoost: 2, prefixBoost: 5, wildcardBoost: 3.0},
	{name: "engine_brand", baseBoost: 3, textBoost: 3, ngramBoost: 2, prefixBoost: 5, wildcardBoost: 3.0},
	{name: "oem_code", baseBoost: 4, textBoost: 4, normBoost: 6},
	{name: "manufacturer_code", baseBoost: 3, textBoost: 3, normBoost: 5},
	{name: "number", baseBoost: 4, textBoost: 1, normBoost: 5},
	{name: "supplier_code", baseBoost: 2, textBoost: 2, wildcardBoost: 1.5},
	{name: "vin", baseBoost: 3, textBoost: 3, wildcardBoost: 1.5},
	{name: "category", baseBoost: 3, textBoost: 3, ngramBoost: 2, prefixBoost: 4, wildcardBoost: 2.0},
	{name: "car_release_date", baseBoost: 3, textBoost: 3, ngramBoost: 2, prefixBoost: 3, wildcardBoost: 1.0},
	{name: "car_release_period", baseBoost: 3, textBoost: 3, ngramBoost: 2, prefixBoost: 3, wildcardBoost: 1.0},
	{name: "front_rear", baseBoost: 3, textBoost: 3, ngramBoost: 2, prefixBoost: 3},
	{name: "left_right", baseBoost: 3, textBoost: 3, ngramBoost: 2, prefixBoost: 3},
	{name: "top_bottom", baseBoost: 3, textBoost: 3, ngramBoost: 2, prefixBoost: 3},
	{name: "color", baseBoost: 3, textBoost: 3, ngramBoost: 2, prefixBoost: 3},
	{name: "condition", baseBoost: 2, textBoost: 2, ngramBoost: 1, prefixBoost: 2},
	{name: "transmission", baseBoost: 3, textBoost: 3, ngramBoost: 2, prefixBoost: 3},
	{name: "transmission_model", baseBoost: 3, textBoost: 3, ngramBoost: 2, prefixBoost: 3, wildcardBoost: 2.0},
	{name: "drive", baseBoost: 3, textBoost: 3, ngramBoost: 2, prefixBoost: 3},
	{name: "manufacturer", baseBoost: 2, textBoost: 2, ngramBoost: 1, prefixBoost: 3, wildcardBoost: 1.0},
	{name: "defect", baseBoost: 2, textBoost: 2, prefixBoost: 1, wildcardBoost: 0.4},
	{name: "season", baseBoost: 3, textBoost: 3, ngramBoost: 2, prefixBoost: 3},
	{name: "diameter", baseBoost: 2, textBoost: 2},
	{name: "width", baseBoost: 2, textBoost: 2},
	{name: "profile", baseBoost: 2, textBoost: 2},
	{name: "drilling", baseBoost: 2, textBoost: 2},
	{name: "offset", baseBoost: 2, textBoost: 2},
	{name: "center_hole_diameter", baseBoost: 2, textBoost: 2},
	{name: "tire_model", baseBoost: 3, textBoost: 3, ngramBoost: 2, prefixBoost: 4, wildcardBoost: 2.0},
	{name: "tire_quantity", baseBoost: 1, textBoost: 1},
	{name: "wear_percentage", baseBoost: 1, textBoost: 1},
	{name: "location", baseBoost: 1, textBoost: 1, prefixBoost: 1},
	{name: "address", baseBoost: 1, textBoost: 1, prefixBoost: 1},
	{name: "salesman", baseBoost: 1, textBoost: 1, prefixBoost: 1},
	{name: "description", baseBoost: 1, prefixBoost: 1, wildcardBoost: 0.2},
}

var (
	defaultSearchableFields     []string
	nonNgramPrefixFields        []string
	textSubstringWildcardFields []weightedField
)

func init() {
	for _, spec := range searchFieldSpecs {
		if spec.baseBoost > 0 {
			defaultSearchableFields = append(defaultSearchableFields, spec.weighted(spec.name, spec.baseBoost))
		}
		if spec.normBoost > 0 {
			defaultSearchableFields = append(defaultSearchableFields, spec.weighted(spec.name+".normalized", spec.normBoost))
		}
		if spec.textBoost > 0 {
			defaultSearchableFields = append(defaultSearchableFields, spec.weighted(spec.name+".text", spec.textBoost))
		}
		if spec.ngramBoost > 0 {
			defaultSearchableFields = append(defaultSearchableFields, spec.weighted(spec.name+".ngram", spec.ngramBoost))
		}
		if spec.prefixBoost > 0 {
			nonNgramPrefixFields = append(nonNgramPrefixFields, spec.weighted(spec.name, spec.prefixBoost))
			if spec.textBoost > 0 {
				nonNgramPrefixFields = append(nonNgramPrefixFields, spec.weighted(spec.name+".text", spec.prefixBoost))
			}
		}
		if spec.wildcardBoost > 0 {
			textSubstringWildcardFields = append(textSubstringWildcardFields, weightedField{
				field: spec.name,
				boost: spec.wildcardBoost,
			})
		}
	}
}

// prefixBoostFields задаёт приоритет префиксу от 2 символов (Fo -> Ford/Focus, cam -> Camry выше Primera Camino).
var prefixBoostFields = []weightedField{
	{field: "name", boost: 18},
	{field: "brand", boost: 20},
	{field: "brand.text", boost: 14},
	{field: "model", boost: 20},
	{field: "model.text", boost: 10},
	{field: "body_brand", boost: 8},
	{field: "body_brand.text", boost: 6},
	{field: "engine_brand", boost: 8},
	{field: "engine_brand.text", boost: 6},
	{field: "category", boost: 6},
	{field: "category.text", boost: 5},
}

var (
	qwertyWildcardFields = []string{"name", "brand", "model", "body_brand", "engine_brand", "category"}
	codeWildcardFields   = []string{"oem_code.normalized", "manufacturer_code.normalized", "number.normalized"}
	fuzzySearchFields    = []string{
		"name^2", "brand^1", "brand.text^1", "model^1", "model.text^1",
		"car_release_date.text^1", "car_release_period.text^1",
		"front_rear.text^1", "color.text^1", "transmission.text^1",
	}
)

func escapeWildcardTerm(s string) string {
	if !strings.ContainsAny(s, `\*?`) {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s) + 4)
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\', '*', '?':
			sb.WriteByte('\\')
		}
		sb.WriteByte(s[i])
	}
	return sb.String()
}

func buildTermQueries(term string, searchableFields []string) []esClause {
	termRunes := len([]rune(term))
	clauses := make([]esClause, 0, 36)

	clauses = append(clauses,
		esMultiMatch(term, searchableFields, "best_fields", 0),
		esMultiMatch(term, nonNgramPrefixFields, "bool_prefix", 0),
	)

	if termRunes >= 2 {
		lowerTerm := strings.ToLower(term)
		for _, fb := range prefixBoostFields {
			clauses = append(clauses, esPrefixCI(fb.field, lowerTerm, fb.boost))
		}
	}

	if termRunes >= 3 {
		pattern := "*" + escapeWildcardTerm(term) + "*"
		for _, fb := range textSubstringWildcardFields {
			clauses = append(clauses, esWildcardCI(fb.field, pattern, fb.boost))
		}
	}

	clauses = append(clauses, GetPositionTermQueries(term)...)
	clauses = appendQwertyTermClauses(clauses, term, termRunes, searchableFields)
	clauses = appendPartCodeTermClauses(clauses, term)

	return clauses
}

func appendQwertyTermClauses(clauses []esClause, term string, termRunes int, searchableFields []string) []esClause {
	if termRunes < 3 {
		return clauses
	}
	lowerTerm := strings.ToLower(term)
	qwerty := ConvertQwertyToRussian(lowerTerm)
	if qwerty == lowerTerm {
		return clauses
	}

	clauses = append(clauses, esMultiMatch(qwerty, searchableFields, "best_fields", 0.25))
	pattern := "*" + escapeWildcardTerm(qwerty) + "*"
	for _, field := range qwertyWildcardFields {
		clauses = append(clauses, esWildcardCI(field, pattern, 0.25))
	}
	return append(clauses, GetPositionTermQueries(qwerty)...)
}

func appendPartCodeTermClauses(clauses []esClause, term string) []esClause {
	clean := CleanPartNumber(term)
	if len(clean) < 3 {
		return clauses
	}
	clauses = append(clauses,
		esTerm("oem_code.normalized", clean, 25),
		esTerm("manufacturer_code.normalized", clean, 20),
		esTerm("number.normalized", clean, 20),
	)
	pattern := "*" + clean + "*"
	for _, field := range codeWildcardFields {
		clauses = append(clauses, esWildcardCI(field, pattern, 2.0))
	}
	return clauses
}

func buildSearchRelevanceBoosts(searchStr string, searchableFields []string) []esClause {
	should := []esClause{
		esMatch("name", searchStr, 100),
		esMatchPhrasePrefix("name", searchStr, 50),
		esMatchPhrasePrefix("brand.text", searchStr, 45),
		esMatchPhrasePrefix("model.text", searchStr, 45),
		esMultiMatch(searchStr, nonNgramPrefixFields, "bool_prefix", 40),
		esMultiMatch(searchStr, searchableFields, "best_fields", 15),
	}

	if clean := CleanPartNumber(searchStr); len(clean) >= 3 {
		should = append(should,
			esTerm("oem_code.normalized", clean, 150),
			esTerm("manufacturer_code.normalized", clean, 140),
			esTerm("number.normalized", clean, 130),
		)
	}

	trimmedLower := strings.ToLower(strings.TrimSpace(searchStr))
	if len([]rune(trimmedLower)) >= 3 {
		if qwerty := ConvertQwertyToRussian(trimmedLower); qwerty != trimmedLower {
			should = append(should,
				esMatch("name", qwerty, 2.0),
				esMultiMatch(qwerty, searchableFields, "best_fields", 0.5),
			)
		}
	}

	return append(should, esFuzzyMultiMatch(searchStr, fuzzySearchFields, 0.1))
}

func buildFragmentClauses(frag string) ([]esClause, []esClause) {
	terms := strings.Fields(frag)
	if len(terms) == 0 {
		return nil, nil
	}

	must := make([]esClause, 0, len(terms))
	for _, term := range terms {
		termQueries := buildTermQueries(term, defaultSearchableFields)
		must = append(must, esShouldMin(termQueries, 1))
	}
	should := buildSearchRelevanceBoosts(frag, defaultSearchableFields)
	return must, should
}

func buildMultiSearchQuery(fragments []string) esClause {
	multiShould := make([]esClause, 0, len(fragments))
	for _, frag := range fragments {
		must, should := buildFragmentClauses(frag)
		if len(must) == 0 {
			continue
		}
		multiShould = append(multiShould, esBool(must, nil, should, nil, 0))
	}
	if len(multiShould) == 0 {
		return nil
	}
	return esShouldMin(multiShould, 1)
}
