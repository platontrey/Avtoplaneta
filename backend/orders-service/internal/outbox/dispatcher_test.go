package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"orders-service/db/sqlc"
	"orders-service/internal/domain"
)

type MockOrderRepo struct {
	mock.Mock
}

func (m *MockOrderRepo) Create(ctx context.Context, order *domain.Order) error {
	return m.Called(ctx, order).Error(0)
}
func (m *MockOrderRepo) CreateItem(ctx context.Context, item *domain.OrderItem) error {
	return m.Called(ctx, item).Error(0)
}
func (m *MockOrderRepo) FindByID(ctx context.Context, id int64) (*domain.Order, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Order), args.Error(1)
}
func (m *MockOrderRepo) FindByIDForUpdate(ctx context.Context, id int64) (*domain.Order, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Order), args.Error(1)
}
func (m *MockOrderRepo) FindWithItemsByID(ctx context.Context, id int64) (*domain.Order, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Order), args.Error(1)
}
func (m *MockOrderRepo) FindAll(ctx context.Context) ([]domain.Order, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Order), args.Error(1)
}
func (m *MockOrderRepo) FindActive(ctx context.Context) ([]domain.Order, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Order), args.Error(1)
}
func (m *MockOrderRepo) FindCompleted(ctx context.Context) ([]domain.Order, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Order), args.Error(1)
}
func (m *MockOrderRepo) FindWithItems(ctx context.Context) ([]domain.Order, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Order), args.Error(1)
}
func (m *MockOrderRepo) FindOrderItem(ctx context.Context, orderID, partID int64) (*domain.OrderItem, error) {
	args := m.Called(ctx, orderID, partID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.OrderItem), args.Error(1)
}
func (m *MockOrderRepo) FindItemByIDForUpdate(ctx context.Context, orderID, itemID int64) (*domain.OrderItem, error) {
	args := m.Called(ctx, orderID, itemID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.OrderItem), args.Error(1)
}
func (m *MockOrderRepo) Update(ctx context.Context, id int64, updates map[string]interface{}) error {
	return m.Called(ctx, id, updates).Error(0)
}
func (m *MockOrderRepo) UpdateStatus(ctx context.Context, id int64, status string) error {
	return m.Called(ctx, id, status).Error(0)
}
func (m *MockOrderRepo) CompleteRecord(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}
func (m *MockOrderRepo) UpdateItem(ctx context.Context, item *domain.OrderItem) error {
	return m.Called(ctx, item).Error(0)
}
func (m *MockOrderRepo) DeleteItem(ctx context.Context, orderID, itemID int64) error {
	return m.Called(ctx, orderID, itemID).Error(0)
}
func (m *MockOrderRepo) Delete(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}
func (m *MockOrderRepo) DeleteItemsByOrderID(ctx context.Context, orderID int64) error {
	return m.Called(ctx, orderID).Error(0)
}
func (m *MockOrderRepo) MarkExpiredAsAutoDeleted(ctx context.Context, before time.Time) error {
	return m.Called(ctx, before).Error(0)
}
func (m *MockOrderRepo) GetMonthlySales(ctx context.Context) ([]domain.MonthlySales, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.MonthlySales), args.Error(1)
}
func (m *MockOrderRepo) CreateSalesHistory(ctx context.Context, history *domain.SalesHistory) error {
	return m.Called(ctx, history).Error(0)
}
func (m *MockOrderRepo) UpdateSellerName(ctx context.Context, sellerID int64, name string) error {
	return m.Called(ctx, sellerID, name).Error(0)
}
func (m *MockOrderRepo) GetPool() *pgxpool.Pool {
	return nil
}
func (m *MockOrderRepo) CreateCustomer(ctx context.Context, customer *domain.Customer) error {
	return m.Called(ctx, customer).Error(0)
}
func (m *MockOrderRepo) GetCustomerByID(ctx context.Context, id int64) (*domain.Customer, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Customer), args.Error(1)
}
func (m *MockOrderRepo) GetCustomerByPhone(ctx context.Context, phone string) (*domain.Customer, error) {
	args := m.Called(ctx, phone)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Customer), args.Error(1)
}
func (m *MockOrderRepo) ListCustomersWithStats(ctx context.Context, category, search string, limit, offset int32) ([]domain.CustomerWithStats, error) {
	args := m.Called(ctx, category, search, limit, offset)
	return args.Get(0).([]domain.CustomerWithStats), args.Error(1)
}
func (m *MockOrderRepo) UpdateCustomer(ctx context.Context, customer *domain.Customer) error {
	return m.Called(ctx, customer).Error(0)
}
func (m *MockOrderRepo) DeleteCustomer(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}
func (m *MockOrderRepo) GetOrdersByCustomerID(ctx context.Context, customerID int64) ([]domain.Order, error) {
	args := m.Called(ctx, customerID)
	return args.Get(0).([]domain.Order), args.Error(1)
}
func (m *MockOrderRepo) CreateOutboxEvent(ctx context.Context, aggregateType string, aggregateID int64, eventType string, payload []byte) error {
	return m.Called(ctx, aggregateType, aggregateID, eventType, payload).Error(0)
}
func (m *MockOrderRepo) FetchPendingOutboxEvents(ctx context.Context, limit int32) ([]sqlc.OutboxEvent, error) {
	args := m.Called(ctx, limit)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]sqlc.OutboxEvent), args.Error(1)
}
func (m *MockOrderRepo) MarkOutboxEventProcessed(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}
func (m *MockOrderRepo) MarkOutboxEventFailed(ctx context.Context, id int64, lastErr string) error {
	return m.Called(ctx, id, lastErr).Error(0)
}
func (m *MockOrderRepo) CleanupProcessedOutboxEvents(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

type MockPartRepoForOrders struct {
	mock.Mock
}

func (m *MockPartRepoForOrders) FindByID(ctx context.Context, id int64) (*domain.Part, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Part), args.Error(1)
}
func (m *MockPartRepoForOrders) UpdateQuantity(ctx context.Context, id int64, newQuantity int) error {
	return m.Called(ctx, id, newQuantity).Error(0)
}
func (m *MockPartRepoForOrders) DecreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	return m.Called(ctx, id, amount, operationID).Error(0)
}
func (m *MockPartRepoForOrders) IncreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	return m.Called(ctx, id, amount, operationID).Error(0)
}
func (m *MockPartRepoForOrders) EnsureOrderStockDeducted(ctx context.Context, orderID int64, items []domain.OrderStockItem) (int, error) {
	args := m.Called(ctx, orderID, items)
	return args.Int(0), args.Error(1)
}
func (m *MockPartRepoForOrders) DeletePart(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}

