package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sort"

	"avtoplaneta/pkg/logger"
	"parts-service/internal/domain"
)

// StatisticsVersion объединяет версию склада и версию выручки для условного кэширования /api/statistics.
func (s *inventoryService) StatisticsVersion(ctx context.Context) (string, error) {
	invVer, err := s.repo.InventoryVersion(ctx)
	if err != nil {
		return "", err
	}
	if invVer == "" {
		return "", nil
	}

	earnVer, err := s.repo.GetEarningsVersion(ctx)
	if err != nil {
		slog.WarnContext(ctx, "Failed to read earnings version for statistics ETag", logger.Err(err))
		return "", nil
	}
	if earnVer == "" || earnVer == "0" {
		return invVer, nil
	}
	return fmt.Sprintf("%s:%s", invVer, earnVer), nil
}

// GetStatistics получает статистику с кэшированием
func (s *inventoryService) GetStatistics(ctx context.Context) (domain.InventoryStatistics, error) {
	// Проверяем кэш
	if s.redis != nil {
		cachedData, err := s.redis.Get(ctx, statisticsCacheKey).Result()
		if err == nil {
			var stats domain.InventoryStatistics
			if err := json.Unmarshal([]byte(cachedData), &stats); err == nil {
				slog.InfoContext(ctx, "Statistics retrieved from cache")
				return stats, nil
			}
			slog.WarnContext(ctx, "Failed to unmarshal cached statistics, falling back to database", logger.Err(err))
		}
	}

	// Получаем данные из базы данных
	stats, err := s.repo.GetStatistics(ctx)
	if err != nil {
		return domain.InventoryStatistics{}, err
	}

	// Читаем актуальный общий заработок из БД (источник истины)
	if liveEarnings, err := s.repo.GetTotalEarnings(ctx); err == nil {
		s.earningsMu.Lock()
		s.totalEarnings = liveEarnings
		s.earningsMu.Unlock()
		stats.TotalEarnings = liveEarnings
	} else {
		slog.WarnContext(ctx, "Failed to read live total earnings from database, using cached in-memory value", logger.Err(err))
		s.earningsMu.RLock()
		stats.TotalEarnings = s.totalEarnings
		s.earningsMu.RUnlock()
	}

	// Получаем месячные продажи из orders-service
	monthlySalesFailed := false
	monthlySales, err := s.getMonthlySalesFromOrdersService(ctx)
	if err != nil {
		monthlySalesFailed = true
		slog.WarnContext(ctx, "Failed to get monthly sales from orders service, using empty list without caching", logger.Err(err))
		stats.MonthlySales = []domain.MonthlySales{}
	} else {
		stats.MonthlySales = monthlySales
	}

	// Рассчитываем динамику продаж по месяцам (реальная разница последнего и предпоследнего месяца)
	if len(stats.MonthlySales) >= 2 {
		sorted := make([]domain.MonthlySales, len(stats.MonthlySales))
		copy(sorted, stats.MonthlySales)
		sort.Slice(sorted, func(i, j int) bool {
			return sorted[i].Month < sorted[j].Month
		})
		last := sorted[len(sorted)-1].Sales
		prev := sorted[len(sorted)-2].Sales
		if prev > 0 {
			stats.EarningsGrowth = math.Round(((last-prev)/prev)*1000) / 10
		} else if last > 0 {
			stats.EarningsGrowth = 100.0
		}
	}

	// Кэшируем результат только если данные от orders-service получены без ошибки
	if s.redis != nil && !monthlySalesFailed {
		if data, err := json.Marshal(stats); err == nil {
			if err := s.redis.Set(ctx, statisticsCacheKey, data, statisticsCacheTTL).Err(); err != nil {
				slog.WarnContext(ctx, "Failed to cache statistics", logger.Err(err))
			} else {
				slog.InfoContext(ctx, "Statistics cached successfully")
			}
		} else {
			slog.WarnContext(ctx, "Failed to marshal statistics for caching", logger.Err(err))
		}
	}

	return stats, nil
}

