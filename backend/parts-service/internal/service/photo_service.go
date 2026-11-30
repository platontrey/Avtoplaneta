package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"parts-service/internal/domain"
	"parts-service/internal/repository"
)

var (
	partPhotoLocks [64]sync.Mutex
	photoFileSeq   uint64
)

func lockPartPhoto(partID int64) func() {
	idx := uint64(partID) % uint64(len(partPhotoLocks))
	partPhotoLocks[idx].Lock()
	return partPhotoLocks[idx].Unlock
}

func nextPhotoFilename(partID int64) string {
	seq := atomic.AddUint64(&photoFileSeq, 1)
	return fmt.Sprintf("%d_%d_%d.jpg", partID, time.Now().UnixNano(), seq)
}

func wrapPhotoLookupError(err error) error {
	if err == nil {
		return nil
	}
	lower := strings.ToLower(err.Error())
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, domain.ErrPartNotFound) ||
		strings.Contains(lower, "not found") || strings.Contains(lower, "не найден") {
		return fmt.Errorf("часть не найдена: %w", errors.Join(domain.ErrPartNotFound, err))
	}
	return fmt.Errorf("не удалось получить данные части: %w", err)
}

func appendPhotoToPart(part *domain.Part, photoPath string) domain.StringArray {
	currentPhotos := make(domain.StringArray, len(part.Photos))
	copy(currentPhotos, part.Photos)

	// Для обратной совместимости, если есть старое поле photo и его нет в массиве
	if part.Photo != "" && !contains(currentPhotos, part.Photo) {
		currentPhotos = append(currentPhotos, part.Photo)
	}

	if !contains(currentPhotos, photoPath) {
		currentPhotos = append(currentPhotos, photoPath)
	}
	return currentPhotos
}

func commitUploadedPhoto(ctx context.Context, partID int64, photoPath, filePath string, repo repository.PartRepository) error {
	unlock := lockPartPhoto(partID)
	defer unlock()

	freshPart, err := repo.FindByID(ctx, partID)
	if err != nil {
		_ = os.Remove(filePath)
		return wrapPhotoLookupError(err)
	}

	currentPhotos := appendPhotoToPart(freshPart, photoPath)
	if err := repo.UpdatePartPhotos(ctx, partID, currentPhotos); err != nil {
		slog.ErrorContext(ctx, "commitUploadedPhoto: failed to update database", "error", err)
		if removeErr := os.Remove(filePath); removeErr != nil && !os.IsNotExist(removeErr) {
			slog.WarnContext(ctx, "commitUploadedPhoto: failed to remove uploaded file after database error", "error", removeErr)
		}
		return fmt.Errorf("не удалось обновить часть с фото: %w", err)
	}
	return nil
}

