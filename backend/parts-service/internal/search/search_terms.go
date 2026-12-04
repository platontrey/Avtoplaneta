package search

import (
	"fmt"
	"regexp"
	"strings"
)

// multiSearchSplitRegex делит мультизапрос по разделителям:
// "бампер, фара; капот | крыло", "фара левая или фара правая", "bumper OR headlight".
var multiSearchSplitRegex = regexp.MustCompile(`(?i)(?:\s+(?:или|or)\s+|[\,\n\r;|]+)`)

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
	name             string
	baseBoost        int
	textBoost        int
	ngramBoost       int
	normBoost        int
	boolPrefixBoost  int
	exactPrefixBoost float64
	textPrefixBoost  float64
	wildcardBoost    float64
	fuzzyBoost       int
	excludeRelevance bool
}

type compiledFieldConfig struct {
	searchableFields []string
	relevanceFields  []string
	relevancePrefix  []string
	nonNgramPrefix   []string
	prefixBoosts     []weightedField
	wildcardBoosts   []weightedField
	fuzzyFields      []string
}

var searchFieldSpecs = []fieldSpec{
	{name: "name", baseBoost: 10, ngramBoost: 5, boolPrefixBoost: 10, exactPrefixBoost: 30, wildcardBoost: 25.0, fuzzyBoost: 2},
	{name: "brand", baseBoost: 4, textBoost: 4, ngramBoost: 3, boolPrefixBoost: 8, exactPrefixBoost: 55, textPrefixBoost: 14, wildcardBoost: 8.0, fuzzyBoost: 1},
	{name: "model", baseBoost: 4, textBoost: 4, ngramBoost: 3, boolPrefixBoost: 8, exactPrefixBoost: 55, textPrefixBoost: 10, wildcardBoost: 8.0, fuzzyBoost: 1},
	{name: "body_brand", baseBoost: 3, textBoost: 3, ngramBoost: 2, boolPrefixBoost: 5, exactPrefixBoost: 12, textPrefixBoost: 8, wildcardBoost: 4.0},
	{name: "engine_brand", baseBoost: 3, textBoost: 3, ngramBoost: 2, boolPrefixBoost: 5, exactPrefixBoost: 12, textPrefixBoost: 8, wildcardBoost: 4.0},
	{name: "oem_code", baseBoost: 4, textBoost: 4, normBoost: 6},
	{name: "manufacturer_code", baseBoost: 3, textBoost: 3, normBoost: 5},
	{name: "number", baseBoost: 4, textBoost: 1, normBoost: 5},
	{name: "supplier_code", baseBoost: 2, textBoost: 2, wildcardBoost: 1.5},
	{name: "vin", baseBoost: 3, textBoost: 3, wildcardBoost: 1.5},
	{name: "category", baseBoost: 3, textBoost: 3, ngramBoost: 2, boolPrefixBoost: 4, exactPrefixBoost: 8, textPrefixBoost: 6, wildcardBoost: 2.0},
	{name: "car_release_date", baseBoost: 3, textBoost: 3, ngramBoost: 2, boolPrefixBoost: 3, wildcardBoost: 1.0, fuzzyBoost: 1},
	{name: "car_release_period", baseBoost: 3, textBoost: 3, ngramBoost: 2, boolPrefixBoost: 3, wildcardBoost: 1.0, fuzzyBoost: 1},
	{name: "front_rear", baseBoost: 3, textBoost: 3, ngramBoost: 2, boolPrefixBoost: 3, fuzzyBoost: 1},
	{name: "left_right", baseBoost: 3, textBoost: 3, ngramBoost: 2, boolPrefixBoost: 3},
	{name: "top_bottom", baseBoost: 3, textBoost: 3, ngramBoost: 2, boolPrefixBoost: 3},
	{name: "color", baseBoost: 3, textBoost: 3, ngramBoost: 2, boolPrefixBoost: 3, fuzzyBoost: 1},
	{name: "condition", baseBoost: 2, textBoost: 2, ngramBoost: 1, boolPrefixBoost: 2},
	{name: "transmission", baseBoost: 3, textBoost: 3, ngramBoost: 2, boolPrefixBoost: 3, fuzzyBoost: 1},
	{name: "transmission_model", baseBoost: 3, textBoost: 3, ngramBoost: 2, boolPrefixBoost: 3, wildcardBoost: 2.0},
	{name: "drive", baseBoost: 3, textBoost: 3, ngramBoost: 2, boolPrefixBoost: 3},
	{name: "manufacturer", baseBoost: 2, textBoost: 2, ngramBoost: 1, boolPrefixBoost: 3, wildcardBoost: 1.0},
	{name: "defect", baseBoost: 2, textBoost: 2, boolPrefixBoost: 1, wildcardBoost: 0.4, excludeRelevance: true},
	{name: "season", baseBoost: 3, textBoost: 3, ngramBoost: 2, boolPrefixBoost: 3},
	{name: "diameter", baseBoost: 2, textBoost: 2},
	{name: "width", baseBoost: 2, textBoost: 2},
	{name: "profile", baseBoost: 2, textBoost: 2},
	{name: "drilling", baseBoost: 2, textBoost: 2},
	{name: "offset", baseBoost: 2, textBoost: 2},
	{name: "center_hole_diameter", baseBoost: 2, textBoost: 2},
	{name: "tire_model", baseBoost: 3, textBoost: 3, ngramBoost: 2, boolPrefixBoost: 4, wildcardBoost: 2.0},
	{name: "tire_quantity", baseBoost: 1, textBoost: 1},
	{name: "wear_percentage", baseBoost: 1, textBoost: 1},
	{name: "location", baseBoost: 3, textBoost: 3, ngramBoost: 2, boolPrefixBoost: 5, exactPrefixBoost: 45, wildcardBoost: 15.0},
	{name: "address", baseBoost: 1, textBoost: 1, boolPrefixBoost: 1},
	{name: "salesman", baseBoost: 1, textBoost: 1, boolPrefixBoost: 1},
	{name: "description", baseBoost: 1, boolPrefixBoost: 1, wildcardBoost: 0.2, excludeRelevance: true},
}

