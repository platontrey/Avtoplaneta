package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	partsv1 "avtoplaneta/gen/parts/v1"
	"parts-service/internal/domain"
)

// MockInventoryService - мок для InventoryService
type MockInventoryService struct {
	mock.Mock
}

func (m *MockInventoryService) GetInventory(ctx context.Context, params domain.InventoryQueryParams) ([]domain.Part, error) {
	args := m.Called(ctx, params)
	return args.Get(0).([]domain.Part), args.Error(1)
}

func (m *MockInventoryService) GetInventoryWithCount(ctx context.Context, params domain.InventoryQueryParams) (domain.InventoryPage, error) {
	for _, call := range m.ExpectedCalls {
		if call.Method == "GetInventoryWithCount" {
			args := m.Called(ctx, params)
			return args.Get(0).(domain.InventoryPage), args.Error(1)
		}
	}
	parts, err := m.GetInventory(ctx, params)
	return domain.InventoryPage{
		Parts: parts,
		Total: int64(len(parts)),
		Limit: params.Limit,
	}, err
}

func (m *MockInventoryService) AddPart(ctx context.Context, part *domain.Part) (*domain.Part, error) {
	args := m.Called(ctx, part)
	return args.Get(0).(*domain.Part), args.Error(1)
}

func (m *MockInventoryService) UpdatePart(ctx context.Context, id int64, updates map[string]interface{}) error {
	args := m.Called(ctx, id, updates)
	return args.Error(0)
}

func (m *MockInventoryService) DeletePart(ctx context.Context, id int64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockInventoryService) MarkPartForDeletion(ctx context.Context, id int64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockInventoryService) GetStatistics(ctx context.Context) (domain.InventoryStatistics, error) {
	args := m.Called(ctx)
	return args.Get(0).(domain.InventoryStatistics), args.Error(1)
}

func (m *MockInventoryService) CleanupExpiredParts(context.Context, time.Time) error {
	return nil
}

func (m *MockInventoryService) StatisticsVersion(ctx context.Context) (string, error) {
	return m.InventoryVersion(ctx)
}

func (m *MockInventoryService) InventoryVersion(context.Context) (string, error) {
	return "", nil
}

func (m *MockInventoryService) BulkDeleteParts(ctx context.Context, ids []int64) error {
	args := m.Called(ctx, ids)
	return args.Error(0)
}

func (m *MockInventoryService) BulkDeletePartsWithProto(ctx context.Context, req *partsv1.BulkDeletePartsRequest) (int, error) {
	args := m.Called(ctx, req)
	return args.Get(0).(int), args.Error(1)
}

func (m *MockInventoryService) DuplicatePart(ctx context.Context, id int64) (*domain.Part, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Part), args.Error(1)
}

func (m *MockInventoryService) BulkUpdateParts(ctx context.Context, req *partsv1.BulkUpdatePartsRequest) (int, error) {
	args := m.Called(ctx, req)
	return args.Get(0).(int), args.Error(1)
}

func (m *MockInventoryService) DeleteZeroQuantityPartsBySupplier(ctx context.Context, supplierCode string) (int64, error) {
	args := m.Called(ctx, supplierCode)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockInventoryService) GetSupplierCodes(ctx context.Context) ([]string, error) {
	args := m.Called(ctx)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockInventoryService) GetNextSupplierCode(ctx context.Context) (string, error) {
	return "1", nil
}

func (m *MockInventoryService) PeekNextSupplierCode(ctx context.Context) (string, error) {
	return "1", nil
}

func (m *MockInventoryService) GetShelves(ctx context.Context) ([]domain.Shelf, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.Shelf), args.Error(1)
}

func (m *MockInventoryService) CreateShelf(ctx context.Context, name string) (*domain.Shelf, error) {
	args := m.Called(ctx, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Shelf), args.Error(1)
}

