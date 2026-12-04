package handler

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"avtoplaneta/pkg/logger"
	"parts-service/internal/domain"
)

// GetInventoryHandler получает список запчастей с фильтрами
func (h *Handler) GetInventoryHandler(c *gin.Context) {
	queryParams := domain.InventoryQueryParams{
		Search:             c.Query("search"),
		Category:           c.Query("category"),
		Brand:              c.Query("brand"),
		Model:              c.Query("model"),
		Location:           c.Query("location"),
		Address:            c.Query("address"),
		Salesman:           c.Query("salesman"),
		Status:             c.Query("status"),
		HasPhoto:           c.Query("hasPhoto"),
		Number:             c.Query("number"),
		OEMCode:            c.Query("oem_code"),
		VIN:                c.Query("vin"),
		BodyBrand:          c.Query("body_brand"),
		EngineBrand:        c.Query("engine_brand"),
		CarReleaseDate:     c.Query("car_release_date"),
		CarReleasePeriod:   c.Query("car_release_period"),
		Transmission:       c.Query("transmission"),
		Drive:              c.Query("drive"),
		Condition:          c.Query("condition"),
		Manufacturer:       c.Query("manufacturer"),
		Defect:             c.Query("defect"),
		Color:              c.Query("color"),
		MinPrice:           c.Query("min_price"),
		MaxPrice:           c.Query("max_price"),
		MinQuantity:        c.Query("min_quantity"),
		MaxQuantity:        c.Query("max_quantity"),
		FrontRear:          c.Query("front_rear"),
		LeftRight:          c.Query("left_right"),
		TopBottom:          c.Query("top_bottom"),
		ManufacturerCode:   c.Query("manufacturer_code"),
		SupplierCode:       c.Query("supplier_code"),
		TransmissionModel:  c.Query("transmission_model"),
		WearPercentage:     c.Query("wear_percentage"),
		Season:             c.Query("season"),
		Diameter:           c.Query("diameter"),
		Width:              c.Query("width"),
		Profile:            c.Query("profile"),
		TireQuantity:       c.Query("tire_quantity"),
		Drilling:           c.Query("drilling"),
		Offset:             c.Query("offset"),
		CenterHoleDiameter: c.Query("center_hole_diameter"),
		TireModel:          c.Query("tire_model"),
		Cursor:             strings.TrimSpace(c.Query("cursor")),
	}

	limit, err := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if err != nil || limit < 1 {
		limit = 50
	}
	if limit > 1000 {
		limit = 1000
	}
	queryParams.Limit = limit

	ctx := c.Request.Context()
	page, err := h.inventoryService.GetInventoryWithCount(ctx, queryParams)
	if err != nil {
		if errors.Is(err, domain.ErrValidation) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		slog.ErrorContext(ctx, "GetInventory failed", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось получить инвентарь"})
		return
	}

	parts := page.Parts
	if parts == nil {
		parts = []domain.Part{}
	}

	if strings.HasPrefix(c.Request.URL.Path, "/api/v1") {
		c.JSON(http.StatusOK, gin.H{
			"parts":       parts,
			"total":       page.Total,
			"limit":       page.Limit,
			"next_cursor": page.NextCursor,
			"has_more":    page.HasMore,
		})
		return
	}

	c.JSON(http.StatusOK, parts)
}

// AddPartHandler добавляет новую запчасть
func (h *Handler) AddPartHandler(c *gin.Context) {
	var part domain.Part
	if err := c.ShouldBindJSON(&part); err != nil {
		slog.WarnContext(c.Request.Context(), "Invalid JSON in AddPart", logger.Err(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный формат данных"})
		return
	}

	slog.DebugContext(c.Request.Context(), "Received part data", slog.String("part_name", part.Name))

	ctx := c.Request.Context()
	createdPart, err := h.inventoryService.AddPart(ctx, &part)
	if err != nil {
		if errors.Is(err, domain.ErrValidation) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		slog.ErrorContext(ctx, "AddPart failed", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось добавить запчасть"})
		return
	}

	// Логируем создание запчасти
	partID := createdPart.ID
	h.logUserActivity(c, "create_part", "part", fmt.Sprintf("Created part: %s (ID: %d, Category: %s, Quantity: %d, Price: %.2f)", part.Name, partID, part.Category, part.Quantity, part.Price), &partID)

	c.JSON(http.StatusCreated, gin.H{
		"message": "Часть добавлена успешно",
		"id":      createdPart.ID,
	})
}

// DuplicatePartHandler дублирует запчасть по ID без фото
func (h *Handler) DuplicatePartHandler(c *gin.Context) {
	partIDStr := c.Param("id")
	partID, err := strconv.ParseInt(partIDStr, 10, 64)
	if err != nil || partID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный ID части"})
		return
	}

	ctx := c.Request.Context()
	duplicatedPart, err := h.inventoryService.DuplicatePart(ctx, partID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, domain.ErrPartNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Запчасть не найдена"})
			return
		}
		slog.ErrorContext(ctx, "DuplicatePart failed", logger.Err(err), slog.Int64("part_id", partID))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось продублировать часть"})
		return
	}

	// Логируем дублирование запчасти
	newID := duplicatedPart.ID
	h.logUserActivity(c, "duplicate_part", "part", fmt.Sprintf("Duplicated part from ID %d to new ID %d: %s", partID, newID, duplicatedPart.Name), &newID)

	c.JSON(http.StatusCreated, duplicatedPart)
}

// UpdatePartHandler обновляет запчасть по ID
func (h *Handler) UpdatePartHandler(c *gin.Context) {
	partIDStr := c.Param("id")
	partID, err := strconv.ParseInt(partIDStr, 10, 64)
	if err != nil || partID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный ID части"})
		return
	}

	var updateData map[string]interface{}
	if err := c.ShouldBindJSON(&updateData); err != nil {
		slog.WarnContext(c.Request.Context(), "Invalid JSON in UpdatePart", logger.Err(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный формат данных"})
		return
	}
	sanitizePartUpdatePayload(updateData)

	slog.DebugContext(c.Request.Context(), "Received updates for part", slog.Int64("part_id", partID), slog.Any("updates", updateData))

	ctx := c.Request.Context()
	if err := h.inventoryService.UpdatePart(ctx, partID, updateData); err != nil {
		if errors.Is(err, domain.ErrValidation) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, domain.ErrPartNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Запчасть не найдена"})
			return
		}
		slog.ErrorContext(ctx, "UpdatePart failed", slog.Int64("part_id", partID), logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось обновить часть"})
		return
	}

	// Логируем обновление запчасти
	h.logUserActivity(c, "update_part", "part", fmt.Sprintf("Updated part ID: %d with fields: %v", partID, getUpdatedFields(updateData)), &partID)

	c.JSON(http.StatusOK, gin.H{"message": "Часть обновлена успешно"})
}

// DeletePartHandler удаляет запчасть по ID
func (h *Handler) DeletePartHandler(c *gin.Context) {
	idStr := c.Param("id")
	partID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || partID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный ID части"})
		return
	}

	ctx := c.Request.Context()
	part, _ := h.inventoryService.GetPartByID(ctx, partID)
	partName := "Unknown"
	if part != nil && part.Name != "" {
		partName = part.Name
	}

	if err := h.inventoryService.DeletePart(ctx, partID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, domain.ErrPartNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Запчасть не найдена"})
			return
		}
		slog.ErrorContext(ctx, "DeletePart failed", slog.Int64("part_id", partID), logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось удалить часть"})
		return
	}

	// Логируем удаление запчасти
	h.logUserActivity(c, "delete_part", "part", fmt.Sprintf("Deleted part: %s (ID: %d)", partName, partID), &partID)

	c.JSON(http.StatusOK, gin.H{"message": "Запчасть удалена успешно"})
}

// MarkPartForDeletionHandler отмечает запчасть для удаления
func (h *Handler) MarkPartForDeletionHandler(c *gin.Context) {
	idStr := c.Param("id")
	partID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || partID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный ID части"})
		return
	}

	ctx := c.Request.Context()
	if err := h.inventoryService.MarkPartForDeletion(ctx, partID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, domain.ErrPartNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Запчасть не найдена"})
			return
		}
		slog.ErrorContext(ctx, "MarkPartForDeletion failed", slog.Int64("part_id", partID), logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось отметить часть для удаления"})
		return
	}

	// Логируем отметку для удаления
	h.logUserActivity(c, "mark_part_for_deletion", "part", fmt.Sprintf("Marked part ID: %d for deletion", partID), &partID)

	c.JSON(http.StatusOK, gin.H{
		"message": "Часть отмечена для удаления через 14 дней",
	})
}

// GetPartByIDHandler получает запчасть по ID
func (h *Handler) GetPartByIDHandler(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный ID запчасти"})
		return
	}

	ctx := c.Request.Context()
	part, err := h.inventoryService.GetPartByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, domain.ErrPartNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Запчасть не найдена"})
			return
		}
		slog.ErrorContext(ctx, "GetPartByID failed", slog.Int64("part_id", id), logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось получить запчасть"})
		return
	}

	c.JSON(http.StatusOK, part)
}
