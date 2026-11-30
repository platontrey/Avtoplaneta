package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"auth-service/db/sqlc"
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
	return s.queries.FetchPendingAuthOutboxEvents(ctx, limit)
}

func (s *txOutboxStore) MarkOutboxEventProcessed(ctx context.Context, id int64) error {
	return s.queries.MarkAuthOutboxEventProcessed(ctx, id)
}

func (s *txOutboxStore) MarkOutboxEventFailed(ctx context.Context, id int64, lastErr string) error {
	return s.queries.MarkAuthOutboxEventFailed(ctx, sqlc.MarkAuthOutboxEventFailedParams{
		ID:        id,
		LastError: pgtype.Text{String: lastErr, Valid: lastErr != ""},
	})
}

func (s *txOutboxStore) CleanupProcessedOutboxEvents(ctx context.Context) error {
	return s.queries.CleanupProcessedAuthOutboxEvents(ctx)
}

func (r *userRepository) WithOutboxTx(tx pgx.Tx) OutboxStore {
	return &txOutboxStore{queries: r.queries.WithTx(tx)}
}
