package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"avtoplaneta/pkg/constants"
	"avtoplaneta/pkg/logger"
	"orders-service/internal/domain"
	"orders-service/internal/repository"
)

// AddOrderItem добавляет позицию в существующий заказ
func (s *ordersService) AddOrderItem(ctx context.Context, orderID int64, req domain.AddOrderItemInput) error {
	if req.Quantity <= 0 {
		req.Quantity = 1
	}

	part, err := s.partRepo.FindByID(ctx, req.PartID)
	if err != nil {
		return domain.NotFoundError{Resource: "part", ID: req.PartID}
	}

	if part.Quantity <= 0 {
		return domain.ValidationError{
			Field:   "quantity",
			Message: fmt.Sprintf("деталь '%s' (ID %d) не может быть добавлена в заказ: количество на складе %d (нет в наличии)", part.Name, part.ID, part.Quantity),
		}
	}

	if part.Quantity < req.Quantity {
		return domain.ValidationError{
			Field:   "quantity",
			Message: fmt.Sprintf("деталь '%s' (ID %d) не может быть добавлена в заказ: запрошено %d, на складе %d", part.Name, part.ID, req.Quantity, part.Quantity),
		}
	}

	itemPrice := part.Price
	if req.Price != nil && *req.Price >= 0 {
		itemPrice = *req.Price
	}

	opID := fmt.Sprintf("order-%d-add-part-%d-ts-%d", orderID, req.PartID, time.Now().UnixNano())

	err = repository.RunInTransaction(ctx, s.orderRepo.GetPool(), func(txCtx context.Context) error {
		if _, err := s.orderRepo.FindByID(txCtx, orderID); err != nil {
			return domain.NotFoundError{Resource: "order", ID: orderID}
		}

		existingItem, err := s.orderRepo.FindOrderItem(txCtx, orderID, req.PartID)
		if err == nil {
			existingItem.Quantity += req.Quantity
			if req.Price != nil && *req.Price >= 0 {
				existingItem.Price = *req.Price
			}
			if err := s.orderRepo.UpdateItem(txCtx, existingItem); err != nil {
				return fmt.Errorf("failed to update order item: %w", err)
			}
		} else {
			orderItem := &domain.OrderItem{
				OrderID:          orderID,
				PartID:           req.PartID,
				PartName:         part.Name,
				PartNameSnapshot: part.Name,
				Quantity:         req.Quantity,
				Price:            itemPrice,
			}

			if err := s.orderRepo.CreateItem(txCtx, orderItem); err != nil {
				return fmt.Errorf("failed to create order item: %w", err)
			}
		}

		payload, err := json.Marshal(map[string]interface{}{
			"order_id":     orderID,
			"part_id":      req.PartID,
			"quantity":     req.Quantity,
			"operation_id": opID,
		})
		if err != nil {
			return fmt.Errorf("failed to marshal order_item_added outbox payload: %w", err)
		}
		if err := s.orderRepo.CreateOutboxEvent(txCtx, "order", orderID, constants.EventOrderItemAdded, payload); err != nil {
			return fmt.Errorf("failed to create order_item_added outbox event: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	// Fast-path: списываем остаток со склада (Outbox Dispatcher гарантирует ретрай при сбое)
	if err := s.partRepo.DecreaseQuantity(ctx, req.PartID, req.Quantity, opID); err != nil {
		slog.WarnContext(ctx, "Fast-path decrease failed on AddOrderItem, Outbox Dispatcher will retry", logger.Err(err), slog.Int64("part_id", req.PartID))
	}

	if s.cache != nil {
		if err := s.cache.InvalidateOrders(ctx); err != nil {
			slog.WarnContext(ctx, "Failed to invalidate orders cache after adding item", logger.Err(err))
		}
	}

	return nil
}

// UpdateOrderItem изменяет количество или цену позиции в заказе
func (s *ordersService) UpdateOrderItem(ctx context.Context, orderID, itemID int64, req domain.UpdateOrderItemInput) error {
	order, err := s.orderRepo.FindWithItemsByID(ctx, orderID)
	if err != nil {
		return domain.NotFoundError{Resource: "order", ID: orderID}
	}

	var target *domain.OrderItem
	for i := range order.Items {
		if order.Items[i].ID == itemID {
			target = &order.Items[i]
			break
		}
	}
	if target == nil {
		return domain.NotFoundError{Resource: "order_item", ID: itemID}
	}

	oldQuantity := target.Quantity
	if req.Quantity != nil && *req.Quantity > 0 {
		target.Quantity = *req.Quantity
	}
	if req.Price != nil && *req.Price >= 0 {
		target.Price = *req.Price
	}

	diff := target.Quantity - oldQuantity
	if target.PartID > 0 && diff > 0 {
		part, err := s.partRepo.FindByID(ctx, target.PartID)
		if err != nil {
			return fmt.Errorf("failed to check stock for part %d: %w", target.PartID, err)
		}
		if part.Quantity < diff {
			return domain.ValidationError{
				Field:   "quantity",
				Message: fmt.Sprintf("недостаточно деталей '%s' (ID %d) на складе: требуется дополнительно %d, доступно %d", part.Name, part.ID, diff, part.Quantity),
			}
		}
	}

	var opID string
	if target.PartID > 0 && diff != 0 {
		opID = fmt.Sprintf("order-%d-item-%d-delta-%d-ts-%d", orderID, itemID, diff, time.Now().UnixNano())
	}

	err = repository.RunInTransaction(ctx, s.orderRepo.GetPool(), func(txCtx context.Context) error {
		if err := s.orderRepo.UpdateItem(txCtx, target); err != nil {
			return err
		}

		if opID != "" {
			payload, err := json.Marshal(map[string]interface{}{
				"order_id":     orderID,
				"part_id":      target.PartID,
				"delta":        diff,
				"operation_id": opID,
			})
			if err != nil {
				return fmt.Errorf("failed to marshal order_item_updated outbox payload: %w", err)
			}
			if err := s.orderRepo.CreateOutboxEvent(txCtx, "order", orderID, constants.EventOrderItemUpdated, payload); err != nil {
				return fmt.Errorf("failed to create order_item_updated outbox event: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	if opID != "" {
		if diff > 0 {
			if err := s.partRepo.DecreaseQuantity(ctx, target.PartID, diff, opID); err != nil {
				slog.WarnContext(ctx, "Fast-path stock decrease failed, Outbox Dispatcher will retry", logger.Err(err))
			}
		} else if diff < 0 {
			if err := s.partRepo.IncreaseQuantity(ctx, target.PartID, -diff, opID); err != nil {
				slog.WarnContext(ctx, "Fast-path stock restore failed, Outbox Dispatcher will retry", logger.Err(err))
			}
		}
	}

	if s.cache != nil {
		if err := s.cache.InvalidateOrders(ctx); err != nil {
			slog.WarnContext(ctx, "Failed to invalidate orders cache after updating item", logger.Err(err))
		}
	}
	return nil
}

// DeleteOrderItem удаляет позицию из заказа и возвращает остаток на склад
func (s *ordersService) DeleteOrderItem(ctx context.Context, orderID, itemID int64) error {
	order, err := s.orderRepo.FindWithItemsByID(ctx, orderID)
	if err != nil {
		return domain.NotFoundError{Resource: "order", ID: orderID}
	}
	if len(order.Items) <= 1 {
		return domain.ValidationError{Field: "items", Message: "cannot remove the last item of an order; delete the order instead"}
	}

	var targetItem *domain.OrderItem
	for i := range order.Items {
		if order.Items[i].ID == itemID {
			targetItem = &order.Items[i]
			break
		}
	}
	if targetItem == nil {
		return domain.NotFoundError{Resource: "order_item", ID: itemID}
	}

	var opID string
	if targetItem.PartID > 0 {
		opID = fmt.Sprintf("order-%d-del-item-%d-part-%d", orderID, itemID, targetItem.PartID)
	}

	err = repository.RunInTransaction(ctx, s.orderRepo.GetPool(), func(txCtx context.Context) error {
		if err := s.orderRepo.DeleteItem(txCtx, orderID, itemID); err != nil {
			return err
		}

		if opID != "" {
			payload, err := json.Marshal(map[string]interface{}{
				"order_id":     orderID,
				"part_id":      targetItem.PartID,
				"quantity":     targetItem.Quantity,
				"operation_id": opID,
			})
			if err != nil {
				return fmt.Errorf("failed to marshal order_item_deleted outbox payload: %w", err)
			}
			if err := s.orderRepo.CreateOutboxEvent(txCtx, "order", orderID, constants.EventOrderItemDeleted, payload); err != nil {
				return fmt.Errorf("failed to create order_item_deleted outbox event: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Fast-path: возвращаем позицию на склад (Outbox Dispatcher гарантирует ретрай при сбое)
	if opID != "" {
		if err := s.partRepo.IncreaseQuantity(ctx, targetItem.PartID, targetItem.Quantity, opID); err != nil {
			slog.WarnContext(ctx, "Fast-path restore failed on DeleteOrderItem, Outbox Dispatcher will retry", logger.Err(err), slog.Int64("part_id", targetItem.PartID))
		}
	}

	if s.cache != nil {
		if err := s.cache.InvalidateOrders(ctx); err != nil {
			slog.WarnContext(ctx, "Failed to invalidate orders cache after deleting item", logger.Err(err))
		}
	}
	return nil
}
