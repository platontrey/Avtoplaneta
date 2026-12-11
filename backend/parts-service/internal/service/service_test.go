package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	partsv1 "avtoplaneta/gen/parts/v1"
	"parts-service/db/sqlc"
	"parts-service/internal/catalog"
	"parts-service/internal/config"
	"parts-service/internal/domain"
	"parts-service/internal/search"
)

// MockPartRepository - мок для PartRepository
type MockPartRepository struct {
	mock.Mock
}

func (m *MockPartRepository) Create(ctx context.Context, part *domain.Part) error {
	args := m.Called(ctx, part)
	return args.Error(0)
}

func (m *MockPartRepository) FindByID(ctx context.Context, id int64) (*domain.Part, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Part), args.Error(1)
}

func (m *MockPartRepository) FindVisibleForReindex(ctx context.Context) ([]domain.Part, error) {
	return m.FindAll(ctx)
}

func (m *MockPartRepository) FindAll(ctx context.Context) ([]domain.Part, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Part), args.Error(1)
}

func (m *MockPartRepository) FindWithFilters(ctx context.Context, filters map[string]interface{}, cursorID int64, limit int) ([]domain.Part, error) {
	args := m.Called(ctx, filters, cursorID, limit)
	return args.Get(0).([]domain.Part), args.Error(1)
}

func (m *MockPartRepository) CountWithFilters(ctx context.Context, filters map[string]interface{}) (int64, error) {
	for _, call := range m.ExpectedCalls {
		if call.Method == "CountWithFilters" {
			args := m.Called(ctx, filters)
			return args.Get(0).(int64), args.Error(1)
		}
	}
	return 0, nil
}

func (m *MockPartRepository) Update(ctx context.Context, id int64, updates map[string]interface{}) error {
	args := m.Called(ctx, id, updates)
	return args.Error(0)
}

func (m *MockPartRepository) Delete(ctx context.Context, id int64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockPartRepository) CreateBatch(ctx context.Context, parts []domain.Part) ([]domain.Part, error) {
	args := m.Called(ctx, parts)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.Part), args.Error(1)
}

func (m *MockPartRepository) DecreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	args := m.Called(ctx, id, amount, operationID)
	return args.Error(0)
}

func (m *MockPartRepository) IncreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	args := m.Called(ctx, id, amount, operationID)
	return args.Error(0)
}

func (m *MockPartRepository) EnsureOrderStockDeducted(ctx context.Context, orderID int64, items []domain.OrderStockItem) (int, error) {
	args := m.Called(ctx, orderID, items)
	return args.Int(0), args.Error(1)
}

func (m *MockPartRepository) MarkForDeletion(ctx context.Context, id int64, deleteAt time.Time) error {
	args := m.Called(ctx, id, deleteAt)
	return args.Error(0)
}

func (m *MockPartRepository) DeleteExpiredPartsWithPhotos(ctx context.Context, before time.Time) ([]domain.StringArray, error) {
	return nil, m.DeleteExpiredParts(ctx, before)
}

func (m *MockPartRepository) GetEarningsVersion(context.Context) (string, error) {
	return "0", nil
}

func (m *MockPartRepository) UpdateTotalEarningsForOrder(context.Context, int64, float64) (float64, bool, error) {
	return 0, true, nil
}

func (m *MockPartRepository) ReverseOrderEarnings(context.Context, int64) (float64, bool, error) {
	return 0, false, nil
}

func (m *MockPartRepository) DeleteExpiredParts(ctx context.Context, before time.Time) error {
	args := m.Called(ctx, before)
	return args.Error(0)
}

func (m *MockPartRepository) GetTotalEarnings(ctx context.Context) (float64, error) {
	args := m.Called(ctx)
	return args.Get(0).(float64), args.Error(1)
}

func (m *MockPartRepository) UpdateTotalEarnings(ctx context.Context, amount float64) error {
	args := m.Called(ctx, amount)
	return args.Error(0)
}

func (m *MockPartRepository) BulkDelete(ctx context.Context, ids []int64) error {
	args := m.Called(ctx, ids)
	return args.Error(0)
}

func (m *MockPartRepository) BulkUpdate(ctx context.Context, updates []map[string]interface{}) (int, error) {
	args := m.Called(ctx, updates)
	return args.Int(0), args.Error(1)
}

func (m *MockPartRepository) BulkUpdateWithProto(ctx context.Context, req *partsv1.BulkUpdatePartsRequest, filterMap map[string]interface{}) ([]domain.Part, error) {
	args := m.Called(ctx, req, filterMap)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.Part), args.Error(1)
}

func (m *MockPartRepository) DeleteZeroQuantityPartsBySupplier(ctx context.Context, supplierCode string) (int64, error) {
	args := m.Called(ctx, supplierCode)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockPartRepository) GetStatistics(ctx context.Context) (domain.InventoryStatistics, error) {
	args := m.Called(ctx)
	return args.Get(0).(domain.InventoryStatistics), args.Error(1)
}

func (m *MockPartRepository) InventoryVersion(context.Context) (string, error) {
	return "", nil
}

func (m *MockPartRepository) RenameSeller(ctx context.Context, sellerID int64, name string) ([]domain.Part, error) {
	args := m.Called(ctx, sellerID, name)
	return args.Get(0).([]domain.Part), args.Error(1)
}

func (m *MockPartRepository) GetSupplierCodes(ctx context.Context) ([]string, error) {
	args := m.Called(ctx)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockPartRepository) GetNextSupplierCode(ctx context.Context) (string, error) {
	args := m.Called(ctx)
	return args.String(0), args.Error(1)
}

func (m *MockPartRepository) PeekNextSupplierCode(ctx context.Context) (string, error) {
	args := m.Called(ctx)
	return args.String(0), args.Error(1)
}


func (m *MockPartRepository) UpdatePartPhotos(ctx context.Context, id int64, photos domain.StringArray) error {
	args := m.Called(ctx, id, photos)
	return args.Error(0)
}

func (m *MockPartRepository) GetPartsForXML(ctx context.Context) ([]domain.Part, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Part), args.Error(1)
}

func (m *MockPartRepository) GetLastCreatedPart(ctx context.Context) (*domain.Part, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Part), args.Error(1)
}

func (m *MockPartRepository) FetchPendingOutboxEvents(ctx context.Context, limit int32) ([]sqlc.OutboxEvent, error) {
	args := m.Called(ctx, limit)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]sqlc.OutboxEvent), args.Error(1)
}

func (m *MockPartRepository) MarkOutboxEventProcessed(ctx context.Context, id int64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockPartRepository) MarkOutboxEventFailed(ctx context.Context, id int64, lastErr string) error {
	args := m.Called(ctx, id, lastErr)
	return args.Error(0)
}

func (m *MockPartRepository) CleanupProcessedOutboxEvents(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *MockPartRepository) GetShelves(ctx context.Context) ([]domain.Shelf, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.Shelf), args.Error(1)
}

