package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"orders-service/db/sqlc"
	"orders-service/internal/domain"
)

// MockOrderRepository мок для OrderRepository
type MockOrderRepository struct {
	mock.Mock
}

func (m *MockOrderRepository) Create(ctx context.Context, order *domain.Order) error {
	args := m.Called(ctx, order)
	if order.ID == 0 {
		order.ID = 100
	}
	return args.Error(0)
}

func (m *MockOrderRepository) CreateItem(ctx context.Context, item *domain.OrderItem) error {
	args := m.Called(ctx, item)
	if item.ID == 0 {
		item.ID = 200
	}
	return args.Error(0)
}

func (m *MockOrderRepository) FindByID(ctx context.Context, id int64) (*domain.Order, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Order), args.Error(1)
}

func (m *MockOrderRepository) FindByIDForUpdate(ctx context.Context, id int64) (*domain.Order, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Order), args.Error(1)
}

func (m *MockOrderRepository) FindWithItemsByID(ctx context.Context, id int64) (*domain.Order, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Order), args.Error(1)
}

func (m *MockOrderRepository) FindAll(ctx context.Context) ([]domain.Order, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Order), args.Error(1)
}

func (m *MockOrderRepository) FindActive(ctx context.Context) ([]domain.Order, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Order), args.Error(1)
}

func (m *MockOrderRepository) FindCompleted(ctx context.Context) ([]domain.Order, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Order), args.Error(1)
}

func (m *MockOrderRepository) FindWithItems(ctx context.Context) ([]domain.Order, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Order), args.Error(1)
}

func (m *MockOrderRepository) FindOrderItem(ctx context.Context, orderID, partID int64) (*domain.OrderItem, error) {
	args := m.Called(ctx, orderID, partID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.OrderItem), args.Error(1)
}

func (m *MockOrderRepository) FindItemByIDForUpdate(ctx context.Context, orderID, itemID int64) (*domain.OrderItem, error) {
	args := m.Called(ctx, orderID, itemID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.OrderItem), args.Error(1)
}

func (m *MockOrderRepository) Update(ctx context.Context, id int64, updates map[string]interface{}) error {
	args := m.Called(ctx, id, updates)
	return args.Error(0)
}

func (m *MockOrderRepository) UpdateStatus(ctx context.Context, id int64, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *MockOrderRepository) CompleteRecord(ctx context.Context, id int64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockOrderRepository) UpdateItem(ctx context.Context, item *domain.OrderItem) error {
	args := m.Called(ctx, item)
	return args.Error(0)
}

func (m *MockOrderRepository) DeleteItem(ctx context.Context, orderID, itemID int64) error {
	args := m.Called(ctx, orderID, itemID)
	return args.Error(0)
}

func (m *MockOrderRepository) Delete(ctx context.Context, id int64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockOrderRepository) DeleteItemsByOrderID(ctx context.Context, orderID int64) error {
	args := m.Called(ctx, orderID)
	return args.Error(0)
}

func (m *MockOrderRepository) MarkExpiredAsAutoDeleted(ctx context.Context, before time.Time) error {
	args := m.Called(ctx, before)
	return args.Error(0)
}

func (m *MockOrderRepository) GetMonthlySales(ctx context.Context) ([]domain.MonthlySales, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.MonthlySales), args.Error(1)
}

func (m *MockOrderRepository) CreateSalesHistory(ctx context.Context, history *domain.SalesHistory) error {
	args := m.Called(ctx, history)
	return args.Error(0)
}

func (m *MockOrderRepository) UpdateSellerName(ctx context.Context, sellerID int64, name string) error {
	args := m.Called(ctx, sellerID, name)
	return args.Error(0)
}

func (m *MockOrderRepository) GetPool() *pgxpool.Pool {
	return nil
}

// Customer repository mocks
func (m *MockOrderRepository) ListCustomersWithStats(ctx context.Context, category, search string, limit, offset int32) ([]domain.CustomerWithStats, error) {
	args := m.Called(ctx, category, search, limit, offset)
	return args.Get(0).([]domain.CustomerWithStats), args.Error(1)
}

func (m *MockOrderRepository) GetCustomerByID(ctx context.Context, id int64) (*domain.Customer, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Customer), args.Error(1)
}

func (m *MockOrderRepository) GetCustomerByPhone(ctx context.Context, phone string) (*domain.Customer, error) {
	args := m.Called(ctx, phone)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Customer), args.Error(1)
}

func (m *MockOrderRepository) CreateCustomer(ctx context.Context, customer *domain.Customer) error {
	args := m.Called(ctx, customer)
	if customer.ID == 0 {
		customer.ID = 10
	}
	return args.Error(0)
}

func (m *MockOrderRepository) UpdateCustomer(ctx context.Context, customer *domain.Customer) error {
	args := m.Called(ctx, customer)
	return args.Error(0)
}

