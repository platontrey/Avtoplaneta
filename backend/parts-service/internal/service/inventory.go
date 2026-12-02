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
	return params.Search != "" || params.Category != "" || params.Brand != "" ||
		params.Model != "" || params.Location != "" || params.Address != "" || params.Salesman != "" ||
		params.Status != "" || params.HasPhoto != "" || params.Number != "" || params.OEMCode != "" ||
		params.VIN != "" || params.BodyBrand != "" || params.EngineBrand != "" ||
		params.CarReleaseDate != "" || params.CarReleasePeriod != "" || params.Transmission != "" || params.Drive != "" ||
		params.Condition != "" || params.Manufacturer != "" || params.Defect != "" || params.Color != "" ||
		params.MinPrice != "" || params.MaxPrice != "" || params.MinQuantity != "" || params.MaxQuantity != "" ||
		params.FrontRear != "" || params.LeftRight != "" || params.TopBottom != "" ||
		params.ManufacturerCode != "" || params.SupplierCode != "" || params.TransmissionModel != "" ||
		params.WearPercentage != "" || params.Season != "" || params.Diameter != "" ||
		params.Width != "" || params.Profile != "" || params.TireQuantity != "" ||
		params.Drilling != "" || params.Offset != "" || params.CenterHoleDiameter != "" || params.TireModel != ""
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

	if params.Search != "" {
		filters["search"] = params.Search
	}
	if params.Category != "" {
		filters["category_ilike"] = catalog.ExpandCategorySynonyms(params.Category)
	}
	if params.Brand != "" {
		filters["brand_ilike"] = params.Brand
	}
	if params.Model != "" {
		filters["model_ilike"] = params.Model
	}
	if v := strings.TrimSpace(params.Location); v != "" {
		filters["location_exact"] = v
	}
	if v := strings.TrimSpace(params.Address); v != "" {
		filters["address_exact"] = v
	}
	if params.Salesman != "" {
		filters["salesman_ilike"] = params.Salesman
	}
	if params.Status != "" {
		filters["status"] = params.Status
	}
	if params.HasPhoto != "" && params.HasPhoto != "all" {
		var hasPhotoBool bool
		if params.HasPhoto == "with" {
			hasPhotoBool = true
		} else if params.HasPhoto == "without" {
			hasPhotoBool = false
		}
		filters["has_photo"] = hasPhotoBool
	}
	if v := strings.TrimSpace(params.Number); v != "" {
		filters["number_exact"] = v
	}
	if v := strings.TrimSpace(params.OEMCode); v != "" {
		filters["oem_code_exact"] = v
	}
	if params.VIN != "" {
		filters["vin_ilike"] = params.VIN
	}
	if params.BodyBrand != "" {
		filters["body_brand_ilike"] = params.BodyBrand
	}
	if params.EngineBrand != "" {
		filters["engine_brand_ilike"] = params.EngineBrand
	}
	if params.CarReleaseDate != "" {
		filters["car_release_date_ilike"] = params.CarReleaseDate
	}
	if params.CarReleasePeriod != "" {
		filters["car_release_period_ilike"] = params.CarReleasePeriod
	}
	if v := strings.TrimSpace(params.Transmission); v != "" {
		filters["transmission_exact"] = v
	}
	if v := strings.TrimSpace(params.Drive); v != "" {
		filters["drive_exact"] = v
	}
	if params.Condition != "" {
		filters["condition_ilike"] = params.Condition
	}
	if params.Manufacturer != "" {
		filters["manufacturer_ilike"] = params.Manufacturer
	}
	if params.Defect != "" {
		filters["defect_ilike"] = params.Defect
	}
	if v := strings.TrimSpace(params.Color); v != "" {
		filters["color_exact"] = v
	}
	if params.MinPrice != "" {
		if val, err := strconv.ParseFloat(params.MinPrice, 64); err == nil {
			filters["min_price"] = val
		}
	}
	if params.MaxPrice != "" {
		if val, err := strconv.ParseFloat(params.MaxPrice, 64); err == nil {
			filters["max_price"] = val
		}
	}
	if params.MinQuantity != "" {
		if val, err := strconv.Atoi(params.MinQuantity); err == nil {
			filters["min_quantity"] = val
		}
	}
	if params.MaxQuantity != "" {
		if val, err := strconv.Atoi(params.MaxQuantity); err == nil {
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
		filters["transmission_model_exact"] = v
	}
	if params.WearPercentage != "" {
		filters["wear_percentage_ilike"] = params.WearPercentage
	}
	if params.Season != "" {
		filters["season_ilike"] = params.Season
	}
	if params.Diameter != "" {
		filters["diameter_ilike"] = params.Diameter
	}
	if params.Width != "" {
		filters["width_ilike"] = params.Width
	}
	if params.Profile != "" {
		filters["profile_ilike"] = params.Profile
	}
	if params.TireQuantity != "" {
		filters["tire_quantity_ilike"] = params.TireQuantity
	}
	if params.Drilling != "" {
		filters["drilling_ilike"] = params.Drilling
	}
	if params.Offset != "" {
		filters["offset_ilike"] = params.Offset
	}
	if params.CenterHoleDiameter != "" {
		filters["center_hole_diameter_ilike"] = params.CenterHoleDiameter
	}
	if params.TireModel != "" {
		filters["tire_model_ilike"] = params.TireModel
	}

	return filters
}