type MockCache struct {
	mock.Mock
}

func (m *MockCache) GetOrders(ctx context.Context) ([]domain.Order, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Order), args.Error(1)
}
func (m *MockCache) SetOrders(ctx context.Context, orders []domain.Order) error {
	return m.Called(ctx, orders).Error(0)
}
func (m *MockCache) InvalidateOrders(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

func TestDispatcher_ProcessOrderCreated_Success(t *testing.T) {
	mockOrderRepo := new(MockOrderRepo)
	mockPartRepo := new(MockPartRepoForOrders)
	mockCache := new(MockCache)

	dispatcher := NewDispatcher(nil, mockOrderRepo, mockPartRepo, nil, mockCache)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	testOrder := &domain.Order{
		ID:       55,
		Discount: 0,
		Items: []domain.OrderItem{
			{PartID: 201, Quantity: 1, Price: 1000},
		},
	}

	payload, _ := json.Marshal(map[string]interface{}{"order_id": 55})
	event := sqlc.OutboxEvent{
		ID:            1,
		AggregateType: "order",
		AggregateID:   55,
		EventType:     "order_created",
		Payload:       payload,
		Status:        "pending",
	}

	mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockOrderRepo.On("FindWithItemsByID", mock.Anything, int64(55)).Return(testOrder, nil)
	mockPartRepo.On("EnsureOrderStockDeducted", mock.Anything, int64(55), []domain.OrderStockItem{{PartID: 201, Quantity: 1}}).Return(0, nil)
	mockOrderRepo.On("MarkOutboxEventProcessed", mock.Anything, int64(1)).Return(nil)
	mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)

	mockOrderRepo.AssertExpectations(t)
	mockPartRepo.AssertExpectations(t)
}

