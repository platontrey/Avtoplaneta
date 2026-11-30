package handler

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"avtoplaneta/pkg/authcontext"
	"avtoplaneta/pkg/logger"
	"parts-service/internal/catalog"
	"parts-service/internal/domain"
	"parts-service/internal/service"
)

type DefectReportPreviewResponse struct {
	CatalogVersion string                   `json:"catalog_version"`
	Total          int                      `json:"total"`
	Parts          []catalog.DefectReportPart `json:"parts"`
}

// PreviewDefectReportHandler возвращает ровно тот набор запчастей, который будет позже создан.
func (h *Handler) PreviewDefectReportHandler(c *gin.Context) {
	var report catalog.DefectReportRequest
	if err := c.ShouldBindJSON(&report); err != nil {
		slog.WarnContext(c.Request.Context(), "Invalid JSON in PreviewDefectReport", logger.Err(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный формат данных дефектной ведомости"})
		return
	}

	prepared, err := h.defectReports.Preview(c.Request.Context(), report)
	if err != nil {
		if errors.Is(err, domain.ErrValidation) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		slog.ErrorContext(c.Request.Context(), "PreviewDefectReport failed", logger.Err(err))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Сервис дефектных ведомостей временно недоступен"})
		return
	}

	c.JSON(http.StatusOK, DefectReportPreviewResponse{
		CatalogVersion: prepared.CatalogVersion,
		Total:          len(prepared.SelectedParts),
		Parts:          prepared.SelectedParts,
	})
}

// CreateDefectReportHandler обрабатывает дефектную ведомость
func (h *Handler) CreateDefectReportHandler(c *gin.Context) {
	var defectReportData catalog.DefectReportRequest

	if err := c.ShouldBindJSON(&defectReportData); err != nil {
		slog.WarnContext(c.Request.Context(), "Invalid JSON in createDefectReport", logger.Err(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный формат данных дефектной ведомости"})
		return
	}

	if user, ok := authcontext.FromRequest(c.Request); ok {
		defectReportData.SellerID = user.ID
		sellerName := strings.TrimSpace(user.Name)
		if sellerName == "" {
			sellerName = strings.TrimSpace(user.Email)
		}
		if sellerName == "" {
			sellerName = "System"
		}
		defectReportData.SellerName = sellerName
	} else {
		// Не позволяем неаутентифицированному клиенту подменять seller_id / seller_name через тело JSON.
		defectReportData.SellerID = 1
		defectReportData.SellerName = "System"
	}

	if defectReportData.IdempotencyKey == "" {
		if key := c.GetHeader("Idempotency-Key"); key != "" {
			defectReportData.IdempotencyKey = key
		} else if key := c.GetHeader("X-Idempotency-Key"); key != "" {
			defectReportData.IdempotencyKey = key
		}
	}

	createdParts, err := h.defectReports.Create(c.Request.Context(), &defectReportData, true)
	if err != nil {
		if errors.Is(err, domain.ErrValidation) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		slog.ErrorContext(c.Request.Context(), "Failed to process defect report", logger.Err(err))
		if service.DefectReportUnavailable(err) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Сервис дефектных ведомостей временно недоступен"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось обработать дефектную ведомость"})
		return
	}
	slog.InfoContext(c.Request.Context(), "Created defect report",
		slog.String("brand", defectReportData.Brand),
		slog.String("model", defectReportData.Model),
		slog.Int("year", defectReportData.Year),
		slog.Int("parts_count", len(createdParts)),
		slog.String("seller", defectReportData.SellerName),
	)

	// Логируем активность пользователя
	h.logUserActivity(c, "create_defect_report", "part", fmt.Sprintf("Created defect report with %d parts for %s %s %d", len(createdParts), defectReportData.Brand, defectReportData.Model, defectReportData.Year), nil)

	c.JSON(http.StatusOK, gin.H{
		"message": "Дефектная ведомость успешно обработана",
		"total":   len(createdParts),
	})
}
