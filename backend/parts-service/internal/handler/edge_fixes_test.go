package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"parts-service/internal/catalog"
	"parts-service/internal/domain"
	"parts-service/internal/service"
)

func TestBulkHandlers_MapValidationErrorsTo400(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("BulkDelete returns 400 when confirmation required", func(t *testing.T) {
		mockSvc := new(MockInventoryService)
		h := NewHandler(mockSvc, nil, nil, nil)
		router := gin.New()
		router.POST("/api/parts/bulk-delete", h.BulkDeletePartsHandler)

		mockSvc.On("BulkDeletePartsWithProto", mock.Anything, mock.Anything).
			Return(0, service.ErrEntireCatalogConfirmationRequired).Once()

		req := httptest.NewRequest(http.MethodPost, "/api/parts/bulk-delete", bytes.NewBufferString(`{"scope":{"type":"BULK_SCOPE_TYPE_FILTER"}}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		mockSvc.AssertExpectations(t)
	})

	t.Run("BulkUpdate returns 400 on ErrValidation", func(t *testing.T) {
		mockSvc := new(MockInventoryService)
		h := NewHandler(mockSvc, nil, nil, nil)
		router := gin.New()
		router.PUT("/api/parts/bulk-update", h.BulkUpdatePartsHandler)

		mockSvc.On("BulkUpdateParts", mock.Anything, mock.Anything).
			Return(0, domain.NewDomainError(domain.ErrValidation, "цена не может быть отрицательной")).Once()

		req := httptest.NewRequest(http.MethodPut, "/api/parts/bulk-update", bytes.NewBufferString(`[{"id":1,"price":-10}]`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		mockSvc.AssertExpectations(t)
	})
}

func TestCreateDefectReportHandler_AuthAndAntiSpoofing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cat, err := catalog.LoadPartCatalog()
	require.NoError(t, err)

	t.Run("preserves authenticated X-User-ID even when X-User-Name is empty", func(t *testing.T) {
		recordingSvc := &recordingInventoryService{}
		h := NewHandler(recordingSvc, cat, nil, service.NewDefectReportWorkflow(cat, recordingSvc))
		router := gin.New()
		router.POST("/api/defect-reports", h.CreateDefectReportHandler)

		body, err := json.Marshal(map[string]any{
			"brand": "Toyota",
			"model": "Camry",
			"year":  2018,
			"selectedParts": []map[string]any{
				{"name": "Капот", "category": "Кузов снаружи"},
			},
		})
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodPost, "/api/defect-reports", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", "42")
		req.Header.Set("X-User-Email", "manager@avtoplaneta.local")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		created := recordingSvc.snapshot()
		require.Len(t, created, 1)
		assert.Equal(t, int64(42), created[0].SellerID)
		assert.Equal(t, "manager@avtoplaneta.local", created[0].Salesman)
	})

	t.Run("prevents unauthenticated seller_id spoofing via JSON body", func(t *testing.T) {
		recordingSvc := &recordingInventoryService{}
		h := NewHandler(recordingSvc, cat, nil, service.NewDefectReportWorkflow(cat, recordingSvc))
		router := gin.New()
		router.POST("/api/defect-reports", h.CreateDefectReportHandler)

		body, err := json.Marshal(map[string]any{
			"brand":       "BMW",
			"model":       "X5",
			"year":        2019,
			"seller_id":   999,
			"seller_name": "Attacker",
			"selectedParts": []map[string]any{
				{"name": "Фара", "category": "Оптика"},
			},
		})
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodPost, "/api/defect-reports", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		created := recordingSvc.snapshot()
		require.Len(t, created, 1)
		assert.Equal(t, int64(1), created[0].SellerID)
		assert.Equal(t, "System", created[0].Salesman)
	})
}

func TestPhotoHandlers_ErrorStatusMapping(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mockSvc := new(MockInventoryService)
	h := NewHandler(mockSvc, nil, nil, nil)
	router := gin.New()
	router.POST("/api/parts/:id/photo", h.UploadPartPhotoHandler)
	router.DELETE("/api/parts/:id/photo", h.DeletePartPhotoHandler)

	mockSvc.On("UploadPartPhoto", mock.Anything, int64(999), mock.Anything).
		Return("", fmt.Errorf("не найдено: %w", domain.ErrPartNotFound)).Once()
	reqUpload := httptest.NewRequest(http.MethodPost, "/api/parts/999/photo", nil)
	wUpload := httptest.NewRecorder()
	router.ServeHTTP(wUpload, reqUpload)
	assert.Equal(t, http.StatusNotFound, wUpload.Code)

	mockSvc.On("DeletePartPhoto", mock.Anything, int64(10), "/uploads/missing.jpg").
		Return(domain.NewDomainError(domain.ErrValidation, "фото не найдено в массиве")).Once()
	reqDelVal := httptest.NewRequest(http.MethodDelete, "/api/parts/10/photo?photo=/uploads/missing.jpg", nil)
	wDelVal := httptest.NewRecorder()
	router.ServeHTTP(wDelVal, reqDelVal)
	assert.Equal(t, http.StatusBadRequest, wDelVal.Code)

	mockSvc.On("DeletePartPhoto", mock.Anything, int64(999), "").
		Return(fmt.Errorf("не найдено: %w", domain.ErrPartNotFound)).Once()
	reqDelNF := httptest.NewRequest(http.MethodDelete, "/api/parts/999/photo", nil)
	wDelNF := httptest.NewRecorder()
	router.ServeHTTP(wDelNF, reqDelNF)
	assert.Equal(t, http.StatusNotFound, wDelNF.Code)

	mockSvc.AssertExpectations(t)
}

func TestGetPartByIDHandler_ErrorStatusMapping(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("returns 404 on pgx.ErrNoRows", func(t *testing.T) {
		mockSvc := new(MockInventoryService)
		h := NewHandler(mockSvc, nil, nil, nil)
		router := gin.New()
		router.GET("/api/v1/parts/item/:id", h.GetPartByIDHandler)

		mockSvc.On("GetPartByID", mock.Anything, int64(999999)).
			Return((*domain.Part)(nil), fmt.Errorf("part 999999 not found: %w", pgx.ErrNoRows)).Once()

		req := httptest.NewRequest(http.MethodGet, "/api/v1/parts/item/999999", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusNotFound, w.Code)
		mockSvc.AssertExpectations(t)
	})

	t.Run("returns 500 on database failure instead of masking as 404", func(t *testing.T) {
		mockSvc := new(MockInventoryService)
		h := NewHandler(mockSvc, nil, nil, nil)
		router := gin.New()
		router.GET("/api/v1/parts/item/:id", h.GetPartByIDHandler)

		mockSvc.On("GetPartByID", mock.Anything, int64(12345)).
			Return((*domain.Part)(nil), errors.New("FATAL: sorry, too many clients already (SQLSTATE 53300)")).Once()

		req := httptest.NewRequest(http.MethodGet, "/api/v1/parts/item/12345", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
		mockSvc.AssertExpectations(t)
	})
}
