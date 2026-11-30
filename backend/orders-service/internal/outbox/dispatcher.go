package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"avtoplaneta/pkg/constants"
	"avtoplaneta/pkg/logger"
	"avtoplaneta/pkg/metrics"
	"avtoplaneta/pkg/outbox"
	"orders-service/internal/domain"
	"orders-service/internal/repository"
)

const defaultOutboxPollInterval = 500 * time.Millisecond

// Dispatcher отвечает за надежную асинхронную обработку событий transactional outbox
// в orders-service на базе универсального движка pkg/outbox.Dispatcher.
type Dispatcher struct {
	pool         *pgxpool.Pool
	orderRepo    repository.OrderRepository
	partRepo     repository.PartRepositoryForOrders
	redisClient  *redis.Client
	cache        repository.CacheService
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

// NewDispatcher создает новый экземпляр диспетчера Outbox для orders-service
func NewDispatcher(
	pool *pgxpool.Pool,
	orderRepo repository.OrderRepository,
	partRepo repository.PartRepositoryForOrders,
	redisClient *redis.Client,
	cache repository.CacheService,
) *Dispatcher {
	return &Dispatcher{
		pool:         pool,
		orderRepo:    orderRepo,
		partRepo:     partRepo,
		redisClient:  redisClient,
		cache:        cache,
		pollInterval: defaultOutboxPollInterval,
		batchSize:    50,
	}
}

// Start запускает цикл диспетчера через универсальный pkg/outbox
func (d *Dispatcher) Start(ctx context.Context) error {
	storage := &outboxStorageAdapter{store: d.orderRepo}
	opts := outbox.Options{
		Name:         "Orders",
		Channel:      constants.OutboxChannelOrders,
		BatchSize:    d.batchSize,
		PollInterval: d.pollInterval,
		Metrics:      metrics.NewOutboxMetrics("orders-service"),
	}

	d.inner = outbox.NewDispatcher(d.pool, storage, d.processEvent, opts)
	return d.inner.Start(ctx)
}

func isPartNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, pgx.ErrNoRows) || domain.IsNotFoundError(err) {
		return true
	}
	var grpcStatusErr interface{ GRPCStatus() *status.Status }
	if errors.As(err, &grpcStatusErr) {
		return grpcStatusErr.GRPCStatus().Code() == codes.NotFound
	}
	return false
}

// processEvent диспетчеризирует обработку отдельного события
func (d *Dispatcher) processEvent(ctx context.Context, event outbox.Event) error {
	switch event.EventType {
	case constants.EventOrderCreated:
		return d.handleOrderCreated(ctx, event)
	case constants.EventOrderDeleted:
		return d.handleOrderDeleted(ctx, event)
	case constants.EventOrderCancelled:
		return d.handleOrderCancelled(ctx, event)
	case constants.EventOrderCompleted:
		return d.handleOrderCompleted(ctx, event)
	case constants.EventOrderItemAdded:
		return d.handleOrderItemAdded(ctx, event)
	case constants.EventOrderItemUpdated:
		return d.handleOrderItemUpdated(ctx, event)
	case constants.EventOrderItemDeleted:
		return d.handleOrderItemDeleted(ctx, event)
	case constants.EventUserAction:
		return d.handleUserAction(ctx, event)
	default:
		slog.WarnContext(ctx, "Orders Outbox: unknown event type, skipping",
			slog.Int64("event_id", event.ID),
			slog.String("event_type", event.EventType))
		return nil
	}
}

type orderStockTask struct {
	partID      int64
	quantity    int
	operationID string
}

func extractOrderStockTasks(order *domain.Order) []orderStockTask {
	if order == nil {
		return nil
	}
	if len(order.Items) > 0 {
		tasks := make([]orderStockTask, 0, len(order.Items))
		for _, it := range order.Items {
			if it.PartID <= 0 || it.Quantity <= 0 {
				continue
			}
			tasks = append(tasks, orderStockTask{partID: it.PartID, quantity: it.Quantity})
		}
		return tasks
	}
	if order.PartID > 0 {
		return []orderStockTask{{partID: order.PartID, quantity: 1}}
	}
	return nil
}

// handleOrderCreated выполняет гарантированное списание запчастей в parts-service при создании заказа
func (d *Dispatcher) handleOrderCreated(ctx context.Context, event outbox.Event) error {
	orderID := event.AggregateID
	order, err := d.orderRepo.FindWithItemsByID(ctx, orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || domain.IsNotFoundError(err) {
			slog.WarnContext(ctx, "Order not found during outbox creation processing",
				logger.Err(err),
				slog.Int64("order_id", orderID))
			return nil
		}
		return fmt.Errorf("failed to fetch order %d for outbox creation: %w", orderID, err)
	}

	return d.deductOrderItems(ctx, orderID, extractOrderStockTasks(order))
}

