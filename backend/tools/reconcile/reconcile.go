package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	partQuantitySold = -1
)

// Config задает параметры запуска сверки БД.
type Config struct {
	OrdersDSN         string
	PartsDSN          string
	AuthDSN           string
	DryRun            bool
	ReconcileEarnings bool
	SyncEarningsTotal bool
	ResetOutbox       bool
}

// CompletedOrder представляет завершённый заказ из orders-db.
type CompletedOrder struct {
	ID         int64
	PartID     int64
	Discount   float64
	Items      []OrderItemSnapshot
	Total      float64
	HasItems   bool
	AutoDelete bool
}

// OrderItemSnapshot представляет позицию заказа.
type OrderItemSnapshot struct {
	PartID   int64
	Quantity int
	Price    float64
}

// PartSnapshot представляет состояние детали в parts-db.
type PartSnapshot struct {
	ID         int64
	Name       string
	Quantity   int
	DeletedAt  *time.Time
	ToDeleteAt *time.Time
}

// StockOperationRecord представляет запись из part_stock_operations.
type StockOperationRecord struct {
	PartID        int64
	OperationID   string
	OperationType string
	Amount        int
}

// StockAdjustmentPlan описывает планируемое идемпотентное списание детали.
type StockAdjustmentPlan struct {
	OrderID         int64  `json:"order_id"`
	PartID          int64  `json:"part_id"`
	PartName        string `json:"part_name,omitempty"`
	OperationID     string `json:"operation_id"`
	RequiredQty     int    `json:"required_qty"`
	AlreadyDeducted int    `json:"already_deducted"`
	CurrentQuantity int    `json:"current_quantity"`
	DeductAmount    int    `json:"deduct_amount"`
	TargetQuantity  int    `json:"target_quantity"`
	PartialClamped  bool   `json:"partial_clamped,omitempty"`
}

// StockSkipRecord описывает пропущенное списание (уже продана/удалена).
type StockSkipRecord struct {
	OrderID int64  `json:"order_id"`
	PartID  int64  `json:"part_id"`
	Reason  string `json:"reason"`
}

// EarningsBackfillItem описывает недостающую запись в processed_order_earnings.
type EarningsBackfillItem struct {
	OrderID int64   `json:"order_id"`
	Amount  float64 `json:"amount"`
}

// Plan содержит полный идемпотентный план исправлений до записи в БД.
type Plan struct {
	CompletedOrdersScanned int                    `json:"completed_orders_scanned"`
	AlreadyAccountedItems  int                    `json:"already_accounted_items"`
	StockAdjustments       []StockAdjustmentPlan  `json:"stock_adjustments"`
	StockSkips             []StockSkipRecord      `json:"stock_skips"`
	EarningsBackfill       []EarningsBackfillItem `json:"earnings_backfill"`
	CurrentEarningsTotal   float64                `json:"current_earnings_total"`
	CompletedOrdersTotal   float64                `json:"completed_orders_total"`
	TrackedEarningsTotal   float64                `json:"tracked_earnings_total"`
}

// OutboxResetSummary фиксирует результат сброса зависших событий в одной БД.
type OutboxResetSummary struct {
	Database string `json:"database"`
	Found    int64  `json:"found"`
	Reset    int64  `json:"reset"`
}

// Report является итоговым отчётом выполнения команды reconcile.
type Report struct {
	DryRun                  bool                 `json:"dry_run"`
	Plan                    Plan                 `json:"plan"`
	StockApplied            int                  `json:"stock_applied"`
	StockSkippedConcurrent  int                  `json:"stock_skipped_concurrent"`
	EarningsBackfillApplied int                  `json:"earnings_backfill_applied"`
	EarningsTotalSynced     bool                 `json:"earnings_total_synced"`
	SyncedEarningsValue     float64              `json:"synced_earnings_value,omitempty"`
	OutboxResets            []OutboxResetSummary `json:"outbox_resets"`
}

