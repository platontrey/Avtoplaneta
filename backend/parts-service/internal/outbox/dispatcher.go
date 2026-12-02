package outbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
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
	statisticsCacheKey        = "parts:statistics"
	defaultOutboxPollInterval = 500 * time.Millisecond
	defaultOutboxBatchSize    = 200
)

type bulkDeleterESClient interface {
	BulkDeletePartsFromIndex(ctx context.Context, ids []int64) error
}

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

func (s *outboxStorageAdapter) MarkOutboxEventsProcessed(ctx context.Context, ids []int64) error {
	if batchStore, ok := s.store.(repository.OutboxBatchStore); ok {
		return batchStore.MarkOutboxEventsProcessed(ctx, ids)
	}
	for _, id := range ids {
		if err := s.store.MarkOutboxEventProcessed(ctx, id); err != nil {
			return err
		}
	}
	return nil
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
		batchSize:    defaultOutboxBatchSize,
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
		BatchHandler: d.processBatch,
	}

	d.inner = outbox.NewDispatcher(d.pool, storage, d.processEvent, opts)
	return d.inner.Start(ctx)
}

func isPartUpsertEvent(eventType string) bool {
	return eventType == constants.EventPartCreated ||
		eventType == constants.EventPartUpdated ||
		eventType == constants.EventPartPhotosUpdated
}

func isKnownPartEvent(eventType string) bool {
	return isPartUpsertEvent(eventType) || eventType == constants.EventPartDeleted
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

// processBatch пакетно обрабатывает несколько outbox-событий:
// 1) дедуплицирует по AggregateID (побеждает последнее событие в пачке),
// 2) загружает детали одним SQL-запросом FindWithFilters,
// 3) индексирует/удаляет в ES через BulkIndexParts и BulkDeletePartsFromIndex,
// 4) сбрасывает кэш статистики и публикует события в Redis Stream через Pipeline.
func (d *Dispatcher) processBatch(ctx context.Context, events []outbox.Event) map[int64]error {
	errs := make(map[int64]error)
	latestByPart := make(map[int64]outbox.Event, len(events))
	knownEvents := make([]outbox.Event, 0, len(events))

	for _, event := range events {
		if !isKnownPartEvent(event.EventType) {
			slog.WarnContext(ctx, "Outbox dispatcher: unknown event type in batch, skipping",
				slog.Int64("event_id", event.ID),
				slog.String("event_type", event.EventType))
			continue
		}
		knownEvents = append(knownEvents, event)
		latestByPart[event.AggregateID] = event
	}

	if len(knownEvents) == 0 {
		return errs
	}

	upsertIDs := make([]int64, 0, len(latestByPart))
	deleteIDSet := make(map[int64]struct{})
	for partID, latest := range latestByPart {
		if latest.EventType == constants.EventPartDeleted {
			deleteIDSet[partID] = struct{}{}
		} else {
			upsertIDs = append(upsertIDs, partID)
		}
	}
	sort.Slice(upsertIDs, func(i, j int) bool { return upsertIDs[i] < upsertIDs[j] })

	var toIndex []domain.Part
	indexIDSet := make(map[int64]struct{}, len(upsertIDs))
	dbFailedIDSet := make(map[int64]error)

	if len(upsertIDs) > 0 {
		parts, err := d.repo.FindWithFilters(ctx, map[string]interface{}{"ids_in": upsertIDs}, 0, len(upsertIDs))
		if err != nil {
			dbErr := fmt.Errorf("failed to fetch parts batch from DB: %w", err)
			for _, id := range upsertIDs {
				dbFailedIDSet[id] = dbErr
			}
		} else {
			partsByID := make(map[int64]domain.Part, len(parts))
			for _, p := range parts {
				partsByID[p.ID] = p
			}
			for _, id := range upsertIDs {
				part, exists := partsByID[id]
				if !exists {
					deleteIDSet[id] = struct{}{}
					continue
				}
				if constants.IsVisiblePart(int32(part.Quantity)) && part.ToDeleteAt == nil {
					toIndex = append(toIndex, part)
					indexIDSet[id] = struct{}{}
				} else {
					deleteIDSet[id] = struct{}{}
				}
			}
		}
	}

	var bulkIndexErr error
	deleteErrByPart := make(map[int64]error)

	if d.esClient != nil {
		if len(toIndex) > 0 {
			if err := d.esClient.BulkIndexParts(ctx, toIndex); err != nil {
				bulkIndexErr = fmt.Errorf("failed to bulk index parts in Elasticsearch: %w", err)
			}
		}

		if len(deleteIDSet) > 0 {
			toDeleteIDs := make([]int64, 0, len(deleteIDSet))
			for id := range deleteIDSet {
				toDeleteIDs = append(toDeleteIDs, id)
			}
			sort.Slice(toDeleteIDs, func(i, j int) bool { return toDeleteIDs[i] < toDeleteIDs[j] })

			if bulkDel, ok := d.esClient.(bulkDeleterESClient); ok {
				if err := bulkDel.BulkDeletePartsFromIndex(ctx, toDeleteIDs); err != nil {
					bulkDelErr := fmt.Errorf("failed to bulk delete parts from Elasticsearch: %w", err)
					for _, id := range toDeleteIDs {
						deleteErrByPart[id] = bulkDelErr
					}
				}
			} else {
				for _, id := range toDeleteIDs {
					if err := d.esClient.DeletePartFromIndex(ctx, id); err != nil {
						deleteErrByPart[id] = fmt.Errorf("failed to delete part %d from Elasticsearch: %w", id, err)
					}
				}
			}
		}
	}

	type publishTask struct {
		eventID         int64
		partID          int64
		streamEventType string
	}
	toPublish := make([]publishTask, 0, len(knownEvents))

	for _, event := range knownEvents {
		if dbErr, hasDBErr := dbFailedIDSet[event.AggregateID]; hasDBErr {
			errs[event.ID] = dbErr
			continue
		}
		if _, isIndexTarget := indexIDSet[event.AggregateID]; isIndexTarget && bulkIndexErr != nil {
			errs[event.ID] = bulkIndexErr
			continue
		}
		if delErr, hasDelErr := deleteErrByPart[event.AggregateID]; hasDelErr {
			errs[event.ID] = delErr
			continue
		}

		streamType := constants.EventPartDeleteRequested
		if event.EventType != constants.EventPartDeleted {
			if _, visible := indexIDSet[event.AggregateID]; visible {
				streamType = constants.EventPartIndexRequested
			}
		}
		toPublish = append(toPublish, publishTask{
			eventID:         event.ID,
			partID:          event.AggregateID,
			streamEventType: streamType,
		})
	}

	if d.redisClient != nil && len(toPublish) > 0 {
		pipe := d.redisClient.Pipeline()
		pipe.Del(ctx, statisticsCacheKey)
		for _, task := range toPublish {
			pipe.XAdd(ctx, &redis.XAddArgs{
				Stream: constants.StreamOrdersEvents,
				Values: map[string]interface{}{
					"type":    task.streamEventType,
					"part_id": fmt.Sprintf("%d", task.partID),
					"source":  "outbox",
				},
			})
		}
		if _, err := pipe.Exec(ctx); err != nil {
			slog.WarnContext(ctx, "Outbox dispatcher: failed batch Redis cache invalidation / stream publish", logger.Err(err))
			redisErr := fmt.Errorf("failed to publish batch events to Redis: %w", err)
			for _, task := range toPublish {
				errs[task.eventID] = redisErr
			}
		}
	}

	return errs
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
	if err := d.redisClient.Del(ctx, statisticsCacheKey).Err(); err != nil {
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