func (m *MockPartRepository) CreateShelf(ctx context.Context, name string) (*domain.Shelf, error) {
	args := m.Called(ctx, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Shelf), args.Error(1)
}

func (m *MockPartRepository) DeleteShelf(ctx context.Context, id int64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}


// MockElasticsearchClient - мок для Elasticsearch клиента
type MockElasticsearchClient struct {
	mock.Mock
}

func (m *MockElasticsearchClient) IndexPart(ctx context.Context, part *domain.Part) error {
	args := m.Called(ctx, part)
	return args.Error(0)
}

func (m *MockElasticsearchClient) BulkIndexParts(ctx context.Context, parts []domain.Part) error {
	args := m.Called(ctx, parts)
	return args.Error(0)
}

func (m *MockElasticsearchClient) DeletePartFromIndex(ctx context.Context, partID int64) error {
	args := m.Called(ctx, partID)
	return args.Error(0)
}

func (m *MockElasticsearchClient) SearchParts(ctx context.Context, query map[string]interface{}, searchAfter []any, size int) ([]search.SearchHit, int64, error) {
	args := m.Called(ctx, query, searchAfter, size)
	return args.Get(0).([]search.SearchHit), args.Get(1).(int64), args.Error(2)
}

// ServiceTestSuite - набор тестов для сервиса
type ServiceTestSuite struct {
	suite.Suite
	mockRepo *MockPartRepository
	mockES   *MockElasticsearchClient
	service  InventoryService
	testPart *domain.Part
}

func (suite *ServiceTestSuite) SetupTest() {
	suite.mockRepo = new(MockPartRepository)
	suite.mockES = new(MockElasticsearchClient)
	cfg := &config.Config{}
	// Настраиваем mock для GetTotalEarnings, который вызывается в NewInventoryService
	suite.mockRepo.On("GetTotalEarnings", mock.Anything).Return(500.0, nil)

	suite.service = NewInventoryService(suite.mockRepo, suite.mockES, cfg, nil)

	// Создаем тестовую запчасть
	suite.testPart = &domain.Part{
		PartCore: domain.PartCore{
			ID:          1,
			Name:        "Test Part",
			Quantity:    10,
			Description: "Test description",
			Category:    "Test Category",
			Price:       100.0,
		},
	}
}

func (suite *ServiceTestSuite) TearDownTest() {
	suite.mockRepo.AssertExpectations(suite.T())
	suite.mockES.AssertExpectations(suite.T())
}

// TestAddPart - тест добавления запчасти
func (suite *ServiceTestSuite) TestAddPart() {
	newPart := &domain.Part{
		PartCore: domain.PartCore{
			Name:     "New Part",
			Quantity: 5,
			Price:    50.0,
		},
	}

	// Настраиваем моки
	suite.mockRepo.On("Create", mock.Anything, newPart).Return(nil).Run(func(args mock.Arguments) {
		part := args.Get(1).(*domain.Part)
		part.ID = 2
	})
	suite.mockRepo.On("FindByID", mock.Anything, int64(2)).Return(newPart, nil)

	result, err := suite.service.AddPart(context.Background(), newPart)
	assert.NoError(suite.T(), err)
	assert.NotNil(suite.T(), result)
	assert.Equal(suite.T(), "New Part", result.Name)
}

// TestDuplicatePart - тест дублирования запчасти без фото
func (suite *ServiceTestSuite) TestDuplicatePart() {
	sourcePart := &domain.Part{
		PartCore: domain.PartCore{
			ID:       10,
			Name:     "Existing Part",
			Quantity: 2,
			Price:    100.0,
			Brand:    "Toyota",
			Model:    "Camry",
			Photos:   domain.StringArray{"photo1.jpg", "photo2.jpg"},
			Photo:    "photo1.jpg",
		},
	}

	suite.mockRepo.On("FindByID", mock.Anything, int64(10)).Return(sourcePart, nil)
	suite.mockRepo.On("Create", mock.Anything, mock.MatchedBy(func(p *domain.Part) bool {
		return p.Name == "Existing Part" && len(p.Photos) == 0 && p.Photo == "" && p.ID == 0 && p.Number == ""
	})).Return(nil).Run(func(args mock.Arguments) {
		p := args.Get(1).(*domain.Part)
		p.ID = 11
		p.Number = "11"
	})
	duplicatedResult := &domain.Part{
		PartCore: domain.PartCore{
			ID:       11,
			Name:     "Existing Part",
			Quantity: 2,
			Price:    100.0,
			Brand:    "Toyota",
			Model:    "Camry",
			Photos:   domain.StringArray{},
		},
		PartSpecifications: domain.PartSpecifications{
			Number: "11",
		},
	}
	suite.mockRepo.On("FindByID", mock.Anything, int64(11)).Return(duplicatedResult, nil)

	res, err := suite.service.DuplicatePart(context.Background(), 10)
	assert.NoError(suite.T(), err)
	assert.NotNil(suite.T(), res)
	assert.Equal(suite.T(), int64(11), res.ID)
	assert.Equal(suite.T(), "11", res.Number)
	assert.Empty(suite.T(), res.Photos)
	assert.Empty(suite.T(), res.Photo)
}

// TestAddPart_InvalidData - тест добавления с невалидными данными
func (suite *ServiceTestSuite) TestAddPart_InvalidData() {
	invalidPart := &domain.Part{
		PartCore: domain.PartCore{
			Name:     "", // пустое имя - невалидно
			Quantity: 5,
		},
	}

	suite.mockRepo.On("Create", mock.Anything, invalidPart).Return(assert.AnError)

	result, err := suite.service.AddPart(context.Background(), invalidPart)
	assert.Error(suite.T(), err)
	assert.Nil(suite.T(), result)
}

// TestUpdatePart - тест обновления запчасти
func (suite *ServiceTestSuite) TestUpdatePart() {
	updates := map[string]interface{}{
		"name":     "Updated Name",
		"quantity": 20,
	}

	// Настраиваем моки
	suite.mockRepo.On("Update", mock.Anything, suite.testPart.ID, updates).Return(nil)
	suite.mockRepo.On("FindByID", mock.Anything, suite.testPart.ID).Return(suite.testPart, nil)

	err := suite.service.UpdatePart(context.Background(), suite.testPart.ID, updates)
	assert.NoError(suite.T(), err)
}

// TestDeletePart - тест удаления запчасти
func (suite *ServiceTestSuite) TestDeletePart() {
	// Настраиваем моки
	suite.mockRepo.On("Delete", mock.Anything, suite.testPart.ID).Return(nil)
	suite.mockRepo.On("FindByID", mock.Anything, suite.testPart.ID).Return(suite.testPart, nil)

	err := suite.service.DeletePart(context.Background(), suite.testPart.ID)
	assert.NoError(suite.T(), err)
}