func TestDispatcher_ProcessOrderDeleted_SuccessAndSkipsMissingPart(t *testing.T) {
	mockOrderRepo := new(MockOrderRepo)
	mockPartRepo := new(MockPartRepoForOrders)
	mockCache := new(MockCache)

	dispatcher := NewDispatcher(nil, mockOrderRepo, mockPartRepo, nil, mockCache)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	payload, _ := json.Marshal(map[string]interface{}{
		"order_id": 56,
		"items": []map[string]interface{}{
			{"part_id": 202, "quantity": 1},
			{"part_id": 203, "quantity": 1},
		},
	})
	event := sqlc.OutboxEvent{
		ID:            2,
		AggregateType: "order",
		AggregateID:   56,
		EventType:     "order_deleted",
		Payload:       payload,
		Status:        "pending",
	}

	mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockPartRepo.On("IncreaseQuantity", mock.Anything, int64(202), 1, "delete-order-56-part-202").Return(nil).Once()
	mockPartRepo.On("IncreaseQuantity", mock.Anything, int64(203), 1, "delete-order-56-part-203").Return(status.Error(codes.NotFound, "part missing")).Once()
	mockOrderRepo.On("MarkOutboxEventProcessed", mock.Anything, int64(2)).Return(nil)
	mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)

	mockOrderRepo.AssertExpectations(t)
	mockPartRepo.AssertExpectations(t)
}

func TestDispatcher_ProcessOrderCreated_PartsServiceFailure(t *testing.T) {
	mockOrderRepo := new(MockOrderRepo)
	mockPartRepo := new(MockPartRepoForOrders)

	dispatcher := NewDispatcher(nil, mockOrderRepo, mockPartRepo, nil, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	testOrder := &domain.Order{
		ID: 57,
		Items: []domain.OrderItem{
			{PartID: 203, Quantity: 2, Price: 1500},
		},
	}

	payload, _ := json.Marshal(map[string]interface{}{"order_id": 57})
	event := sqlc.OutboxEvent{
		ID:            3,
		AggregateType: "order",
		AggregateID:   57,
		EventType:     "order_created",
		Payload:       payload,
		Status:        "pending",
	}

	gRPCErr := errors.New("gRPC connection error to parts-service")

	mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockOrderRepo.On("FindWithItemsByID", mock.Anything, int64(57)).Return(testOrder, nil)
	mockPartRepo.On("EnsureOrderStockDeducted", mock.Anything, int64(57), []domain.OrderStockItem{{PartID: 203, Quantity: 2}}).Return(0, gRPCErr)
	mockOrderRepo.On("MarkOutboxEventFailed", mock.Anything, int64(3), mock.MatchedBy(func(errStr string) bool {
		return assert.Contains(t, errStr, "failed to reconcile order 57 stock via outbox")
	})).Return(nil)
	mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)

	mockOrderRepo.AssertExpectations(t)
	mockPartRepo.AssertExpectations(t)
}

