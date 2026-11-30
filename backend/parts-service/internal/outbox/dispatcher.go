package outbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"avtoplaneta/pkg/constants"
	"avtoplaneta/pkg/logger"
	"avtoplaneta/pkg/metrics"
	"avtoplaneta/pkg/outbox"
	"parts-service/internal/domain"
	"parts-service/internal/repository"
	"parts-service/internal/search"
)

const (
	statisticsCacheKey             = "parts:statistics"
	inventoryCacheKey              = "parts:inventory"
	inventoryCacheKeyWithoutPhotos = "parts:inventory:without_photos"
	defaultOutboxPollInterval      = 500 * time.Millisecond
)

// Dispatcher отвечает за надежную асинхронную обработку событий transactional outbox
// в parts-service на базе универсального движка pkg/outbox.Dispatcher.
type Dispatcher struct {
	pool         *pgxpool.Pool
	repo         repository.PartRepository
	esClient     search.ElasticsearchClient
	redisClient  *redis.Client
	pollInterval time.Duration
	batchSize    int32
	inner        *outbox.Dispatcher
}

type outboxStorageAdapter struct {
	store repository.OutboxStore
}

func (s *outboxStorageAdapter) WithTx(tx pgx.Tx) outbox.Storage {
	if txProvider, ok := s.store.(repository.OutboxTxProvider); ok {
		return &outboxStorageAdapter{store: txProvider.WithOutboxTx(tx)}
	}
	return s
}

func (s *outboxStorageAdapter) FetchPendingOutboxEvents(ctx context.Context, limit int32) ([]outbox.Event, error) {
	events, err := s.store.FetchPendingOutboxEvents(ctx, limit)
	if err != nil {
		return nil, err
	}
	res := make([]outbox.Event, len(events))
	for i, e := range events {
		res[i] = outbox.Event{
			ID:            e.ID,
			AggregateType: e.AggregateType,
			AggregateID:   e.AggregateID,
			EventType:     e.EventType,
			Payload:       e.Payload,
			RetryCount:    e.RetryCount,
		}
	}
	return res, nil
}

func (s *outboxStorageAdapter) MarkOutboxEventProcessed(ctx context.Context, id int64) error {
	return s.store.MarkOutboxEventProcessed(ctx, id)
}

func (s *outboxStorageAdapter) MarkOutboxEventFailed(ctx context.Context, id int64, lastErr string) error {
	return s.store.MarkOutboxEventFailed(ctx, id, lastErr)
}

func (s *outboxStorageAdapter) CleanupProcessedOutboxEvents(ctx context.Context) error {
	return s.store.CleanupProcessedOutboxEvents(ctx)
}

// NewDispatcher создает новый экземпляр диспетчера Outbox для parts-service
func NewDispatcher(
	pool *pgxpool.Pool,
	repo repository.PartRepository,
	esClient search.ElasticsearchClient,
	redisClient *redis.Client,
) *Dispatcher {
	return &Dispatcher{
		pool:         pool,
		repo:         repo,
		esClient:     esClient,
		redisClient:  redisClient,
		pollInterval: defaultOutboxPollInterval,
		batchSize:    50,
	}
}

// Start запускает цикл диспетчера через pkg/outbox
func (d *Dispatcher) Start(ctx context.Context) error {
	storage := &outboxStorageAdapter{store: d.repo}
	opts := outbox.Options{
		Name:         "Parts",
		Channel:      constants.OutboxChannelParts,
		BatchSize:    d.batchSize,
		PollInterval: d.pollInterval,
		Metrics:      metrics.NewOutboxMetrics("parts-service"),
	}

	d.inner = outbox.NewDispatcher(d.pool, storage, d.processEvent, opts)
	return d.inner.Start(ctx)
}

// processEvent диспетчеризирует обработку отдельного события
func (d *Dispatcher) processEvent(ctx context.Context, event outbox.Event) error {
	switch event.EventType {
	case constants.EventPartCreated, constants.EventPartUpdated, constants.EventPartPhotosUpdated:
		return d.handlePartUpsert(ctx, event.AggregateID)
	case constants.EventPartDeleted:
		return d.handlePartDelete(ctx, event.AggregateID)
	default:
		slog.WarnContext(ctx, "Outbox dispatcher: unknown event type, skipping",
			slog.Int64("event_id", event.ID),
			slog.String("event_type", event.EventType))
		return nil
	}
}