// TestMarkPartForDeletion - тест отметки для удаления
func (suite *ServiceTestSuite) TestMarkPartForDeletion() {
	suite.mockRepo.On("MarkForDeletion", mock.Anything, suite.testPart.ID, mock.AnythingOfType("time.Time")).Return(nil)

	err := suite.service.MarkPartForDeletion(context.Background(), suite.testPart.ID)
	assert.NoError(suite.T(), err)
}

// TestGetInventory - тест получения инвентаря с keyset-пагинацией
func (suite *ServiceTestSuite) TestGetInventory() {
	part2 := domain.Part{PartCore: domain.PartCore{ID: 100, Name: "Part 100", Quantity: 1}}
	part1 := domain.Part{PartCore: domain.PartCore{ID: 99, Name: "Part 99", Quantity: 1}}
	partExtra := domain.Part{PartCore: domain.PartCore{ID: 98, Name: "Part 98", Quantity: 1}}

	params := domain.InventoryQueryParams{
		Limit: 2,
	}

	suite.mockRepo.On("FindWithFilters", mock.Anything, mock.Anything, int64(0), 3).Return([]domain.Part{part2, part1, partExtra}, nil).Once()
	suite.mockRepo.On("CountWithFilters", mock.Anything, mock.Anything).Return(int64(3), nil).Once()

	page, err := suite.service.GetInventoryWithCount(context.Background(), params)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), page.Parts, 2)
	assert.True(suite.T(), page.HasMore)
	assert.NotEmpty(suite.T(), page.NextCursor)
	assert.Equal(suite.T(), int64(3), page.Total)

	// Вторая страница по NextCursor должна передать cursorID=99 в FindWithFilters
	suite.mockRepo.On("FindWithFilters", mock.Anything, mock.Anything, int64(99), 3).Return([]domain.Part{partExtra}, nil).Once()
	suite.mockRepo.On("CountWithFilters", mock.Anything, mock.Anything).Return(int64(3), nil).Once()

	page2, err := suite.service.GetInventoryWithCount(context.Background(), domain.InventoryQueryParams{
		Cursor: page.NextCursor,
		Limit:  2,
	})
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), page2.Parts, 1)
	assert.False(suite.T(), page2.HasMore)
	assert.Empty(suite.T(), page2.NextCursor)
}

func (suite *ServiceTestSuite) TestGetInventory_InvalidCursor() {
	_, err := suite.service.GetInventoryWithCount(context.Background(), domain.InventoryQueryParams{
		Cursor: "not-valid-base64!!!",
		Limit:  10,
	})
	assert.ErrorIs(suite.T(), err, domain.ErrValidation)
}

// TestGetInventory_WithSearch - тест поиска в инвентаре
func (suite *ServiceTestSuite) TestGetInventory_WithSearch() {
	params := domain.InventoryQueryParams{
		Search: "Test",
		Limit:  10,
	}

	expectedParts := []domain.Part{*suite.testPart}
	suite.mockES.On("SearchParts", mock.Anything, mock.AnythingOfType("map[string]interface {}"), ([]any)(nil), 11).Return([]search.SearchHit{{Part: search.ElasticsearchPart{ID: suite.testPart.ID, Name: suite.testPart.Name}, Sort: []any{float64(1.5), suite.testPart.ID}}}, int64(1), nil)
	suite.mockRepo.On("FindWithFilters", mock.Anything, mock.Anything, int64(0), 0).Return(expectedParts, nil)

	parts, err := suite.service.GetInventory(context.Background(), params)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), parts, 1)
	assert.Equal(suite.T(), suite.testPart.Name, parts[0].Name)
}

// TestGetStatistics - тест получения статистики
func (suite *ServiceTestSuite) TestGetStatistics() {
	suite.mockRepo.On("GetStatistics", mock.Anything).Return(domain.InventoryStatistics{}, nil)
	suite.mockRepo.On("GetTotalEarnings", mock.Anything).Return(500.0, nil)

	stats, err := suite.service.GetStatistics(context.Background())
	assert.NoError(suite.T(), err)
	assert.NotNil(suite.T(), stats)
	assert.GreaterOrEqual(suite.T(), stats.TotalEarnings, 500.0)
}

// TestBulkDeleteParts - тест массового удаления
func (suite *ServiceTestSuite) TestBulkDeleteParts() {
	part2 := &domain.Part{PartCore: domain.PartCore{ID: 2, Name: "Part 2", Quantity: 5}}
	ids := []int64{suite.testPart.ID, part2.ID}

	suite.mockRepo.On("FindWithFilters", mock.Anything, map[string]interface{}{"ids_in": ids}, int64(0), 2).Return([]domain.Part{*suite.testPart, *part2}, nil)
	suite.mockRepo.On("BulkDelete", mock.Anything, ids).Return(nil)

	err := suite.service.BulkDeleteParts(context.Background(), ids)
	assert.NoError(suite.T(), err)
}

// TestBulkDeletePartsWithProto_FilterScope - тест массового удаления по фильтру с защитой
func (suite *ServiceTestSuite) TestBulkDeletePartsWithProto_FilterScope() {
	// 1. Попытка удалить весь каталог без подтверждения должна завершаться ошибкой
	reqEmpty := &partsv1.BulkDeletePartsRequest{
		Scope: &partsv1.BulkUpdateScope{
			Type:   partsv1.BulkScopeType_BULK_SCOPE_TYPE_FILTER,
			Filter: &partsv1.GetInventoryRequest{},
		},
		ConfirmEntireCatalog: false,
	}
	count, err := suite.service.BulkDeletePartsWithProto(context.Background(), reqEmpty)
	assert.Error(suite.T(), err)
	assert.Contains(suite.T(), err.Error(), "confirm_entire_catalog")
	assert.Equal(suite.T(), 0, count)

	// 2. Успешное удаление по фильтру с параметрами
	reqFilter := &partsv1.BulkDeletePartsRequest{
		Scope: &partsv1.BulkUpdateScope{
			Type: partsv1.BulkScopeType_BULK_SCOPE_TYPE_FILTER,
			Filter: &partsv1.GetInventoryRequest{
				Search:   "Бампер",
				Category: "Бамперы",
			},
		},
	}
	esPartMatched := search.ElasticsearchPart{ID: 55, Name: "Бампер"}
	suite.mockES.On("SearchParts", mock.Anything, mock.Anything, ([]any)(nil), 10000).Return([]search.SearchHit{{Part: esPartMatched}}, int64(1), nil)
	suite.mockRepo.On("FindWithFilters", mock.Anything, map[string]interface{}{"ids_in": []int64{55}}, int64(0), 1).Return([]domain.Part{{PartCore: domain.PartCore{ID: 55, Name: "Бампер"}}}, nil)
	suite.mockRepo.On("BulkDelete", mock.Anything, []int64{55}).Return(nil)

	deleted, err := suite.service.BulkDeletePartsWithProto(context.Background(), reqFilter)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), 1, deleted)
}

