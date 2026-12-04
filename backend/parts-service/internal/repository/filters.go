package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/Masterminds/squirrel"

	"parts-service/internal/catalog"
	"parts-service/internal/domain"
	"parts-service/internal/search"
)

// ─── FindWithFilters (Squirrel dynamic query) ───────────────────────────────

func asString(value interface{}) (string, bool) {
	s, ok := value.(string)
	return s, ok
}

func asBool(value interface{}) (bool, bool) {
	switch v := value.(type) {
	case bool:
		return v, true
	case *bool:
		if v == nil {
			return false, false
		}
		return *v, true
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "1", "active", "yes", "on":
			return true, true
		case "false", "0", "inactive", "no", "off":
			return false, true
		}
	}
	return false, false
}

func buildCategoryPredicates(value interface{}) squirrel.Sqlizer {
	if variants, ok := value.([]string); ok {
		conds := make([]squirrel.Sqlizer, 0, len(variants))
		for _, v := range variants {
			if trimmed := strings.TrimSpace(v); trimmed != "" {
				conds = append(conds, squirrel.Expr("category ILIKE ?", "%"+trimmed+"%"))
			}
		}
		if len(conds) > 0 {
			return squirrel.Or(conds)
		}
		return nil
	}
	if str, ok := value.(string); ok {
		if trimmed := strings.TrimSpace(str); trimmed != "" {
			return squirrel.Expr("category ILIKE ?", "%"+trimmed+"%")
		}
	}
	return nil
}

func buildConditionPredicate(value interface{}) squirrel.Sqlizer {
	s, ok := asString(value)
	if !ok {
		return nil
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}

	synonyms := catalog.ExpandConditionSynonyms(trimmed)
	seenExact := make(map[string]struct{}, len(synonyms))
	exactLower := make([]string, 0, len(synonyms))
	var conds []squirrel.Sqlizer

	for _, syn := range synonyms {
		clean := strings.TrimSpace(syn)
		if clean == "" {
			continue
		}
		lower := strings.ToLower(clean)
		if _, exists := seenExact[lower]; exists {
			continue
		}
		seenExact[lower] = struct{}{}
		exactLower = append(exactLower, lower)
		// Для коротких форм "бу" / "б у" не ставим *ILIKE*, чтобы исключить ложные совпадения на произвольных словах.
		if lower != "бу" && lower != "б у" {
			conds = append(conds, squirrel.Expr("condition ILIKE ?", "%"+clean+"%"))
		}
	}

	if len(exactLower) == 1 {
		conds = append(conds, squirrel.Expr("LOWER(BTRIM(condition)) = ?", exactLower[0]))
	} else if len(exactLower) > 1 {
		placeholders := strings.Repeat("?,", len(exactLower))
		placeholders = placeholders[:len(placeholders)-1]
		args := make([]interface{}, len(exactLower))
		for i, v := range exactLower {
			args[i] = v
		}
		conds = append(conds, squirrel.Expr(fmt.Sprintf("LOWER(BTRIM(condition)) IN (%s)", placeholders), args...))
	}

	if len(conds) == 0 {
		return nil
	}
	return squirrel.Or(conds)
}

func buildExactSynonymPredicate(col string, synonyms []string) squirrel.Sqlizer {
	seen := make(map[string]struct{}, len(synonyms))
	cleanSyns := make([]string, 0, len(synonyms))
	for _, syn := range synonyms {
		clean := strings.TrimSpace(syn)
		if clean == "" {
			continue
		}
		lower := strings.ToLower(clean)
		if _, exists := seen[lower]; exists {
			continue
		}
		seen[lower] = struct{}{}
		cleanSyns = append(cleanSyns, lower)
	}
	if len(cleanSyns) == 0 {
		return nil
	}
	if len(cleanSyns) == 1 {
		return squirrel.Expr(fmt.Sprintf("LOWER(BTRIM(%s)) = ?", col), cleanSyns[0])
	}
	placeholders := strings.Repeat("?,", len(cleanSyns))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]interface{}, len(cleanSyns))
	for i, s := range cleanSyns {
		args[i] = s
	}
	return squirrel.Expr(fmt.Sprintf("LOWER(BTRIM(%s)) IN (%s)", col, placeholders), args...)
}