// SetMonthlySalesProvider задает поставщика месячных продаж
func (s *inventoryService) SetMonthlySalesProvider(fn func(ctx context.Context) ([]domain.MonthlySales, error)) {
	s.monthlySalesProvider = fn
}

// getMonthlySalesFromOrdersService получает месячные продажи через зарегистрированного провайдера
func (s *inventoryService) getMonthlySalesFromOrdersService(ctx context.Context) ([]domain.MonthlySales, error) {
	if s.monthlySalesProvider == nil {
		return []domain.MonthlySales{}, nil
	}
	sales, err := s.monthlySalesProvider(ctx)
	if err != nil {
		return nil, err
	}
	if sales == nil {
		return []domain.MonthlySales{}, nil
	}
	return sales, nil
}

// invalidateStatisticsCache инвалидирует кэш статистики
func (s *inventoryService) invalidateStatisticsCache(ctx context.Context) {
	if s.redis == nil {
		return
	}
	if err := s.redis.Del(ctx, statisticsCacheKey).Err(); err != nil {
		slog.WarnContext(ctx, "Failed to invalidate statistics cache", logger.Err(err))
	} else {
		slog.InfoContext(ctx, "Statistics cache invalidated")
	}
}

// GetTotalEarnings возвращает актуальный общий заработок из БД.
func (s *inventoryService) GetTotalEarnings(ctx context.Context) (float64, error) {
	total, err := s.repo.GetTotalEarnings(ctx)
	if err != nil {
		return 0, err
	}
	s.earningsMu.Lock()
	s.totalEarnings = total
	s.earningsMu.Unlock()
	return total, nil
}

// UpdateEarnings атомарно увеличивает общий заработок на delta в базе данных.
func (s *inventoryService) UpdateEarnings(ctx context.Context, delta float64) error {
	if err := s.repo.UpdateTotalEarnings(ctx, delta); err != nil {
		slog.ErrorContext(ctx, "Failed to increment total earnings in database", logger.Err(err), slog.Float64("delta", delta))
		return err
	}

	s.earningsMu.Lock()
	s.totalEarnings += delta
	current := s.totalEarnings
	s.earningsMu.Unlock()

	s.invalidateStatisticsCache(ctx)
	slog.InfoContext(ctx, "Incremented total earnings in database",
		slog.Float64("delta", delta),
		slog.Float64("cached_total", current))
	return nil
}

// UpdateEarningsForOrder идемпотентно начисляет выручку по конкретному заказу.
func (s *inventoryService) UpdateEarningsForOrder(ctx context.Context, orderID int64, amount float64) error {
	newTotal, updated, err := s.repo.UpdateTotalEarningsForOrder(ctx, orderID, amount)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to record order earnings in database",
			logger.Err(err),
			slog.Int64("order_id", orderID),
			slog.Float64("amount", amount))
		return err
	}

	s.earningsMu.Lock()
	s.totalEarnings = newTotal
	s.earningsMu.Unlock()

	if updated {
		s.invalidateStatisticsCache(ctx)
		slog.InfoContext(ctx, "Recorded order earnings in database",
			slog.Int64("order_id", orderID),
			slog.Float64("amount", amount),
			slog.Float64("total_earnings", newTotal))
	} else {
		slog.InfoContext(ctx, "Skipped duplicate earnings update for order",
			slog.Int64("order_id", orderID),
			slog.Float64("total_earnings", newTotal))
	}
	return nil
}

// ReverseEarningsForOrder идемпотентно откатывает начисленную выручку при удалении/отмене заказа.
func (s *inventoryService) ReverseEarningsForOrder(ctx context.Context, orderID int64) error {
	newTotal, reversed, err := s.repo.ReverseOrderEarnings(ctx, orderID)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to reverse order earnings in database",
			logger.Err(err),
			slog.Int64("order_id", orderID))
		return err
	}

	s.earningsMu.Lock()
	s.totalEarnings = newTotal
	s.earningsMu.Unlock()

	if reversed {
		s.invalidateStatisticsCache(ctx)
		slog.InfoContext(ctx, "Reversed order earnings in database",
			slog.Int64("order_id", orderID),
			slog.Float64("total_earnings", newTotal))
	}
	return nil
}
