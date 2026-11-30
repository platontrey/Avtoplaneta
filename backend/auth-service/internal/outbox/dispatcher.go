package outbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"auth-service/internal/repository"
	"avtoplaneta/pkg/constants"
	"avtoplaneta/pkg/logger"
	"avtoplaneta/pkg/metrics"
	"avtoplaneta/pkg/outbox"
)

const defaultOutboxPollInterval = 500 * time.Millisecond

// StreamPublisher абстрагирует публикацию событий в Redis Streams для тестируемости и отказа при недоступности Redis.
type StreamPublisher interface {
	Publish(ctx context.Context, stream string, values map[string]interface{}) error
}

type redisStreamPublisher struct {
	client *redis.Client
}

func (p *redisStreamPublisher) Publish(ctx context.Context, stream string, values map[string]interface{}) error {
	if p == nil || p.client == nil {
		return errors.New("auth outbox: redisClient is nil, cannot publish event")
	}
	return p.client.XAdd(ctx, &redis.XAddArgs{
		Stream: stream,
		Values: values,
	}).Err()
}

// Dispatcher отвечает за надежную асинхронную обработку событий transactional outbox
// в auth-service на базе универсального движка pkg/outbox.Dispatcher.
type Dispatcher struct {
	userRepo  repository.UserRepository
	publisher StreamPublisher
	inner     *outbox.Dispatcher
}

type outboxStorageAdapter struct {
	store repository.OutboxStore
}

func (a *outboxStorageAdapter) WithTx(tx pgx.Tx) outbox.Storage {
	if txProvider, ok := a.store.(repository.OutboxTxProvider); ok {
		return &outboxStorageAdapter{store: txProvider.WithOutboxTx(tx)}
	}
	return a
}

func (a *outboxStorageAdapter) FetchPendingOutboxEvents(ctx context.Context, limit int32) ([]outbox.Event, error) {
	rows, err := a.store.FetchPendingOutboxEvents(ctx, limit)
	if err != nil {
		return nil, err
	}
	events := make([]outbox.Event, len(rows))
	for i, r := range rows {
		events[i] = outbox.Event{
			ID:            r.ID,
			AggregateType: r.AggregateType,
			AggregateID:   r.AggregateID,
			EventType:     r.EventType,
			Payload:       r.Payload,
			RetryCount:    r.RetryCount,
		}
	}
	return events, nil
}

func (a *outboxStorageAdapter) MarkOutboxEventProcessed(ctx context.Context, id int64) error {
	return a.store.MarkOutboxEventProcessed(ctx, id)
}

func (a *outboxStorageAdapter) MarkOutboxEventFailed(ctx context.Context, id int64, lastErr string) error {
	return a.store.MarkOutboxEventFailed(ctx, id, lastErr)
}

func (a *outboxStorageAdapter) CleanupProcessedOutboxEvents(ctx context.Context) error {
	return a.store.CleanupProcessedOutboxEvents(ctx)
}

// NewDispatcher инициализирует диспетчер Outbox поверх pkg/outbox
func NewDispatcher(pool *pgxpool.Pool, userRepo repository.UserRepository, redisClient *redis.Client) *Dispatcher {
	var pub StreamPublisher
	if redisClient != nil {
		pub = &redisStreamPublisher{client: redisClient}
	}
	return NewDispatcherWithPublisher(pool, userRepo, pub)
}

// NewDispatcherWithPublisher инициализирует диспетчер Outbox с явным StreamPublisher (для unit-тестов).
func NewDispatcherWithPublisher(pool *pgxpool.Pool, userRepo repository.UserRepository, publisher StreamPublisher) *Dispatcher {
	d := &Dispatcher{
		userRepo:  userRepo,
		publisher: publisher,
	}

	storage := &outboxStorageAdapter{store: userRepo}
	opts := outbox.Options{
		Name:         "Auth",
		Channel:      constants.OutboxChannelAuth,
		BatchSize:    50,
		PollInterval: defaultOutboxPollInterval,
		Metrics:      metrics.NewOutboxMetrics("auth-service"),
	}

	d.inner = outbox.NewDispatcher(pool, storage, d.processEvent, opts)
	return d
}

// Start запускает цикл диспетчера через pkg/outbox
func (d *Dispatcher) Start(ctx context.Context) error {
	return d.inner.Start(ctx)
}

// processEvent обрабатывает событие
func (d *Dispatcher) processEvent(ctx context.Context, event outbox.Event) error {
	switch event.EventType {
	case constants.EventSellerRenamed:
		return d.handleSellerRenamed(ctx, event)
	default:
		slog.WarnContext(ctx, "Auth Outbox: unknown event type, skipping",
			slog.Int64("event_id", event.ID),
			slog.String("event_type", event.EventType),
		)
		return nil
	}
}

// handleSellerRenamed публикует событие seller_renamed в Redis Streams events:orders
func (d *Dispatcher) handleSellerRenamed(ctx context.Context, event outbox.Event) error {
	sellerID := event.AggregateID
	var name string

	var payloadMap map[string]interface{}
	if err := json.Unmarshal(event.Payload, &payloadMap); err == nil {
		if n, ok := payloadMap["name"].(string); ok && n != "" {
			name = n
		}
	}

	if name == "" {
		user, err := d.userRepo.FindByID(ctx, sellerID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
				slog.WarnContext(ctx, "User not found during outbox seller_renamed processing",
					logger.Err(err),
					slog.Int64("seller_id", sellerID),
				)
				return nil
			}
			return fmt.Errorf("failed to fetch user %d for seller_renamed outbox: %w", sellerID, err)
		}
		name = user.Name
	}

	if d.publisher == nil {
		return errors.New("auth outbox: redisClient is nil, cannot publish event")
	}

	err := d.publisher.Publish(ctx, constants.StreamOrdersEvents, map[string]interface{}{
		"type":      constants.EventSellerRenamed,
		"seller_id": fmt.Sprintf("%d", sellerID),
		"name":      name,
	})
	if err != nil {
		return fmt.Errorf("failed to publish seller_renamed to Redis Streams: %w", err)
	}

	slog.InfoContext(ctx, "Auth Outbox: successfully published seller_renamed to Redis Streams",
		slog.Int64("seller_id", sellerID),
		slog.String("name", name),
	)

	return nil
}
