package search

import (
	"strings"

	"parts-service/internal/catalog"
)

// GetPositionTermQueries проверяет, является ли терм маркером расположения/стороны,
// и возвращает запросы к колонкам front_rear, left_right, top_bottom.
func GetPositionTermQueries(term string) []esClause {
	matches := catalog.PositionMatchesForSearch(term)
	if len(matches) == 0 {
		return nil
	}

	queries := make([]esClause, 0, len(matches))
	for _, m := range matches {
		if strings.TrimSpace(m.Field) == "" || len(m.Values) == 0 {
			continue
		}
		queries = append(queries, esTerms(m.Field, m.Values))
	}
	return queries
}