// ParseOrderIDFromOperationID извлекает order_id и флаг принадлежности к заказу из operation_id.
func ParseOrderIDFromOperationID(opID string) (int64, bool) {
	opID = strings.TrimSpace(opID)
	prefixes := []string{
		"compensate-create-order-",
		"create-order-",
		"cancel-order-",
		"delete-order-",
		"reconcile-order-",
		"complete-order-",
		"order-",
	}
	for _, prefix := range prefixes {
		if strings.HasPrefix(opID, prefix) {
			rest := strings.TrimPrefix(opID, prefix)
			idx := strings.IndexByte(rest, '-')
			if idx <= 0 {
				return 0, false
			}
			id, err := strconv.ParseInt(rest[:idx], 10, 64)
			if err != nil || id <= 0 {
				return 0, false
			}
			return id, true
		}
	}
	return 0, false
}

// ComputeOrderTotal вычисляет каноническую сумму заказа (как Domain Order.RecalculateTotal).
func ComputeOrderTotal(items []OrderItemSnapshot, discount float64) float64 {
	var subtotal float64
	for _, item := range items {
		if item.Quantity <= 0 || item.Price < 0 {
			continue
		}
		subtotal += item.Price * float64(item.Quantity)
	}
	return math.Max(subtotal-math.Max(discount, 0), 0)
}

// AggregateOrderPartQuantities агрегирует суммарное количество каждой детали в рамках одного заказа.
func AggregateOrderPartQuantities(order CompletedOrder) []OrderItemSnapshot {
	if len(order.Items) == 0 {
		if order.PartID > 0 {
			return []OrderItemSnapshot{{PartID: order.PartID, Quantity: 1}}
		}
		return nil
	}

	qtyByPart := make(map[int64]int, len(order.Items))
	priceByPart := make(map[int64]float64, len(order.Items))
	partIDs := make([]int64, 0, len(order.Items))

	for _, it := range order.Items {
		if it.PartID <= 0 || it.Quantity <= 0 {
			continue
		}
		if _, exists := qtyByPart[it.PartID]; !exists {
			partIDs = append(partIDs, it.PartID)
			priceByPart[it.PartID] = it.Price
		}
		qtyByPart[it.PartID] += it.Quantity
	}

	sort.Slice(partIDs, func(i, j int) bool { return partIDs[i] < partIDs[j] })
	out := make([]OrderItemSnapshot, 0, len(partIDs))
	for _, pid := range partIDs {
		out = append(out, OrderItemSnapshot{
			PartID:   pid,
			Quantity: qtyByPart[pid],
			Price:    priceByPart[pid],
		})
	}
	return out
}

