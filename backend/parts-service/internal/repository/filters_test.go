package repository

import (
	"testing"

	"github.com/Masterminds/squirrel"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildFilterPredicates_StatusParsing(t *testing.T) {
	repo := &partRepository{
		psq: squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar),
	}

	t.Run("parses string boolean values without crashing PG types", func(t *testing.T) {
		cases := []struct {
			input    interface{}
			expected bool
		}{
			{"active", true},
			{"true", true},
			{"1", true},
			{"yes", true},
			{"on", true},
			{"inactive", false},
			{"false", false},
			{"0", false},
			{"no", false},
			{"off", false},
			{true, true},
			{false, false},
		}

		for _, tc := range cases {
			preds := repo.buildFilterPredicates(map[string]interface{}{"status": tc.input})
			require.Len(t, preds, 1)
			builder := repo.psq.Select("id").From("parts")
			for _, p := range preds {
				builder = builder.Where(p)
			}
			sqlStr, args, err := builder.ToSql()
			require.NoError(t, err)
			assert.Contains(t, sqlStr, "status = $1")
			require.Len(t, args, 1)
			b, ok := args[0].(bool)
			require.True(t, ok, "status SQL argument must be bool, got %T for input %v", args[0], tc.input)
			assert.Equal(t, tc.expected, b)
		}
	})

	t.Run("unknown status string evaluates to FALSE predicate instead of PG type error", func(t *testing.T) {
		preds := repo.buildFilterPredicates(map[string]interface{}{"status": "unknown_status"})
		require.Len(t, preds, 1)
		builder := repo.psq.Select("id").From("parts").Where(preds[0])
		sqlStr, args, err := builder.ToSql()
		require.NoError(t, err)
		assert.Contains(t, sqlStr, "FALSE")
		assert.Empty(t, args)
	})
}

func TestBuildSearchPredicates_UsesTrgmIndexedColumns(t *testing.T) {
	repo := &partRepository{
		psq: squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar),
	}
	preds := repo.buildFilterPredicates(map[string]interface{}{"search": "фара"})
	require.Len(t, preds, 1)

	sqlStr, args, err := repo.psq.Select("id").From("parts").Where(preds[0]).ToSql()
	require.NoError(t, err)
	assert.Len(t, args, len(fallbackSearchColumns))
	assert.Contains(t, sqlStr, "name ILIKE $1")
	assert.Contains(t, sqlStr, "oem_code ILIKE")
	assert.NotContains(t, sqlStr, "wear_percentage ILIKE")
	assert.NotContains(t, sqlStr, "center_hole_diameter ILIKE")
}

