package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"parts-service/db/sqlc"
)

// OutboxStore определяет минимальный контракт репозитория для работы Transactional Outbox.
type OutboxStore interface {
	FetchPendingOutboxEvents(ctx context.Context, limit int32) ([]sqlc.OutboxEvent, error)
	MarkOutboxEventProcessed(ctx context.Context, id int64) error
	MarkOutboxEventFailed(ctx context.Context, id int64, lastErr string) error
	CleanupProcessedOutboxEvents(ctx context.Context) error
}

// OutboxBatchStore опциональный интерфейс для пакетной пометки обработанных outbox-событий.
type OutboxBatchStore interface {
	MarkOutboxEventsProcessed(ctx context.Context, ids []int64) error
}

// OutboxTxProvider позволяет привязать Outbox-операции к открытой транзакции pgx.Tx,
// чтобы блокировки FOR UPDATE SKIP LOCKED удерживались на время обработки пачки.
type OutboxTxProvider interface {
	WithOutboxTx(tx pgx.Tx) OutboxStore
}

type txOutboxStore struct {
	queries *sqlc.Queries
}

func (s *txOutboxStore) FetchPendingOutboxEvents(ctx context.Context, limit int32) ([]sqlc.OutboxEvent, error) {
	return s.queries.FetchPendingOutboxEvents(ctx, limit)
}

func (s *txOutboxStore) MarkOutboxEventProcessed(ctx context.Context, id int64) error {
	return s.queries.MarkOutboxEventProcessed(ctx, id)
}

func (s *txOutboxStore) MarkOutboxEventsProcessed(ctx context.Context, ids []int64) error {
	return s.queries.MarkOutboxEventsProcessed(ctx, ids)
}

func (s *txOutboxStore) MarkOutboxEventFailed(ctx context.Context, id int64, lastErr string) error {
	return s.queries.MarkOutboxEventFailed(ctx, sqlc.MarkOutboxEventFailedParams{
		ID:        id,
		LastError: pgtype.Text{String: lastErr, Valid: lastErr != ""},
	})
}

func (s *txOutboxStore) CleanupProcessedOutboxEvents(ctx context.Context) error {
	return s.queries.CleanupProcessedOutboxEvents(ctx)
}

// ─── Outbox ─────────────────────────────────────────────────────────────────

func (r *partRepository) WithOutboxTx(tx pgx.Tx) OutboxStore {
	return &txOutboxStore{queries: r.queries.WithTx(tx)}
}

func (r *partRepository) FetchPendingOutboxEvents(ctx context.Context, limit int32) ([]sqlc.OutboxEvent, error) {
	return r.queries.FetchPendingOutboxEvents(ctx, limit)
}

func (r *partRepository) MarkOutboxEventProcessed(ctx context.Context, id int64) error {
	return r.queries.MarkOutboxEventProcessed(ctx, id)
}

func (r *partRepository) MarkOutboxEventsProcessed(ctx context.Context, ids []int64) error {
	return r.queries.MarkOutboxEventsProcessed(ctx, ids)
}

func (r *partRepository) MarkOutboxEventFailed(ctx context.Context, id int64, lastErr string) error {
	return r.queries.MarkOutboxEventFailed(ctx, sqlc.MarkOutboxEventFailedParams{
		ID:        id,
		LastError: pgtype.Text{String: lastErr, Valid: lastErr != ""},
	})
}

func (r *partRepository) CleanupProcessedOutboxEvents(ctx context.Context) error {
	return r.queries.CleanupProcessedOutboxEvents(ctx)
}