func (m *MockOrderRepository) DeleteCustomer(ctx context.Context, id int64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockOrderRepository) GetOrdersByCustomerID(ctx context.Context, customerID int64) ([]domain.Order, error) {
	args := m.Called(ctx, customerID)
	return args.Get(0).([]domain.Order), args.Error(1)
}

func (m *MockOrderRepository) CreateOutboxEvent(ctx context.Context, aggregateType string, aggregateID int64, eventType string, payload []byte) error {
	args := m.Called(ctx, aggregateType, aggregateID, eventType, payload)
	return args.Error(0)
}

func (m *MockOrderRepository) FetchPendingOutboxEvents(ctx context.Context, limit int32) ([]sqlc.OutboxEvent, error) {
	args := m.Called(ctx, limit)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]sqlc.OutboxEvent), args.Error(1)
}

func (m *MockOrderRepository) MarkOutboxEventProcessed(ctx context.Context, id int64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockOrderRepository) MarkOutboxEventFailed(ctx context.Context, id int64, lastErr string) error {
	args := m.Called(ctx, id, lastErr)
	return args.Error(0)
}

func (m *MockOrderRepository) CleanupProcessedOutboxEvents(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

// MockPartRepositoryForOrders мок для PartRepositoryForOrders
type MockPartRepositoryForOrders struct {
	mock.Mock
}

func (m *MockPartRepositoryForOrders) FindByID(ctx context.Context, id int64) (*domain.Part, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Part), args.Error(1)
}

func (m *MockPartRepositoryForOrders) UpdateQuantity(ctx context.Context, id int64, newQuantity int) error {
	args := m.Called(ctx, id, newQuantity)
	return args.Error(0)
}

func (m *MockPartRepositoryForOrders) DecreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	args := m.Called(ctx, id, amount, operationID)
	return args.Error(0)
}

func (m *MockPartRepositoryForOrders) IncreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	args := m.Called(ctx, id, amount, operationID)
	return args.Error(0)
}

func (m *MockPartRepositoryForOrders) EnsureOrderStockDeducted(ctx context.Context, orderID int64, items []domain.OrderStockItem) (int, error) {
	args := m.Called(ctx, orderID, items)
	return args.Int(0), args.Error(1)
}

func (m *MockPartRepositoryForOrders) DeletePart(ctx context.Context, id int64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

// MockCacheService мок для CacheService
type MockCacheService struct {
	mock.Mock
}

func (m *MockCacheService) GetOrders(ctx context.Context) ([]domain.Order, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.Order), args.Error(1)
}

func (m *MockCacheService) SetOrders(ctx context.Context, orders []domain.Order) error {
	args := m.Called(ctx, orders)
	return args.Error(0)
}