func buildFieldConfig(specs []fieldSpec) compiledFieldConfig {
	var cfg compiledFieldConfig
	weight := func(name string, boost int) string {
		return fmt.Sprintf("%s^%d", name, boost)
	}

	for _, s := range specs {
		var perField []string
		if s.baseBoost > 0 {
			perField = append(perField, weight(s.name, s.baseBoost))
		}
		if s.normBoost > 0 {
			perField = append(perField, weight(s.name+".normalized", s.normBoost))
		}
		if s.textBoost > 0 {
			perField = append(perField, weight(s.name+".text", s.textBoost))
		}
		if s.ngramBoost > 0 {
			perField = append(perField, weight(s.name+".ngram", s.ngramBoost))
		}
		cfg.searchableFields = append(cfg.searchableFields, perField...)
		if !s.excludeRelevance {
			cfg.relevanceFields = append(cfg.relevanceFields, perField...)
		}

		if s.boolPrefixBoost > 0 {
			var prefixPerField []string
			prefixPerField = append(prefixPerField, weight(s.name, s.boolPrefixBoost))
			if s.textBoost > 0 {
				prefixPerField = append(prefixPerField, weight(s.name+".text", s.boolPrefixBoost))
			}
			cfg.nonNgramPrefix = append(cfg.nonNgramPrefix, prefixPerField...)
			if !s.excludeRelevance {
				cfg.relevancePrefix = append(cfg.relevancePrefix, prefixPerField...)
			}
		}
		if s.exactPrefixBoost > 0 {
			cfg.prefixBoosts = append(cfg.prefixBoosts, weightedField{field: s.name, boost: s.exactPrefixBoost})
		}
		if s.textPrefixBoost > 0 {
			cfg.prefixBoosts = append(cfg.prefixBoosts, weightedField{field: s.name + ".text", boost: s.textPrefixBoost})
		}
		if s.wildcardBoost > 0 {
			cfg.wildcardBoosts = append(cfg.wildcardBoosts, weightedField{field: s.name, boost: s.wildcardBoost})
		}
		if s.fuzzyBoost > 0 {
			if s.textBoost > 0 {
				cfg.fuzzyFields = append(cfg.fuzzyFields, weight(s.name+".text", s.fuzzyBoost))
			} else {
				cfg.fuzzyFields = append(cfg.fuzzyFields, weight(s.name, s.fuzzyBoost))
			}
		}
	}
	return cfg
}

