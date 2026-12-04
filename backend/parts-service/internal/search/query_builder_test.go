package search

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"parts-service/internal/domain"
)

func TestSplitMultiSearchQuery(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "empty input",
			input:    "",
			expected: nil,
		},
		{
			name:     "whitespace only",
			input:    "   \t\n  ",
			expected: nil,
		},
		{
			name:     "single word",
			input:    "бампер",
			expected: []string{"бампер"},
		},
		{
			name:     "single phrase with multiple words",
			input:    "бампер передний toyota camry",
			expected: []string{"бампер передний toyota camry"},
		},
		{
			name:     "comma separated",
			input:    "бампер, фара, капот",
			expected: []string{"бампер", "фара", "капот"},
		},
		{
			name:     "semicolon separated",
			input:    "капот camry; крыло camry",
			expected: []string{"капот camry", "крыло camry"},
		},
		{
			name:     "newline separated",
			input:    "бампер\nфара\r\nкапот",
			expected: []string{"бампер", "фара", "капот"},
		},
		{
			name:     "pipe separated",
			input:    "дверь левая | дверь правая",
			expected: []string{"дверь левая", "дверь правая"},
		},
		{
			name:     "russian keyword ИЛИ uppercase and lowercase",
			input:    "фара левая ИЛИ фара правая или решетка",
			expected: []string{"фара левая", "фара правая", "решетка"},
		},
		{
			name:     "english keyword OR",
			input:    "bumper OR headlight",
			expected: []string{"bumper", "headlight"},
		},
		{
			name:     "embedded substrings like мотор or форсунка are not split",
			input:    "мотор форсунка",
			expected: []string{"мотор форсунка"},
		},
		{
			name:     "OEM codes list",
			input:    "81150-33630, 81110-33630; 53101-33230",
			expected: []string{"81150-33630", "81110-33630", "53101-33230"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := SplitMultiSearchQuery(tt.input)
			assert.Equal(t, tt.expected, actual)
		})
	}
}

func TestBuildElasticsearchQuery_SingleSearch(t *testing.T) {
	params := domain.InventoryQueryParams{
		Search: "бампер передний",
	}

	query := BuildElasticsearchQuery(params)
	require.NotNil(t, query)

	boolQ, ok := query["bool"].(map[string]interface{})
	require.True(t, ok)

	mustList, ok := boolQ["must"].([]map[string]interface{})
	require.True(t, ok)
	// Для одиночного поиска должно быть по 1 must-условию на каждое слово ("бампер", "передний")
	assert.Len(t, mustList, 2)

	shouldList, ok := boolQ["should"].([]map[string]interface{})
	require.True(t, ok)
	assert.NotEmpty(t, shouldList)
}

func TestBuildElasticsearchQuery_MultiSearch(t *testing.T) {
	params := domain.InventoryQueryParams{
		Search: "бампер передний, фара левая camry",
	}

	query := BuildElasticsearchQuery(params)
	require.NotNil(t, query)

	boolQ, ok := query["bool"].(map[string]interface{})
	require.True(t, ok)

	mustList, ok := boolQ["must"].([]map[string]interface{})
	require.True(t, ok)
	require.Len(t, mustList, 1)

	// Внутри must[0] должна быть bool-обёртка со should на 2 фрагмента
	multiBool, ok := mustList[0]["bool"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, 1, multiBool["minimum_should_match"])

	multiShould, ok := multiBool["should"].([]map[string]interface{})
	require.True(t, ok)
	assert.Len(t, multiShould, 2)

	// Фрагмент 1: "бампер передний"
	frag1Bool := multiShould[0]["bool"].(map[string]interface{})
	frag1Must := frag1Bool["must"].([]map[string]interface{})
	assert.Len(t, frag1Must, 2) // "бампер", "передний"

	// Фрагмент 2: "фара левая camry"
	frag2Bool := multiShould[1]["bool"].(map[string]interface{})
	frag2Must := frag2Bool["must"].([]map[string]interface{})
	assert.Len(t, frag2Must, 3) // "фара", "левая", "camry"
}

