package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"

	partsv1 "avtoplaneta/gen/parts/v1"
	"avtoplaneta/pkg/logger"
	"parts-service/internal/domain"
)

// ErrEntireCatalogConfirmationRequired возвращается, когда массовая операция по пустому фильтру
// затрагивает весь каталог, а клиент не передал confirm_entire_catalog.
var ErrEntireCatalogConfirmationRequired = errors.New("массовая операция над всем каталогом требует явного подтверждения (confirm_entire_catalog)")

func isFilterEmpty(f *partsv1.GetInventoryRequest) bool {
	if f == nil {
		return true
	}
	hasPhotoFilter := f.GetHasPhoto() != "" && f.GetHasPhoto() != "all"
	return !hasPhotoFilter &&
		f.GetSearch() == "" && f.GetCategory() == "" && f.GetBrand() == "" && f.GetModel() == "" &&
		f.GetLocation() == "" && f.GetSalesman() == "" && f.GetStatus() == "" && f.GetAddress() == "" &&
		f.GetNumber() == "" && f.GetOemCode() == "" && f.GetVin() == "" && f.GetBodyBrand() == "" &&
		f.GetEngineBrand() == "" && f.GetCarReleaseDate() == "" && f.GetCarReleasePeriod() == "" &&
		f.GetTransmission() == "" && f.GetDrive() == "" && f.GetCondition() == "" &&
		f.GetManufacturer() == "" && f.GetDefect() == "" && f.GetColor() == "" &&
		f.GetMinPrice() == "" && f.GetMaxPrice() == "" && f.GetMinQuantity() == "" && f.GetMaxQuantity() == "" &&
		f.GetFrontRear() == "" && f.GetLeftRight() == "" && f.GetTopBottom() == "" &&
		f.GetManufacturerCode() == "" && f.GetSupplierCode() == "" && f.GetTransmissionModel() == "" &&
		f.GetWearPercentage() == "" && f.GetSeason() == "" && f.GetDiameter() == "" &&
		f.GetWidth() == "" && f.GetProfile() == "" && f.GetTireQuantity() == "" && f.GetDrilling() == "" &&
		f.GetOffset() == "" && f.GetCenterHoleDiameter() == "" && f.GetTireModel() == ""
}

func validateBulkOperations(ops *partsv1.BulkFieldOperations) error {
	if ops == nil {
		return nil
	}
	if ops.Quantity != nil && ops.GetQuantity() < 0 {
		return domain.NewDomainError(domain.ErrValidation, "количество должно быть не менее 0")
	}
	if ops.Price != nil {
		val := ops.Price.Value
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return domain.NewDomainError(domain.ErrValidation, "некорректное значение цены")
		}
		switch ops.Price.Mode {
		case partsv1.PriceOperationMode_PRICE_OPERATION_MODE_PERCENT:
			if val < -100 {
				return domain.NewDomainError(domain.ErrValidation, "процент изменения цены не может быть меньше -100%")
			}
		case partsv1.PriceOperationMode_PRICE_OPERATION_MODE_OFFSET:
			// Смещение цены может быть отрицательным (скидка); итоговое значение ограничивается в SQL через GREATEST(0.0, ...).
		default:
			if val < 0 {
				return domain.NewDomainError(domain.ErrValidation, "цена не может быть отрицательной")
			}
		}
	}
	if ops.Name != nil && len(ops.GetName()) > 255 {
		return domain.NewDomainError(domain.ErrValidation, "название слишком длинное")
	}
	if ops.Description != nil && len(ops.GetDescription()) > 1000 {
		return domain.NewDomainError(domain.ErrValidation, "описание слишком длинное")
	}
	return nil
}