// handlePartUpsert синхронизирует состояние созданной или обновленной детали с ES и Redis
func (d *Dispatcher) handlePartUpsert(ctx context.Context, partID int64) error {
	part, err := d.repo.FindByID(ctx, partID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			slog.InfoContext(ctx, "Part not found in DB during outbox upsert, removing from ES",
				slog.Int64("part_id", partID))
			if delErr := d.deleteFromES(ctx, partID); delErr != nil {
				return delErr
			}
			return d.invalidateCachesAndPublish(ctx, constants.EventPartDeleteRequested, partID)
		}
		return fmt.Errorf("failed to fetch part %d from DB: %w", partID, err)
	}

	// 1. Синхронизируем поисковый индекс в Elasticsearch
	if err := d.syncElasticsearch(ctx, part); err != nil {
		return err
	}

	// 2. Сбрасываем кэши инвентаря и статистики и уведомляем внешние сервисы (export-service, orders-service).
	// Для проданной/отмеченной к удалению детали отправляем part_delete_requested, чтобы не вернуть её в поиск и XML.
	streamEventType := constants.EventPartDeleteRequested
	if constants.IsVisiblePart(int32(part.Quantity)) && part.ToDeleteAt == nil {
		streamEventType = constants.EventPartIndexRequested
	}
	return d.invalidateCachesAndPublish(ctx, streamEventType, partID)
}

// syncElasticsearch обновляет или удаляет деталь в поисковом индексе в зависимости от остатка и статуса удаления
func (d *Dispatcher) syncElasticsearch(ctx context.Context, part *domain.Part) error {
	if d.esClient == nil {
		return nil
	}
	if constants.IsVisiblePart(int32(part.Quantity)) && part.ToDeleteAt == nil {
		if err := d.esClient.IndexPart(ctx, part); err != nil {
			return fmt.Errorf("failed to index part %d in Elasticsearch: %w", part.ID, err)
		}
		return nil
	}

	// Запчасть списана/продана или отмечена для удаления — удаляем из активного индекса
	if err := d.esClient.DeletePartFromIndex(ctx, part.ID); err != nil {
		return fmt.Errorf("failed to delete invisible part %d from Elasticsearch: %w", part.ID, err)
	}
	return nil
}

func (d *Dispatcher) deleteFromES(ctx context.Context, partID int64) error {
	if d.esClient == nil {
		return nil
	}
	if err := d.esClient.DeletePartFromIndex(ctx, partID); err != nil {
		return fmt.Errorf("failed to delete part %d from Elasticsearch: %w", partID, err)
	}
	return nil
}

// handlePartDelete удаляет деталь из Elasticsearch и сбрасывает кэши
func (d *Dispatcher) handlePartDelete(ctx context.Context, partID int64) error {
	if err := d.deleteFromES(ctx, partID); err != nil {
		return err
	}
	return d.invalidateCachesAndPublish(ctx, constants.EventPartDeleteRequested, partID)
}

// invalidateCachesAndPublish сбрасывает кэши в Redis и публикует событие в стрим
func (d *Dispatcher) invalidateCachesAndPublish(ctx context.Context, eventType string, partID int64) error {
	if d.redisClient == nil {
		return nil
	}

	// Инвалидация кэшей
	if err := d.redisClient.Del(ctx, inventoryCacheKey, inventoryCacheKeyWithoutPhotos, statisticsCacheKey).Err(); err != nil {
		slog.WarnContext(ctx, "Outbox dispatcher: failed to invalidate Redis caches", logger.Err(err))
		return fmt.Errorf("failed to invalidate Redis caches for part %d: %w", partID, err)
	}

	// Публикация в Redis Stream events:orders для внешних слушателей (export-service, orders-service).
	// Метка source=outbox предотвращает повторную индексацию в собственном consumer parts-service.
	err := d.redisClient.XAdd(ctx, &redis.XAddArgs{
		Stream: constants.StreamOrdersEvents,
		Values: map[string]interface{}{
			"type":    eventType,
			"part_id": fmt.Sprintf("%d", partID),
			"source":  "outbox",
		},
	}).Err()
	if err != nil {
		slog.WarnContext(ctx, "Outbox dispatcher: failed to publish event to Redis stream",
			logger.Err(err),
			slog.String("type", eventType),
			slog.Int64("part_id", partID))
		return fmt.Errorf("failed to publish %s event for part %d to Redis stream: %w", eventType, partID, err)
	}
	return nil
}