func TestCleanPartNumber(t *testing.T) {
	assert.Equal(t, "8628060321", CleanPartNumber("86280-60321"))
	assert.Equal(t, "8628060321", CleanPartNumber("86280 60321"))
	assert.Equal(t, "8628060321", CleanPartNumber("  86280-60321  "))
	assert.Equal(t, "8628060321", CleanPartNumber("8628060321"))
	assert.Equal(t, "8628015000", CleanPartNumber("86280-15000"))
	assert.NotEqual(t, CleanPartNumber("86280-60321"), CleanPartNumber("86280-15000"))
	assert.Equal(t, "a2229003300", CleanPartNumber("A-222-900-33-00"))
}

func TestBuildElasticsearchQuery_ExactCodes(t *testing.T) {
	params := domain.InventoryQueryParams{
		Number:           "  12345-AB ",
		OEMCode:          " 86280-60321 ",
		ManufacturerCode: " DENSO-001 ",
	}

	query := BuildElasticsearchQuery(params)
	require.NotNil(t, query)

	boolQ, ok := query["bool"].(map[string]interface{})
	require.True(t, ok)

	filterList, ok := boolQ["filter"].([]map[string]interface{})
	require.True(t, ok)
	require.NotEmpty(t, filterList)

	expected := map[string]struct {
		raw  string
		norm string
	}{
		"number":            {raw: "12345-AB", norm: "12345ab"},
		"oem_code":          {raw: "86280-60321", norm: "8628060321"},
		"manufacturer_code": {raw: "DENSO-001", norm: "denso001"},
	}
	foundRaw := map[string]bool{}
	foundNorm := map[string]bool{}

	for _, f := range filterList {
		subBool, ok := f["bool"].(map[string]interface{})
		if !ok {
			continue
		}
		shouldList, _ := subBool["should"].([]map[string]interface{})
		for _, s := range shouldList {
			termQ, ok := s["term"].(map[string]interface{})
			if !ok {
				continue
			}
			for field, exp := range expected {
				if cfg, exists := termQ[field].(map[string]interface{}); exists {
					foundRaw[field] = true
					assert.Equal(t, exp.raw, cfg["value"])
					assert.Equal(t, true, cfg["case_insensitive"])
				}
				if cfg, exists := termQ[field+".normalized"].(map[string]interface{}); exists {
					foundNorm[field] = true
					assert.Equal(t, exp.norm, cfg["value"])
					assert.Equal(t, true, cfg["case_insensitive"])
				}
			}
		}
	}

	for field := range expected {
		assert.True(t, foundRaw[field], "Точный keyword-фильтр по %s должен присутствовать", field)
		assert.True(t, foundNorm[field], "Нормализованный фильтр %s.normalized должен присутствовать", field)
	}

	rawJSON, err := json.Marshal(filterList)
	require.NoError(t, err)
	jsonStr := string(rawJSON)
	assert.NotContains(t, jsonStr, ".text", "коды не должны использовать .text edge_ngram во избежание ложных частичных совпадений")
}

