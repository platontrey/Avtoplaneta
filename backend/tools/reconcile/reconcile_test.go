package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseOrderIDFromOperationID(t *testing.T) {
	tests := []struct {
		opID   string
		wantID int64
		wantOK bool
	}{
		{"create-order-105-part-42", 105, true},
		{"compensate-create-order-105-part-42", 105, true},
		{"cancel-order-77-part-9", 77, true},
		{"delete-order-88-part-12", 88, true},
		{"reconcile-order-301-part-55", 301, true},
		{"complete-order-302-part-55-ts-12345", 302, true},
		{"order-99-item-55-delta-2", 99, true},
		{"order-99-add-part-55-event-14", 99, true},
		{"manual-adjustment", 0, false},
		{"create-order-abc-part-1", 0, false},
	}

	for _, tc := range tests {
		id, ok := ParseOrderIDFromOperationID(tc.opID)
		assert.Equal(t, tc.wantOK, ok, tc.opID)
		assert.Equal(t, tc.wantID, id, tc.opID)
	}
}

func TestBuildPlan_IdempotentAndNoDoubleDeduction(t *testing.T) {
	now := time.Now()
	orders := []CompletedOrder{
		// Заказ 101: уже полностью списан по create-order-101-part-10 -> не должен списываться повторно
		{
			ID: 101,
			Items: []OrderItemSnapshot{
				{PartID: 10, Quantity: 1, Price: 5000},
			},
			Total: 5000,
		},
		// Заказ 102: две позиции одной и той же детали 20 (qty 1 + 1 = 2), ничего не списано -> списать 2, qty 2 -> -1
		{
			ID: 102,
			Items: []OrderItemSnapshot{
				{PartID: 20, Quantity: 1, Price: 3000},
				{PartID: 20, Quantity: 1, Price: 3000},
			},
			Total: 6000,
		},
		// Заказ 103: legacy заказ только с PartID=30 (без order_items), остаток 3 -> станет 2
		{
			ID:     103,
			PartID: 30,
			Total:  0,
		},
		// Заказ 104: уже проданная или удалённая деталь -> skip without mutation
		{
			ID: 104,
			Items: []OrderItemSnapshot{
				{PartID: 40, Quantity: 1, Price: 1500},
				{PartID: 50, Quantity: 1, Price: 2000},
			},
			Total: 3500,
		},
	}

	parts := map[int64]*PartSnapshot{
		10: {ID: 10, Name: "Фара", Quantity: 1},
		20: {ID: 20, Name: "Зеркало", Quantity: 2},
		30: {ID: 30, Name: "Ручка", Quantity: 3},
		40: {ID: 40, Name: "Бампер", Quantity: -1},
		50: {ID: 50, Name: "Капот", Quantity: 1, DeletedAt: &now},
	}

	stockOps := []StockOperationRecord{
		{PartID: 10, OperationID: "create-order-101-part-10", OperationType: "decrease", Amount: 1},
	}

	processedEarnings := map[int64]bool{
		101: true,
	}

	plan := BuildPlan(orders, parts, stockOps, processedEarnings, 5000, 5000, true)

	assert.Equal(t, 4, plan.CompletedOrdersScanned)
	assert.Equal(t, 1, plan.AlreadyAccountedItems)
	assert.InDelta(t, 14500.0, plan.CompletedOrdersTotal, 0.01)

	require.Len(t, plan.StockAdjustments, 2)
	assert.Equal(t, StockAdjustmentPlan{
		OrderID:         102,
		PartID:          20,
		PartName:        "Зеркало",
		OperationID:     "reconcile-order-102-part-20",
		RequiredQty:     2,
		AlreadyDeducted: 0,
		CurrentQuantity: 2,
		DeductAmount:    2,
		TargetQuantity:  partQuantitySold,
	}, plan.StockAdjustments[0])

	assert.Equal(t, StockAdjustmentPlan{
		OrderID:         103,
		PartID:          30,
		PartName:        "Ручка",
		OperationID:     "reconcile-order-103-part-30",
		RequiredQty:     1,
		AlreadyDeducted: 0,
		CurrentQuantity: 3,
		DeductAmount:    1,
		TargetQuantity:  2,
	}, plan.StockAdjustments[1])

	require.Len(t, plan.StockSkips, 2)
	assert.Equal(t, "already_marked_sold", plan.StockSkips[0].Reason)
	assert.Equal(t, "already_soft_deleted", plan.StockSkips[1].Reason)

	// 101 уже учтён в processed_order_earnings, 102..104 должны попасть в backfill без дубля 101
	require.Len(t, plan.EarningsBackfill, 3)
	assert.Equal(t, int64(102), plan.EarningsBackfill[0].OrderID)
	assert.Equal(t, int64(103), plan.EarningsBackfill[1].OrderID)
	assert.Equal(t, int64(104), plan.EarningsBackfill[2].OrderID)
}

func TestBuildPlan_MultipleCompletedOrdersForSamePartRespectsRemainingStock(t *testing.T) {
	orders := []CompletedOrder{
		{ID: 1, Items: []OrderItemSnapshot{{PartID: 99, Quantity: 1, Price: 1000}}, Total: 1000},
		{ID: 2, Items: []OrderItemSnapshot{{PartID: 99, Quantity: 1, Price: 1000}}, Total: 1000},
	}
	parts := map[int64]*PartSnapshot{
		99: {ID: 99, Name: "Ступица", Quantity: 2},
	}

	plan := BuildPlan(orders, parts, nil, nil, 0, 0, false)
	require.Len(t, plan.StockAdjustments, 2)
	assert.Equal(t, 2, plan.StockAdjustments[0].CurrentQuantity)
	assert.Equal(t, 1, plan.StockAdjustments[0].TargetQuantity)
	assert.Equal(t, 1, plan.StockAdjustments[1].CurrentQuantity)
	assert.Equal(t, partQuantitySold, plan.StockAdjustments[1].TargetQuantity)
	assert.Empty(t, plan.EarningsBackfill)
}