func (m *MockInventoryService) DeleteShelf(ctx context.Context, id int64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockInventoryService) UploadPartPhoto(ctx context.Context, id int64, c *gin.Context) (string, error) {
	args := m.Called(ctx, id, c)
	return args.String(0), args.Error(1)
}

func (m *MockInventoryService) DeletePartPhoto(ctx context.Context, id int64, photoPath string) error {
	args := m.Called(ctx, id, photoPath)
	return args.Error(0)
}

func (m *MockInventoryService) SavePhotoFromBytes(context.Context, int64, []byte) (string, error) {
	return "", nil
}

func (m *MockInventoryService) GetPartByID(ctx context.Context, id int64) (*domain.Part, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Part), args.Error(1)
}

func (m *MockInventoryService) AddPartsBatch(ctx context.Context, parts []domain.Part) ([]domain.Part, error) {
	args := m.Called(ctx, parts)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.Part), args.Error(1)
}

func (m *MockInventoryService) DecreasePartQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	args := m.Called(ctx, id, amount, operationID)
	return args.Error(0)
}

func (m *MockInventoryService) IncreasePartQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	args := m.Called(ctx, id, amount, operationID)
	return args.Error(0)
}

func (m *MockInventoryService) EnsureOrderStockDeducted(ctx context.Context, orderID int64, items []domain.OrderStockItem) (int, error) {
	args := m.Called(ctx, orderID, items)
	return args.Int(0), args.Error(1)
}

func (m *MockInventoryService) GetTotalEarnings(context.Context) (float64, error) {
	return 0, nil
}

func (m *MockInventoryService) UpdateEarningsForOrder(ctx context.Context, _ int64, amount float64) error {
	return m.UpdateEarnings(ctx, amount)
}

func (m *MockInventoryService) ReverseEarningsForOrder(context.Context, int64) error {
	return nil
}

func (m *MockInventoryService) UpdateEarnings(ctx context.Context, amount float64) error {
	args := m.Called(ctx, amount)
	return args.Error(0)
}

func (m *MockInventoryService) RenameSeller(context.Context, int64, string) ([]domain.Part, error) {
	return nil, nil
}

func (m *MockInventoryService) PartsForExport(context.Context) ([]domain.Part, error) {
	return nil, nil
}

func (m *MockInventoryService) ReindexAllParts(context.Context) error {
	return nil
}

func (m *MockInventoryService) SetMonthlySalesProvider(func(context.Context) ([]domain.MonthlySales, error)) {
}

// HandlersTestSuite - набор тестов для handlers
type HandlersTestSuite struct {
	suite.Suite
	mockService *MockInventoryService
	handler     *Handler
	router      *gin.Engine
}

func (suite *HandlersTestSuite) SetupTest() {
	gin.SetMode(gin.TestMode)
	suite.mockService = new(MockInventoryService)
	suite.handler = NewHandler(suite.mockService, nil, nil, nil)
	suite.router = gin.New()

	// Настраиваем маршруты
	suite.router.GET("/api/v1/inventory", suite.handler.GetInventoryHandler)
	suite.router.GET("/api/inventory", suite.handler.GetInventoryHandler)
	suite.router.POST("/api/addpart", suite.handler.AddPartHandler)
	suite.router.DELETE("/api/deletepart/:id", suite.handler.DeletePartHandler)
	suite.router.PUT("/api/updatepart/:id", suite.handler.UpdatePartHandler)
	suite.router.POST("/api/uploadpartphoto/:id", suite.handler.UploadPartPhotoHandler)
	suite.router.DELETE("/api/deletepartphoto/:id", suite.handler.DeletePartPhotoHandler)
	suite.router.POST("/api/markpartfordeletion/:id", suite.handler.MarkPartForDeletionHandler)
	suite.router.GET("/api/statistics", suite.handler.GetStatisticsHandler)
	suite.router.POST("/api/statistics/update-earnings", suite.handler.UpdateEarningsHandler)
	suite.router.DELETE("/api/admin/delete-zero-quantity-parts/:supplier_code", suite.handler.DeleteZeroQuantityPartsBySupplierHandler)
	suite.router.GET("/api/admin/supplier-codes", suite.handler.GetSupplierCodesHandler)
	suite.router.DELETE("/api/admin/bulk-delete-parts", suite.handler.BulkDeletePartsHandler)
	suite.router.PUT("/api/admin/bulk-update-parts", suite.handler.BulkUpdatePartsHandler)
	suite.router.GET("/api/v1/shelves", suite.handler.GetShelvesHandler)
	suite.router.POST("/api/v1/admin/shelves", suite.handler.CreateShelfHandler)
	suite.router.DELETE("/api/v1/admin/shelves/:id", suite.handler.DeleteShelfHandler)
}