// TestBulkUpdateParts - тест массового обновления
func (suite *ServiceTestSuite) TestBulkUpdateParts() {
	req := &partsv1.BulkUpdatePartsRequest{
		Scope: &partsv1.BulkUpdateScope{
			Type: partsv1.BulkScopeType_BULK_SCOPE_TYPE_IDS,
			Ids:  []int64{suite.testPart.ID},
		},
		Operations: &partsv1.BulkFieldOperations{
			Price: &partsv1.BulkPriceOperation{
				Mode:  partsv1.PriceOperationMode_PRICE_OPERATION_MODE_PERCENT,
				Value: 10,
			},
		},
	}

	suite.mockRepo.On("BulkUpdateWithProto", mock.Anything, req, mock.Anything).Return([]domain.Part{*suite.testPart}, nil)

	count, err := suite.service.BulkUpdateParts(context.Background(), req)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), 1, count)
}

// TestBulkUpdateParts_FilterScope - тест массового обновления по фильтру и защитных механизмов
func (suite *ServiceTestSuite) TestBulkUpdateParts_FilterScope() {
	// 1. Попытка обновить весь каталог по пустому фильтру без подтверждения должна вызывать ошибку
	reqEmpty := &partsv1.BulkUpdatePartsRequest{
		Scope: &partsv1.BulkUpdateScope{
			Type:   partsv1.BulkScopeType_BULK_SCOPE_TYPE_FILTER,
			Filter: &partsv1.GetInventoryRequest{},
		},
		Operations: &partsv1.BulkFieldOperations{
			Location: ptr("Склад 2"),
		},
		ConfirmEntireCatalog: false,
	}
	count, err := suite.service.BulkUpdateParts(context.Background(), reqEmpty)
	assert.Error(suite.T(), err)
	assert.Contains(suite.T(), err.Error(), "confirm_entire_catalog")
	assert.Equal(suite.T(), 0, count)

	// 2. Успешное обновление по поисковому фильтру (через ES)
	reqSearch := &partsv1.BulkUpdatePartsRequest{
		Scope: &partsv1.BulkUpdateScope{
			Type: partsv1.BulkScopeType_BULK_SCOPE_TYPE_FILTER,
			Filter: &partsv1.GetInventoryRequest{
				Search: "Фара",
			},
		},
		Operations: &partsv1.BulkFieldOperations{
			Location: ptr("Стеллаж А"),
		},
	}
	esPartMatched := search.ElasticsearchPart{ID: 77, Name: "Фара левая"}
	suite.mockES.On("SearchParts", mock.Anything, mock.Anything, ([]any)(nil), 10000).Return([]search.SearchHit{{Part: esPartMatched}}, int64(1), nil).Once()
	suite.mockRepo.On("BulkUpdateWithProto", mock.Anything, mock.MatchedBy(func(r *partsv1.BulkUpdatePartsRequest) bool {
		return r.Scope != nil && r.Scope.Type == partsv1.BulkScopeType_BULK_SCOPE_TYPE_IDS && len(r.Scope.Ids) == 1 && r.Scope.Ids[0] == 77
	}), mock.Anything).Return([]domain.Part{{PartCore: domain.PartCore{ID: 77, Name: "Фара левая", Location: "Стеллаж А"}}}, nil).Once()

	countSearch, err := suite.service.BulkUpdateParts(context.Background(), reqSearch)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), 1, countSearch)

	// 3. Фильтр has_photo: "with" не должен считаться пустым фильтром всего каталога
	reqPhoto := &partsv1.BulkUpdatePartsRequest{
		Scope: &partsv1.BulkUpdateScope{
			Type: partsv1.BulkScopeType_BULK_SCOPE_TYPE_FILTER,
			Filter: &partsv1.GetInventoryRequest{
				HasPhoto: "with",
			},
		},
		Operations: &partsv1.BulkFieldOperations{
			Location: ptr("Склад 3"),
		},
		ConfirmEntireCatalog: false,
	}
	suite.mockRepo.On("BulkUpdateWithProto", mock.Anything, mock.MatchedBy(func(r *partsv1.BulkUpdatePartsRequest) bool {
		return r.Scope != nil && r.Scope.Type == partsv1.BulkScopeType_BULK_SCOPE_TYPE_FILTER
	}), mock.MatchedBy(func(fm map[string]interface{}) bool {
		return fm["has_photo"] == true
	})).Return([]domain.Part{{PartCore: domain.PartCore{ID: 88, Location: "Склад 3"}}}, nil).Once()

	countPhoto, err := suite.service.BulkUpdateParts(context.Background(), reqPhoto)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), 1, countPhoto)
}

func ptr[T any](v T) *T {
	return &v
}

// TestGetPartByID - тест получения запчасти по ID
func (suite *ServiceTestSuite) TestGetPartByID() {
	suite.mockRepo.On("FindByID", mock.Anything, suite.testPart.ID).Return(suite.testPart, nil)

	part, err := suite.service.GetPartByID(context.Background(), suite.testPart.ID)
	assert.NoError(suite.T(), err)
	assert.NotNil(suite.T(), part)
	assert.Equal(suite.T(), suite.testPart.Name, part.Name)
}

// TestUpdateEarnings - тест обновления заработка
func (suite *ServiceTestSuite) TestUpdateEarnings() {
	suite.mockRepo.On("UpdateTotalEarnings", mock.Anything, mock.Anything).Return(nil)

	err := suite.service.UpdateEarnings(context.Background(), 100.0)
	assert.NoError(suite.T(), err)
}

// TestBuildElasticsearchQuery_MultiTerm - тест генерации запроса с раздельными словами
func (suite *ServiceTestSuite) TestBuildElasticsearchQuery_MultiTerm() {
	s := suite.service.(*inventoryService)
	params := domain.InventoryQueryParams{
		Search: "АКПП ACV30",
	}
	query := s.buildElasticsearchQuery(params)
	assert.NotNil(suite.T(), query)

	boolQuery, ok := query["bool"].(map[string]interface{})
	assert.True(suite.T(), ok)

	mustClauses, ok := boolQuery["must"].([]map[string]interface{})
	assert.True(suite.T(), ok)
	// Должно быть 2 must clauses: по одному для каждого терма ("АКПП" и "ACV30")
	assert.Equal(suite.T(), 2, len(mustClauses))

	// Должны присутствовать should-клаузы верхнего уровня для релевантности
	shouldClauses, ok := boolQuery["should"].([]map[string]interface{})
	assert.True(suite.T(), ok)
	assert.NotEmpty(suite.T(), shouldClauses)
}

