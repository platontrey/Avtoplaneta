package search

import (
	"strings"

	"avtoplaneta/pkg/constants"
	"parts-service/internal/domain"
)

// BuildElasticsearchQuery строит запрос для Elasticsearch.
func BuildElasticsearchQuery(params domain.InventoryQueryParams) esClause {
	must := make([]esClause, 0, 8)
	should := make([]esClause, 0, 8)
	filter := make([]esClause, 0, 16)

	// Показываем только валидные и дефектные детали (quantity >= 0), исключая помеченные на удаление.
	filter = append(filter, esRange("quantity", esClause{"gte": constants.PartQuantityDefective}))
	filter = append(filter, buildQueryFilters(params)...)

	if trimmedSearch := strings.TrimSpace(params.Search); trimmedSearch != "" {
		fragments := SplitMultiSearchQuery(trimmedSearch)
		switch len(fragments) {
		case 0:
		case 1:
			searchMust, searchShould := buildFragmentClauses(fragments[0])
			must = append(must, searchMust...)
			should = append(should, searchShould...)
		default:
			if multi := buildMultiSearchQuery(fragments); multi != nil {
				must = append(must, multi)
			}
		}
	}

	mustNot := []esClause{esExists("to_delete_at")}
	return esBool(must, filter, should, mustNot, 0)
}