func TestBuildElasticsearchQuery_DiscreteAndFlexibleFilters(t *testing.T) {
	params := domain.InventoryQueryParams{
		Number:            "  ART-001  ",
		Color:             " Черный ",
		SupplierCode:      " SUP-42 ",
		OEMCode:           " OEM-777 ",
		Transmission:      " АКПП ",
		FrontRear:         " F ",
		LeftRight:         " Левый ",
		TransmissionModel: " U660E ",
		Drive:             " Полный ",
		TopBottom:         " Середина ",
		Location:          " Стеллаж A-1 ",
		Address:           " Томск, Профсоюзная 2/11 ",
		ManufacturerCode:  " MFR-999 ",
		Condition:         " Б/У ",
		Defect:            " Царапина ",
	}

	query := BuildElasticsearchQuery(params)
	require.NotNil(t, query)

	boolQ := query["bool"].(map[string]interface{})
	filterList := boolQ["filter"].([]map[string]interface{})

	// quantity >= 0 + 13 параметров + condition + defect = 16 clauses
	assert.Len(t, filterList, 16)

	discreteExpected := map[string]string{
		"supplier_code": "SUP-42",
	}
	foundDiscrete := make(map[string]bool, len(discreteExpected))
	foundFlexible := map[string]bool{
		"color": false, "location": false, "address": false, "transmission_model": false,
	}
	foundDefect := false
	foundCondition := false
	foundPosition := make(map[string]int, 3)
	foundTransmissionTerms := map[string]bool{}
	foundDriveTerms := map[string]bool{}
	foundTransmissionPrefixSpace := false

	for _, f := range filterList {
		if termQ, ok := f["term"].(map[string]interface{}); ok {
			for field, expVal := range discreteExpected {
				if cfg, exists := termQ[field].(map[string]interface{}); exists {
					foundDiscrete[field] = true
					assert.Equal(t, expVal, cfg["value"])
					assert.Equal(t, true, cfg["case_insensitive"])
				}
			}
		}
		if subBool, ok := f["bool"].(map[string]interface{}); ok {
			assert.Equal(t, 1, subBool["minimum_should_match"])
			shouldList := subBool["should"].([]map[string]interface{})
			for _, s := range shouldList {
				if prefixQ, ok := s["prefix"].(map[string]interface{}); ok {
					if cfg, exists := prefixQ["transmission"].(map[string]interface{}); exists {
						if cfg["value"] == "акпп " && cfg["case_insensitive"] == true {
							foundTransmissionPrefixSpace = true
						}
					}
				}
				if termQ, ok := s["term"].(map[string]interface{}); ok {
					for field := range foundFlexible {
						if _, exists := termQ[field]; exists {
							foundFlexible[field] = true
						}
					}
					if _, exists := termQ["defect.keyword"]; exists {
						foundDefect = true
					}
					if _, exists := termQ["condition"]; exists {
						foundCondition = true
					}
					if cfg, exists := termQ["transmission"].(map[string]interface{}); exists {
						assert.Equal(t, true, cfg["case_insensitive"])
						foundTransmissionTerms[cfg["value"].(string)] = true
					}
					if cfg, exists := termQ["drive"].(map[string]interface{}); exists {
						assert.Equal(t, true, cfg["case_insensitive"])
						foundDriveTerms[cfg["value"].(string)] = true
					}
					for _, posField := range []string{"front_rear", "left_right", "top_bottom"} {
						if rawCfg, exists := termQ[posField]; exists {
							cfg := rawCfg.(map[string]interface{})
							assert.Equal(t, true, cfg["case_insensitive"])
							foundPosition[posField]++
						}
					}
				}
			}
		}
	}

	for field := range discreteExpected {
		assert.True(t, foundDiscrete[field], "не найден точный дискретный фильтр для поля %s", field)
	}
	for field, ok := range foundFlexible {
		assert.True(t, ok, "не найден гибкий фильтр для вариативного поля %s", field)
	}
	assert.True(t, foundDefect, "должен присутствовать фильтр по defect.keyword")
	assert.True(t, foundCondition, "должен присутствовать фильтр по condition")
	assert.Greater(t, foundPosition["front_rear"], 1)
	assert.Greater(t, foundPosition["left_right"], 1)
	assert.Greater(t, foundPosition["top_bottom"], 1)
	assert.True(t, foundTransmissionTerms["АКПП"])
	assert.True(t, foundTransmissionTerms["AКПП"], "фильтр АКПП должен включать латинский омоглиф AКПП")
	assert.True(t, foundTransmissionTerms["ТИПТРОНИК"])
	assert.True(t, foundTransmissionPrefixSpace, "фильтр АКПП должен включать пробельный префикс акпп ")
	assert.True(t, foundDriveTerms["Полный"])
	assert.True(t, foundDriveTerms["4WD"], "фильтр Полный должен включать 4WD")

	rawJSON, err := json.Marshal(filterList)
	require.NoError(t, err)
	jsonStr := string(rawJSON)
	assert.Contains(t, jsonStr, "color.ngram")
	assert.Contains(t, jsonStr, "location.ngram")
	assert.Contains(t, jsonStr, "address.ngram")
	assert.Contains(t, jsonStr, "transmission_model.ngram")
	assert.Contains(t, jsonStr, "defect.ngram")
	assert.Contains(t, jsonStr, "*б/у*")
	assert.NotContains(t, jsonStr, "*бу*", "короткая форма *бу* не должна попадать в wildcard")

	t.Run("whitespace-only exact fields are ignored", func(t *testing.T) {
		blankParams := domain.InventoryQueryParams{
			Number:            "   ",
			Color:             "\t",
			SupplierCode:      "  ",
			OEMCode:           "  ",
			Transmission:      " ",
			FrontRear:         "  ",
			LeftRight:         " ",
			TransmissionModel: " ",
			Drive:             " ",
			TopBottom:         " ",
			Location:          " ",
			Address:           " ",
			ManufacturerCode:  " ",
			Condition:         " ",
			Defect:            " ",
		}
		q := BuildElasticsearchQuery(blankParams)
		bq := q["bool"].(map[string]interface{})
		// Остаётся только обязательный range quantity >= 0
		assert.Len(t, bq["filter"].([]map[string]interface{}), 1)
	})

	t.Run("unknown custom position value collapses to single term", func(t *testing.T) {
		customParams := domain.InventoryQueryParams{
			FrontRear: "  Центр ",
		}
		q := BuildElasticsearchQuery(customParams)
		bq := q["bool"].(map[string]interface{})
		filters := bq["filter"].([]map[string]interface{})
		require.Len(t, filters, 2)
		termQ, ok := filters[1]["term"].(map[string]interface{})
		require.True(t, ok)
		cfg := termQ["front_rear"].(map[string]interface{})
		assert.Equal(t, "Центр", cfg["value"])
		assert.Equal(t, true, cfg["case_insensitive"])
	})

	t.Run("condition Novoe expands to russian and english synonyms", func(t *testing.T) {
		q := BuildElasticsearchQuery(domain.InventoryQueryParams{Condition: " Новое "})
		raw, err := json.Marshal(q)
		require.NoError(t, err)
		s := string(raw)
		assert.Contains(t, s, `"Новое"`)
		assert.Contains(t, s, `"Новый"`)
		assert.Contains(t, s, `"New"`)
		assert.Contains(t, s, `"*новое*"`)
		assert.Contains(t, s, `"*новый*"`)
		assert.Contains(t, s, `"*new*"`)
	})

	t.Run("transmission Robotizirovannaya expands to ROBOT and DSG and MKPP includes latin homoglyph", func(t *testing.T) {
		qRobot := BuildElasticsearchQuery(domain.InventoryQueryParams{Transmission: " Роботизированная "})
		rawRobot, err := json.Marshal(qRobot)
		require.NoError(t, err)
		sRobot := string(rawRobot)
		assert.Contains(t, sRobot, `"Роботизированная"`)
		assert.Contains(t, sRobot, `"Робот"`)
		assert.Contains(t, sRobot, `"DSG"`)

		qMkpp := BuildElasticsearchQuery(domain.InventoryQueryParams{Transmission: " МКПП "})
		rawMkpp, err := json.Marshal(qMkpp)
		require.NoError(t, err)
		sMkpp := string(rawMkpp)
		assert.Contains(t, sMkpp, `"МКПП"`)
		assert.Contains(t, sMkpp, `"MКПП"`)
	})

	t.Run("drive Zadniy expands to Zadniy 2WD", func(t *testing.T) {
		qDrive := BuildElasticsearchQuery(domain.InventoryQueryParams{Drive: " Задний "})
		rawDrive, err := json.Marshal(qDrive)
		require.NoError(t, err)
		sDrive := string(rawDrive)
		assert.Contains(t, sDrive, `"Задний"`)
		assert.Contains(t, sDrive, `"Задний 2WD"`)
		assert.Contains(t, sDrive, `"задний "`)
	})

	t.Run("custom transmission AKPP-Variator keeps single exact term", func(t *testing.T) {
		qCustom := BuildElasticsearchQuery(domain.InventoryQueryParams{Transmission: " АКПП-Вариатор "})
		bq := qCustom["bool"].(map[string]interface{})
		filters := bq["filter"].([]map[string]interface{})
		require.Len(t, filters, 2)
		termQ, ok := filters[1]["term"].(map[string]interface{})
		require.True(t, ok)
		cfg := termQ["transmission"].(map[string]interface{})
		assert.Equal(t, "АКПП-Вариатор", cfg["value"])
	})
}

