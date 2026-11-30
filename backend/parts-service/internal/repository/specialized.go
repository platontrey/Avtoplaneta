package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"avtoplaneta/pkg/constants"
	"parts-service/db/sqlc"
	"parts-service/internal/domain"
)

// ─── Additional methods (moved from direct db access) ───────────────────────

func (r *partRepository) UpdatePartPhotos(ctx context.Context, id int64, photos domain.StringArray) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin tx for update photos: %w", err)
	}
	defer tx.Rollback(ctx)

	qtx := r.queries.WithTx(tx)
	photosJSON, err := json.Marshal(photos)
	if err != nil {
		return fmt.Errorf("failed to marshal part photos: %w", err)
	}
	affected, err := qtx.UpdatePartPhotos(ctx, sqlc.UpdatePartPhotosParams{
		ID:     id,
		Photos: photosJSON,
	})
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("part %d not found for update photos: %w", id, pgx.ErrNoRows)
	}

	payload, err := json.Marshal(map[string]interface{}{"id": id, "photos": photos})
	if err != nil {
		return fmt.Errorf("failed to marshal part_photos_updated payload: %w", err)
	}
	_, err = qtx.CreateOutboxEvent(ctx, sqlc.CreateOutboxEventParams{
		AggregateType: "part",
		AggregateID:   id,
		EventType:     "part_photos_updated",
		Payload:       payload,
	})
	if err != nil {
		return fmt.Errorf("failed to create outbox event for photos: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *partRepository) GetPartsForXML(ctx context.Context) ([]domain.Part, error) {
	parts, err := r.queries.GetPartsForXML(ctx)
	if err != nil {
		return nil, err
	}
	res := make([]domain.Part, len(parts))
	for i, p := range parts {
		res[i] = *sqlcPartToDomain(p)
	}
	return res, nil
}

func (r *partRepository) GetLastCreatedPart(ctx context.Context) (*domain.Part, error) {
	p, err := r.queries.GetLastCreatedPart(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, pgx.ErrNoRows
		}
		return nil, err
	}
	return sqlcPartToDomain(p), nil
}

// InventoryVersion возвращает отпечаток состояния склада для условных запросов.
//
// Пара «последнее изменение + число живых строк» ловит все четыре вида правок:
// вставка и обновление двигают updated_at, мягкое и жёсткое удаление меняют
// счётчик. Запрос ложится на частичный индекс idx_parts_updated_at_alive и
// стоит на порядки дешевле, чем собрать сам ответ.
func (r *partRepository) InventoryVersion(ctx context.Context) (string, error) {
	row, err := r.queries.GetInventoryVersion(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to read inventory version: %w", err)
	}

	if !row.LastChange.Valid {
		return fmt.Sprintf("empty-%d", row.Alive), nil
	}
	return fmt.Sprintf("%d-%d", row.LastChange.Time.UTC().UnixNano(), row.Alive), nil
}

// RenameSeller приводит копию имени продавца в строках запчастей в соответствие
// со справочником и возвращает обновлённые строки для переиндексации.
//
// Обновление идёт одним запросом по seller_id (индекс idx_parts_seller_id), а
// не по одной строке: у продавца могут быть тысячи позиций, и после дефектовки
// это обычное дело.
func (r *partRepository) RenameSeller(ctx context.Context, sellerID int64, name string) ([]domain.Part, error) {
	if sellerID <= 0 || name == "" {
		return nil, nil
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin tx for rename seller: %w", err)
	}
	defer tx.Rollback(ctx)

	qtx := r.queries.WithTx(tx)
	ids, err := qtx.RenameSellerInParts(ctx, sqlc.RenameSellerInPartsParams{
		SellerID: sellerID,
		Salesman: name,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to rename seller in parts: %w", err)
	}

	if len(ids) == 0 {
		return nil, nil
	}

	if err := emitPartOutboxBatch(ctx, qtx, ids, constants.EventPartUpdated); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit rename seller transaction: %w", err)
	}

	updated, err := r.FindWithFilters(ctx, map[string]interface{}{"ids_in": ids}, 0, len(ids))
	if err != nil {
		return nil, fmt.Errorf("failed to load renamed parts: %w", err)
	}
	return updated, nil
}