// BuildPlan строит детерминированный идемпотентный план сверки по данным orders-db и parts-db.
func BuildPlan(
	orders []CompletedOrder,
	parts map[int64]*PartSnapshot,
	stockOps []StockOperationRecord,
	processedEarnings map[int64]bool,
	currentEarnings float64,
	trackedEarnings float64,
	reconcileEarnings bool,
) Plan {
	sort.Slice(orders, func(i, j int) bool { return orders[i].ID < orders[j].ID })

	type orderPartKey struct {
		orderID int64
		partID  int64
	}
	netDeducted := make(map[orderPartKey]int)
	hasReconcileOp := make(map[orderPartKey]bool)

	for _, op := range stockOps {
		orderID, ok := ParseOrderIDFromOperationID(op.OperationID)
		if !ok || op.PartID <= 0 {
			continue
		}
		k := orderPartKey{orderID: orderID, partID: op.PartID}
		switch op.OperationType {
		case "decrease":
			netDeducted[k] += op.Amount
		case "increase":
			netDeducted[k] -= op.Amount
		}
		if strings.HasPrefix(op.OperationID, "reconcile-order-") {
			hasReconcileOp[k] = true
		}
	}

	// Клонируем остатки деталей, чтобы корректно учитывать несколько заказов на один part_id.
	simQty := make(map[int64]int, len(parts))
	for id, p := range parts {
		if p != nil {
			simQty[id] = p.Quantity
		}
	}

	plan := Plan{
		CompletedOrdersScanned: len(orders),
		CurrentEarningsTotal:   currentEarnings,
		TrackedEarningsTotal:   trackedEarnings,
	}

	for _, order := range orders {
		orderTotal := order.Total
		if orderTotal == 0 && len(order.Items) > 0 {
			orderTotal = ComputeOrderTotal(order.Items, order.Discount)
		}
		plan.CompletedOrdersTotal += orderTotal

		if reconcileEarnings && !processedEarnings[order.ID] {
			plan.EarningsBackfill = append(plan.EarningsBackfill, EarningsBackfillItem{
				OrderID: order.ID,
				Amount:  orderTotal,
			})
		}

		items := AggregateOrderPartQuantities(order)
		for _, item := range items {
			k := orderPartKey{orderID: order.ID, partID: item.PartID}
			already := netDeducted[k]
			if already >= item.Quantity || hasReconcileOp[k] {
				plan.AlreadyAccountedItems++
				continue
			}

			remainingNeed := item.Quantity - maxInt(already, 0)
			part, exists := parts[item.PartID]
			if !exists || part == nil {
				plan.StockSkips = append(plan.StockSkips, StockSkipRecord{
					OrderID: order.ID,
					PartID:  item.PartID,
					Reason:  "part_not_found",
				})
				continue
			}
			if part.DeletedAt != nil {
				plan.StockSkips = append(plan.StockSkips, StockSkipRecord{
					OrderID: order.ID,
					PartID:  item.PartID,
					Reason:  "already_soft_deleted",
				})
				continue
			}
			if part.ToDeleteAt != nil {
				plan.StockSkips = append(plan.StockSkips, StockSkipRecord{
					OrderID: order.ID,
					PartID:  item.PartID,
					Reason:  "already_marked_for_deletion",
				})
				continue
			}

			curQty := simQty[item.PartID]
			if curQty <= partQuantitySold {
				plan.StockSkips = append(plan.StockSkips, StockSkipRecord{
					OrderID: order.ID,
					PartID:  item.PartID,
					Reason:  "already_marked_sold",
				})
				continue
			}

			deduct := remainingNeed
			partial := false
			targetQty := curQty - remainingNeed
			if targetQty <= 0 {
				targetQty = partQuantitySold
				if curQty > 0 && curQty < remainingNeed {
					partial = true
				}
			}
			if curQty > 0 && deduct > curQty {
				deduct = curQty
			}

			plan.StockAdjustments = append(plan.StockAdjustments, StockAdjustmentPlan{
				OrderID:         order.ID,
				PartID:          item.PartID,
				PartName:        part.Name,
				OperationID:     fmt.Sprintf("reconcile-order-%d-part-%d", order.ID, item.PartID),
				RequiredQty:     item.Quantity,
				AlreadyDeducted: maxInt(already, 0),
				CurrentQuantity: curQty,
				DeductAmount:    deduct,
				TargetQuantity:  targetQty,
				PartialClamped:  partial,
			})
			simQty[item.PartID] = targetQty
		}
	}

	return plan
}

