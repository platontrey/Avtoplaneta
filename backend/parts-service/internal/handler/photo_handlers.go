package handler

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"avtoplaneta/pkg/logger"
	"parts-service/internal/domain"
)

// UploadPartPhotoHandler загружает фото для запчасти
func (h *Handler) UploadPartPhotoHandler(c *gin.Context) {
	idStr := c.Param("id")
	partID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || partID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный ID части"})
		return
	}

	ctx := c.Request.Context()
	photoPath, err := h.inventoryService.UploadPartPhoto(ctx, partID, c)
	if err != nil {
		if errors.Is(err, domain.ErrPartNotFound) || errors.Is(err, pgx.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Запчасть не найдена"})
			return
		}
		if errors.Is(err, domain.ErrValidation) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		slog.WarnContext(ctx, "UploadPartPhotoHandler: upload failed", logger.Err(err), slog.Int64("part_id", partID))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Не удалось загрузить фото"})
		return
	}

	// Логируем загрузку фото
	h.logUserActivity(c, "upload_photo", "part", fmt.Sprintf("Uploaded photo for part ID: %d", partID), &partID)

	// Получить файл для размера и типа
	file, _ := c.FormFile("photo")

	// Получить обновленную часть для возврата всех фото
	updatedPart, err := h.inventoryService.GetPartByID(ctx, partID)
	if err != nil {
		slog.DebugContext(ctx, "UploadPartPhotoHandler: failed to fetch updated part", logger.Err(err))
		updatedPart = &domain.Part{}
	} else {
		slog.DebugContext(ctx, "UploadPartPhotoHandler: updated part photos", slog.Any("photos", updatedPart.Photos))
	}

	response := gin.H{
		"message": "Фото загружено успешно",
		"photo":   photoPath,
		"photos":  updatedPart.Photos,
	}

	// Добавить информацию о файле, если он существует
	if file != nil {
		response["filename"] = file.Filename
		response["size"] = file.Size
		response["type"] = file.Header.Get("Content-Type")
	}

	c.JSON(http.StatusOK, response)
}

// DeletePartPhotoHandler удаляет фото запчасти
func (h *Handler) DeletePartPhotoHandler(c *gin.Context) {
	idStr := c.Param("id")
	partID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || partID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный ID части"})
		return
	}

	photoPath := c.Query("photo")
	if photoPath == "" {
		photoPath = c.Query("photo_url")
	}
	slog.DebugContext(c.Request.Context(), "DeletePartPhotoHandler: started", slog.Int64("part_id", partID), slog.String("photo_path", photoPath))

	ctx := c.Request.Context()
	if err := h.inventoryService.DeletePartPhoto(ctx, partID, photoPath); err != nil {
		if errors.Is(err, domain.ErrPartNotFound) || errors.Is(err, pgx.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Запчасть не найдена"})
			return
		}
		if errors.Is(err, domain.ErrValidation) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		slog.ErrorContext(ctx, "DeletePartPhotoHandler: error deleting photo", logger.Err(err), slog.Int64("part_id", partID), slog.String("photo_path", photoPath))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось удалить фото"})
		return
	}

	// Логируем удаление фото
	photoInfo := "all photos"
	if photoPath != "" {
		photoInfo = photoPath
	}
	slog.InfoContext(ctx, "DeletePartPhotoHandler: photo deleted", slog.String("photo_info", photoInfo), slog.Int64("part_id", partID))
	h.logUserActivity(c, "delete_photo", "part", fmt.Sprintf("Deleted photo %s for part ID: %d", photoInfo, partID), &partID)

	c.JSON(http.StatusOK, gin.H{"message": "Фото удалено успешно"})
}
