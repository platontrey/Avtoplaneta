package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"avtoplaneta/pkg/logger"
	"parts-service/internal/domain"
)

// AddPart добавляет новую запчасть
func (s *inventoryService) AddPart(ctx context.Context, part *domain.Part) (*domain.Part, error) {
	if err := domain.ValidatePart(part); err != nil {
		return nil, err
	}

	if err := s.repo.Create(ctx, part); err != nil {
		return nil, err
	}

	// Получаем созданную запчасть; ES, Redis-кэш и events:orders синхронизируются через Outbox пост-коммит.
	createdPart, err := s.repo.FindByID(ctx, part.ID)
	if err != nil {
		return nil, err
	}

	return createdPart, nil
}

// DuplicatePart создает дубликат существующей запчасти без фото
func (s *inventoryService) DuplicatePart(ctx context.Context, id int64) (*domain.Part, error) {
	source, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("запчасть не найдена: %w", err)
	}

	clone := *source
	clone.ID = 0
	clone.Number = ""
	clone.Photos = domain.StringArray{}
	clone.Photo = ""
	clone.ToDeleteAt = nil
	if clone.Quantity < 0 {
		clone.Quantity = 1
	}

	if err := s.repo.Create(ctx, &clone); err != nil {
		return nil, fmt.Errorf("не удалось создать дубликат запчасти: %w", err)
	}

	created, err := s.repo.FindByID(ctx, clone.ID)
	if err != nil {
		return &clone, nil
	}

	return created, nil
}

// AddPartsBatch пакетно валидирует и создает запчасти в транзакции с Outbox
func (s *inventoryService) AddPartsBatch(ctx context.Context, parts []domain.Part) ([]domain.Part, error) {
	if len(parts) == 0 {
		return nil, nil
	}

	for i := range parts {
		if err := domain.ValidatePart(&parts[i]); err != nil {
			return nil, fmt.Errorf("ошибка валидации детали #%d (%s): %w", i, parts[i].Name, err)
		}
	}

	createdParts, err := s.repo.CreateBatch(ctx, parts)
	if err != nil {
		return nil, fmt.Errorf("ошибка пакетной вставки запчастей: %w", err)
	}

	return createdParts, nil
}

// UpdatePart обновляет запчасть
func (s *inventoryService) UpdatePart(ctx context.Context, id int64, updates map[string]interface{}) error {
	existingPart, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}

	processedUpdates, err := domain.ProcessPartUpdates(updates, existingPart)
	if err != nil {
		return err
	}

	return s.repo.Update(ctx, id, processedUpdates)
}

// DeletePart удаляет запчасть и после успешного коммита удаляет её фотофайлы
func (s *inventoryService) DeletePart(ctx context.Context, id int64) error {
	part, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}

	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}

	for _, photoPath := range part.Photos {
		if photoPath != "" {
			if err := DeletePhotoFile(photoPath); err != nil {
				slog.WarnContext(ctx, "Failed to delete photo file", slog.String("path", photoPath), logger.Err(err))
			}
		}
	}

	return nil
}

// MarkPartForDeletion отмечает запчасть для удаления
func (s *inventoryService) MarkPartForDeletion(ctx context.Context, id int64) error {
	fourteenDaysFromNow := time.Now().AddDate(0, 0, 14)
	return s.repo.MarkForDeletion(ctx, id, fourteenDaysFromNow)
}

// CleanupExpiredParts удаляет запчасти с истекшим сроком отложенного удаления и их фотофайлы.
func (s *inventoryService) CleanupExpiredParts(ctx context.Context, before time.Time) error {
	photosList, err := s.repo.DeleteExpiredPartsWithPhotos(ctx, before)
	if err != nil {
		return err
	}

	for _, photos := range photosList {
		for _, photoPath := range photos {
			if photoPath != "" {
				if delErr := DeletePhotoFile(photoPath); delErr != nil {
					slog.WarnContext(ctx, "Failed to delete expired part photo file",
						slog.String("path", photoPath),
						logger.Err(delErr))
				}
			}
		}
	}

	return nil
}

// GetPartByID получает запчасть по ID
func (s *inventoryService) GetPartByID(ctx context.Context, id int64) (*domain.Part, error) {
	part, err := s.repo.FindByID(ctx, id)
	if err != nil || part == nil {
		return part, err
	}

	return part, nil
}

// DecreasePartQuantity атомарно уменьшает остаток; ES и кэш синхронизируются пост-коммит через Outbox.
func (s *inventoryService) DecreasePartQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	return s.repo.DecreaseQuantity(ctx, id, amount, operationID)
}

// IncreasePartQuantity атомарно увеличивает остаток; ES и кэш синхронизируются пост-коммит через Outbox.
func (s *inventoryService) IncreasePartQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	return s.repo.IncreaseQuantity(ctx, id, amount, operationID)
}

// EnsureOrderStockDeducted сверяет нетто-списание по заказу и досписывает недостающие остатки.
func (s *inventoryService) EnsureOrderStockDeducted(ctx context.Context, orderID int64, items []domain.OrderStockItem) (int, error) {
	return s.repo.EnsureOrderStockDeducted(ctx, orderID, items)
}
