package service

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"avtoplaneta/pkg/cursor"
	"avtoplaneta/pkg/logger"
	"parts-service/internal/catalog"
	"parts-service/internal/domain"
	"parts-service/internal/search"
)

type inventoryCursor struct {
	ID     int64 `json:"id,omitempty"`
	ESSort []any `json:"es_sort,omitempty"`
}

func decodeInventoryCursor(token string) (inventoryCursor, error) {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return inventoryCursor{}, nil
	}
	var cur inventoryCursor
	if err := cursor.DecodeJSON(trimmed, &cur); err != nil {
		return inventoryCursor{}, domain.NewDomainError(domain.ErrValidation, "некорректный курсор пагинации")
	}
	if cur.ID <= 0 && len(cur.ESSort) == 0 {
		return inventoryCursor{}, domain.NewDomainError(domain.ErrValidation, "некорректный курсор пагинации")
	}
	return cur, nil
}

func encodeInventoryCursor(id int64, esSort []any) string {
	if id <= 0 && len(esSort) == 0 {
		return ""
	}
	encoded, err := cursor.EncodeJSON(inventoryCursor{
		ID:     id,
		ESSort: esSort,
	})
	if err != nil {
		return ""
	}
	return encoded
}

func hasNonEmpty(values ...string) bool {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return true
		}
	}
	return false
}

// GetInventory получает инвентарь запчастей с учетом фильтров и курсорной пагинации.
func (s *inventoryService) GetInventory(ctx context.Context, params domain.InventoryQueryParams) ([]domain.Part, error) {
	page, err := s.GetInventoryWithCount(ctx, params)
	return page.Parts, err
}

// GetInventoryWithCount получает страницу инвентаря запчастей с курсором и общим количеством.
func (s *inventoryService) GetInventoryWithCount(ctx context.Context, params domain.InventoryQueryParams) (domain.InventoryPage, error) {
	cur, err := decodeInventoryCursor(params.Cursor)
	if err != nil {
		return domain.InventoryPage{}, err
	}

	if s.shouldUseElasticsearch(params) && s.es != nil {
		return s.getInventoryFromElasticsearchPage(ctx, params, cur)
	}
	return s.getInventoryFromDatabasePage(ctx, params, cur)
}

// shouldUseElasticsearch определяет, использовать ли Elasticsearch
func (s *inventoryService) shouldUseElasticsearch(params domain.InventoryQueryParams) bool {
	hasPhoto := strings.ToLower(strings.TrimSpace(params.HasPhoto))
	hasPhotoFilter := hasPhoto != "" && hasPhoto != "all"

	return hasPhotoFilter || hasNonEmpty(
		params.Search, params.Category, params.Brand,
		params.Model, params.Location, params.Address, params.Salesman,
		params.Status, params.Number, params.OEMCode,
		params.VIN, params.BodyBrand, params.EngineBrand,
		params.CarReleaseDate, params.CarReleasePeriod, params.Transmission, params.Drive,
		params.Condition, params.Manufacturer, params.Defect, params.Color,
		params.MinPrice, params.MaxPrice, params.MinQuantity, params.MaxQuantity,
		params.FrontRear, params.LeftRight, params.TopBottom,
		params.ManufacturerCode, params.SupplierCode, params.TransmissionModel,
		params.WearPercentage, params.Season, params.Diameter,
		params.Width, params.Profile, params.TireQuantity,
		params.Drilling, params.Offset, params.CenterHoleDiameter, params.TireModel,
	)
}