func TestBuildFilterPredicates_ExactNormalizedFlexibleAndConditionFields(t *testing.T) {
	repo := &partRepository{
		psq: squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar),
	}

	codeColumns := []struct {
		filterKey string
		column    string
		rawVal    string
		trimmed   string
		cleaned   string
	}{
		{"number_exact", "number", "  123-AB ", "123-AB", "123ab"},
		{"oem_code_exact", "oem_code", " 52119-33939 ", "52119-33939", "5211933939"},
		{"manufacturer_code_exact", "manufacturer_code", " DENSO-001 ", "DENSO-001", "denso001"},
	}

	for _, tc := range codeColumns {
		t.Run(tc.filterKey, func(t *testing.T) {
			preds := repo.buildFilterPredicates(map[string]interface{}{tc.filterKey: tc.rawVal})
			require.Len(t, preds, 1)

			sqlStr, args, err := repo.psq.Select("id").From("parts").Where(preds[0]).ToSql()
			require.NoError(t, err)
			assert.Contains(t, sqlStr, "LOWER(BTRIM("+tc.column+")) = LOWER($1)")
			assert.Contains(t, sqlStr, "regexp_replace(LOWER("+tc.column+")")
			assert.NotContains(t, sqlStr, "ILIKE")
			assert.Equal(t, []interface{}{tc.trimmed, tc.cleaned}, args)
		})

		t.Run(tc.filterKey+"_whitespace_ignored", func(t *testing.T) {
			preds := repo.buildFilterPredicates(map[string]interface{}{tc.filterKey: "  \t "})
			assert.Empty(t, preds)
		})
	}

	t.Run("supplier_code_exact stays strictly equal", func(t *testing.T) {
		preds := repo.buildFilterPredicates(map[string]interface{}{"supplier_code_exact": " SUP-1 "})
		require.Len(t, preds, 1)

		sqlStr, args, err := repo.psq.Select("id").From("parts").Where(preds[0]).ToSql()
		require.NoError(t, err)
		assert.Contains(t, sqlStr, "LOWER(BTRIM(supplier_code)) = LOWER($1)")
		assert.NotContains(t, sqlStr, "ILIKE")
		assert.Equal(t, []interface{}{"SUP-1"}, args)
	})

	t.Run("transmission_exact expands synonyms, homoglyphs and space prefixes", func(t *testing.T) {
		preds := repo.buildFilterPredicates(map[string]interface{}{"transmission_exact": " АКПП "})
		require.Len(t, preds, 1)
		sqlStr, args, err := repo.psq.Select("id").From("parts").Where(preds[0]).ToSql()
		require.NoError(t, err)
		assert.Contains(t, sqlStr, "LOWER(BTRIM(transmission)) IN (")
		assert.Contains(t, sqlStr, "BTRIM(transmission) ILIKE")
		assert.Contains(t, args, "aкпп")
		assert.Contains(t, args, "типтроник")
		assert.Contains(t, args, "акпп %")

		predsRobot := repo.buildFilterPredicates(map[string]interface{}{"transmission_exact": " Роботизированная "})
		require.Len(t, predsRobot, 1)
		_, argsRobot, err := repo.psq.Select("id").From("parts").Where(predsRobot[0]).ToSql()
		require.NoError(t, err)
		assert.Contains(t, argsRobot, "робот")
		assert.Contains(t, argsRobot, "dsg")

		predsCustom := repo.buildFilterPredicates(map[string]interface{}{"transmission_exact": " АКПП-Вариатор "})
		require.Len(t, predsCustom, 1)
		sqlCustom, argsCustom, err := repo.psq.Select("id").From("parts").Where(predsCustom[0]).ToSql()
		require.NoError(t, err)
		assert.Contains(t, sqlCustom, "LOWER(BTRIM(transmission)) = $1")
		assert.Equal(t, []interface{}{"акпп-вариатор"}, argsCustom)
	})

	t.Run("drive_exact expands 4WD and Задний 2WD synonyms", func(t *testing.T) {
		predsFull := repo.buildFilterPredicates(map[string]interface{}{"drive_exact": " Полный "})
		require.Len(t, predsFull, 1)
		sqlFull, argsFull, err := repo.psq.Select("id").From("parts").Where(predsFull[0]).ToSql()
		require.NoError(t, err)
		assert.Contains(t, sqlFull, "LOWER(BTRIM(drive)) IN (")
		assert.Contains(t, argsFull, "4wd")
		assert.Contains(t, argsFull, "полный")

		predsRear := repo.buildFilterPredicates(map[string]interface{}{"drive_exact": " Задний "})
		require.Len(t, predsRear, 1)
		_, argsRear, err := repo.psq.Select("id").From("parts").Where(predsRear[0]).ToSql()
		require.NoError(t, err)
		assert.Contains(t, argsRear, "задний 2wd")
	})

	flexibleColumns := []struct {
		filterKey string
		sqlCol    string
		rawVal    string
		expected  string
	}{
		{"color_ilike", "color", " Черный ", "%Черный%"},
		{"transmission_model_ilike", "transmission_model", " U660E ", "%U660E%"},
		{"location_ilike", "location", " Полка 4 ", "%Полка 4%"},
		{"address_ilike", "address", " Томск, Профсоюзная 2/11 ", "%Томск, Профсоюзная 2/11%"},
		{"offset_ilike", `"offset"`, " 45 ", "%45%"},
	}

	for _, tc := range flexibleColumns {
		t.Run(tc.filterKey, func(t *testing.T) {
			preds := repo.buildFilterPredicates(map[string]interface{}{tc.filterKey: tc.rawVal})
			require.Len(t, preds, 1)

			sqlStr, args, err := repo.psq.Select("id").From("parts").Where(preds[0]).ToSql()
			require.NoError(t, err)
			assert.Contains(t, sqlStr, tc.sqlCol+" ILIKE $1")
			assert.Equal(t, []interface{}{tc.expected}, args)
		})

		t.Run(tc.filterKey+"_whitespace_ignored", func(t *testing.T) {
			preds := repo.buildFilterPredicates(map[string]interface{}{tc.filterKey: "  \t "})
			assert.Empty(t, preds)
		})
	}

	t.Run("condition_ilike expands synonyms safely", func(t *testing.T) {
		preds := repo.buildFilterPredicates(map[string]interface{}{"condition_ilike": " Б/У "})
		require.Len(t, preds, 1)

		sqlStr, args, err := repo.psq.Select("id").From("parts").Where(preds[0]).ToSql()
		require.NoError(t, err)
		assert.Contains(t, sqlStr, "condition ILIKE")
		assert.Contains(t, sqlStr, "LOWER(BTRIM(condition)) IN")
		assert.Contains(t, args, "%Б/У%")
		assert.Contains(t, args, "%б.у.%")
		assert.Contains(t, args, "бу")
		assert.NotContains(t, args, "%бу%")
	})

	positionTests := []struct {
		filterKey string
		column    string
		value     string
		expected  string
	}{
		{"front_rear_exact", "front_rear", " F ", "перед"},
		{"left_right_exact", "left_right", " Левый ", "левый"},
		{"top_bottom_exact", "top_bottom", " Верх ", "верх"},
		{"top_bottom_exact", "top_bottom", " Середина ", "середина"},
	}

	for _, tc := range positionTests {
		t.Run(tc.filterKey+"_"+tc.expected, func(t *testing.T) {
			preds := repo.buildFilterPredicates(map[string]interface{}{tc.filterKey: tc.value})
			require.Len(t, preds, 1)

			sqlStr, args, err := repo.psq.Select("id").From("parts").Where(preds[0]).ToSql()
			require.NoError(t, err)
			assert.Contains(t, sqlStr, "LOWER(BTRIM("+tc.column+")) IN (")
			assert.NotContains(t, sqlStr, "ILIKE")
			assert.Contains(t, args, tc.expected)
		})
	}

	t.Run("custom position value uses exact equality", func(t *testing.T) {
		preds := repo.buildFilterPredicates(map[string]interface{}{"front_rear_exact": "  Центр  "})
		require.Len(t, preds, 1)
		sqlStr, args, err := repo.psq.Select("id").From("parts").Where(preds[0]).ToSql()
		require.NoError(t, err)
		assert.Contains(t, sqlStr, "LOWER(BTRIM(front_rear)) = $1")
		assert.Equal(t, []interface{}{"центр"}, args)
	})
}