func TestBuildElasticsearchQuery_ExcludesToDeleteAtAndCaseInsensitiveFilters(t *testing.T) {
	params := domain.InventoryQueryParams{
		Brand:  "toyota",
		VIN:    "jtm53rev",
		Status: "ACTIVE",
	}

	query := BuildElasticsearchQuery(params)
	boolQ, ok := query["bool"].(map[string]interface{})
	require.True(t, ok)

	mustNot, ok := boolQ["must_not"].([]map[string]interface{})
	require.True(t, ok)
	require.Len(t, mustNot, 1)
	existsMap, ok := mustNot[0]["exists"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "to_delete_at", existsMap["field"])

	filters := boolQ["filter"].([]map[string]interface{})
	foundBrandCaseInsensitive := false
	foundVINCaseInsensitive := false
	foundStatusTrue := false

	for _, f := range filters {
		if termMap, ok := f["term"].(map[string]interface{}); ok {
			if v, ok := termMap["status"].(bool); ok && v {
				foundStatusTrue = true
			}
		}
		subBool, ok := f["bool"].(map[string]interface{})
		if !ok {
			continue
		}
		shouldList, ok := subBool["should"].([]map[string]interface{})
		if !ok {
			continue
		}
		for _, clause := range shouldList {
			if termMap, ok := clause["term"].(map[string]interface{}); ok {
				if bObj, ok := termMap["brand"].(map[string]interface{}); ok && bObj["case_insensitive"] == true {
					foundBrandCaseInsensitive = true
				}
				if vObj, ok := termMap["vin"].(map[string]interface{}); ok && vObj["case_insensitive"] == true {
					foundVINCaseInsensitive = true
				}
			}
		}
	}

	assert.True(t, foundBrandCaseInsensitive, "brand term filter must set case_insensitive=true")
	assert.True(t, foundVINCaseInsensitive, "vin term filter must set case_insensitive=true")
	assert.True(t, foundStatusTrue, "status=ACTIVE must resolve to boolean true")
}

