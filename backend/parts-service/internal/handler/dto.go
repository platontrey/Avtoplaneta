package handler

import "parts-service/internal/domain"

var uiOnlyPartFields = []string{
	"to_delete_at_formatted",
	"time_until_deletion",
	"toDeleteAtFormatted",
	"timeUntilDeletion",
	"photoPreview",
}

func sanitizePartUpdatePayload(updates map[string]interface{}) {
	for _, key := range uiOnlyPartFields {
		delete(updates, key)
	}
}

func isUIOnlyPartField(key string) bool {
	for _, k := range uiOnlyPartFields {
		if k == key {
			return true
		}
	}
	return false
}

// StatisticsResponse HTTP DTO для ответа эндпоинта статистики склада.
type StatisticsResponse struct {
	TotalParts     int             `json:"total_parts"`
	TotalQuantity  int             `json:"total_quantity"`
	TotalValue     float64         `json:"total_value"`
	TotalEarnings  float64         `json:"total_earnings"`
	PartsGrowth    float64         `json:"parts_growth"`
	QuantityGrowth float64         `json:"quantity_growth"`
	ValueGrowth    float64         `json:"value_growth"`
	EarningsGrowth float64         `json:"earnings_growth"`
	Categories     []CategoryCount `json:"categories"`
	MonthlySales   []MonthlySales  `json:"monthly_sales"`
}

// CategoryCount HTTP DTO количества запчастей в категории.
type CategoryCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// MonthlySales HTTP DTO помесячной выручки.
type MonthlySales struct {
	Month string  `json:"month"`
	Sales float64 `json:"sales"`
}

func toStatisticsResponse(stats domain.InventoryStatistics) StatisticsResponse {
	categories := make([]CategoryCount, len(stats.Categories))
	for i, c := range stats.Categories {
		categories[i] = CategoryCount{
			Name:  c.Name,
			Count: c.Count,
		}
	}

	monthlySales := make([]MonthlySales, len(stats.MonthlySales))
	for i, m := range stats.MonthlySales {
		monthlySales[i] = MonthlySales{
			Month: m.Month,
			Sales: m.Sales,
		}
	}

	return StatisticsResponse{
		TotalParts:     stats.TotalParts,
		TotalQuantity:  stats.TotalQuantity,
		TotalValue:     stats.TotalValue,
		TotalEarnings:  stats.TotalEarnings,
		PartsGrowth:    stats.PartsGrowth,
		QuantityGrowth: stats.QuantityGrowth,
		ValueGrowth:    stats.ValueGrowth,
		EarningsGrowth: stats.EarningsGrowth,
		Categories:     categories,
		MonthlySales:   monthlySales,
	}
}