func (suite *HandlersTestSuite) TearDownTest() {
	suite.mockService.AssertExpectations(suite.T())
}

// TestGetInventoryHandler - тест получения инвентаря
func (suite *HandlersTestSuite) TestGetInventoryHandler() {
	expectedParts := []domain.Part{
		{PartCore: domain.PartCore{ID: 1, Name: "Test Part", Quantity: 10}},
	}

	suite.mockService.On("GetInventoryWithCount", mock.Anything, mock.AnythingOfType("domain.InventoryQueryParams")).Return(domain.InventoryPage{Parts: expectedParts, Total: 1, Limit: 10}, nil)

	req, _ := http.NewRequest("GET", "/api/inventory?limit=10", nil)
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	var response []domain.Part
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), response, 1)
	assert.Equal(suite.T(), "Test Part", response[0].Name)
}

// TestGetInventoryV1Handler - тест получения инвентаря через /api/v1/inventory
func (suite *HandlersTestSuite) TestGetInventoryV1Handler() {
	expectedParts := []domain.Part{
		{PartCore: domain.PartCore{ID: 1, Name: "Test Part", Quantity: 10}},
	}

	suite.mockService.On("GetInventoryWithCount", mock.Anything, mock.MatchedBy(func(p domain.InventoryQueryParams) bool {
		return p.Cursor == "cur-1" && p.Limit == 10
	})).Return(domain.InventoryPage{
		Parts:      expectedParts,
		Total:      2,
		Limit:      10,
		NextCursor: "cur-2",
		HasMore:    true,
	}, nil).Once()

	req, _ := http.NewRequest("GET", "/api/v1/inventory?cursor=cur-1&limit=10", nil)
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	var response struct {
		Parts      []domain.Part `json:"parts"`
		Total      int           `json:"total"`
		Limit      int           `json:"limit"`
		NextCursor string        `json:"next_cursor"`
		HasMore    bool          `json:"has_more"`
	}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), response.Parts, 1)
	assert.Equal(suite.T(), "Test Part", response.Parts[0].Name)
	assert.Equal(suite.T(), 2, response.Total)
	assert.Equal(suite.T(), "cur-2", response.NextCursor)
	assert.True(suite.T(), response.HasMore)
}

func (suite *HandlersTestSuite) TestGetInventoryV1Handler_InvalidCursorReturnsBadRequest() {
	suite.mockService.On("GetInventoryWithCount", mock.Anything, mock.MatchedBy(func(p domain.InventoryQueryParams) bool {
		return p.Cursor == "invalid!"
	})).Return(domain.InventoryPage{}, domain.NewDomainError(domain.ErrValidation, "некорректный курсор пагинации")).Once()

	req, _ := http.NewRequest("GET", "/api/v1/inventory?cursor=invalid!", nil)
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusBadRequest, w.Code)
}

