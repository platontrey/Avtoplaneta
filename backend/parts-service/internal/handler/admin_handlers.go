package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	partsv1 "avtoplaneta/gen/parts/v1"
	"avtoplaneta/pkg/logger"
	"google.golang.org/protobuf/encoding/protojson"
	"parts-service/internal/domain"
	"parts-service/internal/service"
)

func parseBulkDeleteLegacyJSON(bodyBytes []byte) (*partsv1.BulkDeletePartsRequest, error) {
	var requestData struct {
		IDs                  []int64 `json:"ids"`
		ConfirmEntireCatalog bool    `json:"confirm_entire_catalog"`
	}
	if err := json.Unmarshal(bodyBytes, &requestData); err != nil {
		return nil, err
	}
	if len(requestData.IDs) == 0 {
		return nil, errors.New("empty id list")
	}
	return &partsv1.BulkDeletePartsRequest{
		Ids:                  requestData.IDs,
		ConfirmEntireCatalog: requestData.ConfirmEntireCatalog,
	}, nil
}

func parseLegacyUpdateItem(item map[string]interface{}) *partsv1.BulkUpdatePartData {
	partData := &partsv1.BulkUpdatePartData{
		Fields: make(map[string]string),
	}
	for k, v := range item {
		if k == "id" {
			switch idVal := v.(type) {
			case float64:
				partData.Id = int64(idVal)
			case int64:
				partData.Id = idVal
			case int:
				partData.Id = int64(idVal)
			}
			continue
		}
		if isUIOnlyPartField(k) {
			continue
		}
		partData.Fields[k] = fmt.Sprintf("%v", v)
	}
	return partData
}

func parseBulkUpdateLegacyJSON(bodyBytes []byte) ([]*partsv1.BulkUpdatePartData, error) {
	var legacyUpdates []map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &legacyUpdates); err != nil {
		return nil, err
	}
	if len(legacyUpdates) == 0 {
		return nil, errors.New("empty legacy update list")
	}
	parts := make([]*partsv1.BulkUpdatePartData, len(legacyUpdates))
	for i, item := range legacyUpdates {
		parts[i] = parseLegacyUpdateItem(item)
	}
	return parts, nil
}

