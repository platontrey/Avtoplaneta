package search

import (
	"regexp"
	"strings"
)

var multiSearchSplitRegex = regexp.MustCompile(`(?i)(?:\s+(?:или|or)\s+|[\,\n\r;|]+)`)

var wildcardEscaper = strings.NewReplacer(
	`\`, `\\`,
	`*`, `\*`,
	`?`, `\?`,
)

// SplitMultiSearchQuery разбивает строку поиска на отдельные поисковые подзапросы,
// если используются разделители (запятая, точка с запятой, перенос строки, |, ключевые слова "или" / "or").
func SplitMultiSearchQuery(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}

	parts := multiSearchSplitRegex.Split(trimmed, -1)
	var result []string
	for _, p := range parts {
		clean := strings.TrimSpace(p)
		if clean != "" {
			result = append(result, clean)
		}
	}
	return result
}

var defaultSearchableFields = []string{
	"name^10", "name.ngram^5",
	"brand^4", "brand.text^4", "brand.ngram^3",
	"model^4", "model.text^4", "model.ngram^3",
	"body_brand^3", "body_brand.text^3", "body_brand.ngram^2",
	"engine_brand^3", "engine_brand.text^3", "engine_brand.ngram^2",
	"number^4", "number.normalized^5", "number.text^4",
	"oem_code^4", "oem_code.normalized^6", "oem_code.text^4",
	"manufacturer_code^3", "manufacturer_code.normalized^5", "manufacturer_code.text^3",
	"supplier_code^2", "supplier_code.text^2",
	"vin^3", "vin.text^3",
	"category^3", "category.text^3", "category.ngram^2",
	"car_release_date^3", "car_release_date.text^3", "car_release_date.ngram^2",
	"car_release_period^3", "car_release_period.text^3", "car_release_period.ngram^2",
	"front_rear^3", "front_rear.text^3", "front_rear.ngram^2",
	"left_right^3", "left_right.text^3", "left_right.ngram^2",
	"top_bottom^3", "top_bottom.text^3", "top_bottom.ngram^2",
	"color^3", "color.text^3", "color.ngram^2",
	"condition^2", "condition.text^2", "condition.ngram^1",
	"transmission^3", "transmission.text^3", "transmission.ngram^2",
	"transmission_model^3", "transmission_model.text^3", "transmission_model.ngram^2",
	"drive^3", "drive.text^3", "drive.ngram^2",
	"manufacturer^2", "manufacturer.text^2", "manufacturer.ngram^1",
	"defect^2", "defect.text^2",
	"season^3", "season.text^3", "season.ngram^2",
	"diameter^2", "diameter.text^2",
	"width^2", "width.text^2",
	"profile^2", "profile.text^2",
	"drilling^2", "drilling.text^2",
	"offset^2", "offset.text^2",
	"center_hole_diameter^2", "center_hole_diameter.text^2",
	"tire_model^3", "tire_model.text^3", "tire_model.ngram^2",
	"tire_quantity^1", "tire_quantity.text^1",
	"wear_percentage^1", "wear_percentage.text^1",
	"location^1", "location.text^1",
	"address^1", "address.text^1",
	"salesman^1", "salesman.text^1",
	"description^1",
}

// nonNgramPrefixFields покрывает базовые и .text-поля без edge_ngram (исключает взрыв >1024 клауз
// и корректно работает даже при стандартном маппинге без .text/.ngram подполей).
var nonNgramPrefixFields = []string{
	"name^10",
	"brand^8", "brand.text^8",
	"model^8", "model.text^8",
	"body_brand^5", "body_brand.text^5",
	"engine_brand^5", "engine_brand.text^5",
	"category^4", "category.text^4",
	"car_release_date^3", "car_release_date.text^3",
	"car_release_period^3", "car_release_period.text^3",
	"tire_model^4", "tire_model.text^4",
	"manufacturer^3", "manufacturer.text^3",
	"transmission_model^3", "transmission_model.text^3",
	"transmission^3", "transmission.text^3",
	"drive^3", "drive.text^3",
	"condition^2", "condition.text^2",
	"color^3", "color.text^3",
	"front_rear^3", "front_rear.text^3",
	"left_right^3", "left_right.text^3",
	"top_bottom^3", "top_bottom.text^3",
	"season^3", "season.text^3",
	"defect^1",
	"description^1",
	"location^1", "location.text^1",
	"address^1", "address.text^1",
	"salesman^1", "salesman.text^1",
}

type fieldBoost struct {
	field string
	boost float64
}

// prefixBoostFields задаёт приоритет префиксному совпадению от 2 символов (Fo -> Ford/Focus, mer -> Mercedes),
// чтобы префикс марки/модели/названия всегда обгонял случайную подстроку в середине другого слова (Primera).
var prefixBoostFields = []fieldBoost{
	{field: "name", boost: 18.0},
	{field: "brand", boost: 16.0},
	{field: "brand.text", boost: 16.0},
	{field: "model", boost: 15.0},
	{field: "model.text", boost: 15.0},
	{field: "body_brand", boost: 8.0},
	{field: "body_brand.text", boost: 8.0},
	{field: "engine_brand", boost: 8.0},
	{field: "engine_brand.text", boost: 8.0},
	{field: "category", boost: 6.0},
	{field: "category.text", boost: 6.0},
}

// textSubstringWildcardFields — базовые не-.ngram поля с дифференцированными весами для подстрочного поиска *term*,
// чтобы совпадение в названии/марке/модели всегда ранжировалось выше описания и дефектов.
var textSubstringWildcardFields = []fieldBoost{
	{field: "name", boost: 4.0},
	{field: "brand", boost: 2.5},
	{field: "model", boost: 2.5},
	{field: "body_brand", boost: 1.5},
	{field: "engine_brand", boost: 1.5},
	{field: "category", boost: 1.5},
	{field: "transmission_model", boost: 1.5},
	{field: "tire_model", boost: 1.5},
	{field: "supplier_code", boost: 1.5},
	{field: "vin", boost: 1.5},
	{field: "car_release_date", boost: 1.0},
	{field: "car_release_period", boost: 1.0},
	{field: "manufacturer", boost: 1.0},
	{field: "defect", boost: 0.6},
	{field: "description", boost: 0.4},
}

var qwertyWildcardFields = []string{
	"name",
	"brand",
	"model",
	"body_brand",
	"engine_brand",
	"category",
}

var codeWildcardFields = []string{"oem_code.normalized", "manufacturer_code.normalized", "number.normalized"}

func escapeWildcardTerm(s string) string {
	return wildcardEscaper.Replace(s)
}

func buildTermQueries(term string, searchableFields []string) []map[string]interface{} {
	termRunes := len([]rune(term))
	termQueries := make([]map[string]interface{}, 0, 36)

	// 1. Точное / edge_ngram (.ngram, part_number_analyzer) / стеммированное совпадение по всем полям
	termQueries = append(termQueries, map[string]interface{}{
		"multi_match": map[string]interface{}{
			"query":  term,
			"fields": searchableFields,
			"type":   "best_fields",
		},
	})

	// 2. Префиксный поиск по базовым и .text-полям (без дублирования .ngram полей)
	termQueries = append(termQueries, map[string]interface{}{
		"multi_match": map[string]interface{}{
			"query":  term,
			"fields": nonNgramPrefixFields,
			"type":   "bool_prefix",
		},
	})

	// 3. Явный префиксный буст от 2 символов (constant_score) по ключевым полям (Fo -> Ford/Focus, mer -> Mercedes)
	if termRunes >= 2 {
		lowerTerm := strings.ToLower(term)
		for _, fb := range prefixBoostFields {
			termQueries = append(termQueries, map[string]interface{}{
				"prefix": map[string]interface{}{
					fb.field: map[string]interface{}{
						"value":            lowerTerm,
						"case_insensitive": true,
						"boost":            fb.boost,
					},
				},
			})
		}
	}

	// 4. Подстрочный поиск (*term*) от 3 символов с дифференцированными весами полей (без top_terms_50)
	if termRunes >= 3 {
		escaped := escapeWildcardTerm(term)
		for _, fb := range textSubstringWildcardFields {
			termQueries = append(termQueries, map[string]interface{}{
				"wildcard": map[string]interface{}{
					fb.field: map[string]interface{}{
						"value":            "*" + escaped + "*",
						"case_insensitive": true,
						"boost":            fb.boost,
					},
				},
			})
		}
	}

	// 5. Позиционные синонимы (F/R/L и перед/зад/право/лево/верх/низ)
	if posQueries := GetPositionTermQueries(term); len(posQueries) > 0 {
		termQueries = append(termQueries, posQueries...)
	}

	// 6. Резервный вариант для неверной QWERTY-раскладки (afhf -> фара, gjlm -> подь) —
	// только от 3 символов и с низким бустом 0.25, чтобы никогда не вытеснять реальный латинский ввод (Fo -> Ford).
	termLower := strings.ToLower(term)
	if termRunes >= 3 {
		tQwerty := ConvertQwertyToRussian(termLower)
		if tQwerty != termLower {
			termQueries = append(termQueries, map[string]interface{}{
				"multi_match": map[string]interface{}{
					"query":  tQwerty,
					"fields": searchableFields,
					"type":   "best_fields",
					"boost":  0.25,
				},
			})
			escapedQwerty := escapeWildcardTerm(tQwerty)
			for _, field := range qwertyWildcardFields {
				termQueries = append(termQueries, map[string]interface{}{
					"wildcard": map[string]interface{}{
						field: map[string]interface{}{
							"value":            "*" + escapedQwerty + "*",
							"case_insensitive": true,
							"boost":            0.25,
						},
					},
				})
			}
			if posQueries := GetPositionTermQueries(tQwerty); len(posQueries) > 0 {
				termQueries = append(termQueries, posQueries...)
			}
		}
	}

	cleanTerm := CleanPartNumber(term)
	if cleanTerm != "" && len(cleanTerm) >= 3 {
		termQueries = append(termQueries,
			map[string]interface{}{
				"term": map[string]interface{}{
					"oem_code.normalized": map[string]interface{}{
						"value": cleanTerm,
						"boost": 25.0,
					},
				},
			},
			map[string]interface{}{
				"term": map[string]interface{}{
					"manufacturer_code.normalized": map[string]interface{}{
						"value": cleanTerm,
						"boost": 20.0,
					},
				},
			},
			map[string]interface{}{
				"term": map[string]interface{}{
					"number.normalized": map[string]interface{}{
						"value": cleanTerm,
						"boost": 20.0,
					},
				},
			},
		)
		// Подстрочный поиск фрагментов артикулов от 3 символов с дефолтным constant_score rewrite
		for _, field := range codeWildcardFields {
			termQueries = append(termQueries, map[string]interface{}{
				"wildcard": map[string]interface{}{
					field: map[string]interface{}{
						"value":            "*" + cleanTerm + "*",
						"case_insensitive": true,
						"boost":            2.0,
					},
				},
			})
		}
	}

	return termQueries
}

func buildSearchRelevanceBoosts(searchStr string, searchableFields []string) []map[string]interface{} {
	should := []map[string]interface{}{
		// Точное совпадение в названии (Максимальный приоритет 100.0)
		{
			"match": map[string]interface{}{
				"name": map[string]interface{}{
					"query": searchStr,
					"boost": 100.0,
				},
			},
		},
		// Фразовое совпадение с префиксом в названии
		{
			"match_phrase_prefix": map[string]interface{}{
				"name": map[string]interface{}{
					"query": searchStr,
					"boost": 50.0,
				},
			},
		},
		// Точное/префиксное совпадение марки и модели
		{
			"match_phrase_prefix": map[string]interface{}{
				"brand.text": map[string]interface{}{
					"query": searchStr,
					"boost": 45.0,
				},
			},
		},
		{
			"match_phrase_prefix": map[string]interface{}{
				"model.text": map[string]interface{}{
					"query": searchStr,
					"boost": 45.0,
				},
			},
		},
		// Префиксный буст по всей строке по базовым и .text полям (без .ngram explosion)
		{
			"multi_match": map[string]interface{}{
				"query":  searchStr,
				"fields": nonNgramPrefixFields,
				"type":   "bool_prefix",
				"boost":  40.0,
			},
		},
		// Совпадение всей поисковой фразы целиком по всем полям
		{
			"multi_match": map[string]interface{}{
				"query":  searchStr,
				"fields": searchableFields,
				"type":   "best_fields",
				"boost":  15.0,
			},
		},
	}

	cleanSearch := CleanPartNumber(searchStr)
	if cleanSearch != "" && len(cleanSearch) >= 3 {
		should = append(should,
			map[string]interface{}{
				"term": map[string]interface{}{
					"oem_code.normalized": map[string]interface{}{
						"value": cleanSearch,
						"boost": 150.0,
					},
				},
			},
			map[string]interface{}{
				"term": map[string]interface{}{
					"manufacturer_code.normalized": map[string]interface{}{
						"value": cleanSearch,
						"boost": 140.0,
					},
				},
			},
			map[string]interface{}{
				"term": map[string]interface{}{
					"number.normalized": map[string]interface{}{
						"value": cleanSearch,
						"boost": 130.0,
					},
				},
			},
		)
	}

	// Мягкий буст только для неверной QWERTY-раскладки от 3 символов (без агрессивного перебивания оригинала)
	trimmedLower := strings.ToLower(strings.TrimSpace(searchStr))
	if len([]rune(trimmedLower)) >= 3 {
		qwertySearch := ConvertQwertyToRussian(trimmedLower)
		if qwertySearch != trimmedLower {
			should = append(should,
				map[string]interface{}{
					"match": map[string]interface{}{
						"name": map[string]interface{}{
							"query": qwertySearch,
							"boost": 2.0,
						},
					},
				},
				map[string]interface{}{
					"multi_match": map[string]interface{}{
						"query":  qwertySearch,
						"fields": searchableFields,
						"type":   "best_fields",
						"boost":  0.5,
					},
				},
			)
		}
	}

	// Нечёткий поиск для компенсации опечаток
	should = append(should, map[string]interface{}{
		"multi_match": map[string]interface{}{
			"query":                searchStr,
			"fields":               []string{"name^2", "brand^1", "brand.text^1", "model^1", "model.text^1", "car_release_date.text^1", "car_release_period.text^1", "front_rear.text^1", "color.text^1", "transmission.text^1"},
			"type":                 "best_fields",
			"fuzziness":            "AUTO:4,7",
			"prefix_length":        2,
			"minimum_should_match": "75%",
			"boost":                0.1,
		},
	})

	return should
}

// buildSingleFragmentQuery строит bool запрос для отдельного фрагмента мультипоиска
func buildSingleFragmentQuery(frag string, searchableFields []string) map[string]interface{} {
	terms := strings.Fields(frag)
	if len(terms) == 0 {
		return nil
	}

	fragMust := make([]map[string]interface{}, 0, len(terms))
	for _, term := range terms {
		if strings.TrimSpace(term) == "" {
			continue
		}
		termQueries := buildTermQueries(term, searchableFields)
		fragMust = append(fragMust, map[string]interface{}{
			"bool": map[string]interface{}{
				"should":               termQueries,
				"minimum_should_match": 1,
			},
		})
	}

	fragShould := buildSearchRelevanceBoosts(frag, searchableFields)

	fragBool := map[string]interface{}{
		"must": fragMust,
	}
	if len(fragShould) > 0 {
		fragBool["should"] = fragShould
	}

	return map[string]interface{}{
		"bool": fragBool,
	}
}

func buildMultiSearchQuery(fragments []string) map[string]interface{} {
	multiShould := make([]map[string]interface{}, 0, len(fragments))
	for _, frag := range fragments {
		if fragQuery := buildSingleFragmentQuery(frag, defaultSearchableFields); fragQuery != nil {
			multiShould = append(multiShould, fragQuery)
		}
	}
	if len(multiShould) == 0 {
		return nil
	}
	return map[string]interface{}{
		"bool": map[string]interface{}{
			"should":               multiShould,
			"minimum_should_match": 1,
		},
	}
}

func buildSingleSearchQuery(frag string) ([]map[string]interface{}, []map[string]interface{}) {
	var must []map[string]interface{}
	for _, term := range strings.Fields(frag) {
		if strings.TrimSpace(term) == "" {
			continue
		}
		termQueries := buildTermQueries(term, defaultSearchableFields)
		must = append(must, map[string]interface{}{
			"bool": map[string]interface{}{
				"should":               termQueries,
				"minimum_should_match": 1,
			},
		})
	}
	should := buildSearchRelevanceBoosts(frag, defaultSearchableFields)
	return must, should
}