// handleOrderDeleted выполняет гарантированный возврат запчастей в parts-service при удалении заказа
// и отправляет событие отката выручки, если заказ был завершён.
func (d *Dispatcher) handleOrderDeleted(ctx context.Context, event outbox.Event) error {
	var payload struct {
		OrderID      int64 `json:"order_id"`
		WasCompleted bool  `json:"was_completed"`
		Items        []struct {
			PartID   int64 `json:"part_id"`
			Quantity int   `json:"quantity"`
		} `json:"items"`
	}

	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		slog.ErrorContext(ctx, "Corrupt order_deleted outbox payload",
			logger.Err(err),
			slog.Int64("event_id", event.ID))
		return nil
	}
	if payload.OrderID <= 0 {
		payload.OrderID = event.AggregateID
	}

	if d.partRepo != nil {
		for _, item := range payload.Items {
			if item.PartID <= 0 || item.Quantity <= 0 {
				continue
			}
			opID := fmt.Sprintf("delete-order-%d-part-%d", payload.OrderID, item.PartID)
			if err := d.partRepo.IncreaseQuantity(ctx, item.PartID, item.Quantity, opID); err != nil {
				if isPartNotFoundError(err) {
					slog.WarnContext(ctx, "Part already removed on order_deleted restore, skipping",
						slog.Int64("order_id", payload.OrderID),
						slog.Int64("part_id", item.PartID))
					continue
				}
				return fmt.Errorf("failed to restore part %d quantity for order %d: %w", item.PartID, payload.OrderID, err)
			}
		}
	}

	if payload.WasCompleted && d.redisClient != nil {
		err := d.redisClient.XAdd(ctx, &redis.XAddArgs{
			Stream: constants.StreamOrdersEvents,
			Values: map[string]interface{}{
				"type":          constants.EventOrderDeleted,
				"order_id":      fmt.Sprintf("%d", payload.OrderID),
				"was_completed": "true",
				"ts":            time.Now().Unix(),
			},
		}).Err()
		if err != nil {
			return fmt.Errorf("failed to publish order_deleted to Redis Streams: %w", err)
		}
	}
	return nil
}

// handleOrderCancelled возвращает остатки на склад при отмене заказа и при необходимости публикует отмену выручки.
func (d *Dispatcher) handleOrderCancelled(ctx context.Context, event outbox.Event) error {
	var payload struct {
		OrderID      int64 `json:"order_id"`
		WasCompleted bool  `json:"was_completed"`
		Items        []struct {
			PartID      int64  `json:"part_id"`
			Quantity    int    `json:"quantity"`
			OperationID string `json:"operation_id"`
		} `json:"items"`
	}

	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		slog.ErrorContext(ctx, "Corrupt order_cancelled outbox payload",
			logger.Err(err),
			slog.Int64("event_id", event.ID))
		return nil
	}
	if payload.OrderID <= 0 {
		payload.OrderID = event.AggregateID
	}

	if d.partRepo != nil {
		for _, item := range payload.Items {
			if item.PartID <= 0 || item.Quantity <= 0 {
				continue
			}
			opID := item.OperationID
			if opID == "" {
				opID = fmt.Sprintf("cancel-order-%d-part-%d", payload.OrderID, item.PartID)
			}
			if err := d.partRepo.IncreaseQuantity(ctx, item.PartID, item.Quantity, opID); err != nil {
				if isPartNotFoundError(err) {
					slog.WarnContext(ctx, "Part already removed on order_cancelled restore, skipping",
						slog.Int64("order_id", payload.OrderID),
						slog.Int64("part_id", item.PartID))
					continue
				}
				return fmt.Errorf("failed to restore part %d quantity on order %d cancel: %w", item.PartID, payload.OrderID, err)
			}
		}
	}

	if payload.WasCompleted && d.redisClient != nil {
		err := d.redisClient.XAdd(ctx, &redis.XAddArgs{
			Stream: constants.StreamOrdersEvents,
			Values: map[string]interface{}{
				"type":          constants.EventOrderCancelled,
				"order_id":      fmt.Sprintf("%d", payload.OrderID),
				"was_completed": "true",
				"ts":            time.Now().Unix(),
			},
		}).Err()
		if err != nil {
			return fmt.Errorf("failed to publish order_cancelled to Redis Streams: %w", err)
		}
	}
	return nil
}

