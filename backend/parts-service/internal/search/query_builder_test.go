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

	expected := map[string]string{
		"number":            "12345-AB",
		"oem_code":          "86280-60321",
		"manufacturer_code": "DENSO-001",
	}
	found := map[string]bool{}

	for _, f := range filterList {
		termQ, ok := f["term"].(map[string]interface{})
		if !ok {
			continue
		}
		for field, expVal := range expected {
			if cfg, exists := termQ[field].(map[string]interface{}); exists {
				found[field] = true
				assert.Equal(t, expVal, cfg["value"])
				assert.Equal(t, true, cfg["case_insensitive"])
			}
		}
	}

	for field := range expected {
		assert.True(t, found[field], "Точный keyword-фильтр по %s должен присутствовать", field)
	}

	rawJSON, err := json.Marshal(filterList)
	require.NoError(t, err)
	jsonStr := string(rawJSON)
	assert.NotContains(t, jsonStr, ".text", "коды должны искаться строго по полному keyword-полю без .text")
	assert.NotContains(t, jsonStr, ".normalized", "коды должны искаться строго без .normalized")
}

func TestBuildElasticsearchQuery_ExactMatch13Fields(t *testing.T) {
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
		TopBottom:         " Верх ",
		Location:          " Стеллаж A-1 ",
		Address:           " Томск, Профсоюзная 2/11 ",
		ManufacturerCode:  " MFR-999 ",
	}

	query := BuildElasticsearchQuery(params)
	require.NotNil(t, query)

	boolQ := query["bool"].(map[string]interface{})
	filterList := boolQ["filter"].([]map[string]interface{})

	// quantity >= 0 + 10 exact keyword fields + 3 exact synonym fields = 14 clauses
	assert.Len(t, filterList, 14)

	keywordExpected := map[string]string{
		"number":             "ART-001",
		"color":              "Черный",
		"supplier_code":      "SUP-42",
		"oem_code":           "OEM-777",
		"transmission":       "АКПП",
		"transmission_model": "U660E",
		"drive":              "Полный",
		"location":           "Стеллаж A-1",
		"address":            "Томск, Профсоюзная 2/11",
		"manufacturer_code":  "MFR-999",
	}

	foundKeyword := make(map[string]bool, len(keywordExpected))
	foundPosition := make(map[string]int, 3)

	for _, f := range filterList {
		if termQ, ok := f["term"].(map[string]interface{}); ok {
			for field, expVal := range keywordExpected {
				if cfg, exists := termQ[field].(map[string]interface{}); exists {
					foundKeyword[field] = true
					assert.Equal(t, expVal, cfg["value"])
					assert.Equal(t, true, cfg["case_insensitive"])
				}
			}
		}
		if subBool, ok := f["bool"].(map[string]interface{}); ok {
			assert.Equal(t, 1, subBool["minimum_should_match"])
			shouldList := subBool["should"].([]map[string]interface{})
			seenLower := make(map[string]struct{})
			for _, s := range shouldList {
				termQ, ok := s["term"].(map[string]interface{})
				require.True(t, ok, "синонимичный фильтр должен содержать только term clauses, без match/text")
				for field, rawCfg := range termQ {
					cfg := rawCfg.(map[string]interface{})
					assert.Equal(t, true, cfg["case_insensitive"])
					valLower := strings.ToLower(cfg["value"].(string))
					_, dup := seenLower[valLower]
					assert.False(t, dup, "синонимы для %s не должны дублироваться без учёта регистра: %s", field, valLower)
					seenLower[valLower] = struct{}{}
					foundPosition[field]++
				}
			}
		}
	}

	for field := range keywordExpected {
		assert.True(t, foundKeyword[field], "не найден точный фильтр для поля %s", field)
	}
	assert.Greater(t, foundPosition["front_rear"], 1)
	assert.Greater(t, foundPosition["left_right"], 1)
	assert.Greater(t, foundPosition["top_bottom"], 1)

	rawJSON, err := json.Marshal(filterList)
	require.NoError(t, err)
	assert.NotContains(t, string(rawJSON), ".text")
	assert.NotContains(t, string(rawJSON), ".ngram")
	assert.NotContains(t, string(rawJSON), "wildcard")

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
		Type   string             `json:"type"`
		Fields map[string]propDef `json:"fields"`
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
}