// TestBuildElasticsearchQuery_Category - тест фильтрации по категории
func (suite *ServiceTestSuite) TestBuildElasticsearchQuery_Category() {
	s := suite.service.(*inventoryService)
	params := domain.InventoryQueryParams{
		Category: "Тормозная система",
	}
	query := s.buildElasticsearchQuery(params)
	assert.NotNil(suite.T(), query)

	boolQuery, ok := query["bool"].(map[string]interface{})
	assert.True(suite.T(), ok)

	filters, ok := boolQuery["filter"].([]map[string]interface{})
	assert.True(suite.T(), ok)
	assert.GreaterOrEqual(suite.T(), len(filters), 2)

	// Проверяем наличие фильтрации по категории (синонимы, term, text, ngram, wildcard)
	categoryFilter := filters[1]
	catBool, ok := categoryFilter["bool"].(map[string]interface{})
	assert.True(suite.T(), ok)
	shouldList, ok := catBool["should"].([]map[string]interface{})
	assert.True(suite.T(), ok)
	// Должно быть как минимум 4 условия на каждый вариант ("Тормозная система" и "Тормоза" = 8)
	assert.GreaterOrEqual(suite.T(), len(shouldList), 4)

	// Тест обобщенной категории "Кузов" (должна разворачиваться в "Кузов внутри", "Кузов снаружи" и т.д.)
	kuzovVariants := catalog.ExpandCategorySynonyms("Кузов")
	assert.Contains(suite.T(), kuzovVariants, "Кузов")
	assert.Contains(suite.T(), kuzovVariants, "Кузов внутри")
	assert.Contains(suite.T(), kuzovVariants, "Кузов снаружи")

	// Тест обобщенной категории "Подвеска"
	podveskaVariants := catalog.ExpandCategorySynonyms("Подвеска")
	assert.Contains(suite.T(), podveskaVariants, "Подвеска")
	assert.Contains(suite.T(), podveskaVariants, "Подвеска передних колес")
	assert.Contains(suite.T(), podveskaVariants, "Подвеска задних колес")
	assert.Contains(suite.T(), podveskaVariants, "Подвеска ДВС/КПП")

	// Тест синонимов "Электрика" <-> "Электрооснащение"
	electroVariants := catalog.ExpandCategorySynonyms("Электрика")
	assert.Contains(suite.T(), electroVariants, "Электрика")
	assert.Contains(suite.T(), electroVariants, "Электрооснащение")

	// Тест синонимов "Шины и диски" <-> "Диски и шины"
	tiresVariants := catalog.ExpandCategorySynonyms("Шины и диски")
	assert.Contains(suite.T(), tiresVariants, "Шины и диски")
	assert.Contains(suite.T(), tiresVariants, "Диски и шины")
}

// TestBuildElasticsearchQuery_TransliterationAndQwerty - тест транслитерации и исправления раскладки
func (suite *ServiceTestSuite) TestBuildElasticsearchQuery_TransliterationAndQwerty() {
	s := suite.service.(*inventoryService)

	// Тест латиницы (должна транслитерироваться в кириллицу)
	paramsLatin := domain.InventoryQueryParams{
		Search: "bamper toyota",
	}
	queryLatin := s.buildElasticsearchQuery(paramsLatin)
	boolLatin := queryLatin["bool"].(map[string]interface{})
	mustLatin := boolLatin["must"].([]map[string]interface{})
	assert.Equal(suite.T(), 2, len(mustLatin))

	// В первом терме "bamper" должно быть условие для "бампер"
	term1Bool := mustLatin[0]["bool"].(map[string]interface{})
	term1Should := term1Bool["should"].([]map[string]interface{})
	assert.GreaterOrEqual(suite.T(), len(term1Should), 2) // оригинал + транслитерация

	// Тест неверной раскладки QWERTY: "gthtlybq" -> "передний"
	paramsQwerty := domain.InventoryQueryParams{
		Search: "gthtlybq",
	}
	queryQwerty := s.buildElasticsearchQuery(paramsQwerty)
	boolQwerty := queryQwerty["bool"].(map[string]interface{})
	mustQwerty := boolQwerty["must"].([]map[string]interface{})
	assert.Equal(suite.T(), 1, len(mustQwerty))

	termQwertyBool := mustQwerty[0]["bool"].(map[string]interface{})
	termQwertyShould := termQwertyBool["should"].([]map[string]interface{})
	assert.GreaterOrEqual(suite.T(), len(termQwertyShould), 2)
}

// TestBuildElasticsearchQuery_AllFilters - тест добавления всех фильтров
func (suite *ServiceTestSuite) TestBuildElasticsearchQuery_AllFilters() {
	s := suite.service.(*inventoryService)
	params := domain.InventoryQueryParams{
		Category:         "Кузов снаружи",
		Brand:            "Toyota",
		Model:            "Camry",
		Location:         "Стеллаж A-1",
		Address:          "Склад 2",
		Salesman:         "Иванов",
		Status:           "true",
		HasPhoto:         "with",
		Number:           "52119-33939",
		OEMCode:          "5211933939",
		VIN:              "JTM53REV",
		BodyBrand:        "ACV40",
		EngineBrand:      "2AZ-FE",
		CarReleaseDate:   "2008",
		CarReleasePeriod: "2006-2011",
		Transmission:     "АКПП",
		Drive:            "Передний",
		Condition:        "Контрактная",
		Manufacturer:     "Toyota",
		Defect:           "Царапина",
		Color:            "Белый",
	}
	query := s.buildElasticsearchQuery(params)
	boolQuery := query["bool"].(map[string]interface{})
	filters := boolQuery["filter"].([]map[string]interface{})

	// range(quantity >= 0) + category + hasPhoto + brand + model + location + address + salesman + status + 13 характеристик = 22 фильтра
	assert.Equal(suite.T(), 22, len(filters))

	// Проверяем hasPhoto == "without"
	paramsWithoutPhoto := domain.InventoryQueryParams{
		HasPhoto: "without",
	}
	queryWithoutPhoto := s.buildElasticsearchQuery(paramsWithoutPhoto)
	filtersWithout := queryWithoutPhoto["bool"].(map[string]interface{})["filter"].([]map[string]interface{})
	assert.Equal(suite.T(), 2, len(filtersWithout)) // quantity >= 0 + must_not exists photo
}

// TestTransliterationHelpers - тест функций транслитерации и переключения раскладки
func (suite *ServiceTestSuite) TestTransliterationHelpers() {
	assert.Equal(suite.T(), "бампер", search.TransliterateLatinToCyrillic("bamper"))
	assert.Equal(suite.T(), "сирена", search.TransliterateLatinToCyrillic("sirena"))
	assert.Equal(suite.T(), "щетка", search.TransliterateLatinToCyrillic("shchetka"))

	assert.Equal(suite.T(), "передний", search.ConvertQwertyToRussian("gthtlybq"))
	assert.Equal(suite.T(), "тойота", search.ConvertQwertyToRussian("njqjnf"))
	assert.Equal(suite.T(), "капот", search.ConvertQwertyToRussian("rfgjn"))
}