func (d *Dispatcher) handleOrderItemAdded(ctx context.Context, event outbox.Event) error {
	if d.partRepo == nil {
		return nil
	}

	var payload struct {
		OrderID     int64  `json:"order_id"`
		PartID      int64  `json:"part_id"`
		Quantity    int    `json:"quantity"`
		OperationID string `json:"operation_id"`
	}
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		slog.ErrorContext(ctx, "Corrupt order_item_added outbox payload", logger.Err(err), slog.Int64("event_id", event.ID))
		return nil
	}
	if payload.PartID <= 0 || payload.Quantity <= 0 {
		return nil
	}
	opID := payload.OperationID
	if opID == "" {
		opID = fmt.Sprintf("order-%d-add-part-%d-event-%d", payload.OrderID, payload.PartID, event.ID)
	}
	if err := d.partRepo.DecreaseQuantity(ctx, payload.PartID, payload.Quantity, opID); err != nil {
		return fmt.Errorf("failed to decrease part %d quantity on order_item_added: %w", payload.PartID, err)
	}
	return nil
}

func (d *Dispatcher) handleOrderItemUpdated(ctx context.Context, event outbox.Event) error {
	if d.partRepo == nil {
		return nil
	}

	var payload struct {
		OrderID     int64  `json:"order_id"`
		PartID      int64  `json:"part_id"`
		Delta       int    `json:"delta"`
		OperationID string `json:"operation_id"`
	}
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		slog.ErrorContext(ctx, "Corrupt order_item_updated outbox payload", logger.Err(err), slog.Int64("event_id", event.ID))
		return nil
	}
	if payload.PartID <= 0 || payload.Delta == 0 {
		return nil
	}
	opID := payload.OperationID
	if opID == "" {
		opID = fmt.Sprintf("order-%d-upd-part-%d-event-%d", payload.OrderID, payload.PartID, event.ID)
	}
	if payload.Delta > 0 {
		if err := d.partRepo.DecreaseQuantity(ctx, payload.PartID, payload.Delta, opID); err != nil {
			return fmt.Errorf("failed to decrease part %d quantity on order_item_updated: %w", payload.PartID, err)
		}
		return nil
	}
	if err := d.partRepo.IncreaseQuantity(ctx, payload.PartID, -payload.Delta, opID); err != nil {
		if isPartNotFoundError(err) {
			slog.WarnContext(ctx, "Part already removed on order_item_updated restore, skipping",
				slog.Int64("order_id", payload.OrderID),
				slog.Int64("part_id", payload.PartID))
			return nil
		}
		return fmt.Errorf("failed to increase part %d quantity on order_item_updated: %w", payload.PartID, err)
	}
	return nil
}

func (d *Dispatcher) handleOrderItemDeleted(ctx context.Context, event outbox.Event) error {
	if d.partRepo == nil {
		return nil
	}

	var payload struct {
		OrderID     int64  `json:"order_id"`
		PartID      int64  `json:"part_id"`
		Quantity    int    `json:"quantity"`
		OperationID string `json:"operation_id"`
	}
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		slog.ErrorContext(ctx, "Corrupt order_item_deleted outbox payload", logger.Err(err), slog.Int64("event_id", event.ID))
		return nil
	}
	if payload.PartID <= 0 || payload.Quantity <= 0 {
		return nil
	}
	opID := payload.OperationID
	if opID == "" {
		opID = fmt.Sprintf("order-%d-del-part-%d-event-%d", payload.OrderID, payload.PartID, event.ID)
	}
	if err := d.partRepo.IncreaseQuantity(ctx, payload.PartID, payload.Quantity, opID); err != nil {
		if isPartNotFoundError(err) {
			slog.WarnContext(ctx, "Part already removed on order_item_deleted restore, skipping",
				slog.Int64("order_id", payload.OrderID),
				slog.Int64("part_id", payload.PartID))
			return nil
		}
		return fmt.Errorf("failed to restore part %d quantity on order_item_deleted: %w", payload.PartID, err)
	}
	return nil
}