func (m *MockCacheService) InvalidateOrders(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

// MockEventPublisher мок для EventPublisher
type MockEventPublisher struct {
	mock.Mock
}

func (m *MockEventPublisher) PublishOrderCompleted(ctx context.Context, orderID int64, amount float64) error {
	args := m.Called(ctx, orderID, amount)
	return args.Error(0)
}

func (m *MockEventPublisher) PublishUserAction(ctx context.Context, userID, action string, details map[string]interface{}) error {
	args := m.Called(ctx, userID, action, details)
	return args.Error(0)
}

// Тест создания заказа на деталь с привязкой клиента
func TestCreateOrder_SingleItem(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(MockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	part := &domain.Part{
		ID:       50,
		Name:     "Генератор Bosch",
		Price:    15000,
		Quantity: 3,
		Location: "Склад 1",
	}

	mockPartRepo.On("FindByID", ctx, int64(50)).Return(part, nil)
	mockOrderRepo.On("GetCustomerByPhone", ctx, "+79991234567").Return((*domain.Customer)(nil), nil)
	mockOrderRepo.On("CreateCustomer", ctx, mock.AnythingOfType("*domain.Customer")).Return(nil)
	mockOrderRepo.On("Create", ctx, mock.AnythingOfType("*domain.Order")).Return(nil)
	mockOrderRepo.On("CreateItem", ctx, mock.AnythingOfType("*domain.OrderItem")).Return(nil)
	mockOrderRepo.On("FindWithItemsByID", mock.Anything, int64(100)).Return(&domain.Order{
		ID:          100,
		TotalAmount: 15000,
		Status:      "Ожидает предоплаты",
		PartID:      50,
		Seller:      "Менеджер Иван",
		Items: []domain.OrderItem{
			{PartID: 50, Quantity: 1, Price: 15000},
		},
	}, nil)
	mockCache.On("InvalidateOrders", ctx).Return(nil)
	mockOrderRepo.On("CreateOutboxEvent", mock.Anything, "order", int64(100), "order_created", mock.Anything).Return(nil)
	mockPartRepo.On("DecreaseQuantity", ctx, int64(50), 1, "create-order-100-part-50").Return(nil)

	req := domain.CreateOrderInput{
		PartID:      50,
		BuyerNumber: "+79991234567",
		Source:      "drom",
		Items: []domain.CreateOrderItemInput{
			{PartID: 50, Quantity: 1},
		},
	}

	created, err := svc.CreateOrder(ctx, req, 1, "Менеджер Иван")
	require.NoError(t, err)
	assert.NotNil(t, created)
	assert.Equal(t, 15000.0, created.TotalAmount)
	assert.Equal(t, "Ожидает предоплаты", created.Status)
	assert.Equal(t, int64(50), created.PartID)
	assert.Equal(t, "Менеджер Иван", created.Seller)

	mockOrderRepo.AssertExpectations(t)
	mockPartRepo.AssertExpectations(t)
	mockCache.AssertExpectations(t)
}

// Тест компенсации при отказе резервирования второй позиции (строгий синхронный резерв)
func TestCreateOrder_SyncReserveFailure_CompensatesAndRollsBack(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(MockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	part1 := &domain.Part{ID: 10, Name: "Фара левая", Price: 5000, Quantity: 2}
	part2 := &domain.Part{ID: 20, Name: "Бампер", Price: 8000, Quantity: 1}

	mockPartRepo.On("FindByID", ctx, int64(10)).Return(part1, nil).Once()
	mockPartRepo.On("FindByID", ctx, int64(20)).Return(part2, nil).Once()
	mockOrderRepo.On("Create", ctx, mock.AnythingOfType("*domain.Order")).Return(nil).Once()
	mockOrderRepo.On("CreateItem", ctx, mock.AnythingOfType("*domain.OrderItem")).Return(nil).Times(2)
	mockOrderRepo.On("CreateOutboxEvent", ctx, "order", int64(100), "order_created", mock.Anything).Return(nil).Once()
	mockOrderRepo.On("FindWithItemsByID", ctx, int64(100)).Return(&domain.Order{
		ID: 100,
		Items: []domain.OrderItem{
			{PartID: 10, Quantity: 1, Price: 5000},
			{PartID: 20, Quantity: 1, Price: 8000},
		},
	}, nil).Once()

	// Первая позиция списывается успешно, вторая даёт FailedPrecondition (конфликт остатков)
	mockPartRepo.On("DecreaseQuantity", ctx, int64(10), 1, "create-order-100-part-10").Return(nil).Once()
	mockPartRepo.On("DecreaseQuantity", ctx, int64(20), 1, "create-order-100-part-20").
		Return(status.Error(codes.FailedPrecondition, "insufficient stock")).Once()
	// Компенсация первой позиции + откат заказа
	mockPartRepo.On("IncreaseQuantity", ctx, int64(10), 1, "compensate-create-order-100-part-10").Return(nil).Once()
	mockOrderRepo.On("DeleteItemsByOrderID", ctx, int64(100)).Return(nil).Once()
	mockOrderRepo.On("Delete", ctx, int64(100)).Return(nil).Once()

	req := domain.CreateOrderInput{
		BuyerNumber: "Самовывоз",
		Items: []domain.CreateOrderItemInput{
			{PartID: 10, Quantity: 1},
			{PartID: 20, Quantity: 1},
		},
	}

	created, err := svc.CreateOrder(ctx, req, 1, "Менеджер")
	require.Error(t, err)
	assert.Nil(t, created)
	assert.True(t, domain.IsConflictError(err))

	mockOrderRepo.AssertExpectations(t)
	mockPartRepo.AssertExpectations(t)
}

// Тест валидации: заказ без деталей запрещен
func TestCreateOrder_EmptyItems(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(MockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	req := domain.CreateOrderInput{
		BuyerNumber: "+79991234567",
		Items:       []domain.CreateOrderItemInput{},
	}

	_, err := svc.CreateOrder(ctx, req, 1, "Менеджер")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "at least one part must be selected")
}

// Тест удаления заказа с возвратом запчастей на склад
func TestDeleteOrder_RestoresPartQuantity(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(MockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	orderID := int64(42)
	order := &domain.Order{
		ID: orderID,
		Items: []domain.OrderItem{
			{PartID: 10, Quantity: 2},
			{PartID: 20, Quantity: 1},
		},
	}

	mockOrderRepo.On("FindWithItemsByID", ctx, orderID).Return(order, nil)
	mockOrderRepo.On("DeleteItemsByOrderID", mock.Anything, orderID).Return(nil)
	mockOrderRepo.On("Delete", mock.Anything, orderID).Return(nil)
	mockOrderRepo.On("CreateOutboxEvent", mock.Anything, "order", orderID, "order_deleted", mock.Anything).Return(nil)

	mockPartRepo.On("IncreaseQuantity", ctx, int64(10), 2, "delete-order-42-part-10").Return(nil)
	mockPartRepo.On("IncreaseQuantity", ctx, int64(20), 1, "delete-order-42-part-20").Return(nil)
	mockCache.On("InvalidateOrders", ctx).Return(nil)

	err := svc.DeleteOrder(ctx, orderID)
	require.NoError(t, err)

	mockOrderRepo.AssertExpectations(t)
	mockPartRepo.AssertExpectations(t)
	mockCache.AssertExpectations(t)
}

// Тест смены статуса заказа и отмены с возвратом остатков
func TestUpdateOrderStatus(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(MockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	t.Run("ValidStatus", func(t *testing.T) {
		mockOrderRepo.On("FindWithItemsByID", ctx, int64(200)).Return(&domain.Order{
			ID:     200,
			Status: "processing",
		}, nil).Once()
		mockOrderRepo.On("Update", ctx, int64(200), mock.MatchedBy(func(u map[string]interface{}) bool {
			return u["status"] == "ready"
		})).Return(nil).Once()
		mockCache.On("InvalidateOrders", ctx).Return(nil).Once()

		err := svc.UpdateOrderStatus(ctx, 200, "Готов к выдаче")
		require.NoError(t, err)
	})

	t.Run("InvalidStatus", func(t *testing.T) {
		err := svc.UpdateOrderStatus(ctx, 200, "НеизвестныйСтатус")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid status")
	})

	t.Run("CancelStatusRestoresStockAndWritesOutbox", func(t *testing.T) {
		order := &domain.Order{
			ID:     201,
			Status: "processing",
			Items:  []domain.OrderItem{{PartID: 55, Quantity: 2}},
		}
		mockOrderRepo.On("FindWithItemsByID", ctx, int64(201)).Return(order, nil).Once()
		mockOrderRepo.On("Update", ctx, int64(201), mock.MatchedBy(func(u map[string]interface{}) bool {
			return u["status"] == "cancelled"
		})).Return(nil).Once()
		mockOrderRepo.On("CreateOutboxEvent", ctx, "order", int64(201), "order_cancelled", mock.Anything).Return(nil).Once()
		mockPartRepo.On("IncreaseQuantity", ctx, int64(55), 2, "cancel-order-201-part-55").Return(nil).Once()
		mockCache.On("InvalidateOrders", ctx).Return(nil).Once()

		err := svc.UpdateOrderStatus(ctx, 201, "cancelled")
		require.NoError(t, err)
	})
}

// Тест CRUD операций с клиентами CRM
func TestCustomerOperations(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(MockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	t.Run("CreateCustomer", func(t *testing.T) {
		mockOrderRepo.On("GetCustomerByPhone", ctx, "+79998887766").Return((*domain.Customer)(nil), nil)
		mockOrderRepo.On("CreateCustomer", ctx, mock.MatchedBy(func(c *domain.Customer) bool {
			return c.Name == "ООО Автомир" && c.Phone == "+79998887766" && c.Category == "b2b"
		})).Return(nil)

		req := domain.CreateCustomerInput{
			Name:            "ООО Автомир",
			Phone:           "+79998887766",
			Category:        "b2b",
			DiscountPercent: 10,
		}

		c, err := svc.CreateCustomer(ctx, req)
		require.NoError(t, err)
		assert.Equal(t, "ООО Автомир", c.Name)
	})

	t.Run("GetCustomerDetails", func(t *testing.T) {
		customer := &domain.Customer{ID: 10, Name: "ООО Автомир", Phone: "+79998887766"}
		orders := []domain.Order{
			{
				ID:          1,
				OrderNumber: "ORD-001",
				TotalAmount: 10000,
				Status:      "green",
				Items: []domain.OrderItem{
					{PartID: 1, Quantity: 1, Price: 10000},
				},
			},
		}

		mockOrderRepo.On("GetCustomerByID", ctx, int64(10)).Return(customer, nil)
		mockOrderRepo.On("GetOrdersByCustomerID", ctx, int64(10)).Return(orders, nil)

		details, err := svc.GetCustomer(ctx, 10)
		require.NoError(t, err)
		assert.Equal(t, "ООО Автомир", details.Name)
		assert.Equal(t, int64(1), details.TotalOrders)
		assert.Equal(t, 10000.0, details.TotalSpent)
		assert.Len(t, details.Orders, 1)
	})

	t.Run("DeleteCustomer", func(t *testing.T) {
		customer := &domain.Customer{ID: 15, Name: "Клиент на удаление"}
		mockOrderRepo.On("GetCustomerByID", ctx, int64(15)).Return(customer, nil)
		mockOrderRepo.On("DeleteCustomer", ctx, int64(15)).Return(nil)

		err := svc.DeleteCustomer(ctx, 15)
		require.NoError(t, err)
	})

	t.Run("CreateCustomer_DuplicatePhoneConflict", func(t *testing.T) {
		existing := &domain.Customer{ID: 20, Name: "Существующий", Phone: "+79991112233"}
		mockOrderRepo.On("GetCustomerByPhone", ctx, "+79991112233").Return(existing, nil)

		req := domain.CreateCustomerInput{
			Name:  "Новый клон",
			Phone: "+79991112233",
		}

		_, err := svc.CreateCustomer(ctx, req)
		require.Error(t, err)
		assert.True(t, domain.IsConflictError(err))
	})
}

func TestParseBuyerInfo(t *testing.T) {
	tests := []struct {
		input     string
		wantPhone string
		wantName  string
	}{
		{
			input:     "+79528094032",
			wantPhone: "+79528094032",
			wantName:  "+79528094032",
		},
		{
			input:     "89528094032",
			wantPhone: "+79528094032",
			wantName:  "+79528094032",
		},
		{
			input:     "Получатель Кадиров Мадамин Анвархонович 9635102022",
			wantPhone: "+79635102022",
			wantName:  "Кадиров Мадамин Анвархонович",
		},
		{
			input:     "Иванов 89139956718",
			wantPhone: "+79139956718",
			wantName:  "Иванов",
		},
		{
			input:     "1",
			wantPhone: "",
			wantName:  "",
		},
		{
			input:     "Самовывоз",
			wantPhone: "",
			wantName:  "",
		},
		{
			input:     "Продажа на месте",
			wantPhone: "",
			wantName:  "",
		},
	}

	for _, tt := range tests {
		phone, name := parseBuyerInfo(tt.input)
		assert.Equal(t, tt.wantPhone, phone, "phone mismatch for %s", tt.input)
		assert.Equal(t, tt.wantName, name, "name mismatch for %s", tt.input)
	}
}

func TestCreateOrder_Deduplication(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(MockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	part := &domain.Part{
		ID:       50,
		Name:     "Деталь",
		Price:    5000,
		Quantity: 5,
	}

	existingCustomer := &domain.Customer{
		ID:    77,
		Name:  "Кадиров Мадамин Анвархонович",
		Phone: "+79635102022",
	}

	mockPartRepo.On("FindByID", ctx, int64(50)).Return(part, nil)
	mockOrderRepo.On("GetCustomerByPhone", ctx, "+79635102022").Return(existingCustomer, nil)
	mockOrderRepo.On("Create", ctx, mock.MatchedBy(func(o *domain.Order) bool {
		return o.CustomerID == 77
	})).Return(nil)
	mockOrderRepo.On("CreateItem", ctx, mock.AnythingOfType("*domain.OrderItem")).Return(nil)
	mockOrderRepo.On("FindWithItemsByID", mock.Anything, int64(100)).Return(&domain.Order{
		ID:         100,
		CustomerID: 77,
		Items:      []domain.OrderItem{{PartID: 50, Quantity: 1, Price: 5000}},
	}, nil)
	mockCache.On("InvalidateOrders", ctx).Return(nil)
	mockOrderRepo.On("CreateOutboxEvent", mock.Anything, "order", int64(100), "order_created", mock.Anything).Return(nil)
	mockPartRepo.On("DecreaseQuantity", ctx, int64(50), 1, "create-order-100-part-50").Return(nil)

	req := domain.CreateOrderInput{
		PartID:      50,
		BuyerNumber: "Получатель Кадиров Мадамин Анвархонович 9635102022",
		Items:       []domain.CreateOrderItemInput{{PartID: 50, Quantity: 1}},
	}

	order, err := svc.CreateOrder(ctx, req, 1, "Менеджер")
	require.NoError(t, err)
	assert.Equal(t, int64(77), order.CustomerID)
	mockOrderRepo.AssertNotCalled(t, "CreateCustomer", mock.Anything, mock.Anything)
}

// Тест валидации: деталь с количеством 0 или меньше не может быть оформлена в заказ
func TestCreateOrder_ZeroOrNegativeQuantity(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(MockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	t.Run("QuantityZero", func(t *testing.T) {
		partZero := &domain.Part{
			ID:       101,
			Name:     "Бампер с дефектом",
			Price:    5000,
			Quantity: 0,
		}
		mockPartRepo.On("FindByID", ctx, int64(101)).Return(partZero, nil).Once()

		req := domain.CreateOrderInput{
			BuyerNumber: "+79990001122",
			Items: []domain.CreateOrderItemInput{
				{PartID: 101, Quantity: 1},
			},
		}

		_, err := svc.CreateOrder(ctx, req, 1, "Менеджер")
		require.Error(t, err)
		assert.True(t, domain.IsValidationError(err))
		assert.Contains(t, err.Error(), "не может быть оформлена в заказ: количество на складе 0")
	})

	t.Run("QuantityNegative", func(t *testing.T) {
		partNegative := &domain.Part{
			ID:       102,
			Name:     "Проданная фара",
			Price:    8000,
			Quantity: -1,
		}
		mockPartRepo.On("FindByID", ctx, int64(102)).Return(partNegative, nil).Once()

		req := domain.CreateOrderInput{
			BuyerNumber: "+79990001122",
			Items: []domain.CreateOrderItemInput{
				{PartID: 102, Quantity: 1},
			},
		}

		_, err := svc.CreateOrder(ctx, req, 1, "Менеджер")
		require.Error(t, err)
		assert.True(t, domain.IsValidationError(err))
		assert.Contains(t, err.Error(), "не может быть оформлена в заказ: количество на складе -1")
	})
}

// Тест валидации: добавление детали с количеством 0 или меньше в существующий заказ
func TestAddOrderItem_ZeroOrNegativeQuantity(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(MockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	t.Run("AddQuantityZero", func(t *testing.T) {
		partZero := &domain.Part{
			ID:       201,
			Name:     "Зеркало бракованное",
			Price:    3000,
			Quantity: 0,
		}
		mockOrderRepo.On("FindByID", ctx, int64(1)).Return(&domain.Order{ID: 1, Status: "processing"}, nil).Once()
		mockPartRepo.On("FindByID", ctx, int64(201)).Return(partZero, nil).Once()

		err := svc.AddOrderItem(ctx, 1, domain.AddOrderItemInput{
			PartID:   201,
			Quantity: 1,
		})
		require.Error(t, err)
		assert.True(t, domain.IsValidationError(err))
		assert.Contains(t, err.Error(), "не может быть добавлена в заказ: количество на складе 0")
	})

	t.Run("AddQuantityNegative", func(t *testing.T) {
		partNeg := &domain.Part{
			ID:       202,
			Name:     "Дверь списанная",
			Price:    12000,
			Quantity: -1,
		}
		mockOrderRepo.On("FindByID", ctx, int64(1)).Return(&domain.Order{ID: 1, Status: "processing"}, nil).Once()
		mockPartRepo.On("FindByID", ctx, int64(202)).Return(partNeg, nil).Once()

		err := svc.AddOrderItem(ctx, 1, domain.AddOrderItemInput{
			PartID:   202,
			Quantity: 1,
		})
		require.Error(t, err)
		assert.True(t, domain.IsValidationError(err))
		assert.Contains(t, err.Error(), "не может быть добавлена в заказ: количество на складе -1")
	})
}

func TestCompleteOrder_SyncControlAndWritesOutboxWithItems(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(MockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	order := &domain.Order{
		ID:       77,
		Status:   "processing",
		Discount: 500,
		Items: []domain.OrderItem{
			{ID: 1, PartID: 10, Quantity: 2, Price: 2000},
		},
	}

	mockOrderRepo.On("FindWithItemsByID", ctx, int64(77)).Return(order, nil).Once()
	mockPartRepo.On("EnsureOrderStockDeducted", ctx, int64(77), []domain.OrderStockItem{{PartID: 10, Quantity: 2}}).Return(0, nil).Once()
	mockOrderRepo.On("CompleteRecord", ctx, int64(77)).Return(nil).Once()
	mockOrderRepo.On("CreateSalesHistory", ctx, mock.AnythingOfType("*domain.SalesHistory")).Return(nil).Once()
	mockOrderRepo.On("CreateOutboxEvent", ctx, "order", int64(77), "order_completed", mock.MatchedBy(func(raw []byte) bool {
		var p map[string]interface{}
		if err := json.Unmarshal(raw, &p); err != nil {
			return false
		}
		items, ok := p["items"].([]interface{})
		return ok && len(items) == 1
	})).Return(nil).Once()
	mockCache.On("InvalidateOrders", ctx).Return(nil).Once()

	err := svc.CompleteOrder(ctx, 77)
	require.NoError(t, err)
	mockPublisher.AssertNotCalled(t, "PublishOrderCompleted", mock.Anything, mock.Anything, mock.Anything)
	mockOrderRepo.AssertExpectations(t)
	mockPartRepo.AssertExpectations(t)
	mockCache.AssertExpectations(t)
}

func TestCompleteOrder_PartsUnavailableDoesNotCommit(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(MockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	order := &domain.Order{
		ID:     78,
		Status: "processing",
		Items: []domain.OrderItem{
			{ID: 1, PartID: 15, Quantity: 1, Price: 2000},
		},
	}

	mockOrderRepo.On("FindWithItemsByID", ctx, int64(78)).Return(order, nil).Once()
	mockPartRepo.On("EnsureOrderStockDeducted", ctx, int64(78), []domain.OrderStockItem{{PartID: 15, Quantity: 1}}).
		Return(0, status.Error(codes.Unavailable, "parts-service down")).Once()

	err := svc.CompleteOrder(ctx, 78)
	require.Error(t, err)
	assert.True(t, domain.IsUnavailableError(err))
	mockOrderRepo.AssertNotCalled(t, "CompleteRecord", mock.Anything, mock.Anything)
	mockOrderRepo.AssertNotCalled(t, "CreateOutboxEvent", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestUpdateOrderItem_InsufficientStock(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(MockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	order := &domain.Order{
		ID:     15,
		Status: "processing",
		Items: []domain.OrderItem{
			{ID: 101, OrderID: 15, PartID: 55, Quantity: 1, Price: 1000},
		},
	}
	newQty := 5

	mockOrderRepo.On("FindWithItemsByID", ctx, int64(15)).Return(order, nil).Once()
	mockPartRepo.On("FindByID", ctx, int64(55)).Return(&domain.Part{
		ID:       55,
		Name:     "Рычаг",
		Quantity: 2,
	}, nil).Once()

	err := svc.UpdateOrderItem(ctx, 15, 101, domain.UpdateOrderItemInput{Quantity: &newQty})
	require.Error(t, err)
	assert.True(t, domain.IsValidationError(err))
	assert.Contains(t, err.Error(), "недостаточно деталей")
	mockOrderRepo.AssertNotCalled(t, "UpdateItem", mock.Anything, mock.Anything)
}

func TestAddOrderItem_SyncReserveAndTXCompensation(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(MockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	mockOrderRepo.On("FindByID", ctx, int64(30)).Return(&domain.Order{ID: 30, Status: "processing"}, nil).Twice()
	mockPartRepo.On("FindByID", ctx, int64(70)).Return(&domain.Part{ID: 70, Name: "Стойка", Quantity: 3, Price: 2500}, nil).Once()
	mockPartRepo.On("DecreaseQuantity", ctx, int64(70), 2, mock.AnythingOfType("string")).Return(nil).Once()
	mockOrderRepo.On("FindOrderItem", ctx, int64(30), int64(70)).Return((*domain.OrderItem)(nil), errors.New("not found")).Once()
	mockOrderRepo.On("CreateItem", ctx, mock.AnythingOfType("*domain.OrderItem")).Return(errors.New("db write error")).Once()
	mockPartRepo.On("IncreaseQuantity", ctx, int64(70), 2, mock.MatchedBy(func(op string) bool {
		return len(op) > len("compensate-")
	})).Return(nil).Once()

	err := svc.AddOrderItem(ctx, 30, domain.AddOrderItemInput{PartID: 70, Quantity: 2})
	require.Error(t, err)
	mockPartRepo.AssertExpectations(t)
	mockOrderRepo.AssertExpectations(t)
}

type versionedMockCacheService struct {
	MockCacheService
}

func (m *versionedMockCacheService) GetOrdersVersion(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

func (m *versionedMockCacheService) SetOrdersIfVersion(ctx context.Context, orders []domain.Order, expectedVersion int64) error {
	args := m.Called(ctx, orders, expectedVersion)
	return args.Error(0)
}

func TestAddOrderItem_ThenCompleteOrderReconcilesStockWithoutConflict(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(MockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	// 1. Добавляем запчасть к уже существующему заказу (напр., предоплаченному)
	mockOrderRepo.On("FindByID", ctx, int64(44)).Return(&domain.Order{ID: 44, Status: "processing", PaymentStatus: "prepaid"}, nil).Twice()
	mockPartRepo.On("FindByID", ctx, int64(88)).Return(&domain.Part{ID: 88, Name: "Фара", Quantity: 1, Price: 5000}, nil).Once()
	mockPartRepo.On("DecreaseQuantity", ctx, int64(88), 1, mock.MatchedBy(func(op string) bool {
		return len(op) > len("order-44-add-part-88-")
	})).Return(nil).Once()
	mockOrderRepo.On("FindOrderItem", ctx, int64(44), int64(88)).Return((*domain.OrderItem)(nil), errors.New("not found")).Once()
	mockOrderRepo.On("CreateItem", ctx, mock.AnythingOfType("*domain.OrderItem")).Return(nil).Once()
	mockOrderRepo.On("CreateOutboxEvent", ctx, "order", int64(44), "order_item_added", mock.Anything).Return(nil).Once()
	mockCache.On("InvalidateOrders", ctx).Return(nil).Twice()

	err := svc.AddOrderItem(ctx, 44, domain.AddOrderItemInput{PartID: 88, Quantity: 1})
	require.NoError(t, err)

	// 2. Завершение заказа должно вызвать EnsureOrderStockDeducted (учитывающее order-44-add-part-...),
	// а не жёсткий DecreaseQuantity("create-order-44-part-88").
	completedOrder := &domain.Order{
		ID:            44,
		Status:        "processing",
		PaymentStatus: "prepaid",
		Items:         []domain.OrderItem{{ID: 1, OrderID: 44, PartID: 88, Quantity: 1, Price: 5000}},
	}
	mockOrderRepo.On("FindWithItemsByID", ctx, int64(44)).Return(completedOrder, nil).Once()
	mockPartRepo.On("EnsureOrderStockDeducted", ctx, int64(44), []domain.OrderStockItem{{PartID: 88, Quantity: 1}}).Return(0, nil).Once()
	mockOrderRepo.On("CompleteRecord", ctx, int64(44)).Return(nil).Once()
	mockOrderRepo.On("CreateSalesHistory", ctx, mock.AnythingOfType("*domain.SalesHistory")).Return(nil).Once()
	mockOrderRepo.On("CreateOutboxEvent", ctx, "order", int64(44), "order_completed", mock.Anything).Return(nil).Once()

	err = svc.CompleteOrder(ctx, 44)
	require.NoError(t, err)
	mockOrderRepo.AssertExpectations(t)
	mockPartRepo.AssertExpectations(t)
	mockCache.AssertExpectations(t)
}

func TestUpdateOrderDetails_EmptyStatusWithShippedCompletesOrder(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(MockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	activeOrder := &domain.Order{
		ID:              51,
		Status:          "processing",
		WarehouseStatus: "packed",
		PaymentStatus:   "prepaid",
		Items:           []domain.OrderItem{{ID: 1, OrderID: 51, PartID: 91, Quantity: 1, Price: 3200}},
	}
	finishedOrder := &domain.Order{
		ID:              51,
		Status:          "completed",
		WarehouseStatus: "shipped",
		PaymentStatus:   "paid",
		AutoDeleted:     true,
		Items:           []domain.OrderItem{{ID: 1, OrderID: 51, PartID: 91, Quantity: 1, Price: 3200}},
	}

	emptyStatus := ""
	shipped := "shipped"

	mockOrderRepo.On("FindWithItemsByID", ctx, int64(51)).Return(activeOrder, nil).Twice()
	mockPartRepo.On("EnsureOrderStockDeducted", ctx, int64(51), []domain.OrderStockItem{{PartID: 91, Quantity: 1}}).Return(0, nil).Once()
	mockOrderRepo.On("CompleteRecord", ctx, int64(51)).Return(nil).Once()
	mockOrderRepo.On("CreateSalesHistory", ctx, mock.AnythingOfType("*domain.SalesHistory")).Return(nil).Once()
	mockOrderRepo.On("CreateOutboxEvent", ctx, "order", int64(51), "order_completed", mock.Anything).Return(nil).Once()
	mockCache.On("InvalidateOrders", ctx).Return(nil).Once()
	mockOrderRepo.On("FindWithItemsByID", ctx, int64(51)).Return(finishedOrder, nil).Once()

	res, err := svc.UpdateOrderDetails(ctx, 51, domain.UpdateOrderDetailsInput{
		Status:          &emptyStatus,
		WarehouseStatus: &shipped,
	})
	require.NoError(t, err)
	assert.Equal(t, domain.OrderStatusCompleted, res.Status)
	assert.True(t, res.AutoDeleted)
	mockOrderRepo.AssertExpectations(t)
	mockPartRepo.AssertExpectations(t)
	mockCache.AssertExpectations(t)
}

func TestGetOrders_UsesVersionedCacheToPreventStaleOverwrite(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockPartRepo := new(MockPartRepositoryForOrders)
	mockCache := new(versionedMockCacheService)
	mockPublisher := new(MockEventPublisher)

	svc := NewOrdersService(mockOrderRepo, mockPartRepo, mockCache, mockPublisher)
	ctx := context.Background()

	orders := []domain.Order{{ID: 1, Status: "new"}}
	mockCache.On("GetOrders", ctx).Return(([]domain.Order)(nil), nil).Once()
	mockCache.On("GetOrdersVersion", ctx).Return(int64(7), nil).Once()
	mockOrderRepo.On("FindActive", ctx).Return(orders, nil).Once()
	mockCache.On("SetOrdersIfVersion", ctx, orders, int64(7)).Return(nil).Once()

	got, err := svc.GetOrders(ctx)
	require.NoError(t, err)
	require.Len(t, got, 1)
	mockCache.AssertNotCalled(t, "SetOrders", mock.Anything, mock.Anything)
	mockCache.AssertExpectations(t)
	mockOrderRepo.AssertExpectations(t)
}
