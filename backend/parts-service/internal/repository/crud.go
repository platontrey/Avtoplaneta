package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"avtoplaneta/pkg/constants"
	"parts-service/db/sqlc"
	"parts-service/internal/domain"
)

func marshalPhotosJSON(part *domain.Part) ([]byte, error) {
	if part.Photo != "" && len(part.Photos) == 0 {
		data, err := json.Marshal(domain.StringArray{part.Photo})
		if err != nil {
			return nil, fmt.Errorf("failed to marshal single photo: %w", err)
		}
		return data, nil
	}
	data, err := json.Marshal(part.Photos)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal photos: %w", err)
	}
	return data, nil
}

func marshalUpdatePhotosValue(value interface{}) (interface{}, error) {
	switch v := value.(type) {
	case domain.StringArray:
		data, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal photos StringArray: %w", err)
		}
		return data, nil
	case []string:
		data, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal photos slice: %w", err)
		}
		return data, nil
	default:
		return value, nil
	}
}

func setWhitelistedPartColumn(builder squirrel.UpdateBuilder, key string, value interface{}) (squirrel.UpdateBuilder, error) {
	switch key {
	case "name":
		return builder.Set("name", value), nil
	case "quantity":
		return builder.Set("quantity", value), nil
	case "description":
		return builder.Set("description", value), nil
	case "category":
		return builder.Set("category", value), nil
	case "price":
		return builder.Set("price", value), nil
	case "salesman":
		return builder.Set("salesman", value), nil
	case "location":
		return builder.Set("location", value), nil
	case "address":
		return builder.Set("address", value), nil
	case "status":
		return builder.Set("status", value), nil
	case "brand":
		return builder.Set("brand", value), nil
	case "model":
		return builder.Set("model", value), nil
	case "photos":
		val, err := marshalUpdatePhotosValue(value)
		if err != nil {
			return builder, err
		}
		return builder.Set("photos", val), nil
	case "seller_id":
		return builder.Set("seller_id", value), nil
	case "to_delete_at":
		return builder.Set("to_delete_at", value), nil
	case "vin":
		return builder.Set("vin", value), nil
	case "body_brand":
		return builder.Set("body_brand", value), nil
	case "engine_brand":
		return builder.Set("engine_brand", value), nil
	case "car_release_date":
		return builder.Set("car_release_date", value), nil
	case "car_release_period":
		return builder.Set("car_release_period", value), nil
	case "front_rear":
		return builder.Set("front_rear", value), nil
	case "left_right":
		return builder.Set("left_right", value), nil
	case "top_bottom":
		return builder.Set("top_bottom", value), nil
	case "number":
		return builder.Set("number", value), nil
	case "manufacturer":
		return builder.Set("manufacturer", value), nil
	case "manufacturer_code":
		return builder.Set("manufacturer_code", value), nil
	case "oem_code":
		return builder.Set("oem_code", value), nil
	case "color":
		return builder.Set("color", value), nil
	case "condition":
		return builder.Set("condition", value), nil
	case "supplier_code":
		return builder.Set("supplier_code", value), nil
	case "defect":
		return builder.Set("defect", value), nil
	case "transmission":
		return builder.Set("transmission", value), nil
	case "transmission_model":
		return builder.Set("transmission_model", value), nil
	case "drive":
		return builder.Set("drive", value), nil
	case "wear_percentage":
		return builder.Set("wear_percentage", value), nil
	case "season":
		return builder.Set("season", value), nil
	case "diameter":
		return builder.Set("diameter", value), nil
	case "width":
		return builder.Set("width", value), nil
	case "profile":
		return builder.Set("profile", value), nil
	case "tire_quantity":
		return builder.Set("tire_quantity", value), nil
	case "drilling":
		return builder.Set("drilling", value), nil
	case "offset":
		return builder.Set(`"offset"`, value), nil
	case "center_hole_diameter":
		return builder.Set("center_hole_diameter", value), nil
	case "tire_model":
		return builder.Set("tire_model", value), nil
	default:
		return builder, fmt.Errorf("unsupported update column: %q", key)
	}
}

// ─── CRUD ───────────────────────────────────────────────────────────────────