func TestBuildTermQueries_NoTranslitHijackingAndPrioritizedPrefixes(t *testing.T) {
	for _, field := range nonNgramPrefixFields {
		assert.False(t, strings.Contains(field, ".ngram"), "nonNgramPrefixFields must not contain .ngram field: %s", field)
	}
	assert.Contains(t, nonNgramPrefixFields, "brand^8")
	assert.Contains(t, nonNgramPrefixFields, "model^8")

	// Запрос "Fo" не должен транслитерироваться в "фо" (Фонарь/Форсунка) или в QWERTY "ащ",
	// а должен искать префиксы по brand/model (Ford, Focus).
	qFo := buildTermQueries("Fo", defaultSearchableFields)
	foJSON, err := json.Marshal(qFo)
	require.NoError(t, err)
	foStr := string(foJSON)

	assert.NotContains(t, foStr, `"фо"`, "latin prefix Fo must not be transliterated to Cyrillic фо")
	assert.NotContains(t, foStr, `"ащ"`, "short 2-char latin input must not trigger QWERTY fallback")
	assert.Contains(t, foStr, `"prefix":{"brand":{"boost":55,"case_insensitive":true,"value":"fo"}}`)
	assert.Contains(t, foStr, `"prefix":{"model":{"boost":55,"case_insensitive":true,"value":"fo"}}`)

	// Запрос "mer" (3 символа) даёт префиксный буст 55 для Mercedes выше подстроки *mer* (8) в Primera,
	// а вес name (25) в подстрочном wildcard значительно выше description (0.2).
	qMer := buildTermQueries("mer", defaultSearchableFields)
	merJSON, err := json.Marshal(qMer)
	require.NoError(t, err)
	merStr := string(merJSON)

	assert.Contains(t, merStr, `"prefix":{"brand":{"boost":55,"case_insensitive":true,"value":"mer"}}`)
	assert.Contains(t, merStr, `"wildcard":{"name":{"boost":25,"case_insensitive":true,"value":"*mer*"}}`)
	assert.Contains(t, merStr, `"wildcard":{"description":{"boost":0.2,"case_insensitive":true,"value":"*mer*"}}`)
	assert.NotContains(t, merStr, `"мер"`, "latin input must not be transliterated to Cyrillic")

	// 3-символьный фрагмент (например, кузов W202 -> "202" или артикул "336") ищет подстроку без top_terms_50.
	q202 := buildTermQueries("202", defaultSearchableFields)
	rawJSON, err := json.Marshal(q202)
	require.NoError(t, err)
	jsonStr := string(rawJSON)

	assert.NotContains(t, jsonStr, "top_terms_50", "wildcard must not truncate matches at 50 terms")
	assert.Contains(t, jsonStr, `"body_brand":{"boost":4,"case_insensitive":true,"value":"*202*"}`)
	assert.Contains(t, jsonStr, `"name":{"boost":25,"case_insensitive":true,"value":"*202*"}`)
	assert.Contains(t, jsonStr, `"oem_code.normalized":{"boost":2,"case_insensitive":true,"value":"*202*"}`)

	// Неверная раскладка QWERTY ("gjlm" -> "подь") поддерживается от 3 символов с низким бустом 0.25
	qQwerty := buildTermQueries("gjlm", defaultSearchableFields)
	qwertyJSON, err := json.Marshal(qQwerty)
	require.NoError(t, err)
	qwertyStr := string(qwertyJSON)
	assert.Contains(t, qwertyStr, `"wildcard":{"name":{"boost":0.25,"case_insensitive":true,"value":"*подь*"}}`)

	// Спецсимволы wildcard экранируются безопасно
	assert.Equal(t, `3s\*fe\?\\1`, escapeWildcardTerm(`3s*fe?\1`))
}