func inventoryQueryParamsFromProtoFilter(f *partsv1.GetInventoryRequest) domain.InventoryQueryParams {
	if f == nil {
		return domain.InventoryQueryParams{}
	}
	return domain.InventoryQueryParams{
		Search:             f.GetSearch(),
		Category:           f.GetCategory(),
		Brand:              f.GetBrand(),
		Model:              f.GetModel(),
		Location:           f.GetLocation(),
		Address:            f.GetAddress(),
		Salesman:           f.GetSalesman(),
		Status:             f.GetStatus(),
		HasPhoto:           f.GetHasPhoto(),
		Number:             f.GetNumber(),
		OEMCode:            f.GetOemCode(),
		VIN:                f.GetVin(),
		BodyBrand:          f.GetBodyBrand(),
		EngineBrand:        f.GetEngineBrand(),
		CarReleaseDate:     f.GetCarReleaseDate(),
		CarReleasePeriod:   f.GetCarReleasePeriod(),
		Transmission:       f.GetTransmission(),
		Drive:              f.GetDrive(),
		Condition:          f.GetCondition(),
		Manufacturer:       f.GetManufacturer(),
		Defect:             f.GetDefect(),
		Color:              f.GetColor(),
		MinPrice:           f.GetMinPrice(),
		MaxPrice:           f.GetMaxPrice(),
		MinQuantity:        f.GetMinQuantity(),
		MaxQuantity:        f.GetMaxQuantity(),
		FrontRear:          f.GetFrontRear(),
		LeftRight:          f.GetLeftRight(),
		TopBottom:          f.GetTopBottom(),
		ManufacturerCode:   f.GetManufacturerCode(),
		SupplierCode:       f.GetSupplierCode(),
		TransmissionModel:  f.GetTransmissionModel(),
		WearPercentage:     f.GetWearPercentage(),
		Season:             f.GetSeason(),
		Diameter:           f.GetDiameter(),
		Width:              f.GetWidth(),
		Profile:            f.GetProfile(),
		TireQuantity:       f.GetTireQuantity(),
		Drilling:           f.GetDrilling(),
		Offset:             f.GetOffset(),
		CenterHoleDiameter: f.GetCenterHoleDiameter(),
		TireModel:          f.GetTireModel(),
		Limit:              10000,
	}
}

func (s *inventoryService) searchPartIDsViaES(ctx context.Context, params domain.InventoryQueryParams) ([]int64, bool) {
	if strings.TrimSpace(params.Search) == "" || s.es == nil {
		return nil, false
	}
	esQuery := s.buildElasticsearchQuery(params)
	hits, total, err := s.es.SearchParts(ctx, esQuery, nil, 10000)
	if err != nil {
		slog.WarnContext(ctx, "resolvePartIDsFromFilter: Failed to search via Elasticsearch, falling back to database", logger.Err(err))
		return nil, false
	}
	if total > 10000 {
		slog.InfoContext(ctx, "resolvePartIDsFromFilter: Search matched >10000 items in Elasticsearch, resolving all IDs via database", slog.Int64("total", total))
		return nil, false
	}
	ids := make([]int64, len(hits))
	for i, hit := range hits {
		ids[i] = hit.Part.ID
	}
	return ids, true
}

func (s *inventoryService) resolvePartIDsFromFilter(ctx context.Context, f *partsv1.GetInventoryRequest) ([]int64, error) {
	params := inventoryQueryParamsFromProtoFilter(f)

	// Полнотекстовый поиск через Elasticsearch используем только при наличии поисковой строки Search
	if ids, ok := s.searchPartIDsViaES(ctx, params); ok {
		return ids, nil
	}

	filterMap := s.buildDatabaseFilters(params)
	filterMap["to_delete_at_is_null"] = true
	filterMap["quantity_gte"] = 0

	// limit = 0 означает отсутствие лимита в FindWithFilters (выбираются все совпавшие записи)
	dbParts, err := s.repo.FindWithFilters(ctx, filterMap, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("resolvePartIDsFromFilter: database query failed: %w", err)
	}
	ids := make([]int64, len(dbParts))
	for i, p := range dbParts {
		ids[i] = p.ID
	}
	return ids, nil
}

// BulkDeleteParts удаляет несколько запчастей с использованием worker pool для параллельной обработки
func (s *inventoryService) BulkDeleteParts(ctx context.Context, ids []int64) error {
	_, err := s.BulkDeletePartsWithProto(ctx, &partsv1.BulkDeletePartsRequest{
		Ids: ids,
	})
	return err
}