// Run выполняет сверку БД в режиме DryRun или реального применения.
func Run(ctx context.Context, cfg Config) (*Report, error) {
	if strings.TrimSpace(cfg.OrdersDSN) == "" {
		return nil, errors.New("не указан DSN базы заказов (-orders-dsn или ORDERS_DATABASE_URL)")
	}
	if strings.TrimSpace(cfg.PartsDSN) == "" {
		return nil, errors.New("не указан DSN базы запчастей (-parts-dsn или PARTS_DATABASE_URL)")
	}

	ordersPool, err := pgxpool.New(ctx, cfg.OrdersDSN)
	if err != nil {
		return nil, fmt.Errorf("ошибка подключения к orders-db: %w", err)
	}
	defer ordersPool.Close()

	partsPool, err := pgxpool.New(ctx, cfg.PartsDSN)
	if err != nil {
		return nil, fmt.Errorf("ошибка подключения к parts-db: %w", err)
	}
	defer partsPool.Close()

	var authPool *pgxpool.Pool
	if strings.TrimSpace(cfg.AuthDSN) != "" && cfg.AuthDSN != cfg.OrdersDSN && cfg.AuthDSN != cfg.PartsDSN {
		authPool, err = pgxpool.New(ctx, cfg.AuthDSN)
		if err != nil {
			return nil, fmt.Errorf("ошибка подключения к auth-db: %w", err)
		}
		defer authPool.Close()
	}

	orders, partIDs, err := fetchCompletedOrders(ctx, ordersPool)
	if err != nil {
		return nil, err
	}

	partsMap, stockOps, processedEarnings, currentEarnings, trackedEarnings, err := fetchPartsState(ctx, partsPool, partIDs)
	if err != nil {
		return nil, err
	}

	plan := BuildPlan(orders, partsMap, stockOps, processedEarnings, currentEarnings, trackedEarnings, cfg.ReconcileEarnings)
	report := &Report{
		DryRun: cfg.DryRun,
		Plan:   plan,
	}

	if !cfg.DryRun {
		applied, skippedConcurrent, err := applyStockAdjustments(ctx, partsPool, plan.StockAdjustments)
		if err != nil {
			return nil, err
		}
		report.StockApplied = applied
		report.StockSkippedConcurrent = skippedConcurrent

		if cfg.ReconcileEarnings && len(plan.EarningsBackfill) > 0 {
			inserted, err := applyEarningsBackfill(ctx, partsPool, plan.EarningsBackfill)
			if err != nil {
				return nil, err
			}
			report.EarningsBackfillApplied = inserted
		}

		if cfg.SyncEarningsTotal {
			syncedVal, err := syncCanonicalEarningsTotal(ctx, partsPool, plan.CompletedOrdersTotal)
			if err != nil {
				return nil, err
			}
			report.EarningsTotalSynced = true
			report.SyncedEarningsValue = syncedVal
		}
	}

	if cfg.ResetOutbox {
		pools := []struct {
			name string
			pool *pgxpool.Pool
		}{
			{name: "orders-db", pool: ordersPool},
		}
		if cfg.PartsDSN != cfg.OrdersDSN {
			pools = append(pools, struct {
				name string
				pool *pgxpool.Pool
			}{name: "parts-db", pool: partsPool})
		}
		if authPool != nil {
			pools = append(pools, struct {
				name string
				pool *pgxpool.Pool
			}{name: "auth-db", pool: authPool})
		}

		for _, entry := range pools {
			summary, err := reconcileOutboxEvents(ctx, entry.pool, entry.name, cfg.DryRun)
			if err != nil {
				return nil, err
			}
			report.OutboxResets = append(report.OutboxResets, summary)
		}
	}

	return report, nil
}