func TestBuildSearchRelevanceBoosts_PrioritizesOriginalAndExcludesTranslit(t *testing.T) {
	assert.NotContains(t, searchConfig.relevanceFields, "description^1")
	assert.NotContains(t, searchConfig.relevanceFields, "defect^2")
	assert.NotContains(t, searchConfig.relevancePrefix, "description^1")
	assert.NotContains(t, searchConfig.relevancePrefix, "defect^1")

	shouldFo := buildSearchRelevanceBoosts("Fo")
	foJSON, err := json.Marshal(shouldFo)
	require.NoError(t, err)
	foStr := string(foJSON)

	assert.NotContains(t, foStr, `"фо"`)
	assert.NotContains(t, foStr, `"ащ"`)
	assert.Contains(t, foStr, `"type":"bool_prefix"`)
	assert.Contains(t, foStr, `"boost":40`)
	assert.Contains(t, foStr, `"match_phrase_prefix":{"brand.text":{"boost":12,"query":"Fo"}}`)
	assert.Contains(t, foStr, `"match_phrase_prefix":{"model.text":{"boost":12,"query":"Fo"}}`)

	shouldCam := buildSearchRelevanceBoosts("toyota camry")
	camJSON, err := json.Marshal(shouldCam)
	require.NoError(t, err)
	camStr := string(camJSON)
	assert.NotContains(t, camStr, `"тойота"`)
	assert.Contains(t, camStr, `"boost":2`) // мягкий QWERTY-буст не перебивает оригинал
}

func TestMatchPhrasePrefixTargetsOnlyTextFieldsInSchema(t *testing.T) {
	mappingJSON, err := buildPartsIndexMapping()
	require.NoError(t, err)

	type propDef struct {
		Type       string             `json:"type"`
		Normalizer string             `json:"normalizer"`
		Fields     map[string]propDef `json:"fields"`
	}
	var parsed struct {
		Mappings struct {
			Properties map[string]propDef `json:"properties"`
		} `json:"mappings"`
	}
	require.NoError(t, json.Unmarshal([]byte(mappingJSON), &parsed))

	fieldType := func(field string) string {
		parts := strings.Split(field, ".")
		def, ok := parsed.Mappings.Properties[parts[0]]
		if !ok {
			return ""
		}
		if len(parts) == 1 {
			return def.Type
		}
		sub, ok := def.Fields[parts[1]]
		if !ok {
			return ""
		}
		return sub.Type
	}

	for _, clause := range buildSearchRelevanceBoosts("Fo") {
		if mpp, ok := clause["match_phrase_prefix"].(map[string]interface{}); ok {
			for field := range mpp {
				assert.Equal(t, "text", fieldType(field), "match_phrase_prefix requires a text field, got %q for %s", fieldType(field), field)
			}
		}
	}

	for _, kwField := range []string{"condition", "color", "location", "address", "transmission", "drive", "supplier_code"} {
		prop := parsed.Mappings.Properties[kwField]
		assert.Equal(t, "keyword", prop.Type)
		assert.Equal(t, "trimmed_lowercase", prop.Normalizer, "keyword field %s must use trimmed_lowercase normalizer", kwField)
	}
	for _, ngramField := range []string{"salesman", "location", "address", "vin", "diameter", "width", "profile", "drilling", "offset", "center_hole_diameter", "tire_quantity", "wear_percentage", "defect"} {
		assert.Equal(t, "text", fieldType(ngramField+".ngram"), "field %s.ngram must exist", ngramField)
	}
	assert.Equal(t, "keyword", fieldType("defect.keyword"))
	assert.Equal(t, "trimmed_lowercase", parsed.Mappings.Properties["defect"].Fields["keyword"].Normalizer)
}

