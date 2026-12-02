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

func TestBuildFilterPredicates_ExactMatchFields(t *testing.T) {
	repo := &partRepository{
		psq: squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar),
	}

	exactColumns := []struct {
		filterKey string
		column    string
		rawVal    string
		trimmed   string
	}{
		{"number_exact", "number", "  123-AB ", "123-AB"},
		{"color_exact", "color", " Черный ", "Черный"},
		{"supplier_code_exact", "supplier_code", " SUP-1 ", "SUP-1"},
		{"oem_code_exact", "oem_code", " 52119-33939 ", "52119-33939"},
		{"transmission_exact", "transmission", " АКПП ", "АКПП"},
		{"transmission_model_exact", "transmission_model", " U660E ", "U660E"},
		{"drive_exact", "drive", " Полный ", "Полный"},
		{"location_exact", "location", " Полка 4 ", "Полка 4"},
		{"address_exact", "address", " Томск, Профсоюзная 2/11 ", "Томск, Профсоюзная 2/11"},
		{"manufacturer_code_exact", "manufacturer_code", " DENSO-001 ", "DENSO-001"},
	}

	for _, tc := range exactColumns {
		t.Run(tc.filterKey, func(t *testing.T) {
			preds := repo.buildFilterPredicates(map[string]interface{}{tc.filterKey: tc.rawVal})
			require.Len(t, preds, 1)

			sqlStr, args, err := repo.psq.Select("id").From("parts").Where(preds[0]).ToSql()
			require.NoError(t, err)
			assert.Contains(t, sqlStr, "LOWER(BTRIM("+tc.column+")) = LOWER($1)")
			assert.NotContains(t, sqlStr, "ILIKE")
			assert.Equal(t, []interface{}{tc.trimmed}, args)
		})

		t.Run(tc.filterKey+"_whitespace_ignored", func(t *testing.T) {
			preds := repo.buildFilterPredicates(map[string]interface{}{tc.filterKey: "  \t "})
			assert.Empty(t, preds)
		})
	}

	positionTests := []struct {
		filterKey string
		column    string
		value     string
		expected  string
	}{
		{"front_rear_exact", "front_rear", " F ", "перед"},
		{"left_right_exact", "left_right", " Левый ", "левый"},
		{"top_bottom_exact", "top_bottom", " Верх ", "верх"},
	}

	for _, tc := range positionTests {
		t.Run(tc.filterKey, func(t *testing.T) {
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