// BulkDeletePartsHandler удаляет несколько запчастей
func (h *Handler) BulkDeletePartsHandler(c *gin.Context) {
	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "BulkDeletePartsHandler: Failed to read request body", logger.Err(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Не удалось прочитать тело запроса"})
		return
	}

	protoReq := &partsv1.BulkDeletePartsRequest{}
	unmarshaler := protojson.UnmarshalOptions{DiscardUnknown: true}
	if err := unmarshaler.Unmarshal(bodyBytes, protoReq); err != nil {
		legacyReq, errLegacy := parseBulkDeleteLegacyJSON(bodyBytes)
		if errLegacy != nil {
			slog.ErrorContext(c.Request.Context(), "BulkDeletePartsHandler: Failed to unmarshal request", logger.Err(err))
			c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный формат данных"})
			return
		}
		protoReq = legacyReq
	}

	ctx := c.Request.Context()
	deletedCount, err := h.inventoryService.BulkDeletePartsWithProto(ctx, protoReq)
	if err != nil {
		if errors.Is(err, domain.ErrValidation) || errors.Is(err, service.ErrEntireCatalogConfirmationRequired) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		slog.ErrorContext(ctx, "BulkDeletePartsHandler: Failed to bulk delete parts", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось удалить запчасти"})
		return
	}

	// Логируем массовое удаление
	h.logUserActivity(c, "bulk_delete_parts", "part", fmt.Sprintf("Bulk deleted %d parts", deletedCount), nil)

	slog.InfoContext(ctx, "BulkDeletePartsHandler: Successfully deleted parts", slog.Int("deleted_count", deletedCount))
	c.JSON(http.StatusOK, gin.H{
		"message":       "Запчасти удалены успешно",
		"deleted_count": deletedCount,
	})
}

// BulkUpdatePartsHandler обновляет несколько запчастей
func (h *Handler) BulkUpdatePartsHandler(c *gin.Context) {
	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "BulkUpdatePartsHandler: Failed to read request body", logger.Err(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Не удалось прочитать тело запроса"})
		return
	}

	var protoReq partsv1.BulkUpdatePartsRequest
	unmarshaler := protojson.UnmarshalOptions{DiscardUnknown: true}
	if err := unmarshaler.Unmarshal(bodyBytes, &protoReq); err != nil {
		legacyParts, errLegacy := parseBulkUpdateLegacyJSON(bodyBytes)
		if errLegacy != nil {
			slog.WarnContext(c.Request.Context(), "BulkUpdatePartsHandler: Invalid Protobuf request payload", logger.Err(err))
			c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный формат данных"})
			return
		}
		protoReq.Parts = legacyParts
	}

	if protoReq.GetScope() == nil && len(protoReq.GetParts()) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Не указана область выборки (scope) для обновления"})
		return
	}

	ctx := c.Request.Context()
	updatedCount, err := h.inventoryService.BulkUpdateParts(ctx, &protoReq)
	if err != nil {
		if errors.Is(err, domain.ErrValidation) || errors.Is(err, service.ErrEntireCatalogConfirmationRequired) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		slog.ErrorContext(ctx, "BulkUpdatePartsHandler: Failed to bulk update parts", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось обновить запчасти"})
		return
	}

	h.logUserActivity(c, "bulk_update_parts", "part", fmt.Sprintf("Bulk updated %d parts", updatedCount), nil)
	slog.InfoContext(ctx, "BulkUpdatePartsHandler: Successfully updated parts", slog.Int("updated_count", updatedCount))
	c.JSON(http.StatusOK, gin.H{
		"message":       "Запчасти обновлены успешно",
		"updated_count": updatedCount,
	})
}

// DeleteZeroQuantityPartsBySupplierHandler удаляет запчасти с нулевым количеством по поставщику
func (h *Handler) DeleteZeroQuantityPartsBySupplierHandler(c *gin.Context) {
	supplierCode := strings.TrimSpace(c.Param("supplier_code"))
	if supplierCode == "" {
		supplierCode = strings.TrimSpace(c.Query("supplier_code"))
	}
	if supplierCode == "" {
		var body struct {
			SupplierCode string `json:"supplier_code"`
		}
		if err := c.ShouldBindJSON(&body); err == nil {
			supplierCode = strings.TrimSpace(body.SupplierCode)
		}
	}
	if supplierCode == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Не указан код поставки"})
		return
	}

	ctx := c.Request.Context()
	slog.DebugContext(ctx, "DeleteZeroQuantityPartsBySupplierHandler started", slog.String("supplier_code", supplierCode))

	deletedCount, err := h.inventoryService.DeleteZeroQuantityPartsBySupplier(ctx, supplierCode)
	if err != nil {
		slog.ErrorContext(ctx, "DeleteZeroQuantityPartsBySupplierHandler: error deleting parts", slog.String("supplier_code", supplierCode), logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось удалить запчасти"})
		return
	}

	slog.InfoContext(ctx, "DeleteZeroQuantityPartsBySupplierHandler: successfully deleted parts", slog.Int64("deleted_count", deletedCount), slog.String("supplier_code", supplierCode))

	// Логируем массовое удаление запчастей с quantity=0
	h.logUserActivity(c, "delete_zero_quantity_parts", "part", fmt.Sprintf("Deleted %d zero-quantity parts for supplier code: %s", deletedCount, supplierCode), nil)

	c.JSON(http.StatusOK, gin.H{
		"message":       "Запчасти с нулевым количеством удалены",
		"deleted_count": deletedCount,
	})
}

// GetSupplierCodesHandler получает коды поставщиков
func (h *Handler) GetSupplierCodesHandler(c *gin.Context) {
	ctx := c.Request.Context()
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate")

	var batches []domain.SupplierBatchInfo
	if batchProvider, ok := h.inventoryService.(interface {
		GetSupplierBatches(ctx context.Context) ([]domain.SupplierBatchInfo, error)
	}); ok {
		var err error
		batches, err = batchProvider.GetSupplierBatches(ctx)
		if err != nil {
			slog.ErrorContext(ctx, "Handler: GetSupplierBatches failed", logger.Err(err))
		}
	}

	codes, err := h.inventoryService.GetSupplierCodes(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Handler: GetSupplierCodes failed", logger.Err(err))
		codes = []string{}
	}

	if len(batches) == 0 && len(codes) > 0 {
		batches = make([]domain.SupplierBatchInfo, 0, len(codes))
		for _, code := range codes {
			batches = append(batches, domain.SupplierBatchInfo{Code: code, Label: code})
		}
	}
	if batches == nil {
		batches = []domain.SupplierBatchInfo{}
	}
	if codes == nil {
		codes = []string{}
	}

	c.JSON(http.StatusOK, gin.H{
		"supplier_codes": codes,
		"codes":          codes,
		"batches":        batches,
	})
}

// GetShelvesHandler возвращает список складских полок
func (h *Handler) GetShelvesHandler(c *gin.Context) {
	ctx := c.Request.Context()
	c.Header("Cache-Control", "no-cache")

	shelves, err := h.inventoryService.GetShelves(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Handler: GetShelves failed", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось загрузить список полок"})
		return
	}
	if shelves == nil {
		shelves = []domain.Shelf{}
	}

	c.JSON(http.StatusOK, gin.H{
		"shelves": shelves,
	})
}

// CreateShelfHandler добавляет новую складскую полку
func (h *Handler) CreateShelfHandler(c *gin.Context) {
	var req struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный формат запроса"})
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Название полки не может быть пустым"})
		return
	}

	ctx := c.Request.Context()
	shelf, err := h.inventoryService.CreateShelf(ctx, name)
	if err != nil {
		slog.ErrorContext(ctx, "Handler: CreateShelf failed", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось создать полку"})
		return
	}

	h.logUserActivity(c, "create_shelf", "shelf", fmt.Sprintf("Создана полка: %s (id: %d)", shelf.Name, shelf.ID), nil)

	c.JSON(http.StatusOK, gin.H{
		"message": "Полка успешно создана",
		"shelf":   shelf,
	})
}

// DeleteShelfHandler удаляет складскую полку
func (h *Handler) DeleteShelfHandler(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Некорректный ID полки"})
		return
	}

	ctx := c.Request.Context()
	if err := h.inventoryService.DeleteShelf(ctx, id); err != nil {
		slog.ErrorContext(ctx, "Handler: DeleteShelf failed", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось удалить полку"})
		return
	}

	h.logUserActivity(c, "delete_shelf", "shelf", fmt.Sprintf("Удалена полка id: %d", id), nil)

	c.JSON(http.StatusOK, gin.H{
		"message": "Полка успешно удалена",
		"id":      id,
	})
}
