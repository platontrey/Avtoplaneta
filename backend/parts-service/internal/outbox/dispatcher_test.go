package outbox

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	partsv1 "avtoplaneta/gen/parts/v1"
	"avtoplaneta/pkg/constants"
	"parts-service/db/sqlc"
	"parts-service/internal/domain"
	"parts-service/internal/search"
)

// MockRepository реализует repository.PartRepository для тестов
type MockRepository struct {
	mock.Mock
}

func (m *MockRepository) Create(ctx context.Context, part *domain.Part) error {
	return m.Called(ctx, part).Error(0)
}
func (m *MockRepository) CreateBatch(ctx context.Context, parts []domain.Part) ([]domain.Part, error) {
	args := m.Called(ctx, parts)
	return args.Get(0).([]domain.Part), args.Error(1)
}
func (m *MockRepository) FindByID(ctx context.Context, id int64) (*domain.Part, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Part), args.Error(1)
}
func (m *MockRepository) FindAll(ctx context.Context) ([]domain.Part, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Part), args.Error(1)
}
func (m *MockRepository) FindVisibleForReindex(ctx context.Context) ([]domain.Part, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Part), args.Error(1)
}
func (m *MockRepository) Update(ctx context.Context, id int64, updates map[string]interface{}) error {
	return m.Called(ctx, id, updates).Error(0)
}
func (m *MockRepository) Delete(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}
func (m *MockRepository) DecreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	return m.Called(ctx, id, amount, operationID).Error(0)
}
func (m *MockRepository) IncreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	return m.Called(ctx, id, amount, operationID).Error(0)
}
func (m *MockRepository) EnsureOrderStockDeducted(ctx context.Context, orderID int64, items []domain.OrderStockItem) (int, error) {
	args := m.Called(ctx, orderID, items)
	return args.Int(0), args.Error(1)
}
func (m *MockRepository) FindWithFilters(ctx context.Context, filters map[string]interface{}, cursorID int64, limit int) ([]domain.Part, error) {
	args := m.Called(ctx, filters, cursorID, limit)
	return args.Get(0).([]domain.Part), args.Error(1)
}
func (m *MockRepository) MarkForDeletion(ctx context.Context, id int64, deleteAt time.Time) error {
	return m.Called(ctx, id, deleteAt).Error(0)
}
func (m *MockRepository) DeleteExpiredParts(ctx context.Context, before time.Time) error {
	return m.Called(ctx, before).Error(0)
}
func (m *MockRepository) DeleteExpiredPartsWithPhotos(ctx context.Context, before time.Time) ([]domain.StringArray, error) {
	args := m.Called(ctx, before)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.StringArray), args.Error(1)
}
func (m *MockRepository) GetStatistics(ctx context.Context) (domain.InventoryStatistics, error) {
	args := m.Called(ctx)
	return args.Get(0).(domain.InventoryStatistics), args.Error(1)
}
func (m *MockRepository) InventoryVersion(ctx context.Context) (string, error) {
	args := m.Called(ctx)
	return args.String(0), args.Error(1)
}
func (m *MockRepository) GetEarningsVersion(ctx context.Context) (string, error) {
	return "0", nil
}
func (m *MockRepository) RenameSeller(ctx context.Context, sellerID int64, name string) ([]domain.Part, error) {
	args := m.Called(ctx, sellerID, name)
	return args.Get(0).([]domain.Part), args.Error(1)
}
func (m *MockRepository) BulkDelete(ctx context.Context, ids []int64) error {
	return m.Called(ctx, ids).Error(0)
}
func (m *MockRepository) BulkUpdate(ctx context.Context, updates []map[string]interface{}) (int, error) {
	args := m.Called(ctx, updates)
	return args.Int(0), args.Error(1)
}
func (m *MockRepository) BulkUpdateWithProto(ctx context.Context, req *partsv1.BulkUpdatePartsRequest, filterMap map[string]interface{}) ([]domain.Part, error) {
	args := m.Called(ctx, req, filterMap)
	return args.Get(0).([]domain.Part), args.Error(1)
}
func (m *MockRepository) DeleteZeroQuantityPartsBySupplier(ctx context.Context, supplierCode string) (int64, error) {
	args := m.Called(ctx, supplierCode)
	return args.Get(0).(int64), args.Error(1)
}
func (m *MockRepository) GetSupplierCodes(ctx context.Context) ([]string, error) {
	args := m.Called(ctx)
	return args.Get(0).([]string), args.Error(1)
}
func (m *MockRepository) GetNextSupplierCode(ctx context.Context) (string, error) {
	args := m.Called(ctx)
	return args.String(0), args.Error(1)
}
func (m *MockRepository) PeekNextSupplierCode(ctx context.Context) (string, error) {
	args := m.Called(ctx)
	return args.String(0), args.Error(1)
}
func (m *MockRepository) GetTotalEarnings(ctx context.Context) (float64, error) {
	args := m.Called(ctx)
	return args.Get(0).(float64), args.Error(1)
}
func (m *MockRepository) UpdateTotalEarnings(ctx context.Context, amount float64) error {
	return m.Called(ctx, amount).Error(0)
}
func (m *MockRepository) UpdateTotalEarningsForOrder(ctx context.Context, orderID int64, delta float64) (float64, bool, error) {
	return 0, true, nil
}
func (m *MockRepository) ReverseOrderEarnings(ctx context.Context, orderID int64) (float64, bool, error) {
	return 0, false, nil
}
func (m *MockRepository) UpdatePartPhotos(ctx context.Context, id int64, photos domain.StringArray) error {
	return m.Called(ctx, id, photos).Error(0)
}
func (m *MockRepository) GetPartsForXML(ctx context.Context) ([]domain.Part, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Part), args.Error(1)
}
func (m *MockRepository) GetLastCreatedPart(ctx context.Context) (*domain.Part, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Part), args.Error(1)
}