func buildKeywordSynonymPredicate(
	col string,
	value interface{},
	expandSynonyms func(string) []string,
	expandPrefixes func(string) []string,
) squirrel.Sqlizer {
	s, ok := asString(value)
	if !ok {
		return nil
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}

	exactPred := buildExactSynonymPredicate(col, expandSynonyms(trimmed))
	var prefixes []string
	if expandPrefixes != nil {
		prefixes = expandPrefixes(trimmed)
	}
	if len(prefixes) == 0 {
		return exactPred
	}

	conds := make([]squirrel.Sqlizer, 0, 1+len(prefixes))
	if exactPred != nil {
		conds = append(conds, exactPred)
	}
	seenPrefix := make(map[string]struct{}, len(prefixes))
	for _, p := range prefixes {
		lower := strings.ToLower(p)
		if lower == "" {
			continue
		}
		if _, exists := seenPrefix[lower]; exists {
			continue
		}
		seenPrefix[lower] = struct{}{}
		conds = append(conds, squirrel.Expr(fmt.Sprintf("BTRIM(%s) ILIKE ?", col), p+"%"))
	}
	if len(conds) == 0 {
		return nil
	}
	if len(conds) == 1 {
		return conds[0]
	}
	return squirrel.Or(conds)
}

var fallbackSearchColumns = []string{
	"name", "description", "brand", "model", "number", "oem_code", "vin", "category",
	"car_release_date", "car_release_period", "body_brand", "engine_brand",
	"manufacturer", "manufacturer_code", "supplier_code", "tire_model",
}

func buildSearchTermSqlizer(term string) squirrel.Sqlizer {
	termPattern := "%" + term + "%"
	var b strings.Builder
	b.WriteByte('(')
	args := make([]interface{}, len(fallbackSearchColumns))
	for i, col := range fallbackSearchColumns {
		if i > 0 {
			b.WriteString(" OR ")
		}
		b.WriteString(col)
		b.WriteString(" ILIKE ?")
		args[i] = termPattern
	}
	baseExpr := b.String()

	cleanTerm := strings.ToLower(term)
	if strings.HasPrefix(cleanTerm, "перед") || cleanTerm == "front" {
		baseExpr += " OR front_rear = 'F' OR front_rear ILIKE '%перед%'"
	} else if strings.HasPrefix(cleanTerm, "зад") || cleanTerm == "rear" {
		baseExpr += " OR front_rear = 'R' OR front_rear ILIKE '%зад%'"
	}
	if strings.HasPrefix(cleanTerm, "прав") || cleanTerm == "right" {
		baseExpr += " OR left_right = 'R' OR left_right ILIKE '%прав%'"
	} else if strings.HasPrefix(cleanTerm, "лев") || cleanTerm == "left" {
		baseExpr += " OR left_right = 'L' OR left_right ILIKE '%лев%'"
	}
	if strings.HasPrefix(cleanTerm, "верх") || cleanTerm == "top" || cleanTerm == "upper" {
		baseExpr += " OR top_bottom = 'T' OR top_bottom = 'U' OR top_bottom ILIKE '%верх%'"
	} else if strings.HasPrefix(cleanTerm, "низ") || cleanTerm == "bottom" || cleanTerm == "lower" {
		baseExpr += " OR top_bottom = 'B' OR top_bottom = 'L' OR top_bottom ILIKE '%низ%'"
	} else if strings.HasPrefix(cleanTerm, "серед") || strings.HasPrefix(cleanTerm, "средн") || cleanTerm == "mid" || cleanTerm == "middle" {
		baseExpr += " OR LOWER(BTRIM(top_bottom)) = 'm' OR top_bottom ILIKE '%серед%' OR top_bottom ILIKE '%средн%'"
	}
	baseExpr += ")"
	return squirrel.Expr(baseExpr, args...)
}

func buildFragmentAndPred(frag string) squirrel.Sqlizer {
	var andPreds []squirrel.Sqlizer
	for _, term := range strings.Fields(frag) {
		if strings.TrimSpace(term) != "" {
			andPreds = append(andPreds, buildSearchTermSqlizer(term))
		}
	}
	if len(andPreds) == 0 {
		return nil
	}
	return squirrel.And(andPreds)
}

func buildSearchPredicates(searchStr string) []squirrel.Sqlizer {
	searchStr = strings.TrimSpace(searchStr)
	if searchStr == "" {
		return nil
	}

	fragments := search.SplitMultiSearchQuery(searchStr)
	if len(fragments) > 1 {
		var orPreds []squirrel.Sqlizer
		for _, frag := range fragments {
			if pred := buildFragmentAndPred(frag); pred != nil {
				orPreds = append(orPreds, pred)
			}
		}
		if len(orPreds) > 0 {
			return []squirrel.Sqlizer{squirrel.Or(orPreds)}
		}
		return nil
	}

	if len(fragments) == 1 {
		var preds []squirrel.Sqlizer
		for _, term := range strings.Fields(fragments[0]) {
			if strings.TrimSpace(term) != "" {
				preds = append(preds, buildSearchTermSqlizer(term))
			}
		}
		return preds
	}

	return nil
}

