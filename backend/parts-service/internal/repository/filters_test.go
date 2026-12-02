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