func TestPartToESPart_TrimsWhitespaceAndCleansPhotos(t *testing.T) {
	part := &domain.Part{
		PartCore: domain.PartCore{
			ID:       77,
			Name:     "  Фара левая  ",
			Category: "  Оптика ",
			Brand:    " Toyota ",
			Model:    " Camry ",
			Location: " Полка 1 ",
			Address:  " Склад 2 ",
			Photos:   []string{"", "   ", " uploads/77.jpg "},
		},
		PartSpecifications: domain.PartSpecifications{
			Number:            " 123-AB ",
			Condition:         " Б/У ",
			Transmission:      " АКПП ",
			OEMCode:           " 81150-33630 ",
			ManufacturerCode:  " KOITO-1 ",
			SupplierCode:      " SUP-9 ",
			Color:             " Черный ",
			TransmissionModel: " U660E ",
		},
	}

	doc := partToESPart(part)
	assert.Equal(t, "Фара левая", doc.Name)
	assert.Equal(t, "Оптика", doc.Category)
	assert.Equal(t, "Toyota", doc.Brand)
	assert.Equal(t, "Camry", doc.Model)
	assert.Equal(t, "Полка 1", doc.Location)
	assert.Equal(t, "Склад 2", doc.Address)
	assert.Equal(t, []string{"uploads/77.jpg"}, doc.Photos)
	assert.Equal(t, "123-AB", doc.Number)
	assert.Equal(t, "Б/У", doc.Condition)
	assert.Equal(t, "АКПП", doc.Transmission)
	assert.Equal(t, "81150-33630", doc.OEMCode)
	assert.Equal(t, "KOITO-1", doc.ManufacturerCode)
	assert.Equal(t, "SUP-9", doc.SupplierCode)
	assert.Equal(t, "Черный", doc.Color)
	assert.Equal(t, "U660E", doc.TransmissionModel)

	emptyPhotosDoc := partToESPart(&domain.Part{
		PartCore: domain.PartCore{ID: 78, Photos: []string{"", "   "}},
	})
	assert.Nil(t, emptyPhotosDoc.Photos)
}

func TestBuildElasticsearchQuery_ShelfCodeStrictnessAndRelevance(t *testing.T) {
	t.Run("search Г.В.74 requires all sub-tokens per term and prioritizes location", func(t *testing.T) {
		q := BuildElasticsearchQuery(domain.InventoryQueryParams{Search: "Г.В.74"})
		raw, err := json.Marshal(q)
		require.NoError(t, err)
		s := string(raw)

		assert.Contains(t, s, `"location^3"`)
		assert.Contains(t, s, `"location.ngram^2"`)
		assert.Contains(t, s, `"operator":"and"`)
		assert.Contains(t, s, `"prefix":{"location":{"boost":45,"case_insensitive":true,"value":"г.в.74"}}`)
		assert.Contains(t, s, `"wildcard":{"location":{"boost":15,"case_insensitive":true,"value":"*Г.В.74*"}}`)

		boolQ := q["bool"].(map[string]interface{})
		mustClauses := boolQ["must"].([]map[string]interface{})
		require.Len(t, mustClauses, 1)
		termBool := mustClauses[0]["bool"].(map[string]interface{})
		shouldList := termBool["should"].([]map[string]interface{})
		for _, clause := range shouldList {
			if mm, ok := clause["multi_match"].(map[string]interface{}); ok {
				assert.Equal(t, "and", mm["operator"], "single-term multi_match (%v) must use operator=and", mm["type"])
			}
		}
	})

	t.Run("location and category filters require all tokens with operator=and", func(t *testing.T) {
		q := BuildElasticsearchQuery(domain.InventoryQueryParams{
			Location: "Г.В.74",
			Category: "Выхлопная система",
		})
		raw, err := json.Marshal(q)
		require.NoError(t, err)
		s := string(raw)

		assert.Contains(t, s, `"location.text":{"operator":"and","query":"Г.В.74"}`)
		assert.Contains(t, s, `"location.ngram":{"operator":"and","query":"Г.В.74"}`)
		assert.Contains(t, s, `"category.text":{"operator":"and","query":"Выхлопная система"}`)
		assert.Contains(t, s, `"category.ngram":{"operator":"and","query":"Выхлопная система"}`)
	})
}