func (r *partRepository) Create(ctx context.Context, part *domain.Part) error {
	photosJSON, err := marshalPhotosJSON(part)
	if err != nil {
		return err
	}

	var toDeleteAt pgtype.Timestamptz
	if part.ToDeleteAt != nil {
		toDeleteAt = pgtype.Timestamptz{Time: *part.ToDeleteAt, Valid: true}
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin tx for create: %w", err)
	}
	defer tx.Rollback(ctx)

	qtx := r.queries.WithTx(tx)
	created, err := qtx.CreatePart(ctx, sqlc.CreatePartParams{
		Name:               part.Name,
		Quantity:           int32(part.Quantity),
		Description:        part.Description,
		Category:           part.Category,
		Price:              part.Price,
		Salesman:           part.Salesman,
		Location:           part.Location,
		Address:            part.Address,
		Status:             part.Status,
		Brand:              part.Brand,
		Model:              part.Model,
		Photos:             photosJSON,
		SellerID:           part.SellerID,
		ToDeleteAt:         toDeleteAt,
		Vin:                part.VIN,
		BodyBrand:          part.BodyBrand,
		EngineBrand:        part.EngineBrand,
		CarReleaseDate:     part.CarReleaseDate,
		CarReleasePeriod:   part.CarReleasePeriod,
		FrontRear:          part.FrontRear,
		LeftRight:          part.LeftRight,
		TopBottom:          part.TopBottom,
		Number:             part.Number,
		Manufacturer:       part.Manufacturer,
		ManufacturerCode:   part.ManufacturerCode,
		OemCode:            part.OEMCode,
		Color:              part.Color,
		Condition:          part.Condition,
		SupplierCode:       part.SupplierCode,
		Defect:             part.Defect,
		Transmission:       part.Transmission,
		TransmissionModel:  part.TransmissionModel,
		Drive:              part.Drive,
		WearPercentage:     part.WearPercentage,
		Season:             part.Season,
		Diameter:           part.Diameter,
		Width:              part.Width,
		Profile:            part.Profile,
		TireQuantity:       part.TireQuantity,
		Drilling:           part.Drilling,
		TireOffset:         part.Offset,
		CenterHoleDiameter: part.CenterHoleDiameter,
		TireModel:          part.TireModel,
	})
	if err != nil {
		return err
	}
	part.ID = created.ID

	payload, err := json.Marshal(map[string]interface{}{"id": created.ID, "name": part.Name})
	if err != nil {
		return fmt.Errorf("failed to marshal part_created payload: %w", err)
	}
	_, err = qtx.CreateOutboxEvent(ctx, sqlc.CreateOutboxEventParams{
		AggregateType: "part",
		AggregateID:   created.ID,
		EventType:     "part_created",
		Payload:       payload,
	})
	if err != nil {
		return fmt.Errorf("failed to create outbox event: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *partRepository) FindByID(ctx context.Context, id int64) (*domain.Part, error) {
	p, err := r.queries.GetPartByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("part %d not found: %w", id, pgx.ErrNoRows)
		}
		return nil, err
	}
	return sqlcPartToDomain(p), nil
}

func (r *partRepository) FindAll(ctx context.Context) ([]domain.Part, error) {
	parts, err := r.queries.GetAllParts(ctx)
	if err != nil {
		return nil, err
	}
	res := make([]domain.Part, len(parts))
	for i, p := range parts {
		res[i] = *sqlcPartToDomain(p)
	}
	return res, nil
}

func (r *partRepository) FindVisibleForReindex(ctx context.Context) ([]domain.Part, error) {
	parts, err := r.queries.GetVisiblePartsForReindex(ctx)
	if err != nil {
		return nil, err
	}
	res := make([]domain.Part, len(parts))
	for i, p := range parts {
		res[i] = *sqlcPartToDomain(p)
	}
	return res, nil
}

