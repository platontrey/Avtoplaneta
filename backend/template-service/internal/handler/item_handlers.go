package handler

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"avtoplaneta/pkg/httpcache"
	"avtoplaneta/pkg/logger"
	"template-service/internal/domain"
)

type CreateItemRequest struct {
	Name        string         `json:"name" binding:"required"`
	Description string         `json:"description"`
	Status      string         `json:"status"`
	Metadata    map[string]any `json:"metadata"`
}

type UpdateItemRequest struct {
	Name        string         `json:"name" binding:"required"`
	Description string         `json:"description"`
	Status      string         `json:"status"`
	Metadata    map[string]any `json:"metadata"`
}

func (h *Handler) CreateItem(c *gin.Context) {
	var req CreateItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Некорректный запрос"})
		return
	}

	item := &domain.Item{
		Name:        req.Name,
		Description: req.Description,
		Status:      req.Status,
		Metadata:    req.Metadata,
	}

	created, err := h.itemService.CreateItem(c.Request.Context(), item)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Некорректные данные элемента"})
			return
		}
		slog.ErrorContext(c.Request.Context(), "Ошибка создания элемента", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Внутренняя ошибка сервера"})
		return
	}

	c.JSON(http.StatusCreated, created)
}

func (h *Handler) GetItem(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Некорректный ID элемента"})
		return
	}

	item, err := h.itemService.GetItem(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrItemNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Элемент не найден"})
			return
		}
		slog.ErrorContext(c.Request.Context(), "Ошибка получения элемента", logger.Err(err), slog.Int64("id", id))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Внутренняя ошибка сервера"})
		return
	}

	// Использование pkg/httpcache: если клиент прислал подходящий If-None-Match, возвращаем 304 Not Modified
	version := fmt.Sprintf("%d", item.UpdatedAt.UnixNano())
	if httpcache.ServeVersioned(c.Writer, c.Request, version, 5*time.Minute) {
		return
	}

	c.JSON(http.StatusOK, item)
}

func (h *Handler) ListItems(c *gin.Context) {
	limitVal, err := strconv.ParseInt(c.DefaultQuery("limit", "20"), 10, 32)
	if err != nil || limitVal <= 0 || limitVal > 100 {
		limitVal = 20
	}

	var cursorID int64
	var cursorCreatedAt *time.Time

	if cursorIDStr := c.Query("cursor_id"); cursorIDStr != "" {
		parsedID, parseErr := strconv.ParseInt(cursorIDStr, 10, 64)
		if parseErr != nil || parsedID <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Некорректный cursor_id"})
			return
		}
		cursorID = parsedID

		cursorTimeStr := c.Query("cursor_created_at")
		if cursorTimeStr == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Параметр cursor_created_at обязателен при указании cursor_id"})
			return
		}
		parsedTime, timeErr := time.Parse(time.RFC3339Nano, cursorTimeStr)
		if timeErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Некорректный формат cursor_created_at (ожидается RFC3339)"})
			return
		}
		cursorCreatedAt = &parsedTime
	}

	items, err := h.itemService.ListItems(c.Request.Context(), cursorCreatedAt, cursorID, int32(limitVal))
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "Ошибка получения списка элементов", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка получения списка элементов"})
		return
	}

	resp := gin.H{
		"items": items,
		"limit": limitVal,
	}
	if len(items) > 0 {
		last := items[len(items)-1]
		resp["next_cursor_id"] = last.ID
		resp["next_cursor_created_at"] = last.CreatedAt.UTC().Format(time.RFC3339Nano)
	}

	c.JSON(http.StatusOK, resp)
}

func (h *Handler) UpdateItem(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Некорректный ID элемента"})
		return
	}

	var req UpdateItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Некорректный запрос"})
		return
	}

	item := &domain.Item{
		ID:          id,
		Name:        req.Name,
		Description: req.Description,
		Status:      req.Status,
		Metadata:    req.Metadata,
	}

	updated, err := h.itemService.UpdateItem(c.Request.Context(), item)
	if err != nil {
		if errors.Is(err, domain.ErrItemNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Элемент не найден"})
			return
		}
		if errors.Is(err, domain.ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Некорректные данные элемента"})
			return
		}
		slog.ErrorContext(c.Request.Context(), "Ошибка обновления элемента", logger.Err(err), slog.Int64("id", id))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Внутренняя ошибка сервера"})
		return
	}

	c.JSON(http.StatusOK, updated)
}

func (h *Handler) DeleteItem(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Некорректный ID элемента"})
		return
	}

	if err := h.itemService.DeleteItem(c.Request.Context(), id); err != nil {
		if errors.Is(err, domain.ErrItemNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Элемент не найден"})
			return
		}
		slog.ErrorContext(c.Request.Context(), "Ошибка удаления элемента", logger.Err(err), slog.Int64("id", id))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка удаления элемента"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "deleted", "id": id})
}