// TestBuildDatabaseFilters - тест сборки фильтров для базы данных
func (suite *ServiceTestSuite) TestBuildDatabaseFilters() {
	s := suite.service.(*inventoryService)
	params := domain.InventoryQueryParams{
		Search:             "АКПП",
		Category:           "Трансмиссия",
		Brand:              "Honda",
		Model:              "Civic",
		Location:           "Стеллаж 5",
		Address:            "Центральный склад",
		Salesman:           "Петров",
		Status:             "true",
		HasPhoto:           "with",
		Number:             "12345",
		OEMCode:            "OEM123",
		VIN:                "VIN123",
		BodyBrand:          "EK3",
		EngineBrand:        "D15B",
		CarReleaseDate:     "1999",
		CarReleasePeriod:   "1995-2000",
		Transmission:       "МКПП",
		Drive:              "Передний",
		Condition:          "Б/у",
		Manufacturer:       "Honda",
		Defect:             "Нет",
		Color:              "Черный",
		MinPrice:           "1000",
		MaxPrice:           "50000",
		MinQuantity:        "1",
		MaxQuantity:        "10",
		FrontRear:          "Передний",
		LeftRight:          "Левый",
		TopBottom:          "Верхний",
		ManufacturerCode:   "MF123",
		SupplierCode:       "SUP456",
		TransmissionModel:  "W58",
		WearPercentage:     "15%",
		Season:             "Зима",
		Diameter:           "R16",
		Width:              "205",
		Profile:            "55",
		TireQuantity:       "4",
		Drilling:           "5x114.3",
		Offset:             "45",
		CenterHoleDiameter: "60.1",
		TireModel:          "Hakkapeliitta 9",
	}

	filters := s.buildDatabaseFilters(params)
	assert.Equal(suite.T(), "АКПП", filters["search"])
	assert.Contains(suite.T(), filters["category_ilike"], "Трансмиссия")
	assert.Equal(suite.T(), "Honda", filters["brand_ilike"])
	assert.Equal(suite.T(), "Civic", filters["model_ilike"])
	assert.Equal(suite.T(), "Стеллаж 5", filters["location_ilike"])
	assert.Equal(suite.T(), "Центральный склад", filters["address_ilike"])
	assert.Equal(suite.T(), "Петров", filters["salesman_ilike"])
	assert.Equal(suite.T(), "true", filters["status"])
	assert.Equal(suite.T(), true, filters["has_photo"])
	assert.Equal(suite.T(), "12345", filters["number_exact"])
	assert.Equal(suite.T(), "OEM123", filters["oem_code_exact"])
	assert.Equal(suite.T(), "VIN123", filters["vin_ilike"])
	assert.Equal(suite.T(), "EK3", filters["body_brand_ilike"])
	assert.Equal(suite.T(), "D15B", filters["engine_brand_ilike"])
	assert.Equal(suite.T(), "1999", filters["car_release_date_ilike"])
	assert.Equal(suite.T(), "1995-2000", filters["car_release_period_ilike"])
	assert.Equal(suite.T(), "МКПП", filters["transmission_exact"])
	assert.Equal(suite.T(), "Передний", filters["drive_exact"])
	assert.Equal(suite.T(), "Б/у", filters["condition_ilike"])
	assert.Equal(suite.T(), "Honda", filters["manufacturer_ilike"])
	assert.Equal(suite.T(), "Нет", filters["defect_ilike"])
	assert.Equal(suite.T(), "Черный", filters["color_ilike"])
	assert.Equal(suite.T(), float64(1000), filters["min_price"])
	assert.Equal(suite.T(), float64(50000), filters["max_price"])
	assert.Equal(suite.T(), 1, filters["min_quantity"])
	assert.Equal(suite.T(), 10, filters["max_quantity"])
	assert.Equal(suite.T(), "Передний", filters["front_rear_exact"])
	assert.Equal(suite.T(), "Левый", filters["left_right_exact"])
	assert.Equal(suite.T(), "Верхний", filters["top_bottom_exact"])
	assert.Equal(suite.T(), "MF123", filters["manufacturer_code_exact"])
	assert.Equal(suite.T(), "SUP456", filters["supplier_code_exact"])
	assert.Equal(suite.T(), "W58", filters["transmission_model_ilike"])
	assert.Equal(suite.T(), "15%", filters["wear_percentage_ilike"])
	assert.Equal(suite.T(), "Зима", filters["season_ilike"])
	assert.Equal(suite.T(), "R16", filters["diameter_ilike"])
	assert.Equal(suite.T(), "205", filters["width_ilike"])
	assert.Equal(suite.T(), "55", filters["profile_ilike"])
	assert.Equal(suite.T(), "4", filters["tire_quantity_ilike"])
	assert.Equal(suite.T(), "5x114.3", filters["drilling_ilike"])
	assert.Equal(suite.T(), "45", filters["offset_ilike"])
	assert.Equal(suite.T(), "60.1", filters["center_hole_diameter_ilike"])
	assert.Equal(suite.T(), "Hakkapeliitta 9", filters["tire_model_ilike"])

	trimmedFilters := s.buildDatabaseFilters(domain.InventoryQueryParams{
		Number:       "  12345  ",
		OEMCode:      " OEM-1 ",
		Color:        "  Белый ",
		HasPhoto:     "  ALL ",
		SupplierCode: "   ",
	})
	assert.Equal(suite.T(), "12345", trimmedFilters["number_exact"])
	assert.Equal(suite.T(), "OEM-1", trimmedFilters["oem_code_exact"])
	assert.Equal(suite.T(), "Белый", trimmedFilters["color_ilike"])
	assert.NotContains(suite.T(), trimmedFilters, "has_photo")
	assert.NotContains(suite.T(), trimmedFilters, "supplier_code_exact")

	assert.False(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{
		Search:   "   ",
		HasPhoto: " All ",
		Color:    " \t ",
	}))
	assert.True(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{
		Condition: " Б/У ",
	}))
}

// TestBuildElasticsearchQuery_NewSpecificationAndRangeFilters - тест новых фильтров в Elasticsearch
func (suite *ServiceTestSuite) TestBuildElasticsearchQuery_NewSpecificationAndRangeFilters() {
	s := suite.service.(*inventoryService)
	params := domain.InventoryQueryParams{
		MinPrice:          "500",
		MaxPrice:          "15000",
		MinQuantity:       "2",
		MaxQuantity:       "20",
		FrontRear:         "Передний",
		Season:            "Зима",
		TransmissionModel: "W58",
	}
	query := s.buildElasticsearchQuery(params)
	boolQuery := query["bool"].(map[string]interface{})
	filters := boolQuery["filter"].([]map[string]interface{})

	// quantity >= 0 + price range + quantity range + front_rear + season + transmission_model = 6
	assert.Equal(suite.T(), 6, len(filters))

	// Проверяем фильтр по диапазону цены
	foundPriceRange := false
	for _, f := range filters {
		if r, ok := f["range"].(map[string]interface{}); ok {
			if pr, ok := r["price"].(map[string]interface{}); ok {
				assert.Equal(suite.T(), float64(500), pr["gte"])
				assert.Equal(suite.T(), float64(15000), pr["lte"])
				foundPriceRange = true
			}
		}
	}
	assert.True(suite.T(), foundPriceRange, "Должен присутствовать фильтр по цене")
}