func appendILIKEPredicate(preds []squirrel.Sqlizer, col string, value interface{}) []squirrel.Sqlizer {
	if s, ok := asString(value); ok {
		trimmed := strings.TrimSpace(s)
		if trimmed != "" {
			if col == "offset" {
				col = `"offset"`
			}
			return append(preds, squirrel.Expr(col+" ILIKE ?", "%"+trimmed+"%"))
		}
	}
	return preds
}

func appendExactPredicate(preds []squirrel.Sqlizer, col string, value interface{}) []squirrel.Sqlizer {
	if s, ok := asString(value); ok {
		trimmed := strings.TrimSpace(s)
		if trimmed != "" {
			return append(preds, squirrel.Expr(fmt.Sprintf("LOWER(BTRIM(%s)) = LOWER(?)", col), trimmed))
		}
	}
	return preds
}

func appendNormalizedCodePredicate(preds []squirrel.Sqlizer, col string, value interface{}) []squirrel.Sqlizer {
	if s, ok := asString(value); ok {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			return preds
		}
		clean := search.CleanPartNumber(trimmed)
		if clean == "" {
			return append(preds, squirrel.Expr(fmt.Sprintf("LOWER(BTRIM(%s)) = LOWER(?)", col), trimmed))
		}
		return append(preds, squirrel.Expr(
			fmt.Sprintf("(LOWER(BTRIM(%s)) = LOWER(?) OR regexp_replace(LOWER(%s), '[^a-z0-9а-яё]+', '', 'g') = ?)", col, col),
			trimmed, clean,
		))
	}
	return preds
}