// TestAddPartHandler - тест добавления запчасти
func (suite *HandlersTestSuite) TestAddPartHandler() {
	newPart := &domain.Part{
		PartCore: domain.PartCore{
			Name:     "New Part",
			Quantity: 5,
			Price:    50.0,
		},
	}

	expectedResult := &domain.Part{
		PartCore: domain.PartCore{
			ID:       1,
			Name:     "New Part",
			Quantity: 5,
			Price:    50.0,
		},
	}

	suite.mockService.On("AddPart", mock.Anything, mock.AnythingOfType("*domain.Part")).Return(expectedResult, nil)

	partJSON, _ := json.Marshal(newPart)
	req, _ := http.NewRequest("POST", "/api/addpart", bytes.NewBuffer(partJSON))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusCreated, w.Code)

	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Часть добавлена успешно", response["message"])
	assert.Equal(suite.T(), float64(1), response["id"])
}

// TestAddPartHandler_InvalidJSON - тест с невалидным JSON
func (suite *HandlersTestSuite) TestAddPartHandler_InvalidJSON() {
	req, _ := http.NewRequest("POST", "/api/addpart", bytes.NewBufferString("invalid json"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusBadRequest, w.Code)
}

// TestUpdatePartHandler - тест обновления запчасти
func (suite *HandlersTestSuite) TestUpdatePartHandler() {
	updates := map[string]interface{}{
		"name":                   "Updated Name",
		"quantity":               20,
		"to_delete_at_formatted": "через 14 дней",
		"time_until_deletion":    "14d",
		"toDeleteAtFormatted":    "14d",
		"timeUntilDeletion":      "14d",
		"photoPreview":           "data:image/png;base64,...",
	}

	suite.mockService.On("UpdatePart", mock.Anything, int64(1), map[string]interface{}{"name": "Updated Name", "quantity": float64(20)}).Return(nil)

	updatesJSON, _ := json.Marshal(updates)
	req, _ := http.NewRequest("PUT", "/api/updatepart/1", bytes.NewBuffer(updatesJSON))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Часть обновлена успешно", response["message"])
}

// TestUpdatePartHandler_InvalidID - тест с невалидным ID
func (suite *HandlersTestSuite) TestUpdatePartHandler_InvalidID() {
	updates := map[string]interface{}{"name": "Test"}
	updatesJSON, _ := json.Marshal(updates)

	req, _ := http.NewRequest("PUT", "/api/updatepart/invalid", bytes.NewBuffer(updatesJSON))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusBadRequest, w.Code)
}

// TestDeletePartHandler - тест удаления запчасти
func (suite *HandlersTestSuite) TestDeletePartHandler() {
	suite.mockService.On("DeletePart", mock.Anything, int64(1)).Return(nil)
	suite.mockService.On("GetPartByID", mock.Anything, int64(1)).Return(&domain.Part{PartCore: domain.PartCore{Name: "Test Part"}}, nil)

	req, _ := http.NewRequest("DELETE", "/api/deletepart/1", nil)
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Запчасть удалена успешно", response["message"])
}

// TestGetStatisticsHandler - тест получения статистики
func (suite *HandlersTestSuite) TestGetStatisticsHandler() {
	expectedStats := domain.InventoryStatistics{
		TotalParts:    10,
		TotalQuantity: 50,
		TotalValue:    1000.0,
		TotalEarnings: 500.0,
		Categories: []domain.CategoryCount{
			{Name: "Category 1", Count: 5},
		},
	}

	suite.mockService.On("GetStatistics", mock.Anything).Return(expectedStats, nil)

	req, _ := http.NewRequest("GET", "/api/statistics", nil)
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	var response StatisticsResponse
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), 10, response.TotalParts)
	assert.Equal(suite.T(), 1000.0, response.TotalValue)
}

