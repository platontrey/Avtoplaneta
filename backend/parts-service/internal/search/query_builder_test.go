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
		OEMCode:          "86280-60321",
		ManufacturerCode: "DENSO-001",
	}

	query := BuildElasticsearchQuery(params)
	require.NotNil(t, query)

	boolQ, ok := query["bool"].(map[string]interface{})
	require.True(t, ok)

	filterList, ok := boolQ["filter"].([]map[string]interface{})
	require.True(t, ok)
	require.NotEmpty(t, filterList)

	// Проверяем наличие фильтров по oem_code и manufacturer_code
	foundOEM := false
	foundMfr := false

	for _, f := range filterList {
		subBool, ok := f["bool"].(map[string]interface{})
		if !ok {
			continue
		}
		shouldList, ok := subBool["should"].([]map[string]interface{})
		if !ok {
			continue
		}
		for _, s := range shouldList {
			if termQ, ok := s["term"].(map[string]interface{}); ok {
				if _, ok := termQ["oem_code"]; ok {
					foundOEM = true
				}
				if _, ok := termQ["manufacturer_code"]; ok {
					foundMfr = true
				}
			}
			if matchQ, ok := s["match"].(map[string]interface{}); ok {
				if m, ok := matchQ["oem_code.text"].(map[string]interface{}); ok {
					assert.Equal(t, "AND", m["operator"])
				}
				if m, ok := matchQ["manufacturer_code.text"].(map[string]interface{}); ok {
					assert.Equal(t, "AND", m["operator"])
				}
			}
		}
	}

	assert.True(t, foundOEM, "Фильтр по OEM коду должен присутствовать")
	assert.True(t, foundMfr, "Фильтр по коду производителя должен присутствовать")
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