// handleOrderCompleted гарантирует идемпотентное списание/удаление позиций заказа перед публикацией order_completed в Redis Stream.
func (d *Dispatcher) handleOrderCompleted(ctx context.Context, event outbox.Event) error {
	orderID := event.AggregateID

	var payload struct {
		OrderID int64    `json:"order_id"`
		Amount  *float64 `json:"amount"`
		Items   []struct {
			PartID      int64  `json:"part_id"`
			Quantity    int    `json:"quantity"`
			OperationID string `json:"operation_id"`
		} `json:"items"`
	}
	if len(event.Payload) > 0 {
		if err := json.Unmarshal(event.Payload, &payload); err != nil {
			slog.ErrorContext(ctx, "Failed to unmarshal order_completed outbox payload",
				logger.Err(err),
				slog.Int64("event_id", event.ID),
				slog.Int64("order_id", orderID))
		}
	}

	var tasks []orderStockTask
	for _, it := range payload.Items {
		if it.PartID <= 0 || it.Quantity <= 0 {
			continue
		}
		tasks = append(tasks, orderStockTask{
			partID:      it.PartID,
			quantity:    it.Quantity,
			operationID: it.OperationID,
		})
	}

	var order *domain.Order
	if len(tasks) == 0 || payload.Amount == nil {
		var err error
		order, err = d.orderRepo.FindWithItemsByID(ctx, orderID)
		if err != nil {
			if (errors.Is(err, pgx.ErrNoRows) || domain.IsNotFoundError(err)) && len(tasks) == 0 {
				slog.WarnContext(ctx, "Order not found during outbox completion processing",
					logger.Err(err),
					slog.Int64("order_id", orderID))
				return nil
			}
			if len(tasks) == 0 {
				return fmt.Errorf("failed to fetch order %d for outbox completion: %w", orderID, err)
			}
		}
		if len(tasks) == 0 && order != nil {
			tasks = extractOrderStockTasks(order)
		}
	}

	// 1. Гарантированная идемпотентная доставка списания/удаления в parts-service ДО публикации завершения
	if err := d.deductOrderItems(ctx, orderID, tasks); err != nil {
		return err
	}

	// 2. Публикация события order_completed в Redis Stream events:orders
	if err := d.publishOrderCompleted(ctx, orderID, order, event.Payload); err != nil {
		return err
	}

	// 3. Инвалидация кэша заказов
	if d.cache != nil {
		if err := d.cache.InvalidateOrders(ctx); err != nil {
			slog.WarnContext(ctx, "Orders Outbox: failed to invalidate orders cache", logger.Err(err))
		}
	}

	return nil
}

func (d *Dispatcher) deductOrderItems(ctx context.Context, orderID int64, tasks []orderStockTask) error {
	if d.partRepo == nil {
		return nil
	}

	for _, task := range tasks {
		if err := d.deductSingleItem(ctx, orderID, task); err != nil {
			return err
		}
	}
	return nil
}

func (d *Dispatcher) deductSingleItem(ctx context.Context, orderID int64, task orderStockTask) error {
	if task.partID <= 0 || task.quantity <= 0 {
		return nil
	}

	opID := task.operationID
	if opID == "" {
		opID = fmt.Sprintf("create-order-%d-part-%d", orderID, task.partID)
	}
	if err := d.partRepo.DecreaseQuantity(ctx, task.partID, task.quantity, opID); err != nil {
		return fmt.Errorf("failed to decrease part %d quantity: %w", task.partID, err)
	}
	return nil
}

func (d *Dispatcher) publishOrderCompleted(ctx context.Context, orderID int64, order *domain.Order, payload []byte) error {
	if d.redisClient == nil {
		return nil
	}

	totalAmount := resolveTotalAmount(order, payload)
	err := d.redisClient.XAdd(ctx, &redis.XAddArgs{
		Stream: constants.StreamOrdersEvents,
		Values: map[string]interface{}{
			"type":     constants.EventOrderCompleted,
			"order_id": fmt.Sprintf("%d", orderID),
			"amount":   fmt.Sprintf("%.2f", totalAmount),
			"ts":       time.Now().Unix(),
		},
	}).Err()
	if err != nil {
		return fmt.Errorf("failed to publish order_completed to Redis Streams: %w", err)
	}
	return nil
}

func resolveTotalAmount(order *domain.Order, payload []byte) float64 {
	var payloadMap map[string]interface{}
	if err := json.Unmarshal(payload, &payloadMap); err == nil {
		if amt, ok := payloadMap["amount"].(float64); ok {
			return amt
		}
	}
	if order == nil {
		return 0
	}

	var subtotal float64
	for _, item := range order.Items {
		subtotal += item.Price * float64(item.Quantity)
	}
	return math.Max(subtotal-order.Discount, 0)
}

// handleUserAction публикует аудит-действие в Redis Streams
func (d *Dispatcher) handleUserAction(ctx context.Context, event outbox.Event) error {
	if d.redisClient == nil {
		return nil
	}

	var values map[string]interface{}
	if err := json.Unmarshal(event.Payload, &values); err != nil {
		slog.ErrorContext(ctx, "Corrupt user_action outbox payload", logger.Err(err), slog.Int64("event_id", event.ID))
		return nil
	}
	values["type"] = constants.EventUserAction
	values["ts"] = time.Now().Unix()

	return d.redisClient.XAdd(ctx, &redis.XAddArgs{
		Stream: constants.StreamOrdersEvents,
		Values: values,
	}).Err()
}
