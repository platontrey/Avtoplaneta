package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"avtoplaneta/pkg/constants"
	"avtoplaneta/pkg/logger"
	"parts-service/db/sqlc"
	"parts-service/internal/domain"
)

// ─── Specific operations ────────────────────────────────────────────────────

func (r *partRepository) MarkForDeletion(ctx context.Context, id int64, deleteAt time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin tx for mark deletion: %w", err)
	}
	defer tx.Rollback(ctx)

	qtx := r.queries.WithTx(tx)
	affected, err := qtx.MarkForDeletion(ctx, sqlc.MarkForDeletionParams{
		ID:         id,
		ToDeleteAt: pgtype.Timestamptz{Time: deleteAt, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("failed to mark part %d for deletion: %w", id, err)
	}
	if affected == 0 {
		return fmt.Errorf("part %d not found for mark deletion: %w", id, pgx.ErrNoRows)
	}

	payload, err := json.Marshal(map[string]interface{}{
		"id":           id,
		"to_delete_at": deleteAt.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return fmt.Errorf("failed to marshal mark deletion outbox payload: %w", err)
	}
	if _, err := qtx.CreateOutboxEvent(ctx, sqlc.CreateOutboxEventParams{
		AggregateType: "part",
		AggregateID:   id,
		EventType:     constants.EventPartUpdated,
		Payload:       payload,
	}); err != nil {
		return fmt.Errorf("failed to create outbox event for mark deletion: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *partRepository) DeleteExpiredParts(ctx context.Context, before time.Time) error {
	_, err := r.DeleteExpiredPartsWithPhotos(ctx, before)
	return err
}

func (r *partRepository) DeleteExpiredPartsWithPhotos(ctx context.Context, before time.Time) ([]domain.StringArray, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin tx for expired parts cleanup: %w", err)
	}
	defer tx.Rollback(ctx)

	qtx := r.queries.WithTx(tx)
	deleted, err := qtx.DeleteExpiredParts(ctx, pgtype.Timestamptz{Time: before, Valid: true})
	if err != nil {
		return nil, fmt.Errorf("failed to delete expired parts: %w", err)
	}
	if len(deleted) == 0 {
		return nil, nil
	}

	ids := make([]int64, 0, len(deleted))
	photosList := make([]domain.StringArray, 0, len(deleted))
	for _, row := range deleted {
		ids = append(ids, row.ID)
		var arr domain.StringArray
		if len(row.Photos) > 0 {
			_ = json.Unmarshal(row.Photos, &arr)
		}
		if len(arr) > 0 {
			photosList = append(photosList, arr)
		}
	}

	if err := emitPartOutboxBatch(ctx, qtx, ids, constants.EventPartDeleted); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit expired parts cleanup: %w", err)
	}

	return photosList, nil
}

func calculateGrowth(current, previous float64) float64 {
	if previous <= 0 {
		return 0
	}
	growth := ((current - previous) / previous) * 100.0
	return math.Round(growth*10) / 10
}

func (r *partRepository) GetStatistics(ctx context.Context) (domain.InventoryStatistics, error) {
	var stats domain.InventoryStatistics

	totals, err := r.queries.GetStatsTotals(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get totals", logger.Err(err))
		return stats, err
	}
	stats.TotalParts = int(totals.TotalParts)
	stats.TotalQuantity = int(totals.TotalQuantity)
	stats.TotalValue = totals.TotalValue

	now := time.Now()
	// Срез на 30 дней назад для стабильного расчёта динамики роста склада
	cutoff := now.AddDate(0, 0, -30)
	prev, err := r.queries.GetStatsTotalsBefore(ctx, pgtype.Timestamptz{Time: cutoff, Valid: true})

	if err == nil && prev.PrevParts > 0 {
		stats.PartsGrowth = calculateGrowth(float64(totals.TotalParts), float64(prev.PrevParts))
		stats.QuantityGrowth = calculateGrowth(float64(totals.TotalQuantity), float64(prev.PrevQuantity))
		stats.ValueGrowth = calculateGrowth(totals.TotalValue, prev.PrevValue)
	}

	categories, err := r.queries.GetStatsCategories(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get categories", logger.Err(err))
		return stats, err
	}

	catList := make([]domain.CategoryCount, len(categories))
	for i, c := range categories {
		catList[i] = domain.CategoryCount{
			Name:  c.Name,
			Count: int(c.Count),
		}
	}
	stats.Categories = catList

	slog.InfoContext(ctx, "Statistics retrieved successfully",
		slog.Int("total_parts", stats.TotalParts),
		slog.Float64("total_value", stats.TotalValue),
		slog.Float64("parts_growth", stats.PartsGrowth),
		slog.Float64("quantity_growth", stats.QuantityGrowth),
		slog.Float64("value_growth", stats.ValueGrowth),
		slog.Int("categories_count", len(stats.Categories)))

	return stats, nil
}

// ─── Earnings ───────────────────────────────────────────────────────────────

func (r *partRepository) GetEarningsVersion(ctx context.Context) (string, error) {
	updatedAt, err := r.queries.GetEarningsVersion(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "0", nil
		}
		return "", fmt.Errorf("failed to read earnings version: %w", err)
	}
	if !updatedAt.Valid {
		return "0", nil
	}
	return strconv.FormatInt(updatedAt.Time.UTC().UnixNano(), 10), nil
}

func (r *partRepository) GetTotalEarnings(ctx context.Context) (float64, error) {
	earning, err := r.queries.GetEarnings(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			created, createErr := r.queries.CreateEarnings(ctx, 0)
			if createErr != nil {
				return 0, createErr
			}
			return created.TotalAmount, nil
		}
		return 0, err
	}
	return earning.TotalAmount, nil
}

