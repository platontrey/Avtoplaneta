package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"avtoplaneta/pkg/logger"
	"parts-service/internal/domain"
)

// DeleteZeroQuantityPartsBySupplier удаляет запчасти с нулевым количеством по поставщику и их фотофайлы после коммита БД.
// Синхронизация Elasticsearch и сброс Redis выполняются транзакционно через Outbox.
func (s *inventoryService) DeleteZeroQuantityPartsBySupplier(ctx context.Context, supplierCode string) (int64, error) {
	slog.InfoContext(ctx, "DeleteZeroQuantityPartsBySupplier started", slog.String("supplier_code", supplierCode))

	var (
		deletedCount int64
		photosList   []domain.StringArray
		err          error
	)

	if photoDeleter, ok := s.repo.(interface {
		DeleteZeroQuantityPartsWithPhotos(ctx context.Context, supplierCode string) ([]int64, []domain.StringArray, error)
	}); ok {
		var ids []int64
		ids, photosList, err = photoDeleter.DeleteZeroQuantityPartsWithPhotos(ctx, supplierCode)
		deletedCount = int64(len(ids))
	} else {
		deletedCount, err = s.repo.DeleteZeroQuantityPartsBySupplier(ctx, supplierCode)
	}
	if err != nil {
		slog.ErrorContext(ctx, "DeleteZeroQuantityPartsBySupplier failed", slog.String("supplier_code", supplierCode), logger.Err(err))
		return 0, err
	}

	for _, photos := range photosList {
		for _, photoPath := range photos {
			if photoPath != "" {
				if delErr := DeletePhotoFile(photoPath); delErr != nil {
					slog.WarnContext(ctx, "Failed to delete photo file for zero-quantity part",
						slog.String("path", photoPath),
						logger.Err(delErr))
				}
			}
		}
	}

	slog.InfoContext(ctx, "DeleteZeroQuantityPartsBySupplier completed successfully",
		slog.String("supplier_code", supplierCode),
		slog.Int64("deleted_count", deletedCount),
	)
	return deletedCount, nil
}

// GetSupplierBatches получает расширенную информацию о поставках / ведомостях с нулевым количеством
func (s *inventoryService) GetSupplierBatches(ctx context.Context) ([]domain.SupplierBatchInfo, error) {
	if batchProvider, ok := s.repo.(interface {
		GetSupplierBatches(ctx context.Context) ([]domain.SupplierBatchInfo, error)
	}); ok {
		return batchProvider.GetSupplierBatches(ctx)
	}
	codes, err := s.repo.GetSupplierCodes(ctx)
	if err != nil {
		return nil, err
	}
	batches := make([]domain.SupplierBatchInfo, 0, len(codes))
	for _, code := range codes {
		batches = append(batches, domain.SupplierBatchInfo{Code: code, Label: code})
	}
	return batches, nil
}

// GetSupplierCodes получает коды поставщиков
func (s *inventoryService) GetSupplierCodes(ctx context.Context) ([]string, error) {
	codes, err := s.repo.GetSupplierCodes(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "GetSupplierCodes failed", logger.Err(err))
		return nil, err
	}
	slog.DebugContext(ctx, "GetSupplierCodes returned codes", slog.Int("count", len(codes)))
	return codes, nil
}

// GetNextSupplierCode получает следующий номер поставки через репозиторий
func (s *inventoryService) GetNextSupplierCode(ctx context.Context) (string, error) {
	return s.repo.GetNextSupplierCode(ctx)
}

// PeekNextSupplierCode просматривает следующий номер поставки без инкремента
func (s *inventoryService) PeekNextSupplierCode(ctx context.Context) (string, error) {
	return s.repo.PeekNextSupplierCode(ctx)
}

// GetShelves возвращает список полок склада (с кэшированием в Redis)
func (s *inventoryService) GetShelves(ctx context.Context) ([]domain.Shelf, error) {
	const cacheKey = "parts:shelves:list"
	if s.redis != nil {
		if cached, err := s.redis.Get(ctx, cacheKey).Bytes(); err == nil && len(cached) > 0 {
			var shelves []domain.Shelf
			if err := json.Unmarshal(cached, &shelves); err == nil {
				return shelves, nil
			}
		}
	}

	shelves, err := s.repo.GetShelves(ctx)
	if err != nil {
		return nil, err
	}

	if s.redis != nil && len(shelves) > 0 {
		if data, err := json.Marshal(shelves); err == nil {
			_ = s.redis.Set(ctx, cacheKey, data, 10*time.Minute).Err()
		}
	}
	return shelves, nil
}

// CreateShelf добавляет новую полку склада
func (s *inventoryService) CreateShelf(ctx context.Context, name string) (*domain.Shelf, error) {
	shelf, err := s.repo.CreateShelf(ctx, name)
	if err != nil {
		return nil, err
	}
	if s.redis != nil {
		_ = s.redis.Del(ctx, "parts:shelves:list").Err()
	}
	return shelf, nil
}

// DeleteShelf удаляет полку склада по ID
func (s *inventoryService) DeleteShelf(ctx context.Context, id int64) error {
	if err := s.repo.DeleteShelf(ctx, id); err != nil {
		return err
	}
	if s.redis != nil {
		_ = s.redis.Del(ctx, "parts:shelves:list").Err()
	}
	return nil
}
