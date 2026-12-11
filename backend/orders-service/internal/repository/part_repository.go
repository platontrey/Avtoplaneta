package repository

import (
	"errors"
	"context"
	"fmt"
	"log/slog"

	"orders-service/internal/domain"
)

// PartsGRPCClient интерфейс для работы с запчастями по gRPC
type PartsGRPCClient interface {
	GetPartByID(ctx context.Context, id int64) (*domain.Part, error)
	DecreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error
	IncreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error
	EnsureOrderStockDeducted(ctx context.Context, orderID int64, items []domain.OrderStockItem) (int, error)
	DeletePart(ctx context.Context, id int64) error
	Close() error
}

// PartRepositoryForOrders определяет интерфейс для работы с запчастями (для orders-service)
type PartRepositoryForOrders interface {
	FindByID(ctx context.Context, id int64) (*domain.Part, error)
	UpdateQuantity(ctx context.Context, id int64, newQuantity int) error
	DecreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error
	IncreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error
	EnsureOrderStockDeducted(ctx context.Context, orderID int64, items []domain.OrderStockItem) (int, error)
	DeletePart(ctx context.Context, id int64) error
}

// partRepositoryForOrders реализует PartRepositoryForOrders через gRPC
type partRepositoryForOrders struct {
	client PartsGRPCClient
}

// NewPartRepositoryForOrders создает новый репозиторий деталей через gRPC
func NewPartRepositoryForOrders(client PartsGRPCClient) PartRepositoryForOrders {
	return &partRepositoryForOrders{
		client: client,
	}
}

func (r *partRepositoryForOrders) FindByID(ctx context.Context, id int64) (*domain.Part, error) {
	p, err := r.client.GetPartByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to find part with ID %d via gRPC: %w", id, err)
	}
	return p, nil
}

func (r *partRepositoryForOrders) UpdateQuantity(ctx context.Context, id int64, newQuantity int) error {
	return errors.New("UpdateQuantity is not supported via gRPC yet")
}

func (r *partRepositoryForOrders) DecreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	err := r.client.DecreaseQuantity(ctx, id, amount, operationID)
	if err != nil {
		return fmt.Errorf("failed to decrease quantity for part %d by %d: %w", id, amount, err)
	}
	return nil
}

func (r *partRepositoryForOrders) IncreaseQuantity(ctx context.Context, id int64, amount int, operationID string) error {
	err := r.client.IncreaseQuantity(ctx, id, amount, operationID)
	if err != nil {
		return fmt.Errorf("failed to increase quantity for part %d by %d: %w", id, amount, err)
	}
	return nil
}

func (r *partRepositoryForOrders) EnsureOrderStockDeducted(ctx context.Context, orderID int64, items []domain.OrderStockItem) (int, error) {
	deducted, err := r.client.EnsureOrderStockDeducted(ctx, orderID, items)
	if err != nil {
		return 0, fmt.Errorf("failed to reconcile stock for order %d via gRPC: %w", orderID, err)
	}
	return deducted, nil
}

func (r *partRepositoryForOrders) DeletePart(ctx context.Context, id int64) error {
	slog.InfoContext(ctx, "Starting part deletion via gRPC", slog.Int64("part_id", id))
	err := r.client.DeletePart(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to delete part with ID %d via gRPC: %w", id, err)
	}
	return nil
}