// UpdateTotalEarnings атомарно увеличивает общий заработок на delta в PostgreSQL.
func (r *partRepository) UpdateTotalEarnings(ctx context.Context, delta float64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin tx for earnings update: %w", err)
	}
	defer tx.Rollback(ctx)

	qtx := r.queries.WithTx(tx)
	if _, err := qtx.IncrementEarnings(ctx, delta); err != nil {
		return fmt.Errorf("failed to increment earnings: %w", err)
	}

	return tx.Commit(ctx)
}

// UpdateTotalEarningsForOrder идемпотентно начисляет выручку по конкретному заказу.
func (r *partRepository) UpdateTotalEarningsForOrder(ctx context.Context, orderID int64, delta float64) (float64, bool, error) {
	if orderID <= 0 {
		if err := r.UpdateTotalEarnings(ctx, delta); err != nil {
			return 0, false, err
		}
		total, err := r.GetTotalEarnings(ctx)
		return total, true, err
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, false, fmt.Errorf("failed to begin tx for order earnings update: %w", err)
	}
	defer tx.Rollback(ctx)

	qtx := r.queries.WithTx(tx)
	inserted, err := qtx.RecordOrderEarnings(ctx, sqlc.RecordOrderEarningsParams{
		OrderID: orderID,
		Amount:  delta,
	})
	if err != nil {
		return 0, false, fmt.Errorf("failed to record order %d earnings: %w", orderID, err)
	}
	if inserted == 0 {
		total, err := r.GetTotalEarnings(ctx)
		return total, false, err
	}

	newTotal, err := qtx.IncrementEarnings(ctx, delta)
	if err != nil {
		return 0, false, fmt.Errorf("failed to increment earnings for order %d: %w", orderID, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, false, fmt.Errorf("failed to commit order %d earnings update: %w", orderID, err)
	}

	return newTotal, true, nil
}

// ReverseOrderEarnings идемпотентно откатывает начисленную выручку при удалении/отмене заказа.
func (r *partRepository) ReverseOrderEarnings(ctx context.Context, orderID int64) (float64, bool, error) {
	if orderID <= 0 {
		return 0, false, nil
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, false, fmt.Errorf("failed to begin tx for order earnings reversal: %w", err)
	}
	defer tx.Rollback(ctx)

	qtx := r.queries.WithTx(tx)
	reversedAmount, err := qtx.ReverseOrderEarnings(ctx, orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			total, totalErr := r.GetTotalEarnings(ctx)
			return total, false, totalErr
		}
		return 0, false, fmt.Errorf("failed to reverse order %d earnings: %w", orderID, err)
	}

	newTotal, err := qtx.IncrementEarnings(ctx, -reversedAmount)
	if err != nil {
		return 0, false, fmt.Errorf("failed to decrement earnings for order %d: %w", orderID, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, false, fmt.Errorf("failed to commit order %d earnings reversal: %w", orderID, err)
	}

	return newTotal, true, nil
}