func TestDispatcher_ProcessOrderCompleted_GuaranteedDelivery(t *testing.T) {
	t.Run("DeductsItemsFromPayloadAndProcesses", func(t *testing.T) {
		mockOrderRepo := new(MockOrderRepo)
		mockPartRepo := new(MockPartRepoForOrders)
		mockCache := new(MockCache)

		dispatcher := NewDispatcher(nil, mockOrderRepo, mockPartRepo, nil, mockCache)
		dispatcher.pollInterval = 10 * time.Millisecond

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		defer cancel()

		payload, _ := json.Marshal(map[string]interface{}{
			"order_id": 58,
			"amount":   1000.0,
			"items": []map[string]interface{}{
				{"part_id": 204, "quantity": 1, "operation_id": "create-order-58-part-204"},
			},
		})
		event := sqlc.OutboxEvent{
			ID:            4,
			AggregateType: "order",
			AggregateID:   58,
			EventType:     "order_completed",
			Payload:       payload,
			Status:        "pending",
		}

		mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{event}, nil).Once()
		mockPartRepo.On("EnsureOrderStockDeducted", mock.Anything, int64(58), []domain.OrderStockItem{{PartID: 204, Quantity: 1}}).Return(0, nil).Once()
		mockCache.On("InvalidateOrders", mock.Anything).Return(nil)
		mockOrderRepo.On("MarkOutboxEventProcessed", mock.Anything, int64(4)).Return(nil)
		mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{}, nil)

		err := dispatcher.Start(ctx)
		assert.NoError(t, err)

		mockOrderRepo.AssertExpectations(t)
		mockPartRepo.AssertExpectations(t)
		mockCache.AssertExpectations(t)
	})

	t.Run("RetriesIfDecreaseQuantityFails", func(t *testing.T) {
		mockOrderRepo := new(MockOrderRepo)
		mockPartRepo := new(MockPartRepoForOrders)

		dispatcher := NewDispatcher(nil, mockOrderRepo, mockPartRepo, nil, nil)
		dispatcher.pollInterval = 10 * time.Millisecond

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		defer cancel()

		payload, _ := json.Marshal(map[string]interface{}{
			"order_id": 59,
			"amount":   2000.0,
			"items": []map[string]interface{}{
				{"part_id": 205, "quantity": 2, "operation_id": "create-order-59-part-205"},
			},
		})
		event := sqlc.OutboxEvent{
			ID:            5,
			AggregateType: "order",
			AggregateID:   59,
			EventType:     "order_completed",
			Payload:       payload,
			Status:        "pending",
		}

		mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{event}, nil).Once()
		mockPartRepo.On("EnsureOrderStockDeducted", mock.Anything, int64(59), []domain.OrderStockItem{{PartID: 205, Quantity: 2}}).
			Return(0, status.Error(codes.Unavailable, "parts-service unreachable")).Once()
		mockOrderRepo.On("MarkOutboxEventFailed", mock.Anything, int64(5), mock.MatchedBy(func(errStr string) bool {
			return assert.Contains(t, errStr, "failed to reconcile order 59 stock via outbox")
		})).Return(nil).Once()
		mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{}, nil)

		err := dispatcher.Start(ctx)
		assert.NoError(t, err)

		mockOrderRepo.AssertNotCalled(t, "MarkOutboxEventProcessed", mock.Anything, int64(5))
		mockOrderRepo.AssertExpectations(t)
		mockPartRepo.AssertExpectations(t)
	})
}

func TestDispatcher_ProcessOrderCancelled_RestoresStock(t *testing.T) {
	mockOrderRepo := new(MockOrderRepo)
	mockPartRepo := new(MockPartRepoForOrders)

	dispatcher := NewDispatcher(nil, mockOrderRepo, mockPartRepo, nil, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	payload, _ := json.Marshal(map[string]interface{}{
		"order_id": 88,
		"items": []map[string]interface{}{
			{"part_id": 301, "quantity": 3, "operation_id": "cancel-order-88-part-301"},
		},
	})
	event := sqlc.OutboxEvent{
		ID:            6,
		AggregateType: "order",
		AggregateID:   88,
		EventType:     "order_cancelled",
		Payload:       payload,
		Status:        "pending",
	}

	mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockPartRepo.On("IncreaseQuantity", mock.Anything, int64(301), 3, "cancel-order-88-part-301").Return(nil).Once()
	mockOrderRepo.On("MarkOutboxEventProcessed", mock.Anything, int64(6)).Return(nil).Once()
	mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)

	mockOrderRepo.AssertExpectations(t)
	mockPartRepo.AssertExpectations(t)
}