// TestBuildElasticsearchQuery_DigitsAndReleaseDate - тест поиска с цифрами и годом выпуска
func (suite *ServiceTestSuite) TestBuildElasticsearchQuery_DigitsAndReleaseDate() {
	s := suite.service.(*inventoryService)
	params := domain.InventoryQueryParams{
		Search: "Audi 2010",
	}
	query := s.buildElasticsearchQuery(params)
	assert.NotNil(suite.T(), query)

	boolQuery := query["bool"].(map[string]interface{})
	mustClauses := boolQuery["must"].([]map[string]interface{})
	assert.Equal(suite.T(), 2, len(mustClauses))

	// Проверяем, что car_release_date и model.ngram присутствуют в searchableFields
	term0 := mustClauses[0]["bool"].(map[string]interface{})
	shouldList := term0["should"].([]map[string]interface{})
	firstMatch := shouldList[0]["multi_match"].(map[string]interface{})
	fields := firstMatch["fields"].([]string)

	assert.Contains(suite.T(), fields, "car_release_date^3")
	assert.Contains(suite.T(), fields, "car_release_date.text^3")
	assert.Contains(suite.T(), fields, "car_release_date.ngram^2")
	assert.Contains(suite.T(), fields, "model.ngram^3")
	assert.Contains(suite.T(), fields, "brand.ngram^3")
	assert.Contains(suite.T(), fields, "front_rear^3")
	assert.Contains(suite.T(), fields, "color^3")
	assert.Contains(suite.T(), fields, "transmission^3")
	assert.Contains(suite.T(), fields, "season^3")
	assert.Contains(suite.T(), fields, "tire_model^3")

	// Проверяем наличие безопасного префиксного поиска bool_prefix (по non-ngram полям) и ограниченного wildcard без query_string explosion
	hasBoolPrefix := false
	hasBoundedCodeWildcard := false
	for _, q := range shouldList {
		if mm, ok := q["multi_match"].(map[string]interface{}); ok {
			if mm["type"] == "bool_prefix" {
				hasBoolPrefix = true
			}
		}
		if _, ok := q["wildcard"].(map[string]interface{}); ok {
			hasBoundedCodeWildcard = true
		}
		_, hasQueryString := q["query_string"]
		assert.False(suite.T(), hasQueryString, "query_string с wildcard по 66 полям не должен использоваться (риск too_many_nested_clauses)")
	}
	assert.True(suite.T(), hasBoolPrefix, "должен присутствовать bool_prefix для недописанных слов")
	assert.True(suite.T(), hasBoundedCodeWildcard, "должен присутствовать ограниченный wildcard query для кодов деталей")
}

// TestBuildElasticsearchQuery_IncompleteWords - тест поиска по недописанным словам (автодополнение/префикс)
func (suite *ServiceTestSuite) TestBuildElasticsearchQuery_IncompleteWords() {
	s := suite.service.(*inventoryService)
	// Пользователь ввел "Toyota cam" - второе слово недописано
	params := domain.InventoryQueryParams{
		Search: "Toyota cam",
	}
	query := s.buildElasticsearchQuery(params)
	assert.NotNil(suite.T(), query)

	boolQuery := query["bool"].(map[string]interface{})
	mustClauses := boolQuery["must"].([]map[string]interface{})
	assert.Equal(suite.T(), 2, len(mustClauses))

	// Клауза для "cam"
	termCam := mustClauses[1]["bool"].(map[string]interface{})
	shouldList := termCam["should"].([]map[string]interface{})

	// Префикс "cam" покрывается полями .ngram (edge_ngram) в best_fields и bool_prefix без query_string explosion
	foundNgramBestFields := false
	foundBoolPrefix := false
	for _, q := range shouldList {
		if mm, ok := q["multi_match"].(map[string]interface{}); ok {
			if mm["query"] == "cam" && mm["type"] == "best_fields" {
				if fields, ok := mm["fields"].([]string); ok {
					for _, f := range fields {
						if strings.HasPrefix(f, "model.ngram") {
							foundNgramBestFields = true
						}
					}
				}
			}
			if mm["query"] == "cam" && mm["type"] == "bool_prefix" {
				foundBoolPrefix = true
			}
		}
	}
	assert.True(suite.T(), foundNgramBestFields, "должен присутствовать multi_match с model.ngram для поиска недописанного слова")
	assert.True(suite.T(), foundBoolPrefix, "должен присутствовать bool_prefix для не-ngram текстовых полей")
}

// TestBuildElasticsearchQuery_BrandAndModelFilters - тест гибкой фильтрации бренда, модели и года
func (suite *ServiceTestSuite) TestBuildElasticsearchQuery_BrandAndModelFilters() {
	s := suite.service.(*inventoryService)
	params := domain.InventoryQueryParams{
		Brand:          "Audi",
		Model:          "A6",
		CarReleaseDate: "2015",
	}
	query := s.buildElasticsearchQuery(params)
	assert.NotNil(suite.T(), query)

	boolQuery := query["bool"].(map[string]interface{})
	filters := boolQuery["filter"].([]map[string]interface{})
	// range(quantity >= 0) + brand + model + car_release_date = 4 фильтра
	assert.Equal(suite.T(), 4, len(filters))

	// Проверяем структуру фильтра Brand (должен быть bool should с 4 вариантами: term, text, ngram, wildcard)
	brandFilter := filters[1]["bool"].(map[string]interface{})
	brandShould := brandFilter["should"].([]map[string]interface{})
	assert.Equal(suite.T(), 4, len(brandShould))

	// Проверяем структуру фильтра Model
	modelFilter := filters[2]["bool"].(map[string]interface{})
	modelShould := modelFilter["should"].([]map[string]interface{})
	assert.Equal(suite.T(), 4, len(modelShould))

	// Проверяем структуру фильтра CarReleaseDate
	yearFilter := filters[3]["bool"].(map[string]interface{})
	yearShould := yearFilter["should"].([]map[string]interface{})
	assert.Equal(suite.T(), 4, len(yearShould))
}

// TestShouldUseElasticsearch_Specifications - тест переключения на Elasticsearch при фильтрации по спецификациям
func (suite *ServiceTestSuite) TestShouldUseElasticsearch_Specifications() {
	s := suite.service.(*inventoryService)

	// Пустые параметры -> false
	assert.False(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{}))

	// Спецификации по отдельности -> true
	assert.True(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{CarReleaseDate: "2010"}))
	assert.True(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{CarReleasePeriod: "2001-2007"}))
	assert.True(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{Number: "12345"}))
	assert.True(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{OEMCode: "OEM999"}))
	assert.True(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{VIN: "VIN123"}))
	assert.True(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{BodyBrand: "E90"}))
	assert.True(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{EngineBrand: "1NZ"}))
	assert.True(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{Transmission: "АКПП"}))
	assert.True(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{Drive: "Передний"}))
	assert.True(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{Condition: "Б/у"}))
	assert.True(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{Manufacturer: "Toyota"}))
	assert.True(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{Defect: "Царапина"}))
	assert.True(suite.T(), s.shouldUseElasticsearch(domain.InventoryQueryParams{Color: "Белый"}))
}