// getInventoryFromElasticsearchPage получает страницу из Elasticsearch с использованием search_after.
// Fallback на PostgreSQL выполняется ТОЛЬКО при реальной ошибке/недоступности Elasticsearch.
func (s *inventoryService) getInventoryFromElasticsearchPage(ctx context.Context, params domain.InventoryQueryParams, cur inventoryCursor) (domain.InventoryPage, error) {
	esQuery := s.buildElasticsearchQuery(params)

	const maxESRefillBatches = 4
	parts := make([]domain.Part, 0, max(params.Limit, 16))
	searchAfter := cur.ESSort
	var totalES int64
	var staleTotal int64
	var lastProcessedHit search.SearchHit
	hasLastHit := false
	hasMore := false

	for attempt := 0; attempt < maxESRefillBatches; attempt++ {
		need := params.Limit
		if params.Limit > 0 {
			need = params.Limit - len(parts)
			if need <= 0 {
				break
			}
		}

		searchSize := need
		if searchSize > 0 {
			searchSize = need + 1
		}

		hits, batchTotal, err := s.es.SearchParts(ctx, esQuery, searchAfter, searchSize)
		if err != nil {
			if attempt == 0 {
				slog.WarnContext(ctx, "Error searching with Elasticsearch, falling back to database", logger.Err(err))
				return s.getInventoryFromDatabasePage(ctx, params, cur)
			}
			slog.WarnContext(ctx, "Error refilling underfilled Elasticsearch page, returning partial verified batch", logger.Err(err))
			break
		}
		if attempt == 0 {
			totalES = batchTotal
		}

		if len(hits) == 0 {
			hasMore = false
			break
		}

		batchHasMore := false
		if need > 0 && len(hits) > need {
			batchHasMore = true
			hits = hits[:need]
		}

		partIDs := make([]int64, len(hits))
		for i, hit := range hits {
			partIDs[i] = hit.Part.ID
		}

		// Получаем актуальные строки из PostgreSQL (Source of Truth)
		filters := map[string]interface{}{
			"ids_in":               partIDs,
			"to_delete_at_is_null": true,
			"quantity_gte":         0,
		}
		validParts, err := s.repo.FindWithFilters(ctx, filters, 0, 0)
		if err != nil {
			return domain.InventoryPage{}, err
		}

		validPartsMap := make(map[int64]domain.Part, len(validParts))
		for _, part := range validParts {
			validPartsMap[part.ID] = part
		}

		validInBatch := 0
		for _, hit := range hits {
			lastProcessedHit = hit
			hasLastHit = true
			if part, ok := validPartsMap[hit.Part.ID]; ok {
				parts = append(parts, part)
				validInBatch++
			}
		}
		staleTotal += int64(len(hits) - validInBatch)
		hasMore = batchHasMore

		if !hasMore || params.Limit <= 0 || len(parts) >= params.Limit || len(lastProcessedHit.Sort) == 0 {
			break
		}
		searchAfter = lastProcessedHit.Sort
	}

	if len(parts) == 0 && !hasMore {
		return domain.InventoryPage{
			Parts: []domain.Part{},
			Total: 0,
			Limit: params.Limit,
		}, nil
	}

	adjustedTotal := totalES - staleTotal
	if adjustedTotal < int64(len(parts)) {
		adjustedTotal = int64(len(parts))
	}
	if len(cur.ESSort) == 0 && !hasMore {
		adjustedTotal = int64(len(parts))
	}

	var nextCursor string
	if hasMore && hasLastHit {
		lastID := lastProcessedHit.Part.ID
		if len(parts) > 0 {
			lastID = parts[len(parts)-1].ID
		}
		nextCursor = encodeInventoryCursor(lastID, lastProcessedHit.Sort)
	}

	return domain.InventoryPage{
		Parts:      parts,
		Total:      adjustedTotal,
		Limit:      params.Limit,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// buildElasticsearchQuery строит запрос для Elasticsearch (делегирует в search.BuildElasticsearchQuery)
func (s *inventoryService) buildElasticsearchQuery(params domain.InventoryQueryParams) map[string]interface{} {
	return search.BuildElasticsearchQuery(params)
}

// getInventoryFromDatabasePage получает страницу данных из PostgreSQL через keyset-пагинацию (id < cursorID).
func (s *inventoryService) getInventoryFromDatabasePage(ctx context.Context, params domain.InventoryQueryParams, cur inventoryCursor) (domain.InventoryPage, error) {
	filters := s.buildDatabaseFilters(params)
	// Add default filters
	filters["to_delete_at_is_null"] = true
	filters["quantity_gte"] = 0

	queryLimit := 0
	if params.Limit > 0 {
		queryLimit = params.Limit + 1
	}

	parts, err := s.repo.FindWithFilters(ctx, filters, cur.ID, queryLimit)
	if err != nil {
		return domain.InventoryPage{}, err
	}

	hasMore := false
	if params.Limit > 0 && len(parts) > params.Limit {
		hasMore = true
		parts = parts[:params.Limit]
	}

	var nextCursor string
	if hasMore && len(parts) > 0 {
		nextCursor = encodeInventoryCursor(parts[len(parts)-1].ID, nil)
	}

	count, err := s.repo.CountWithFilters(ctx, filters)
	if err != nil {
		slog.WarnContext(ctx, "Failed to count parts with filters, falling back to len(parts)", logger.Err(err))
		count = int64(len(parts))
	}

	if parts == nil {
		parts = []domain.Part{}
	}

	return domain.InventoryPage{
		Parts:      parts,
		Total:      count,
		Limit:      params.Limit,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// buildDatabaseFilters строит фильтры для базы данных
func (s *inventoryService) buildDatabaseFilters(params domain.InventoryQueryParams) map[string]interface{} {
	filters := make(map[string]interface{})

	if v := strings.TrimSpace(params.Search); v != "" {
		filters["search"] = v
	}
	if v := strings.TrimSpace(params.Category); v != "" {
		filters["category_ilike"] = catalog.ExpandCategorySynonyms(v)
	}
	if v := strings.TrimSpace(params.Brand); v != "" {
		filters["brand_ilike"] = v
	}
	if v := strings.TrimSpace(params.Model); v != "" {
		filters["model_ilike"] = v
	}
	if v := strings.TrimSpace(params.Location); v != "" {
		filters["location_ilike"] = v
	}
	if v := strings.TrimSpace(params.Address); v != "" {
		filters["address_ilike"] = v
	}
	if v := strings.TrimSpace(params.Salesman); v != "" {
		filters["salesman_ilike"] = v
	}
	if v := strings.TrimSpace(params.Status); v != "" {
		filters["status"] = v
	}
	switch strings.ToLower(strings.TrimSpace(params.HasPhoto)) {
	case "with":
		filters["has_photo"] = true
	case "without":
		filters["has_photo"] = false
	}
	if v := strings.TrimSpace(params.Number); v != "" {
		filters["number_exact"] = v
	}
	if v := strings.TrimSpace(params.OEMCode); v != "" {
		filters["oem_code_exact"] = v
	}
	if v := strings.TrimSpace(params.VIN); v != "" {
		filters["vin_ilike"] = v
	}
	if v := strings.TrimSpace(params.BodyBrand); v != "" {
		filters["body_brand_ilike"] = v
	}
	if v := strings.TrimSpace(params.EngineBrand); v != "" {
		filters["engine_brand_ilike"] = v
	}
	if v := strings.TrimSpace(params.CarReleaseDate); v != "" {
		filters["car_release_date_ilike"] = v
	}
	if v := strings.TrimSpace(params.CarReleasePeriod); v != "" {
		filters["car_release_period_ilike"] = v
	}
	if v := strings.TrimSpace(params.Transmission); v != "" {
		filters["transmission_exact"] = v
	}
	if v := strings.TrimSpace(params.Drive); v != "" {
		filters["drive_exact"] = v
	}
	if v := strings.TrimSpace(params.Condition); v != "" {
		filters["condition_ilike"] = v
	}
	if v := strings.TrimSpace(params.Manufacturer); v != "" {
		filters["manufacturer_ilike"] = v
	}
	if v := strings.TrimSpace(params.Defect); v != "" {
		filters["defect_ilike"] = v
	}
	if v := strings.TrimSpace(params.Color); v != "" {
		filters["color_ilike"] = v
	}
	if v := strings.TrimSpace(params.MinPrice); v != "" {
		if val, err := strconv.ParseFloat(v, 64); err == nil {
			filters["min_price"] = val
		}
	}
	if v := strings.TrimSpace(params.MaxPrice); v != "" {
		if val, err := strconv.ParseFloat(v, 64); err == nil {
			filters["max_price"] = val
		}
	}
	if v := strings.TrimSpace(params.MinQuantity); v != "" {
		if val, err := strconv.Atoi(v); err == nil {
			filters["min_quantity"] = val
		}
	}
	if v := strings.TrimSpace(params.MaxQuantity); v != "" {
		if val, err := strconv.Atoi(v); err == nil {
			filters["max_quantity"] = val
		}
	}
	if v := strings.TrimSpace(params.FrontRear); v != "" {
		filters["front_rear_exact"] = v
	}
	if v := strings.TrimSpace(params.LeftRight); v != "" {
		filters["left_right_exact"] = v
	}
	if v := strings.TrimSpace(params.TopBottom); v != "" {
		filters["top_bottom_exact"] = v
	}
	if v := strings.TrimSpace(params.ManufacturerCode); v != "" {
		filters["manufacturer_code_exact"] = v
	}
	if v := strings.TrimSpace(params.SupplierCode); v != "" {
		filters["supplier_code_exact"] = v
	}
	if v := strings.TrimSpace(params.TransmissionModel); v != "" {
		filters["transmission_model_ilike"] = v
	}
	if v := strings.TrimSpace(params.WearPercentage); v != "" {
		filters["wear_percentage_ilike"] = v
	}
	if v := strings.TrimSpace(params.Season); v != "" {
		filters["season_ilike"] = v
	}
	if v := strings.TrimSpace(params.Diameter); v != "" {
		filters["diameter_ilike"] = v
	}
	if v := strings.TrimSpace(params.Width); v != "" {
		filters["width_ilike"] = v
	}
	if v := strings.TrimSpace(params.Profile); v != "" {
		filters["profile_ilike"] = v
	}
	if v := strings.TrimSpace(params.TireQuantity); v != "" {
		filters["tire_quantity_ilike"] = v
	}
	if v := strings.TrimSpace(params.Drilling); v != "" {
		filters["drilling_ilike"] = v
	}
	if v := strings.TrimSpace(params.Offset); v != "" {
		filters["offset_ilike"] = v
	}
	if v := strings.TrimSpace(params.CenterHoleDiameter); v != "" {
		filters["center_hole_diameter_ilike"] = v
	}
	if v := strings.TrimSpace(params.TireModel); v != "" {
		filters["tire_model_ilike"] = v
	}

	return filters
}