var (
	searchConfig            = buildFieldConfig(searchFieldSpecs)
	defaultSearchableFields = searchConfig.searchableFields
	nonNgramPrefixFields    = searchConfig.nonNgramPrefix
	qwertyWildcardFields    = []string{"name", "brand", "model", "body_brand", "engine_brand", "category"}
	codeWildcardFields      = []string{"oem_code.normalized", "manufacturer_code.normalized", "number.normalized"}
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

	// Один поисковый терм (например, "Г.В.74" или "81150-33630") может разбиваться анализатором
	// по знакам пунктуации на суб-токены ("г.в", "74"). operator=and не даёт половине токена
	// (например, "74" из КАМАЗ-740 или "г.в" из другой полки) перебивать точное совпадение.
	clauses = append(clauses,
		esMultiMatchOp(term, searchableFields, "best_fields", "and"),
		esMultiMatchOp(term, nonNgramPrefixFields, "bool_prefix", "and"),
	)

	if termRunes >= 2 {
		lowerTerm := strings.ToLower(term)
		for _, fb := range searchConfig.prefixBoosts {
			clauses = append(clauses, esPrefixCI(fb.field, lowerTerm, fb.boost))
		}
	}

	if termRunes >= 3 {
		pattern := "*" + escapeWildcardTerm(term) + "*"
		for _, fb := range searchConfig.wildcardBoosts {
			clauses = append(clauses, esWildcardCIBoost(fb.field, pattern, fb.boost))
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

	clauses = append(clauses, esMultiMatchBoostOp(qwerty, searchableFields, "best_fields", "and", 0.25))
	pattern := "*" + escapeWildcardTerm(qwerty) + "*"
	for _, field := range qwertyWildcardFields {
		clauses = append(clauses, esWildcardCIBoost(field, pattern, 0.25))
	}
	return append(clauses, GetPositionTermQueries(qwerty)...)
}

func appendPartCodeTermClauses(clauses []esClause, term string) []esClause {
	clean := CleanPartNumber(term)
	if len(clean) < 3 {
		return clauses
	}
	clauses = append(clauses,
		esTermBoost("oem_code.normalized", clean, 25),
		esTermBoost("manufacturer_code.normalized", clean, 20),
		esTermBoost("number.normalized", clean, 20),
	)
	pattern := "*" + clean + "*"
	for _, field := range codeWildcardFields {
		clauses = append(clauses, esWildcardCIBoost(field, pattern, 2.0))
	}
	return clauses
}

func buildSearchRelevanceBoosts(searchStr string) []esClause {
	should := []esClause{
		esMatchBoost("name", searchStr, 100),
		esMatchPhrasePrefix("name", searchStr, 50),
		esMatchPhrasePrefix("brand.text", searchStr, 12),
		esMatchPhrasePrefix("model.text", searchStr, 12),
		esMultiMatchBoost(searchStr, searchConfig.relevancePrefix, "bool_prefix", 40),
		esMultiMatchBoost(searchStr, searchConfig.relevanceFields, "best_fields", 15),
	}

	if clean := CleanPartNumber(searchStr); len(clean) >= 3 {
		should = append(should,
			esTermBoost("oem_code.normalized", clean, 150),
			esTermBoost("manufacturer_code.normalized", clean, 140),
			esTermBoost("number.normalized", clean, 130),
		)
	}

	trimmedLower := strings.ToLower(strings.TrimSpace(searchStr))
	if len([]rune(trimmedLower)) >= 3 {
		if qwerty := ConvertQwertyToRussian(trimmedLower); qwerty != trimmedLower {
			should = append(should,
				esMatchBoost("name", qwerty, 2.0),
				esMultiMatchBoost(qwerty, searchConfig.relevanceFields, "best_fields", 0.5),
			)
		}
	}

	return append(should, esFuzzyMultiMatch(searchStr, searchConfig.fuzzyFields, 0.1))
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
	should := buildSearchRelevanceBoosts(frag)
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