// TestBulkDeletePartsHandler - тест массового удаления
func (suite *HandlersTestSuite) TestBulkDeletePartsHandler() {
	ids := []int64{1, 2, 3}

	suite.mockService.On("BulkDeletePartsWithProto", mock.Anything, mock.Anything).Return(len(ids), nil)

	requestData := map[string]interface{}{"ids": ids}
	jsonData, _ := json.Marshal(requestData)

	req, _ := http.NewRequest("DELETE", "/api/admin/bulk-delete-parts", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Запчасти удалены успешно", response["message"])
}

// TestMarkPartForDeletionHandler - тест отметки для удаления
func (suite *HandlersTestSuite) TestMarkPartForDeletionHandler() {
	suite.mockService.On("MarkPartForDeletion", mock.Anything, int64(1)).Return(nil)

	req, _ := http.NewRequest("POST", "/api/markpartfordeletion/1", nil)
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Часть отмечена для удаления через 14 дней", response["message"])
}

// TestUploadPartPhotoHandler - тест загрузки фото
func (suite *HandlersTestSuite) TestUploadPartPhotoHandler() {
	suite.mockService.On("UploadPartPhoto", mock.Anything, int64(1), mock.Anything).Return("uploads/photo.jpg", nil)
	suite.mockService.On("GetPartByID", mock.Anything, int64(1)).Return(&domain.Part{PartCore: domain.PartCore{Photos: []string{"uploads/photo.jpg"}}}, nil)

	req, _ := http.NewRequest("POST", "/api/uploadpartphoto/1", nil)
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Фото загружено успешно", response["message"])
	assert.Equal(suite.T(), "uploads/photo.jpg", response["photo"])
}

// TestDeletePartPhotoHandler - тест удаления фото
func (suite *HandlersTestSuite) TestDeletePartPhotoHandler() {
	suite.mockService.On("DeletePartPhoto", mock.Anything, int64(1), "").Return(nil)

	req, _ := http.NewRequest("DELETE", "/api/deletepartphoto/1", nil)
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Фото удалено успешно", response["message"])
}

// TestBulkUpdatePartsHandler - тест массового обновления
func (suite *HandlersTestSuite) TestBulkUpdatePartsHandler() {
	updates := []map[string]interface{}{
		{"id": 1, "name": "Updated Part", "to_delete_at_formatted": "ignored", "photoPreview": "ignored"},
	}

	suite.mockService.On("BulkUpdateParts", mock.Anything, mock.MatchedBy(func(req *partsv1.BulkUpdatePartsRequest) bool {
		if len(req.GetParts()) != 1 {
			return false
		}
		fields := req.GetParts()[0].GetFields()
		_, hasFormatted := fields["to_delete_at_formatted"]
		_, hasPreview := fields["photoPreview"]
		return fields["name"] == "Updated Part" && !hasFormatted && !hasPreview
	})).Return(1, nil)

	jsonData, _ := json.Marshal(updates)

	req, _ := http.NewRequest("PUT", "/api/admin/bulk-update-parts", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Запчасти обновлены успешно", response["message"])
	assert.Equal(suite.T(), float64(1), response["updated_count"])
}

// TestDeleteZeroQuantityPartsBySupplierHandler - тест удаления по поставщику
func (suite *HandlersTestSuite) TestDeleteZeroQuantityPartsBySupplierHandler() {
	suite.mockService.On("DeleteZeroQuantityPartsBySupplier", mock.Anything, "SUP001").Return(int64(5), nil)

	req, _ := http.NewRequest("DELETE", "/api/admin/delete-zero-quantity-parts/SUP001", nil)
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Запчасти с нулевым количеством удалены", response["message"])
	assert.Equal(suite.T(), float64(5), response["deleted_count"])
}

// TestGetSupplierCodesHandler - тест получения кодов поставщиков
func (suite *HandlersTestSuite) TestGetSupplierCodesHandler() {
	expectedCodes := []string{"SUP001", "SUP002"}

	suite.mockService.On("GetSupplierCodes", mock.Anything).Return(expectedCodes, nil)

	req, _ := http.NewRequest("GET", "/api/admin/supplier-codes", nil)
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)

	codesInterface := response["supplier_codes"].([]interface{})
	var codes []string
	for _, code := range codesInterface {
		codes = append(codes, code.(string))
	}
	assert.Equal(suite.T(), expectedCodes, codes)
}

// TestUpdateEarningsHandler - тест обновления заработка
func (suite *HandlersTestSuite) TestUpdateEarningsHandler() {
	reqData := map[string]float64{"amount": 100.0}
	jsonData, _ := json.Marshal(reqData)

	suite.mockService.On("UpdateEarnings", mock.Anything, 100.0).Return(nil)

	req, _ := http.NewRequest("POST", "/api/statistics/update-earnings", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Заработок обновлен", response["message"])
}

// TestGetShelvesHandler - тест получения полок склада
func (suite *HandlersTestSuite) TestGetShelvesHandler() {
	expectedShelves := []domain.Shelf{
		{ID: 1, Name: "Полка 1"},
		{ID: 2, Name: "Полка 2"},
	}
	suite.mockService.On("GetShelves", mock.Anything).Return(expectedShelves, nil)

	req, _ := http.NewRequest("GET", "/api/v1/shelves", nil)
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)
	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.NotNil(suite.T(), response["shelves"])
}

// TestCreateShelfHandler - тест создания полки склада
func (suite *HandlersTestSuite) TestCreateShelfHandler() {
	shelf := &domain.Shelf{ID: 10, Name: "Стеллаж А"}
	suite.mockService.On("CreateShelf", mock.Anything, "Стеллаж А").Return(shelf, nil)

	body := []byte(`{"name":"Стеллаж А"}`)
	req, _ := http.NewRequest("POST", "/api/v1/admin/shelves", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)
	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Полка успешно создана", response["message"])
}

// TestDeleteShelfHandler - тест удаления полки склада
func (suite *HandlersTestSuite) TestDeleteShelfHandler() {
	suite.mockService.On("DeleteShelf", mock.Anything, int64(10)).Return(nil)

	req, _ := http.NewRequest("DELETE", "/api/v1/admin/shelves/10", nil)
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)
	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Полка успешно удалена", response["message"])
}