func TestDispatcher_ProcessOrderCreated_TransientDBErrorTriggersRetry(t *testing.T) {
	mockOrderRepo := new(MockOrderRepo)
	mockPartRepo := new(MockPartRepoForOrders)

	dispatcher := NewDispatcher(nil, mockOrderRepo, mockPartRepo, nil, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	event := sqlc.OutboxEvent{
		ID:            10,
		AggregateType: "order",
		AggregateID:   99,
		EventType:     "order_created",
		Payload:       []byte(`{"order_id":99}`),
		Status:        "pending",
	}

	mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockOrderRepo.On("FindWithItemsByID", mock.Anything, int64(99)).Return((*domain.Order)(nil), errors.New("connection reset"))
	mockOrderRepo.On("MarkOutboxEventFailed", mock.Anything, int64(10), mock.MatchedBy(func(errStr string) bool {
		return assert.Contains(t, errStr, "failed to fetch order 99")
	})).Return(nil)
	mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)
	mockOrderRepo.AssertExpectations(t)
}

func TestDispatcher_NotFoundDoesNotRetryForever(t *testing.T) {
	mockOrderRepo := new(MockOrderRepo)
	dispatcher := NewDispatcher(nil, mockOrderRepo, nil, nil, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	event := sqlc.OutboxEvent{
		ID:            11,
		AggregateType: "order",
		AggregateID:   100,
		EventType:     "order_created",
		Status:        "pending",
	}

	mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockOrderRepo.On("FindWithItemsByID", mock.Anything, int64(100)).Return((*domain.Order)(nil), pgx.ErrNoRows)
	mockOrderRepo.On("MarkOutboxEventProcessed", mock.Anything, int64(11)).Return(nil)
	mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)
	mockOrderRepo.AssertExpectations(t)
}

func TestDispatcher_ProcessOrderItemEvents_Success(t *testing.T) {
	mockOrderRepo := new(MockOrderRepo)
	mockPartRepo := new(MockPartRepoForOrders)
	dispatcher := NewDispatcher(nil, mockOrderRepo, mockPartRepo, nil, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()

	addPayload, _ := json.Marshal(map[string]interface{}{"order_id": 10, "part_id": 50, "quantity": 2, "operation_id": "op-add-1"})
	updPayload, _ := json.Marshal(map[string]interface{}{"order_id": 10, "part_id": 50, "delta": -1, "operation_id": "op-upd-1"})
	delPayload, _ := json.Marshal(map[string]interface{}{"order_id": 10, "part_id": 51, "quantity": 3, "operation_id": "op-del-1"})

	events := []sqlc.OutboxEvent{
		{ID: 21, AggregateType: "order", AggregateID: 10, EventType: "order_item_added", Payload: addPayload, Status: "pending"},
		{ID: 22, AggregateType: "order", AggregateID: 10, EventType: "order_item_updated", Payload: updPayload, Status: "pending"},
		{ID: 23, AggregateType: "order", AggregateID: 10, EventType: "order_item_deleted", Payload: delPayload, Status: "pending"},
	}

	mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return(events, nil).Once()
	mockPartRepo.On("DecreaseQuantity", mock.Anything, int64(50), 2, "op-add-1").Return(nil).Once()
	mockOrderRepo.On("MarkOutboxEventProcessed", mock.Anything, int64(21)).Return(nil).Once()
	mockPartRepo.On("IncreaseQuantity", mock.Anything, int64(50), 1, "op-upd-1").Return(nil).Once()
	mockOrderRepo.On("MarkOutboxEventProcessed", mock.Anything, int64(22)).Return(nil).Once()
	mockPartRepo.On("IncreaseQuantity", mock.Anything, int64(51), 3, "op-del-1").Return(nil).Once()
	mockOrderRepo.On("MarkOutboxEventProcessed", mock.Anything, int64(23)).Return(nil).Once()
	mockOrderRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)
	mockOrderRepo.AssertExpectations(t)
	mockPartRepo.AssertExpectations(t)
}