func fetchCompletedOrders(ctx context.Context, pool *pgxpool.Pool) ([]CompletedOrder, []int64, error) {
	const ordersSQL = `
SELECT id, part_id, discount, auto_deleted
FROM orders
WHERE status IN ('completed', 'green', 'Выдан / Завершён', 'Выдан клиенту', 'Завершён')
   OR auto_deleted = TRUE
ORDER BY id ASC`

	rows, err := pool.Query(ctx, ordersSQL)
	if err != nil {
		return nil, nil, fmt.Errorf("ошибка чтения завершённых заказов: %w", err)
	}
	defer rows.Close()

	var orders []CompletedOrder
	orderIdx := make(map[int64]int)
	var orderIDs []int64
	partIDSet := make(map[int64]struct{})

	for rows.Next() {
		var o CompletedOrder
		if err := rows.Scan(&o.ID, &o.PartID, &o.Discount, &o.AutoDelete); err != nil {
			return nil, nil, fmt.Errorf("ошибка сканирования заказа: %w", err)
		}
		orderIdx[o.ID] = len(orders)
		orderIDs = append(orderIDs, o.ID)
		if o.PartID > 0 {
			partIDSet[o.PartID] = struct{}{}
		}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("ошибка итерации по заказам: %w", err)
	}

	if len(orderIDs) > 0 {
		const itemsSQL = `
SELECT order_id, part_id, quantity, price
FROM order_items
WHERE order_id = ANY($1)
ORDER BY id ASC`
		itemRows, err := pool.Query(ctx, itemsSQL, orderIDs)
		if err != nil {
			return nil, nil, fmt.Errorf("ошибка чтения позиций заказов: %w", err)
		}
		defer itemRows.Close()

		for itemRows.Next() {
			var (
				orderID int64
				item    OrderItemSnapshot
			)
			if err := itemRows.Scan(&orderID, &item.PartID, &item.Quantity, &item.Price); err != nil {
				return nil, nil, fmt.Errorf("ошибка сканирования позиции заказа: %w", err)
			}
			if idx, ok := orderIdx[orderID]; ok {
				orders[idx].Items = append(orders[idx].Items, item)
				orders[idx].HasItems = true
			}
			if item.PartID > 0 {
				partIDSet[item.PartID] = struct{}{}
			}
		}
		if err := itemRows.Err(); err != nil {
			return nil, nil, fmt.Errorf("ошибка итерации по позициям заказов: %w", err)
		}
	}

	for i := range orders {
		orders[i].Total = ComputeOrderTotal(orders[i].Items, orders[i].Discount)
	}

	partIDs := make([]int64, 0, len(partIDSet))
	for pid := range partIDSet {
		partIDs = append(partIDs, pid)
	}
	sort.Slice(partIDs, func(i, j int) bool { return partIDs[i] < partIDs[j] })
	return orders, partIDs, nil
}

func fetchPartsState(
	ctx context.Context,
	pool *pgxpool.Pool,
	partIDs []int64,
) (
	map[int64]*PartSnapshot,
	[]StockOperationRecord,
	map[int64]bool,
	float64,
	float64,
	error,
) {
	partsMap := make(map[int64]*PartSnapshot, len(partIDs))
	var stockOps []StockOperationRecord

	if len(partIDs) > 0 {
		const partsSQL = `
SELECT id, name, quantity, deleted_at, to_delete_at
FROM parts
WHERE id = ANY($1)`
		rows, err := pool.Query(ctx, partsSQL, partIDs)
		if err != nil {
			return nil, nil, nil, 0, 0, fmt.Errorf("ошибка чтения запчастей из parts-db: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var p PartSnapshot
			if err := rows.Scan(&p.ID, &p.Name, &p.Quantity, &p.DeletedAt, &p.ToDeleteAt); err != nil {
				return nil, nil, nil, 0, 0, fmt.Errorf("ошибка сканирования запчасти: %w", err)
			}
			partsMap[p.ID] = &p
		}
		if err := rows.Err(); err != nil {
			return nil, nil, nil, 0, 0, fmt.Errorf("ошибка итерации по запчастям: %w", err)
		}

		const opsSQL = `
SELECT part_id, operation_id, operation_type, amount
FROM part_stock_operations
WHERE part_id = ANY($1)`
		opRows, err := pool.Query(ctx, opsSQL, partIDs)
		if err != nil {
			return nil, nil, nil, 0, 0, fmt.Errorf("ошибка чтения part_stock_operations: %w", err)
		}
		defer opRows.Close()

		for opRows.Next() {
			var rec StockOperationRecord
			if err := opRows.Scan(&rec.PartID, &rec.OperationID, &rec.OperationType, &rec.Amount); err != nil {
				return nil, nil, nil, 0, 0, fmt.Errorf("ошибка сканирования part_stock_operations: %w", err)
			}
			stockOps = append(stockOps, rec)
		}
		if err := opRows.Err(); err != nil {
			return nil, nil, nil, 0, 0, fmt.Errorf("ошибка итерации по part_stock_operations: %w", err)
		}
	}

	processedEarnings := make(map[int64]bool)
	var trackedEarnings float64
	earnRows, err := pool.Query(ctx, `SELECT order_id, amount, reversed_at FROM processed_order_earnings`)
	if err != nil {
		return nil, nil, nil, 0, 0, fmt.Errorf("ошибка чтения processed_order_earnings: %w", err)
	}
	defer earnRows.Close()

	for earnRows.Next() {
		var (
			orderID    int64
			amount     float64
			reversedAt *time.Time
		)
		if err := earnRows.Scan(&orderID, &amount, &reversedAt); err != nil {
			return nil, nil, nil, 0, 0, fmt.Errorf("ошибка сканирования processed_order_earnings: %w", err)
		}
		processedEarnings[orderID] = true
		if reversedAt == nil {
			trackedEarnings += amount
		}
	}
	if err := earnRows.Err(); err != nil {
		return nil, nil, nil, 0, 0, fmt.Errorf("ошибка итерации по processed_order_earnings: %w", err)
	}

	var currentEarnings float64
	err = pool.QueryRow(ctx, `SELECT total_amount FROM earnings WHERE id = 1`).Scan(&currentEarnings)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil, 0, 0, fmt.Errorf("ошибка чтения earnings: %w", err)
	}

	return partsMap, stockOps, processedEarnings, currentEarnings, trackedEarnings, nil
}

