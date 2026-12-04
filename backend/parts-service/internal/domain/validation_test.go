package domain

import (
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidatePart(t *testing.T) {
	t.Run("rejects nil part", func(t *testing.T) {
		err := ValidatePart(nil)
		require.ErrorIs(t, err, ErrValidation)
	})

	t.Run("rejects negative quantity and price, NaN/Inf, oversized text", func(t *testing.T) {
		cases := []struct {
			name string
			part Part
		}{
			{
				name: "negative quantity",
				part: Part{PartCore: PartCore{Name: "Бампер", Quantity: -1, Price: 100}},
			},
			{
				name: "negative price",
				part: Part{PartCore: PartCore{Name: "Бампер", Quantity: 1, Price: -0.01}},
			},
			{
				name: "NaN price",
				part: Part{PartCore: PartCore{Name: "Бампер", Quantity: 1, Price: math.NaN()}},
			},
			{
				name: "Inf price",
				part: Part{PartCore: PartCore{Name: "Бампер", Quantity: 1, Price: math.Inf(1)}},
			},
			{
				name: "oversized name",
				part: Part{PartCore: PartCore{Name: strings.Repeat("a", 256), Quantity: 1, Price: 100}},
			},
			{
				name: "oversized description",
				part: Part{PartCore: PartCore{Name: "Фара", Description: strings.Repeat("b", 1001), Quantity: 1, Price: 100}},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				err := ValidatePart(&tc.part)
				require.ErrorIs(t, err, ErrValidation)
			})
		}
	})

	t.Run("accepts zero quantity and zero price", func(t *testing.T) {
		err := ValidatePart(&Part{PartCore: PartCore{Name: "Фара", Quantity: 0, Price: 0}})
		require.NoError(t, err)
	})
}

func TestProcessPartUpdates_ValidationAndNormalization(t *testing.T) {
	t.Run("rejects invalid price and quantity values as ErrValidation", func(t *testing.T) {
		invalidCases := []struct {
			name    string
			updates map[string]interface{}
		}{
			{"negative price float", map[string]interface{}{"price": -10.5}},
			{"negative price string", map[string]interface{}{"price": "-100"}},
			{"NaN price", map[string]interface{}{"price": math.NaN()}},
			{"negative quantity int", map[string]interface{}{"quantity": -1}},
			{"negative quantity string", map[string]interface{}{"quantity": "-2"}},
			{"fractional quantity float", map[string]interface{}{"quantity": 1.5}},
			{"invalid status string", map[string]interface{}{"status": "maybe"}},
		}

		for _, tc := range invalidCases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := ProcessPartUpdates(tc.updates, nil)
				require.ErrorIs(t, err, ErrValidation)
			})
		}
	})

	t.Run("normalizes valid numeric and string inputs", func(t *testing.T) {
		out, err := ProcessPartUpdates(map[string]interface{}{
			"price":    "1250.5",
			"quantity": float64(3),
			"status":   "active",
		}, nil)
		require.NoError(t, err)
		assert.Equal(t, 1250.5, out["price"])
		assert.Equal(t, 3, out["quantity"])
		assert.Equal(t, true, out["status"])

		outFalse, err := ProcessPartUpdates(map[string]interface{}{"status": "inactive"}, nil)
		require.NoError(t, err)
		assert.Equal(t, false, outFalse["status"])
	})

	t.Run("strips immutable system fields without owning HTTP presentation fields", func(t *testing.T) {
		out, err := ProcessPartUpdates(map[string]interface{}{
			"id":                    10,
			"created_at":            "2025-01-01",
			"updated_at":            "2025-01-02",
			"deleted_at":            "2025-01-03",
			"name":                  "Бампер",
			"to_delete_at_formatted": "через 14 дн.",
		}, nil)
		require.NoError(t, err)
		assert.NotContains(t, out, "id")
		assert.NotContains(t, out, "created_at")
		assert.NotContains(t, out, "updated_at")
		assert.NotContains(t, out, "deleted_at")
		assert.Equal(t, "Бампер", out["name"])
		assert.Equal(t, "через 14 дн.", out["to_delete_at_formatted"])
	})
}