func collectPhotosToDelete(parts []domain.Part) []string {
	var photos []string
	for _, p := range parts {
		for _, photo := range p.Photos {
			if strings.TrimSpace(photo) != "" {
				photos = append(photos, photo)
			}
		}
	}
	return photos
}

func (s *inventoryService) resolveDeleteIDs(ctx context.Context, req *partsv1.BulkDeletePartsRequest) ([]int64, error) {
	scope := req.GetScope()
	if scope != nil && scope.GetType() == partsv1.BulkScopeType_BULK_SCOPE_TYPE_FILTER {
		if isFilterEmpty(scope.GetFilter()) && !req.GetConfirmEntireCatalog() {
			return nil, ErrEntireCatalogConfirmationRequired
		}
		resolved, err := s.resolvePartIDsFromFilter(ctx, scope.GetFilter())
		if err != nil {
			return nil, fmt.Errorf("ошибка выборки запчастей для удаления: %w", err)
		}
		return resolved, nil
	}
	if scope != nil && (scope.GetType() == partsv1.BulkScopeType_BULK_SCOPE_TYPE_IDS || len(scope.GetIds()) > 0) {
		return scope.GetIds(), nil
	}
	return req.GetIds(), nil
}

// BulkDeletePartsWithProto выполняет массовое удаление запчастей по Protobuf спецификации
func (s *inventoryService) BulkDeletePartsWithProto(ctx context.Context, req *partsv1.BulkDeletePartsRequest) (int, error) {
	if req == nil {
		return 0, nil
	}

	ids, err := s.resolveDeleteIDs(ctx, req)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}

	slog.InfoContext(ctx, "InventoryService.BulkDeletePartsWithProto: Starting bulk delete", slog.Int("count", len(ids)))

	// 1. Считываем фотографии для удаления файлов с диска после коммита БД
	partsToDelete, err := s.repo.FindWithFilters(ctx, map[string]interface{}{"ids_in": ids}, 0, len(ids))
	var photosToDelete []string
	if err == nil {
		photosToDelete = collectPhotosToDelete(partsToDelete)
	}

	// 2. Транзакционное удаление записей и публикация part_deleted в Outbox (ES и Redis синхронизируются пост-коммит)
	if err := s.repo.BulkDelete(ctx, ids); err != nil {
		slog.ErrorContext(ctx, "InventoryService.BulkDeletePartsWithProto: Failed to bulk delete in database", logger.Err(err))
		return 0, err
	}

	// 3. Зачистка физических файлов фото с диска после коммита в PostgreSQL
	for _, photo := range photosToDelete {
		if ctx.Err() != nil {
			slog.WarnContext(ctx, "Context cancelled during bulk photo cleanup", logger.Err(ctx.Err()))
			break
		}
		if err := DeletePhotoFile(photo); err != nil {
			slog.WarnContext(ctx, "Failed to delete photo file during bulk delete", logger.Err(err), slog.String("photo", photo))
		}
	}

	slog.InfoContext(ctx, "InventoryService.BulkDeletePartsWithProto: Successfully deleted parts", slog.Int("deleted_count", len(ids)))
	return len(ids), nil
}

func convertLegacyPartsUpdates(parts []*partsv1.BulkUpdatePartData) []map[string]interface{} {
	updates := make([]map[string]interface{}, len(parts))
	for i, p := range parts {
		m := make(map[string]interface{}, len(p.GetFields())+1)
		m["id"] = p.GetId()
		for k, v := range p.GetFields() {
			m[k] = v
		}
		updates[i] = m
	}
	return updates
}

func validateLegacyPartsUpdates(updates []map[string]interface{}) ([]map[string]interface{}, error) {
	processed := make([]map[string]interface{}, len(updates))
	for i, update := range updates {
		rawFields := make(map[string]interface{}, len(update))
		for k, v := range update {
			if k == "id" {
				continue
			}
			rawFields[k] = v
		}
		cleanFields, err := domain.ProcessPartUpdates(rawFields, nil)
		if err != nil {
			return nil, fmt.Errorf("элемент #%d: %w", i, err)
		}
		if idVal, exists := update["id"]; exists {
			cleanFields["id"] = idVal
		}
		processed[i] = cleanFields
	}
	return processed, nil
}