// HandlePhotoUpload обрабатывает загрузку фото для запчасти
func HandlePhotoUpload(ctx context.Context, c *gin.Context, partID int64, repo repository.PartRepository) (string, error) {
	slog.DebugContext(ctx, "HandlePhotoUpload: starting upload", "part_id", partID)

	// Быстрая проверка существования запчасти до декодирования изображения
	part, err := repo.FindByID(ctx, partID)
	if err != nil {
		slog.WarnContext(ctx, "HandlePhotoUpload: part lookup failed", "part_id", partID, "error", err)
		return "", wrapPhotoLookupError(err)
	}
	slog.DebugContext(ctx, "HandlePhotoUpload: part found", "part_id", part.ID, "photos", part.Photos)

	// Получить загруженный файл
	file, err := c.FormFile("photo")
	if err != nil {
		slog.WarnContext(ctx, "HandlePhotoUpload: no photo file provided", "error", err)
		return "", domain.NewDomainError(domain.ErrValidation, "файл фото не предоставлен")
	}
	slog.DebugContext(ctx, "HandlePhotoUpload: file received", "filename", file.Filename, "size", file.Size, "content_type", file.Header.Get("Content-Type"))

	// Валидировать тип файла
	contentType := file.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "image/") {
		ext := strings.ToLower(filepath.Ext(file.Filename))
		if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" && ext != ".gif" {
			slog.WarnContext(ctx, "HandlePhotoUpload: invalid file type", "content_type", contentType, "ext", ext)
			return "", domain.NewDomainError(domain.ErrValidation, "файл должен быть изображением")
		}
	}

	// Валидировать размер файла (макс MaxUploadFileSize)
	if file.Size > MaxUploadFileSize {
		slog.WarnContext(ctx, "HandlePhotoUpload: file too large", "size", file.Size)
		return "", domain.NewDomainError(domain.ErrValidation, fmt.Sprintf("размер файла должен быть менее %dМБ", MaxUploadFileSize/(1024*1024)))
	}

	// Открыть загруженный файл для оптимизации
	src, err := file.Open()
	if err != nil {
		slog.ErrorContext(ctx, "HandlePhotoUpload: failed to open uploaded file", "error", err)
		return "", fmt.Errorf("не удалось открыть файл: %w", err)
	}
	defer src.Close()

	// Сгенерировать уникальное имя файла (.jpg для полной совместимости со всеми сервисами и Drom)
	filename := nextPhotoFilename(partID)
	filePath := filepath.Join("./uploads", filename)
	slog.DebugContext(ctx, "HandlePhotoUpload: generated filename", "filename", filename, "path", filePath)

	// Оптимизировать и сохранить файл в Progressive JPEG вне блокировки БД (семафор ограничивает параллелизм)
	slog.DebugContext(ctx, "HandlePhotoUpload: optimizing and saving file", "path", filePath)
	if err := OptimizeAndSaveImage(ctx, src, filePath); err != nil {
		slog.ErrorContext(ctx, "HandlePhotoUpload: failed to process and save file", "error", err)
		return "", fmt.Errorf("не удалось обработать и сохранить фото: %w", err)
	}
	slog.DebugContext(ctx, "HandlePhotoUpload: file optimized and saved successfully")

	photoPath := "/uploads/" + filename
	if err := commitUploadedPhoto(ctx, partID, photoPath, filePath, repo); err != nil {
		return "", err
	}
	slog.InfoContext(ctx, "HandlePhotoUpload: photo uploaded successfully", "part_id", partID, "photo_path", photoPath)

	return photoPath, nil
}

func deleteAllPartPhotos(ctx context.Context, partID int64, photos domain.StringArray, repo repository.PartRepository) ([]string, error) {
	slog.DebugContext(ctx, "DeletePhoto: deleting all photos", "part_id", partID, "count", len(photos))
	if err := repo.UpdatePartPhotos(ctx, partID, domain.StringArray{}); err != nil {
		slog.ErrorContext(ctx, "DeletePhoto: failed to update database", "error", err)
		return nil, fmt.Errorf("не удалось обновить часть: %w", err)
	}
	files := make([]string, 0, len(photos))
	for _, p := range photos {
		if strings.TrimSpace(p) != "" {
			files = append(files, p)
		}
	}
	return files, nil
}

func deleteSpecificPartPhoto(ctx context.Context, partID int64, photoPath string, photos domain.StringArray, repo repository.PartRepository) ([]string, error) {
	slog.DebugContext(ctx, "DeletePhoto: deleting specific photo", "part_id", partID, "photo_path", photoPath)
	newPhotos := make(domain.StringArray, 0, len(photos))
	var removedPath string

	for _, p := range photos {
		if p == photoPath && removedPath == "" {
			removedPath = p
			continue
		}
		newPhotos = append(newPhotos, p)
	}

	if removedPath == "" {
		slog.WarnContext(ctx, "DeletePhoto: photo not found in array", "photo_path", photoPath)
		return nil, domain.NewDomainError(domain.ErrValidation, "фото не найдено в массиве")
	}

	slog.DebugContext(ctx, "DeletePhoto: new photos array", "photos", newPhotos)
	if err := repo.UpdatePartPhotos(ctx, partID, newPhotos); err != nil {
		slog.ErrorContext(ctx, "DeletePhoto: failed to update database", "error", err)
		return nil, fmt.Errorf("не удалось обновить часть: %w", err)
	}
	return []string{removedPath}, nil
}

