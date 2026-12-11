package repository

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"avtoplaneta/pkg/logger"
	"orders-service/internal/domain"
)

const (
	ordersActiveCacheKey        = "orders:active"
	ordersActiveCacheVersionKey = "orders:active:version"
	ordersActiveCacheTTL        = 10 * time.Minute
)

var (
	setOrdersIfVersionScript = redis.NewScript(`
local cur = tonumber(redis.call("GET", KEYS[2]) or "0")
if cur ~= tonumber(ARGV[1]) then
	return 0
end
redis.call("SET", KEYS[1], ARGV[2], "EX", tonumber(ARGV[3]))
return 1
`)

	invalidateOrdersCacheScript = redis.NewScript(`
redis.call("INCR", KEYS[2])
redis.call("DEL", KEYS[1])
return 1
`)
)

// CacheService определяет интерфейс для кеширования активных заказов
type CacheService interface {
	GetOrders(ctx context.Context) ([]domain.Order, error)
	SetOrders(ctx context.Context, orders []domain.Order) error
	InvalidateOrders(ctx context.Context) error
}

// VersionedCacheService опциональный интерфейс для защиты Cache-Aside от записи устаревших данных при гонке с инвалидацией.
type VersionedCacheService interface {
	GetOrdersVersion(ctx context.Context) (int64, error)
	SetOrdersIfVersion(ctx context.Context, orders []domain.Order, expectedVersion int64) error
}

// redisCacheService реализует CacheService с Redis
type redisCacheService struct {
	client *redis.Client
}

// NewCacheService создает новый сервис кеширования заказов
func NewCacheService(client *redis.Client) CacheService {
	return &redisCacheService{
		client: client,
	}
}

// GetOrders получает заказы из кеша
func (c *redisCacheService) GetOrders(ctx context.Context) ([]domain.Order, error) {
	if c.client == nil {
		return nil, nil
	}
	key := "orders:active"

	val, err := c.client.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get orders from cache", logger.Err(err))
		return nil, err
	}

	var orders []domain.Order
	if err := json.Unmarshal([]byte(val), &orders); err != nil {
		slog.ErrorContext(ctx, "Failed to unmarshal orders from cache", logger.Err(err))
		return nil, err
	}

	slog.InfoContext(ctx, "Orders retrieved from cache")
	return orders, nil
}

// GetOrdersVersion возвращает текущую версию кеша активных заказов.
func (c *redisCacheService) GetOrdersVersion(ctx context.Context) (int64, error) {
	if c.client == nil {
		return 0, nil
	}
	v, err := c.client.Get(ctx, ordersActiveCacheVersionKey).Int64()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return v, nil
}

// SetOrders сохраняет заказы в кеш на 10 минут
func (c *redisCacheService) SetOrders(ctx context.Context, orders []domain.Order) error {
	if c.client == nil {
		return nil
	}
	data, err := json.Marshal(orders)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to marshal orders for cache", logger.Err(err))
		return err
	}

	if err := c.client.Set(ctx, ordersActiveCacheKey, data, ordersActiveCacheTTL).Err(); err != nil {
		slog.ErrorContext(ctx, "Failed to set orders in cache", logger.Err(err))
		return err
	}

	slog.InfoContext(ctx, "Orders cached successfully")
	return nil
}

// SetOrdersIfVersion записывает список заказов только если версия кеша не изменилась за время чтения/обогащения из БД.
func (c *redisCacheService) SetOrdersIfVersion(ctx context.Context, orders []domain.Order, expectedVersion int64) error {
	if c.client == nil {
		return nil
	}
	data, err := json.Marshal(orders)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to marshal orders for versioned cache", logger.Err(err))
		return err
	}

	applied, err := setOrdersIfVersionScript.Run(
		ctx,
		c.client,
		[]string{ordersActiveCacheKey, ordersActiveCacheVersionKey},
		expectedVersion,
		data,
		int64(ordersActiveCacheTTL.Seconds()),
	).Int()
	if err != nil {
		slog.ErrorContext(ctx, "Failed to conditionally set orders in cache", logger.Err(err))
		return err
	}
	if applied == 0 {
		slog.InfoContext(ctx, "Skipped caching stale orders due to concurrent invalidation", slog.Int64("expected_version", expectedVersion))
	} else {
		slog.InfoContext(ctx, "Orders cached successfully", slog.Int64("version", expectedVersion))
	}
	return nil
}

// InvalidateOrders атомарно увеличивает версию и удаляет заказы из кеша
func (c *redisCacheService) InvalidateOrders(ctx context.Context) error {
	if c.client == nil {
		return nil
	}

	if err := invalidateOrdersCacheScript.Run(ctx, c.client, []string{ordersActiveCacheKey, ordersActiveCacheVersionKey}).Err(); err != nil {
		slog.ErrorContext(ctx, "Failed to invalidate orders cache", logger.Err(err))
		return err
	}

	slog.InfoContext(ctx, "Orders cache invalidated")
	return nil
}