func (s *inventoryService) prepareBulkUpdateFilter(ctx context.Context, req *partsv1.BulkUpdatePartsRequest) (map[string]interface{}, bool, error) {
	if req.GetScope().GetType() == partsv1.BulkScopeType_BULK_SCOPE_TYPE_FILTER {
		if isFilterEmpty(req.GetScope().GetFilter()) && !req.GetConfirmEntireCatalog() {
			return nil, false, ErrEntireCatalogConfirmationRequired
		}

		params := inventoryQueryParamsFromProtoFilter(req.GetScope().GetFilter())
		// Резолвим IDs через Elasticsearch ТОЛЬКО если задан свободный текстовый поиск (Search != "").
		// Для структурных фильтров склада (наличие фото, статус, категория, бренд, склад и т.д.)
		// запрос выполняется напрямую в PostgreSQL без искусственного лимита Elasticsearch в 10 000.
		if strings.TrimSpace(params.Search) != "" {
			resolvedIDs, err := s.resolvePartIDsFromFilter(ctx, req.GetScope().GetFilter())
			if err != nil {
				return nil, false, fmt.Errorf("ошибка разрешения списка запчастей: %w", err)
			}
			if len(resolvedIDs) == 0 {
				return nil, true, nil
			}
			req.Scope.Type = partsv1.BulkScopeType_BULK_SCOPE_TYPE_IDS
			req.Scope.Ids = resolvedIDs
		}
	}

	var filterMap map[string]interface{}
	if req.GetScope().GetType() == partsv1.BulkScopeType_BULK_SCOPE_TYPE_FILTER && req.GetScope().GetFilter() != nil {
		params := inventoryQueryParamsFromProtoFilter(req.GetScope().GetFilter())
		filterMap = s.buildDatabaseFilters(params)
		filterMap["to_delete_at_is_null"] = true
		filterMap["quantity_gte"] = 0
	}
	return filterMap, false, nil
}

func (s *inventoryService) executeLegacyBulkUpdate(ctx context.Context, parts []*partsv1.BulkUpdatePartData) (int, error) {
	rawUpdates := convertLegacyPartsUpdates(parts)
	updates, err := validateLegacyPartsUpdates(rawUpdates)
	if err != nil {
		return 0, err
	}
	count, err := s.repo.BulkUpdate(ctx, updates)
	if err != nil {
		slog.ErrorContext(ctx, "InventoryService.BulkUpdateParts: Failed legacy bulk update", logger.Err(err))
		return 0, err
	}
	return count, nil
}

// BulkUpdateParts обновляет запчасти по Protobuf спецификации
func (s *inventoryService) BulkUpdateParts(ctx context.Context, req *partsv1.BulkUpdatePartsRequest) (int, error) {
	if req == nil {
		return 0, nil
	}

	if err := validateBulkOperations(req.GetOperations()); err != nil {
		return 0, err
	}

	slog.InfoContext(ctx, "InventoryService.BulkUpdateParts: Starting bulk update",
		slog.Bool("has_scope", req.GetScope() != nil),
		slog.Int("legacy_parts", len(req.GetParts())))

	var updatedCount int

	// Сценарий 1: Умный Scope (по IDs или по Filter)
	if req.GetScope() != nil {
		filterMap, earlyExit, err := s.prepareBulkUpdateFilter(ctx, req)
		if err != nil {
			return 0, err
		}
		if earlyExit {
			return 0, nil
		}

		parts, err := s.repo.BulkUpdateWithProto(ctx, req, filterMap)
		if err != nil {
			slog.ErrorContext(ctx, "InventoryService.BulkUpdateParts: Failed to update with proto scope", logger.Err(err))
			return 0, err
		}
		updatedCount = len(parts)
	} else if len(req.GetParts()) > 0 {
		// Сценарий 2: Обратная совместимость с массивом parts: [{id, fields}]
		count, err := s.executeLegacyBulkUpdate(ctx, req.GetParts())
		if err != nil {
			return 0, err
		}
		updatedCount = count
	}

	slog.InfoContext(ctx, "InventoryService.BulkUpdateParts: Successfully completed bulk update", slog.Int("updated_count", updatedCount))
	return updatedCount, nil
}
