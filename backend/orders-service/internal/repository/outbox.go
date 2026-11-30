package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"orders-service/db/sqlc"
)

// OutboxStore определяет минимальный контракт репозитория для работы Transactional Outbox.
type OutboxStore interface {
	FetchPendingOutboxEvents(ctx context.Context, limit int32) ([]sqlc.OutboxEvent, error)
	MarkOutboxEventProcessed(ctx context.Context, id int64) error
	MarkOutboxEventFailed(ctx context.Context, id int64, lastErr string) error
	CleanupProcessedOutboxEvents(ctx context.Context) error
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
	return s.queries.FetchPendingOrdersOutboxEvents(ctx, limit)
}

func (s *txOutboxStore) MarkOutboxEventProcessed(ctx context.Context, id int64) error {
	return s.queries.MarkOrdersOutboxEventProcessed(ctx, id)
}

func (s *txOutboxStore) MarkOutboxEventFailed(ctx context.Context, id int64, lastErr string) error {
	return s.queries.MarkOrdersOutboxEventFailed(ctx, sqlc.MarkOrdersOutboxEventFailedParams{
		ID:        id,
		LastError: pgtype.Text{String: lastErr, Valid: lastErr != ""},
	})
}

func (s *txOutboxStore) CleanupProcessedOutboxEvents(ctx context.Context) error {
	return s.queries.CleanupProcessedOrdersOutboxEvents(ctx)
}

func (r *orderRepository) WithOutboxTx(tx pgx.Tx) OutboxStore {
	return &txOutboxStore{queries: r.queries.WithTx(tx)}
}