func (m *MockRepository) GetShelves(ctx context.Context) ([]domain.Shelf, error) {
	return nil, nil
}
func (m *MockRepository) CreateShelf(ctx context.Context, name string) (*domain.Shelf, error) {
	return &domain.Shelf{Name: name}, nil
}
func (m *MockRepository) DeleteShelf(ctx context.Context, id int64) error {
	return nil
}

func (m *MockRepository) CountWithFilters(ctx context.Context, filters map[string]interface{}) (int64, error) {
	args := m.Called(ctx, filters)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockRepository) FetchPendingOutboxEvents(ctx context.Context, limit int32) ([]sqlc.OutboxEvent, error) {
	args := m.Called(ctx, limit)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]sqlc.OutboxEvent), args.Error(1)
}

func (m *MockRepository) MarkOutboxEventProcessed(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockRepository) MarkOutboxEventsProcessed(ctx context.Context, ids []int64) error {
	return m.Called(ctx, ids).Error(0)
}

func (m *MockRepository) MarkOutboxEventFailed(ctx context.Context, id int64, lastErr string) error {
	return m.Called(ctx, id, lastErr).Error(0)
}

func (m *MockRepository) CleanupProcessedOutboxEvents(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

// MockESClient реализует search.ElasticsearchClient для тестов
type MockESClient struct {
	mock.Mock
}

func (m *MockESClient) IndexPart(ctx context.Context, part *domain.Part) error {
	return m.Called(ctx, part).Error(0)
}

func (m *MockESClient) BulkIndexParts(ctx context.Context, parts []domain.Part) error {
	return m.Called(ctx, parts).Error(0)
}

func (m *MockESClient) DeletePartFromIndex(ctx context.Context, partID int64) error {
	return m.Called(ctx, partID).Error(0)
}

func (m *MockESClient) SearchParts(ctx context.Context, query map[string]interface{}, searchAfter []any, size int) ([]search.SearchHit, int64, error) {
	args := m.Called(ctx, query, searchAfter, size)
	return args.Get(0).([]search.SearchHit), args.Get(1).(int64), args.Error(2)
}

type MockBulkESClient struct {
	MockESClient
}

func (m *MockBulkESClient) BulkDeletePartsFromIndex(ctx context.Context, ids []int64) error {
	return m.Called(ctx, ids).Error(0)
}

func TestDispatcher_ProcessEvent_PartCreated_Success(t *testing.T) {
	mockRepo := new(MockRepository)
	mockES := new(MockESClient)

	dispatcher := NewDispatcher(nil, mockRepo, mockES, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	testPart := &domain.Part{
		PartCore: domain.PartCore{
			ID:       101,
			Name:     "Тестовая фара",
			Quantity: 1,
			Photos:   domain.StringArray{"/uploads/101/photo.jpg"},
		},
	}

	event := sqlc.OutboxEvent{
		ID:            1,
		AggregateType: "part",
		AggregateID:   101,
		EventType:     constants.EventPartCreated,
		Status:        "pending",
	}

	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockRepo.On("FindByID", mock.Anything, int64(101)).Return(testPart, nil)
	mockES.On("IndexPart", mock.Anything, testPart).Return(nil)
	mockRepo.On("MarkOutboxEventProcessed", mock.Anything, int64(1)).Return(nil)

	// Следующий вызов вернет пустой список, чтобы цикл не зациклился
	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)

	mockRepo.AssertExpectations(t)
	mockES.AssertExpectations(t)
}

func TestDispatcher_ProcessEvent_PartDeleted(t *testing.T) {
	mockRepo := new(MockRepository)
	mockES := new(MockESClient)

	dispatcher := NewDispatcher(nil, mockRepo, mockES, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	event := sqlc.OutboxEvent{
		ID:            2,
		AggregateType: "part",
		AggregateID:   102,
		EventType:     constants.EventPartDeleted,
		Status:        "pending",
	}

	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockES.On("DeletePartFromIndex", mock.Anything, int64(102)).Return(nil)
	mockRepo.On("MarkOutboxEventProcessed", mock.Anything, int64(2)).Return(nil)
	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)

	mockRepo.AssertExpectations(t)
	mockES.AssertExpectations(t)
}

func TestDispatcher_ProcessEvent_PartDeleted_ESFailure_MarksFailed(t *testing.T) {
	mockRepo := new(MockRepository)
	mockES := new(MockESClient)

	dispatcher := NewDispatcher(nil, mockRepo, mockES, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	event := sqlc.OutboxEvent{
		ID:            20,
		AggregateType: "part",
		AggregateID:   202,
		EventType:     constants.EventPartDeleted,
		Status:        "pending",
	}

	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockES.On("DeletePartFromIndex", mock.Anything, int64(202)).Return(errors.New("es down"))
	mockRepo.On("MarkOutboxEventFailed", mock.Anything, int64(20), mock.MatchedBy(func(errStr string) bool {
		return assert.Contains(t, errStr, "failed to delete part 202 from Elasticsearch")
	})).Return(nil)
	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)

	mockRepo.AssertExpectations(t)
	mockES.AssertExpectations(t)
}

func TestDispatcher_ProcessEvent_SoldPart_DeletesFromES(t *testing.T) {
	mockRepo := new(MockRepository)
	mockES := new(MockESClient)

	dispatcher := NewDispatcher(nil, mockRepo, mockES, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	soldPart := &domain.Part{
		PartCore: domain.PartCore{
			ID:       303,
			Name:     "Проданный бампер",
			Quantity: constants.PartQuantitySold,
		},
	}

	event := sqlc.OutboxEvent{
		ID:            30,
		AggregateType: "part",
		AggregateID:   303,
		EventType:     constants.EventPartUpdated,
		Status:        "pending",
	}

	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockRepo.On("FindByID", mock.Anything, int64(303)).Return(soldPart, nil)
	mockES.On("DeletePartFromIndex", mock.Anything, int64(303)).Return(nil)
	mockRepo.On("MarkOutboxEventProcessed", mock.Anything, int64(30)).Return(nil)
	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)

	mockRepo.AssertExpectations(t)
	mockES.AssertExpectations(t)
}

func TestDispatcher_ProcessEvent_MarkedForDeletionPart_DeletesFromES(t *testing.T) {
	mockRepo := new(MockRepository)
	mockES := new(MockESClient)

	dispatcher := NewDispatcher(nil, mockRepo, mockES, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	deleteAt := time.Now().Add(14 * 24 * time.Hour)
	markedPart := &domain.Part{
		PartCore: domain.PartCore{
			ID:         304,
			Name:       "Отмеченный бампер",
			Quantity:   2,
			ToDeleteAt: &deleteAt,
		},
	}

	event := sqlc.OutboxEvent{
		ID:            31,
		AggregateType: "part",
		AggregateID:   304,
		EventType:     constants.EventPartUpdated,
		Status:        "pending",
	}

	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockRepo.On("FindByID", mock.Anything, int64(304)).Return(markedPart, nil)
	mockES.On("DeletePartFromIndex", mock.Anything, int64(304)).Return(nil)
	mockRepo.On("MarkOutboxEventProcessed", mock.Anything, int64(31)).Return(nil)
	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)

	mockRepo.AssertExpectations(t)
	mockES.AssertExpectations(t)
}

func TestDispatcher_ProcessEvent_ESFailure_MarksFailed(t *testing.T) {
	mockRepo := new(MockRepository)
	mockES := new(MockESClient)

	dispatcher := NewDispatcher(nil, mockRepo, mockES, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	testPart := &domain.Part{
		PartCore: domain.PartCore{
			ID:       103,
			Name:     "Капот",
			Quantity: 1,
		},
	}

	event := sqlc.OutboxEvent{
		ID:            3,
		AggregateType: "part",
		AggregateID:   103,
		EventType:     constants.EventPartUpdated,
		Status:        "pending",
	}

	esErr := errors.New("connection timeout to elasticsearch")

	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockRepo.On("FindByID", mock.Anything, int64(103)).Return(testPart, nil)
	mockES.On("IndexPart", mock.Anything, testPart).Return(esErr)
	mockRepo.On("MarkOutboxEventFailed", mock.Anything, int64(3), mock.MatchedBy(func(errStr string) bool {
		return assert.Contains(t, errStr, "failed to index part 103 in Elasticsearch")
	})).Return(nil)
	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)

	mockRepo.AssertExpectations(t)
	mockES.AssertExpectations(t)
}

func TestDispatcher_ProcessEvent_PartNotFoundInDB(t *testing.T) {
	mockRepo := new(MockRepository)
	mockES := new(MockESClient)

	dispatcher := NewDispatcher(nil, mockRepo, mockES, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	event := sqlc.OutboxEvent{
		ID:            4,
		AggregateType: "part",
		AggregateID:   104,
		EventType:     constants.EventPartPhotosUpdated,
		Status:        "pending",
	}

	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockRepo.On("FindByID", mock.Anything, int64(104)).Return(nil, pgx.ErrNoRows)
	mockES.On("DeletePartFromIndex", mock.Anything, int64(104)).Return(nil)
	mockRepo.On("MarkOutboxEventProcessed", mock.Anything, int64(4)).Return(nil)
	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)

	mockRepo.AssertExpectations(t)
	mockES.AssertExpectations(t)
}

func TestDispatcher_ProcessEvent_PartNotFoundInDB_ESFailure_MarksFailed(t *testing.T) {
	mockRepo := new(MockRepository)
	mockES := new(MockESClient)

	dispatcher := NewDispatcher(nil, mockRepo, mockES, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	event := sqlc.OutboxEvent{
		ID:            40,
		AggregateType: "part",
		AggregateID:   140,
		EventType:     constants.EventPartUpdated,
		Status:        "pending",
	}

	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockRepo.On("FindByID", mock.Anything, int64(140)).Return(nil, pgx.ErrNoRows)
	mockES.On("DeletePartFromIndex", mock.Anything, int64(140)).Return(errors.New("es timeout"))
	mockRepo.On("MarkOutboxEventFailed", mock.Anything, int64(40), mock.MatchedBy(func(errStr string) bool {
		return assert.Contains(t, errStr, "failed to delete part 140 from Elasticsearch")
	})).Return(nil)
	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)

	mockRepo.AssertExpectations(t)
	mockES.AssertExpectations(t)
}

func TestDispatcher_ProcessEvent_UnknownEventType(t *testing.T) {
	mockRepo := new(MockRepository)
	mockES := new(MockESClient)

	dispatcher := NewDispatcher(nil, mockRepo, mockES, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	event := sqlc.OutboxEvent{
		ID:            5,
		AggregateType: "part",
		AggregateID:   105,
		EventType:     "unknown_future_event",
		Status:        "pending",
	}

	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockRepo.On("MarkOutboxEventProcessed", mock.Anything, int64(5)).Return(nil)
	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)

	mockRepo.AssertExpectations(t)
}

func TestDispatcher_ProcessBatch_MixedUpsertAndDelete_Success(t *testing.T) {
	mockRepo := new(MockRepository)
	mockES := new(MockBulkESClient)

	dispatcher := NewDispatcher(nil, mockRepo, mockES, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	visiblePart := domain.Part{
		PartCore: domain.PartCore{ID: 101, Name: "Фара", Quantity: 1},
	}
	soldPart := domain.Part{
		PartCore: domain.PartCore{ID: 102, Name: "Капот", Quantity: constants.PartQuantitySold},
	}

	events := []sqlc.OutboxEvent{
		{ID: 1, AggregateType: "part", AggregateID: 101, EventType: constants.EventPartUpdated, Status: "pending"},
		{ID: 2, AggregateType: "part", AggregateID: 101, EventType: constants.EventPartPhotosUpdated, Status: "pending"},
		{ID: 3, AggregateType: "part", AggregateID: 102, EventType: constants.EventPartUpdated, Status: "pending"},
		{ID: 4, AggregateType: "part", AggregateID: 103, EventType: constants.EventPartDeleted, Status: "pending"},
	}

	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return(events, nil).Once()
	mockRepo.On("FindWithFilters", mock.Anything, map[string]interface{}{"ids_in": []int64{101, 102}}, int64(0), 2).
		Return([]domain.Part{visiblePart, soldPart}, nil).Once()
	mockES.On("BulkIndexParts", mock.Anything, []domain.Part{visiblePart}).Return(nil).Once()
	mockES.On("BulkDeletePartsFromIndex", mock.Anything, []int64{102, 103}).Return(nil).Once()
	mockRepo.On("MarkOutboxEventsProcessed", mock.Anything, []int64{1, 2, 3, 4}).Return(nil).Once()
	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockES.AssertExpectations(t)
}

func TestDispatcher_ProcessBatch_BulkIndexFailure_KeepsDeleteSuccess(t *testing.T) {
	mockRepo := new(MockRepository)
	mockES := new(MockBulkESClient)

	dispatcher := NewDispatcher(nil, mockRepo, mockES, nil)
	dispatcher.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	visiblePart := domain.Part{
		PartCore: domain.PartCore{ID: 201, Name: "Крыло", Quantity: 2},
	}

	events := []sqlc.OutboxEvent{
		{ID: 11, AggregateType: "part", AggregateID: 201, EventType: constants.EventPartCreated, Status: "pending"},
		{ID: 12, AggregateType: "part", AggregateID: 202, EventType: constants.EventPartDeleted, Status: "pending"},
	}

	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return(events, nil).Once()
	mockRepo.On("FindWithFilters", mock.Anything, map[string]interface{}{"ids_in": []int64{201}}, int64(0), 1).
		Return([]domain.Part{visiblePart}, nil).Once()
	mockES.On("BulkIndexParts", mock.Anything, []domain.Part{visiblePart}).Return(errors.New("es timeout")).Once()
	mockES.On("BulkDeletePartsFromIndex", mock.Anything, []int64{202}).Return(nil).Once()
	mockRepo.On("MarkOutboxEventFailed", mock.Anything, int64(11), mock.MatchedBy(func(errStr string) bool {
		return assert.Contains(t, errStr, "failed to bulk index parts in Elasticsearch")
	})).Return(nil).Once()
	mockRepo.On("MarkOutboxEventsProcessed", mock.Anything, []int64{12}).Return(nil).Once()
	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(200)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockES.AssertExpectations(t)
}