func (r *partRepository) buildFilterPredicates(filters map[string]interface{}) []squirrel.Sqlizer {
	var preds []squirrel.Sqlizer

	for key, value := range filters {
		switch key {
		case "ids_in":
			preds = append(preds, squirrel.Eq{"id": value})
		case "to_delete_at_is_null":
			if b, ok := value.(bool); ok && b {
				preds = append(preds, squirrel.Expr("to_delete_at IS NULL"))
			}
		case "quantity_gte":
			preds = append(preds, squirrel.GtOrEq{"quantity": value})
		case "category_ilike":
			if pred := buildCategoryPredicates(value); pred != nil {
				preds = append(preds, pred)
			}
		case "brand_ilike":
			preds = appendILIKEPredicate(preds, "brand", value)
		case "model_ilike":
			preds = appendILIKEPredicate(preds, "model", value)
		case "location_ilike":
			preds = appendILIKEPredicate(preds, "location", value)
		case "address_ilike":
			preds = appendILIKEPredicate(preds, "address", value)
		case "salesman_ilike":
			preds = appendILIKEPredicate(preds, "salesman", value)
		case "status":
			if b, ok := asBool(value); ok {
				preds = append(preds, squirrel.Eq{"status": b})
			} else {
				preds = append(preds, squirrel.Expr("FALSE"))
			}
		case "has_photo":
			if b, ok := value.(bool); ok {
				if b {
					preds = append(preds, squirrel.Expr("photos IS NOT NULL AND CASE WHEN jsonb_typeof(photos) = 'array' THEN jsonb_array_length(photos) > 0 ELSE false END"))
				} else {
					preds = append(preds, squirrel.Expr("(photos IS NULL OR CASE WHEN jsonb_typeof(photos) = 'array' THEN jsonb_array_length(photos) = 0 ELSE true END)"))
				}
			}
		case "number_exact":
			preds = appendNormalizedCodePredicate(preds, "number", value)
		case "oem_code_exact":
			preds = appendNormalizedCodePredicate(preds, "oem_code", value)
		case "vin_ilike":
			preds = appendILIKEPredicate(preds, "vin", value)
		case "body_brand_ilike":
			preds = appendILIKEPredicate(preds, "body_brand", value)
		case "engine_brand_ilike":
			preds = appendILIKEPredicate(preds, "engine_brand", value)
		case "car_release_date_ilike":
			preds = appendILIKEPredicate(preds, "car_release_date", value)
		case "car_release_period_ilike":
			preds = appendILIKEPredicate(preds, "car_release_period", value)
		case "transmission_exact":
			if pred := buildKeywordSynonymPredicate("transmission", value, catalog.ExpandTransmissionSynonyms, catalog.ExpandTransmissionPrefixes); pred != nil {
				preds = append(preds, pred)
			}
		case "drive_exact":
			if pred := buildKeywordSynonymPredicate("drive", value, catalog.ExpandDriveSynonyms, catalog.ExpandDrivePrefixes); pred != nil {
				preds = append(preds, pred)
			}
		case "condition_ilike":
			if pred := buildConditionPredicate(value); pred != nil {
				preds = append(preds, pred)
			}
		case "manufacturer_ilike":
			preds = appendILIKEPredicate(preds, "manufacturer", value)
		case "defect_ilike":
			preds = appendILIKEPredicate(preds, "defect", value)
		case "color_ilike":
			preds = appendILIKEPredicate(preds, "color", value)
		case "min_price":
			preds = append(preds, squirrel.GtOrEq{"price": value})
		case "max_price":
			preds = append(preds, squirrel.LtOrEq{"price": value})
		case "min_quantity":
			preds = append(preds, squirrel.GtOrEq{"quantity": value})
		case "max_quantity":
			preds = append(preds, squirrel.LtOrEq{"quantity": value})
		case "front_rear_exact":
			if s, ok := asString(value); ok {
				if pred := buildExactSynonymPredicate("front_rear", catalog.ExpandFrontRearSynonyms(s)); pred != nil {
					preds = append(preds, pred)
				}
			}
		case "left_right_exact":
			if s, ok := asString(value); ok {
				if pred := buildExactSynonymPredicate("left_right", catalog.ExpandLeftRightSynonyms(s)); pred != nil {
					preds = append(preds, pred)
				}
			}
		case "top_bottom_exact":
			if s, ok := asString(value); ok {
				if pred := buildExactSynonymPredicate("top_bottom", catalog.ExpandTopBottomSynonyms(s)); pred != nil {
					preds = append(preds, pred)
				}
			}
		case "manufacturer_code_exact":
			preds = appendNormalizedCodePredicate(preds, "manufacturer_code", value)
		case "supplier_code_exact":
			preds = appendExactPredicate(preds, "supplier_code", value)
		case "transmission_model_ilike":
			preds = appendILIKEPredicate(preds, "transmission_model", value)
		case "wear_percentage_ilike":
			preds = appendILIKEPredicate(preds, "wear_percentage", value)
		case "season_ilike":
			preds = appendILIKEPredicate(preds, "season", value)
		case "diameter_ilike":
			preds = appendILIKEPredicate(preds, "diameter", value)
		case "width_ilike":
			preds = appendILIKEPredicate(preds, "width", value)
		case "profile_ilike":
			preds = appendILIKEPredicate(preds, "profile", value)
		case "tire_quantity_ilike":
			preds = appendILIKEPredicate(preds, "tire_quantity", value)
		case "drilling_ilike":
			preds = appendILIKEPredicate(preds, "drilling", value)
		case "offset_ilike":
			preds = appendILIKEPredicate(preds, "offset", value)
		case "center_hole_diameter_ilike":
			preds = appendILIKEPredicate(preds, "center_hole_diameter", value)
		case "tire_model_ilike":
			preds = appendILIKEPredicate(preds, "tire_model", value)
		case "search":
			if s, ok := asString(value); ok {
				if sp := buildSearchPredicates(s); len(sp) > 0 {
					preds = append(preds, sp...)
				}
			}
		}
	}
	return preds
}

func (r *partRepository) FindWithFilters(ctx context.Context, filters map[string]interface{}, cursorID int64, limit int) ([]domain.Part, error) {
	builder := r.psq.Select(partColumns).From("parts").Where("deleted_at IS NULL")

	for _, pred := range r.buildFilterPredicates(filters) {
		builder = builder.Where(pred)
	}

	if cursorID > 0 {
		builder = builder.Where(squirrel.Lt{"id": cursorID})
	}

	builder = builder.OrderBy("id DESC")

	if limit > 0 {
		builder = builder.Limit(uint64(limit))
	}

	sql, args, err := builder.ToSql()
	if err != nil {
		return nil, err
	}

	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanParts(rows)
}

func (r *partRepository) CountWithFilters(ctx context.Context, filters map[string]interface{}) (int64, error) {
	builder := r.psq.Select("COUNT(*)").From("parts").Where("deleted_at IS NULL")

	for _, pred := range r.buildFilterPredicates(filters) {
		builder = builder.Where(pred)
	}

	sql, args, err := builder.ToSql()
	if err != nil {
		return 0, err
	}

	var count int64
	err = r.pool.QueryRow(ctx, sql, args...).Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil
}