func applyStockAdjustments(ctx context.Context, pool *pgxpool.Pool, adjustments []StockAdjustmentPlan) (applied, skippedConcurrent int, err error) {
	for _, adj := range adjustments {
		tx, err := pool.Begin(ctx)
		if err != nil {
			return applied, skippedConcurrent, fmt.Errorf("begin tx for stock adjustment: %w", err)
		}

		var recCount int64
		tag, err := tx.Exec(ctx, `
INSERT INTO part_stock_operations (operation_id, part_id, operation_type, amount)
VALUES ($1, $2, 'decrease', $3)
ON CONFLICT (operation_id, part_id, operation_type) DO NOTHING`,
			adj.OperationID, adj.PartID, adj.DeductAmount,
		)
		if err != nil {
			_ = tx.Rollback(ctx)
			return applied, skippedConcurrent, fmt.Errorf("insert stock operation %s: %w", adj.OperationID, err)
		}
		recCount = tag.RowsAffected()
		if recCount == 0 {
			_ = tx.Rollback(ctx)
			skippedConcurrent++
			continue
		}

		updTag, err := tx.Exec(ctx, `
UPDATE parts
SET quantity = CASE
        WHEN quantity - $2::int <= 0 THEN -1
        ELSE quantity - $2::int
    END,
    updated_at = NOW()
WHERE id = $1
  AND deleted_at IS NULL
  AND to_delete_at IS NULL
  AND quantity >= 0`,
			adj.PartID, adj.DeductAmount,
		)
		if err != nil {
			_ = tx.Rollback(ctx)
			return applied, skippedConcurrent, fmt.Errorf("update part %d stock: %w", adj.PartID, err)
		}
		if updTag.RowsAffected() == 0 {
			_ = tx.Rollback(ctx)
			skippedConcurrent++
			continue
		}

		payload, err := json.Marshal(map[string]any{
			"id":           adj.PartID,
			"amount":       adj.DeductAmount,
			"operation":    "decrease",
			"operation_id": adj.OperationID,
			"order_id":     adj.OrderID,
		})
		if err != nil {
			_ = tx.Rollback(ctx)
			return applied, skippedConcurrent, fmt.Errorf("marshal outbox payload for part %d: %w", adj.PartID, err)
		}

		if _, err := tx.Exec(ctx, `
INSERT INTO outbox_events (aggregate_type, aggregate_id, event_type, payload, status)
VALUES ('part', $1, 'part_updated', $2, 'pending')`,
			adj.PartID, payload,
		); err != nil {
			_ = tx.Rollback(ctx)
			return applied, skippedConcurrent, fmt.Errorf("insert part_updated outbox for part %d: %w", adj.PartID, err)
		}

		if err := tx.Commit(ctx); err != nil {
			return applied, skippedConcurrent, fmt.Errorf("commit stock adjustment for order %d part %d: %w", adj.OrderID, adj.PartID, err)
		}
		applied++
	}
	return applied, skippedConcurrent, nil
}