// TestRunSuite - запуск всех тестов handlers
func TestHandlersTestSuite(t *testing.T) {
	suite.Run(t, new(HandlersTestSuite))
}

func TestSetupRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	mockService := new(MockInventoryService)
	mockService.On("GetInventory", mock.Anything, mock.AnythingOfType("domain.InventoryQueryParams")).Return([]domain.Part{}, nil)
	handler := &Handler{inventoryService: mockService}
	assert.NotPanics(t, func() {
		SetupRoutes(r, handler)
	})

	// Test health endpoint
	req, _ := http.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	// Test /api/v1/inventory
	req2, _ := http.NewRequest("GET", "/api/v1/inventory", nil)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	assert.Equal(t, http.StatusOK, w2.Code)
}

func TestSetupRoutes_RBAC(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	mockService := new(MockInventoryService)
	handler := &Handler{inventoryService: mockService}
	SetupRoutes(r, handler)

	t.Run("Unauthenticated mutation returns 401", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, "/api/v1/parts", bytes.NewBufferString(`{"name":"X"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("Unauthenticated admin endpoint returns 401", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodDelete, "/api/v1/admin/shelves/1", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("Unknown role returns 403 on mutation", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, "/api/v1/parts", bytes.NewBufferString(`{"name":"X"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", "1")
		req.Header.Set("X-User-Role", "guest")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusForbidden, w.Code)
	})

	t.Run("Operator forbidden on admin endpoint", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodDelete, "/api/v1/admin/shelves/1", nil)
		req.Header.Set("X-User-ID", "1")
		req.Header.Set("X-User-Role", "operator")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusForbidden, w.Code)
	})

	t.Run("Admin allowed on admin endpoint", func(t *testing.T) {
		mockService.On("DeleteShelf", mock.Anything, int64(1)).Return(nil).Once()
		req, _ := http.NewRequest(http.MethodDelete, "/api/v1/admin/shelves/1", nil)
		req.Header.Set("X-User-ID", "1")
		req.Header.Set("X-User-Role", "admin")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
		mockService.AssertExpectations(t)
	})
}