func (r *partRepository) Update(ctx context.Context, id int64, updates map[string]interface{}) error {
	if len(updates) == 0 {
		return nil
	}

	builder := r.psq.Update("parts").Where(squirrel.Eq{"id": id, "deleted_at": nil})
	for key, value := range updates {
		var err error
		builder, err = setWhitelistedPartColumn(builder, key, value)
		if err != nil {
			return err
		}
	}
	builder = builder.Set("updated_at", time.Now())

	sqlStr, args, err := builder.ToSql()
	if err != nil {
		return err
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin tx for update: %w", err)
	}
	defer tx.Rollback(ctx)

	res, err := tx.Exec(ctx, sqlStr, args...)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("part %d not found: %w", id, pgx.ErrNoRows)
	}

	qtx := r.queries.WithTx(tx)
	_, err = qtx.CreateOutboxEvent(ctx, sqlc.CreateOutboxEventParams{
		AggregateType: "part",
		AggregateID:   id,
		EventType:     "part_updated",
		Payload:       []byte("{}"),
	})
	if err != nil {
		return fmt.Errorf("failed to create outbox event for update: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *partRepository) CreateBatch(ctx context.Context, parts []domain.Part) ([]domain.Part, error) {
	if len(parts) == 0 {
		return parts, nil
	}

	batchParams := make([]sqlc.CreatePartBatchParams, len(parts))
	for i := range parts {
		part := &parts[i]
		photosJSON, err := marshalPhotosJSON(part)
		if err != nil {
			return nil, fmt.Errorf("part %d: %w", i, err)
		}
		var toDeleteAt pgtype.Timestamptz
		if part.ToDeleteAt != nil {
			toDeleteAt = pgtype.Timestamptz{Time: *part.ToDeleteAt, Valid: true}
		}

		batchParams[i] = sqlc.CreatePartBatchParams{
			Name:               part.Name,
			Quantity:           int32(part.Quantity),
			Description:        part.Description,
			Category:           part.Category,
			Price:              part.Price,
			Salesman:           part.Salesman,
			Location:           part.Location,
			Address:            part.Address,
			Status:             part.Status,
			Brand:              part.Brand,
			Model:              part.Model,
			Photos:             photosJSON,
			SellerID:           part.SellerID,
			ToDeleteAt:         toDeleteAt,
			Vin:                part.VIN,
			BodyBrand:          part.BodyBrand,
			EngineBrand:        part.EngineBrand,
			CarReleaseDate:     part.CarReleaseDate,
			CarReleasePeriod:   part.CarReleasePeriod,
			FrontRear:          part.FrontRear,
			LeftRight:          part.LeftRight,
			TopBottom:          part.TopBottom,
			Number:             part.Number,
			Manufacturer:       part.Manufacturer,
			ManufacturerCode:   part.ManufacturerCode,
			OemCode:            part.OEMCode,
			Color:              part.Color,
			Condition:          part.Condition,
			SupplierCode:       part.SupplierCode,
			Defect:             part.Defect,
			Transmission:       part.Transmission,
			TransmissionModel:  part.TransmissionModel,
			Drive:              part.Drive,
			WearPercentage:     part.WearPercentage,
			Season:             part.Season,
			Diameter:           part.Diameter,
			Width:              part.Width,
			Profile:            part.Profile,
			TireQuantity:       part.TireQuantity,
			Drilling:           part.Drilling,
			TireOffset:         part.Offset,
			CenterHoleDiameter: part.CenterHoleDiameter,
			TireModel:          part.TireModel,
		}
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction for batch create: %w", err)
	}
	defer tx.Rollback(ctx)

	qtx := r.queries.WithTx(tx)
	var batchErr error
	qtx.CreatePartBatch(ctx, batchParams).QueryRow(func(i int, id int64, scanErr error) {
		if scanErr != nil {
			if batchErr == nil {
				batchErr = fmt.Errorf("failed to create part %d in batch: %w", i, scanErr)
			}
			return
		}
		parts[i].ID = id
	})
	if batchErr != nil {
		return nil, batchErr
	}

	outboxParams := make([]sqlc.CreateOutboxEventsBatchParams, len(parts))
	for i := range parts {
		payload, marshalErr := json.Marshal(map[string]interface{}{"id": parts[i].ID, "name": parts[i].Name})
		if marshalErr != nil {
			return nil, fmt.Errorf("failed to marshal outbox payload for part %d: %w", parts[i].ID, marshalErr)
		}
		outboxParams[i] = sqlc.CreateOutboxEventsBatchParams{
			AggregateType: "part",
			AggregateID:   parts[i].ID,
			EventType:     "part_created",
			Payload:       payload,
		}
	}

	var outboxErr error
	qtx.CreateOutboxEventsBatch(ctx, outboxParams).Exec(func(i int, execErr error) {
		if execErr != nil && outboxErr == nil {
			outboxErr = fmt.Errorf("failed to create outbox event for batch part %d: %w", parts[i].ID, execErr)
		}
	})
	if outboxErr != nil {
		return nil, outboxErr
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit batch create transaction: %w", err)
	}

	return parts, nil
}

func (r *partRepository) DecreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	if amount <= 0 {
		return fmt.Errorf("invalid decrease amount %d for part %d: %w", amount, id, domain.ErrInvalidStockAmount)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	q := r.queries.WithTx(tx)
	if operationID != "" {
		rowsAffected, err := q.RecordStockOperation(ctx, sqlc.RecordStockOperationParams{
			OperationID:   operationID,
			PartID:        id,
			OperationType: "decrease",
			Amount:        int32(amount),
		})
		if err != nil {
			return fmt.Errorf("failed to record stock operation: %w", err)
		}

		if rowsAffected == 0 {
			slog.InfoContext(ctx, "Stock operation already recorded, skipping decrease (idempotent)",
				slog.String("operation_id", operationID),
				slog.Int64("part_id", id))
			return nil
		}
	}

	if err := decreasePartInTx(ctx, q, id, amount); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func decreasePartInTx(ctx context.Context, q *sqlc.Queries, id int64, amount int) error {
	affected, err := q.DecreasePartQuantity(ctx, sqlc.DecreasePartQuantityParams{
		ID:     id,
		Amount: int32(amount),
	})
	if err != nil {
		return fmt.Errorf("failed to decrease part %d quantity: %w", id, err)
	}
	if affected == 0 {
		state, stateErr := q.GetPartStockState(ctx, id)
		if errors.Is(stateErr, pgx.ErrNoRows) || (stateErr == nil && state.DeletedAt.Valid) {
			return fmt.Errorf("part %d not found for decrease: %w", id, domain.ErrPartNotFound)
		}
		if stateErr == nil && state.ToDeleteAt.Valid {
			return fmt.Errorf("part %d is marked for deletion: %w", id, domain.ErrPartMarkedForDeletion)
		}
		if stateErr == nil && state.Quantity == constants.PartQuantitySold {
			return fmt.Errorf("part %d is already sold: %w", id, domain.ErrPartAlreadySold)
		}
		return fmt.Errorf("insufficient stock for part %d (requested %d): %w", id, amount, domain.ErrInsufficientQuantity)
	}

	payload, err := json.Marshal(map[string]interface{}{"id": id, "amount": amount, "operation": "decrease"})
	if err != nil {
		return fmt.Errorf("failed to marshal stock decrease payload: %w", err)
	}
	_, err = q.CreateOutboxEvent(ctx, sqlc.CreateOutboxEventParams{
		AggregateType: "part",
		AggregateID:   id,
		EventType:     "part_updated",
		Payload:       payload,
	})
	if err != nil {
		return fmt.Errorf("failed to create outbox event: %w", err)
	}
	return nil
}

// EnsureOrderStockDeducted идемпотентно сверяет нетто-списание в part_stock_operations по заказу и досписывает только недостающую дельту.
func (r *partRepository) EnsureOrderStockDeducted(ctx context.Context, orderID int64, items []domain.OrderStockItem) (int, error) {
	if orderID <= 0 {
		return 0, fmt.Errorf("invalid order id %d: %w", orderID, domain.ErrValidation)
	}
	if len(items) == 0 {
		return 0, nil
	}

	aggregated := make(map[int64]int, len(items))
	for _, it := range items {
		if it.PartID <= 0 || it.Quantity <= 0 {
			return 0, fmt.Errorf("invalid stock item (part_id=%d, qty=%d): %w", it.PartID, it.Quantity, domain.ErrInvalidStockAmount)
		}
		aggregated[it.PartID] += it.Quantity
	}

	partIDs := make([]int64, 0, len(aggregated))
	for partID := range aggregated {
		partIDs = append(partIDs, partID)
	}
	sort.Slice(partIDs, func(i, j int) bool { return partIDs[i] < partIDs[j] })

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	q := r.queries.WithTx(tx)
	if err := q.AcquireOrderStockLock(ctx, orderID); err != nil {
		return 0, fmt.Errorf("failed to lock order %d stock reconciliation: %w", orderID, err)
	}

	deductedCount := 0
	for _, partID := range partIDs {
		expectedQty := aggregated[partID]

		_, lockErr := q.GetPartStockStateForUpdate(ctx, partID)
		if lockErr != nil && !errors.Is(lockErr, pgx.ErrNoRows) {
			return 0, fmt.Errorf("failed to lock part %d state: %w", partID, lockErr)
		}

		netDeducted, err := q.GetOrderPartNetDeducted(ctx, sqlc.GetOrderPartNetDeductedParams{
			PartID:  partID,
			OrderID: orderID,
		})
		if err != nil {
			return 0, fmt.Errorf("failed to read stock ledger for order %d part %d: %w", orderID, partID, err)
		}

		missing := expectedQty - int(netDeducted)
		if missing <= 0 {
			continue
		}

		if errors.Is(lockErr, pgx.ErrNoRows) {
			return 0, fmt.Errorf("part %d not found for order %d completion: %w", partID, orderID, domain.ErrPartNotFound)
		}

		opID := fmt.Sprintf("complete-order-%d-part-%d-ts-%d", orderID, partID, time.Now().UnixNano())
		if _, err := q.RecordStockOperation(ctx, sqlc.RecordStockOperationParams{
			OperationID:   opID,
			PartID:        partID,
			OperationType: "decrease",
			Amount:        int32(missing),
		}); err != nil {
			return 0, fmt.Errorf("failed to record order %d completion stock operation: %w", orderID, err)
		}

		if err := decreasePartInTx(ctx, q, partID, missing); err != nil {
			return 0, err
		}
		deductedCount++
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("failed to commit order %d stock reconciliation: %w", orderID, err)
	}
	return deductedCount, nil
}

func (r *partRepository) IncreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	if amount <= 0 {
		return fmt.Errorf("invalid increase amount %d for part %d: %w", amount, id, domain.ErrInvalidStockAmount)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	q := r.queries.WithTx(tx)
	if operationID != "" {
		rowsAffected, err := q.RecordStockOperation(ctx, sqlc.RecordStockOperationParams{
			OperationID:   operationID,
			PartID:        id,
			OperationType: "increase",
			Amount:        int32(amount),
		})
		if err != nil {
			return fmt.Errorf("failed to record stock operation: %w", err)
		}

		if rowsAffected == 0 {
			slog.InfoContext(ctx, "Stock operation already recorded, skipping increase (idempotent)",
				slog.String("operation_id", operationID),
				slog.Int64("part_id", id))
			return nil
		}
	}

	affected, err := q.IncreasePartQuantity(ctx, sqlc.IncreasePartQuantityParams{
		ID:     id,
		Amount: int32(amount),
	})
	if err != nil {
		return fmt.Errorf("failed to increase part %d quantity: %w", id, err)
	}
	if affected == 0 {
		return fmt.Errorf("part %d not found for increase: %w", id, domain.ErrPartNotFound)
	}

	payload, err := json.Marshal(map[string]interface{}{"id": id, "amount": amount, "operation": "increase"})
	if err != nil {
		return fmt.Errorf("failed to marshal stock increase payload: %w", err)
	}
	_, err = q.CreateOutboxEvent(ctx, sqlc.CreateOutboxEventParams{
		AggregateType: "part",
		AggregateID:   id,
		EventType:     "part_updated",
		Payload:       payload,
	})
	if err != nil {
		return fmt.Errorf("failed to create outbox event: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *partRepository) Delete(ctx context.Context, id int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin tx for delete: %w", err)
	}
	defer tx.Rollback(ctx)

	qtx := r.queries.WithTx(tx)
	affected, err := qtx.DeletePart(ctx, id)
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("part %d not found for delete: %w", id, pgx.ErrNoRows)
	}

	_, err = qtx.CreateOutboxEvent(ctx, sqlc.CreateOutboxEventParams{
		AggregateType: "part",
		AggregateID:   id,
		EventType:     "part_deleted",
		Payload:       []byte("{}"),
	})
	if err != nil {
		return fmt.Errorf("failed to create outbox event for delete: %w", err)
	}

	return tx.Commit(ctx)
}