// TestPositionSynonyms_AndSearch проверяет нормализацию синонимов перед/зад, право/лево, верх/низ и полнотекстовый поиск
func (suite *ServiceTestSuite) TestPositionSynonyms_AndSearch() {
	// 1. Проверяем разворачивание синонимов
	frSyns := catalog.ExpandFrontRearSynonyms("зад")
	assert.Contains(suite.T(), frSyns, "R")
	assert.Contains(suite.T(), frSyns, "Rear")
	assert.Contains(suite.T(), frSyns, "зад")
	assert.Contains(suite.T(), frSyns, "задний")

	frontSyns := catalog.ExpandFrontRearSynonyms("передний")
	assert.Contains(suite.T(), frontSyns, "F")
	assert.Contains(suite.T(), frontSyns, "Front")
	assert.Contains(suite.T(), frontSyns, "перед")

	lrSyns := catalog.ExpandLeftRightSynonyms("право")
	assert.Contains(suite.T(), lrSyns, "R")
	assert.Contains(suite.T(), lrSyns, "Right")
	assert.Contains(suite.T(), lrSyns, "правый")

	leftSyns := catalog.ExpandLeftRightSynonyms("левый")
	assert.Contains(suite.T(), leftSyns, "L")
	assert.Contains(suite.T(), leftSyns, "Left")
	assert.Contains(suite.T(), leftSyns, "лево")

	tbSyns := catalog.ExpandTopBottomSynonyms("верхний")
	assert.Contains(suite.T(), tbSyns, "T")
	assert.Contains(suite.T(), tbSyns, "U")
	assert.Contains(suite.T(), tbSyns, "верх")

	// 2. Проверяем построение фильтра Elasticsearch для "Зад" и "Право"
	s := suite.service.(*inventoryService)
	params := domain.InventoryQueryParams{
		FrontRear: "Зад",
		LeftRight: "Право",
	}
	esQuery := s.buildElasticsearchQuery(params)
	boolQ := esQuery["bool"].(map[string]interface{})
	filters := boolQ["filter"].([]map[string]interface{})

	// Должны присутствовать фильтры front_rear и left_right
	foundFR := false
	foundLR := false
	var frValues, lrValues []string
	for _, f := range filters {
		if b, ok := f["bool"].(map[string]interface{}); ok {
			if shouldList, ok := b["should"].([]map[string]interface{}); ok {
				for _, sh := range shouldList {
					if termQ, ok := sh["term"].(map[string]interface{}); ok {
						if frObj, ok := termQ["front_rear"].(map[string]interface{}); ok {
							assert.Equal(suite.T(), true, frObj["case_insensitive"])
							frValues = append(frValues, frObj["value"].(string))
							foundFR = true
						}
						if lrObj, ok := termQ["left_right"].(map[string]interface{}); ok {
							assert.Equal(suite.T(), true, lrObj["case_insensitive"])
							lrValues = append(lrValues, lrObj["value"].(string))
							foundLR = true
						}
					}
				}
			}
		}
	}
	assert.True(suite.T(), foundFR, "Фильтр front_rear должен содержать синонимы")
	assert.True(suite.T(), foundLR, "Фильтр left_right должен содержать синонимы")
	assert.Contains(suite.T(), frValues, "R")
	assert.Contains(suite.T(), frValues, "зад")
	assert.Contains(suite.T(), lrValues, "R")
	assert.Contains(suite.T(), lrValues, "право")

	// 3. Проверяем, что при текстовом поиске со словами "бампер задний"
	// терм "задний" генерирует terms запрос для front_rear
	searchParams := domain.InventoryQueryParams{
		Search: "бампер задний",
	}
	searchESQuery := s.buildElasticsearchQuery(searchParams)
	searchBoolQ := searchESQuery["bool"].(map[string]interface{})
	mustClauses := searchBoolQ["must"].([]map[string]interface{})
	assert.Equal(suite.T(), 2, len(mustClauses))

	// Ищем clause для "задний"
	term1 := mustClauses[1]["bool"].(map[string]interface{})
	shoulds1 := term1["should"].([]map[string]interface{})
	foundPosTerm := false
	for _, sh := range shoulds1 {
		if termsQ, ok := sh["terms"].(map[string]interface{}); ok {
			if frList, ok := termsQ["front_rear"].([]interface{}); ok {
				assert.Contains(suite.T(), frList, "R")
				assert.Contains(suite.T(), frList, "зад")
				foundPosTerm = true
			}
		}
	}
	assert.True(suite.T(), foundPosTerm, "Текстовый поиск 'задний' должен включать terms front_rear со значением 'R'")
}

func (suite *ServiceTestSuite) TestShelves() {
	ctx := context.Background()
	expectedShelves := []domain.Shelf{
		{ID: 1, Name: "Стеллаж 1 полка 2"},
		{ID: 2, Name: "Полка А"},
	}

	suite.mockRepo.On("GetShelves", ctx).Return(expectedShelves, nil).Once()
	shelves, err := suite.service.GetShelves(ctx)
	suite.NoError(err)
	suite.Equal(2, len(shelves))
	suite.Equal("Стеллаж 1 полка 2", shelves[0].Name)

	newShelf := &domain.Shelf{ID: 3, Name: "Новая полка"}
	suite.mockRepo.On("CreateShelf", ctx, "Новая полка").Return(newShelf, nil).Once()
	created, err := suite.service.CreateShelf(ctx, "Новая полка")
	suite.NoError(err)
	suite.Equal(int64(3), created.ID)

	suite.mockRepo.On("DeleteShelf", ctx, int64(3)).Return(nil).Once()
	err = suite.service.DeleteShelf(ctx, 3)
	suite.NoError(err)
}

func (suite *ServiceTestSuite) TestDecreaseAndIncreasePartQuantity_NoDualWrite() {
	ctx := context.Background()
	// Проверяем, что списание и возврат остатка выполняются атомарно через репозиторий
	// без прямого dual-write вызова ES (IndexPart / DeletePartFromIndex).
	suite.mockRepo.On("DecreaseQuantity", ctx, int64(42), 2, "op-dec-42").Return(nil).Once()
	err := suite.service.DecreasePartQuantity(ctx, 42, 2, "op-dec-42")
	suite.NoError(err)

	suite.mockRepo.On("IncreaseQuantity", ctx, int64(42), 2, "op-inc-42").Return(nil).Once()
	err = suite.service.IncreasePartQuantity(ctx, 42, 2, "op-inc-42")
	suite.NoError(err)

	suite.mockES.AssertNotCalled(suite.T(), "IndexPart", mock.Anything, mock.Anything)
	suite.mockES.AssertNotCalled(suite.T(), "DeletePartFromIndex", mock.Anything, mock.Anything)
}

// TestRunSuite - запуск всех тестов сервиса
func TestServiceTestSuite(t *testing.T) {
	suite.Run(t, new(ServiceTestSuite))
}