func applyEarningsBackfill(ctx context.Context, pool *pgxpool.Pool, items []EarningsBackfillItem) (int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin tx for earnings backfill: %w", err)
	}
	defer tx.Rollback(ctx)

	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
INSERT INTO processed_order_earnings (order_id, amount, processed_at, reversed_at)
VALUES ($1, $2, NOW(), NULL)
ON CONFLICT (order_id) DO NOTHING`,
			it.OrderID, it.Amount,
		)
	}

	br := tx.SendBatch(ctx, batch)
	var inserted int
	for range items {
		tag, execErr := br.Exec()
		if execErr != nil {
			_ = br.Close()
			return 0, fmt.Errorf("execute earnings backfill batch: %w", execErr)
		}
		inserted += int(tag.RowsAffected())
	}
	if err := br.Close(); err != nil {
		return 0, fmt.Errorf("close earnings backfill batch: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit earnings backfill: %w", err)
	}
	return inserted, nil
}

func syncCanonicalEarningsTotal(ctx context.Context, pool *pgxpool.Pool, total float64) (float64, error) {
	total = math.Max(total, 0)
	_, err := pool.Exec(ctx, `
INSERT INTO earnings (id, total_amount, updated_at)
VALUES (1, $1, NOW())
ON CONFLICT (id) DO UPDATE
SET total_amount = EXCLUDED.total_amount,
    updated_at = NOW()`,
		total,
	)
	if err != nil {
		return 0, fmt.Errorf("sync canonical earnings total: %w", err)
	}
	return total, nil
}

func reconcileOutboxEvents(ctx context.Context, pool *pgxpool.Pool, dbName string, dryRun bool) (OutboxResetSummary, error) {
	summary := OutboxResetSummary{Database: dbName}

	const countSQL = `
SELECT COUNT(*)
FROM outbox_events
WHERE status = 'failed'
   OR (status = 'processing' AND (locked_until IS NULL OR locked_until < NOW() - INTERVAL '5 minutes'))
   OR (status = 'pending' AND next_retry_at > NOW() + INTERVAL '10 minutes')`

	if err := pool.QueryRow(ctx, countSQL).Scan(&summary.Found); err != nil {
		return summary, fmt.Errorf("ошибка подсчёта зависших outbox_events в %s: %w", dbName, err)
	}

	if dryRun || summary.Found == 0 {
		return summary, nil
	}

	const resetSQL = `
UPDATE outbox_events
SET status = 'pending',
    retry_count = 0,
    locked_until = NULL,
    next_retry_at = NOW(),
    last_error = NULL
WHERE status = 'failed'
   OR (status = 'processing' AND (locked_until IS NULL OR locked_until < NOW() - INTERVAL '5 minutes'))
   OR (status = 'pending' AND next_retry_at > NOW() + INTERVAL '10 minutes')`

	tag, err := pool.Exec(ctx, resetSQL)
	if err != nil {
		return summary, fmt.Errorf("ошибка сброса зависших outbox_events в %s: %w", dbName, err)
	}
	summary.Reset = tag.RowsAffected()
	return summary, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
