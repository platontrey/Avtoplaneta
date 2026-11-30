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

// CacheService определяет интерфейс для кеширования активных заказов
type CacheService interface {
	GetOrders(ctx context.Context) ([]domain.Order, error)
	SetOrders(ctx context.Context, orders []domain.Order) error
	InvalidateOrders(ctx context.Context) error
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

// SetOrders сохраняет заказы в кеш на 10 минут
func (c *redisCacheService) SetOrders(ctx context.Context, orders []domain.Order) error {
	if c.client == nil {
		return nil
	}
	key := "orders:active"
	ttl := 10 * time.Minute

	data, err := json.Marshal(orders)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to marshal orders for cache", logger.Err(err))
		return err
	}

	if err := c.client.Set(ctx, key, data, ttl).Err(); err != nil {
		slog.ErrorContext(ctx, "Failed to set orders in cache", logger.Err(err))
		return err
	}

	slog.InfoContext(ctx, "Orders cached successfully")
	return nil
}

// InvalidateOrders удаляет заказы из кеша
func (c *redisCacheService) InvalidateOrders(ctx context.Context) error {
	if c.client == nil {
		return nil
	}
	key := "orders:active"

	if err := c.client.Del(ctx, key).Err(); err != nil {
		slog.ErrorContext(ctx, "Failed to invalidate orders cache", logger.Err(err))
		return err
	}

	slog.InfoContext(ctx, "Orders cache invalidated")
	return nil
}