// DeletePhoto удаляет конкретное фото или все фото запчасти.
// Если photoPath пустой, удаляет все фото. Файлы на диске удаляются строго после коммита в БД.
func DeletePhoto(ctx context.Context, partID int64, photoPath string, repo repository.PartRepository) error {
	slog.DebugContext(ctx, "DeletePhoto: starting deletion", "part_id", partID, "photo_path", photoPath)

	unlock := lockPartPhoto(partID)
	part, err := repo.FindByID(ctx, partID)
	if err != nil {
		unlock()
		slog.WarnContext(ctx, "DeletePhoto: part lookup failed", "part_id", partID, "error", err)
		return wrapPhotoLookupError(err)
	}

	slog.DebugContext(ctx, "DeletePhoto: part found", "part_id", part.ID, "photos", part.Photos)

	var filesToDelete []string
	if photoPath == "" {
		filesToDelete, err = deleteAllPartPhotos(ctx, partID, part.Photos, repo)
	} else {
		filesToDelete, err = deleteSpecificPartPhoto(ctx, partID, photoPath, part.Photos, repo)
	}
	unlock()
	if err != nil {
		return err
	}

	// Удаляем физические файлы с диска только после успешного обновления записи в PostgreSQL.
	for _, p := range filesToDelete {
		if delErr := DeletePhotoFile(p); delErr != nil {
			slog.WarnContext(ctx, "DeletePhoto: failed to remove photo file", "path", p, "error", delErr)
		}
	}

	slog.InfoContext(ctx, "DeletePhoto: photo deletion completed", "part_id", partID, "photo_path", photoPath, "deleted_files", len(filesToDelete))
	return nil
}

// contains проверяет, содержит ли слайс строку
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

// SavePhotoFromBytes сохраняет фото из байтов (для gRPC streaming upload)
func SavePhotoFromBytes(ctx context.Context, partID int64, data []byte, repo repository.PartRepository) (string, error) {
	if len(data) == 0 {
		return "", domain.NewDomainError(domain.ErrValidation, "пустые данные фото")
	}

	// Валидировать размер (макс MaxUploadFileSize)
	if len(data) > MaxUploadFileSize {
		return "", domain.NewDomainError(domain.ErrValidation, fmt.Sprintf("размер файла должен быть менее %dМБ", MaxUploadFileSize/(1024*1024)))
	}

	// Быстрая проверка существования части до обработки изображения
	if _, err := repo.FindByID(ctx, partID); err != nil {
		return "", wrapPhotoLookupError(err)
	}

	// Сгенерировать уникальное имя файла (.jpg)
	filename := nextPhotoFilename(partID)
	filePath := filepath.Join("./uploads", filename)

	// Оптимизировать и сохранить файл вне блокировки
	if err := OptimizeAndSaveImageBytes(ctx, data, filePath); err != nil {
		return "", fmt.Errorf("не удалось обработать и сохранить фото: %w", err)
	}

	photoPath := "/uploads/" + filename
	if err := commitUploadedPhoto(ctx, partID, photoPath, filePath, repo); err != nil {
		return "", err
	}

	return photoPath, nil
}

// DeletePhotoFile безопасно удаляет локальный файл фото строго внутри ./uploads.
func DeletePhotoFile(photoPath string) error {
	trimmed := strings.TrimSpace(photoPath)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return nil
	}

	uploadsDir, err := filepath.Abs("./uploads")
	if err != nil {
		return fmt.Errorf("не удалось определить директорию uploads: %w", err)
	}

	relInput := strings.TrimPrefix(trimmed, "/")
	if relInput == "" || filepath.IsAbs(relInput) {
		return domain.NewDomainError(domain.ErrValidation, "недопустимый путь к файлу фото")
	}

	absTarget, err := filepath.Abs(relInput)
	if err != nil {
		return domain.NewDomainError(domain.ErrValidation, "недопустимый путь к файлу фото")
	}

	rel, err := filepath.Rel(uploadsDir, absTarget)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return domain.NewDomainError(domain.ErrValidation, "недопустимый путь к файлу фото")
	}

	if err := os.Remove(absTarget); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("не удалось удалить файл фото: %w", err)
	}
	return nil
}
