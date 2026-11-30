package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"avtoplaneta/pkg/constants"
	"avtoplaneta/pkg/logger"
	"orders-service/internal/domain"
	"orders-service/internal/repository"
)

// AddOrderItem добавляет позицию в существующий заказ с синхронным резервированием остатка
func (s *ordersService) AddOrderItem(ctx context.Context, orderID int64, req domain.AddOrderItemInput) error {
	if req.Quantity < 0 {
		return domain.ValidationError{Field: "quantity", Message: "quantity cannot be negative"}
	}
	if req.Quantity == 0 {
		req.Quantity = 1
	}
	if req.Price != nil && *req.Price < 0 {
		return domain.ValidationError{Field: "price", Message: "price cannot be negative"}
	}

	order, err := s.orderRepo.FindByID(ctx, orderID)
	if err != nil {
		return classifyOrderLookupError(orderID, err)
	}
	if order.IsCompleted() {
		return domain.ErrOrderAlreadyCompleted
	}
	if order.IsCancelled() {
		return domain.ErrOrderCancelled
	}

	part, err := s.partRepo.FindByID(ctx, req.PartID)
	if err != nil {
		var grpcStatusErr interface{ GRPCStatus() *status.Status }
		if errors.As(err, &grpcStatusErr) && grpcStatusErr.GRPCStatus().Code() == codes.NotFound {
			return domain.NotFoundError{Resource: "part", ID: req.PartID}
		}
		if domain.IsNotFoundError(err) {
			return err
		}
		return classifyPartRepoError(err, fmt.Sprintf("failed to find part %d", req.PartID))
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

	// Строгое синхронное списание до модификации заказа
	if err := s.partRepo.DecreaseQuantity(ctx, req.PartID, req.Quantity, opID); err != nil {
		return classifyPartRepoError(err, fmt.Sprintf("failed to reserve part %d for order %d", req.PartID, orderID))
	}

	err = repository.RunInTransaction(ctx, s.orderRepo.GetPool(), func(txCtx context.Context) error {
		var lockedOrder *domain.Order
		var errOrder error
		if s.orderRepo.GetPool() != nil {
			lockedOrder, errOrder = s.orderRepo.FindByIDForUpdate(txCtx, orderID)
		} else {
			lockedOrder, errOrder = s.orderRepo.FindByID(txCtx, orderID)
		}
		if errOrder != nil {
			return classifyOrderLookupError(orderID, errOrder)
		}
		if lockedOrder.IsCompleted() {
			return domain.ErrOrderAlreadyCompleted
		}
		if lockedOrder.IsCancelled() {
			return domain.ErrOrderCancelled
		}

		existingItem, errFind := s.orderRepo.FindOrderItem(txCtx, orderID, req.PartID)
		if errFind == nil {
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
		// Откатываем списанный остаток при провале транзакции БД заказов
		compOpID := "compensate-" + opID
		if compErr := s.partRepo.IncreaseQuantity(ctx, req.PartID, req.Quantity, compOpID); compErr != nil {
			slog.ErrorContext(ctx, "CRITICAL: failed to compensate part quantity after failed AddOrderItem TX",
				logger.Err(compErr),
				slog.Int64("order_id", orderID),
				slog.Int64("part_id", req.PartID),
				slog.Int("quantity", req.Quantity))
		}
		return err
	}

	if s.cache != nil {
		if err := s.cache.InvalidateOrders(ctx); err != nil {
			slog.WarnContext(ctx, "Failed to invalidate orders cache after adding item", logger.Err(err))
		}
	}

	return nil
}

// UpdateOrderItem изменяет количество или цену позиции в заказе с синхронным дорезервированием при росте количества
func (s *ordersService) UpdateOrderItem(ctx context.Context, orderID, itemID int64, req domain.UpdateOrderItemInput) error {
	if req.Quantity != nil && *req.Quantity <= 0 {
		return domain.ValidationError{Field: "quantity", Message: "quantity must be greater than zero"}
	}
	if req.Price != nil && *req.Price < 0 {
		return domain.ValidationError{Field: "price", Message: "price cannot be negative"}
	}

	order, err := s.orderRepo.FindWithItemsByID(ctx, orderID)
	if err != nil {
		return classifyOrderLookupError(orderID, err)
	}
	if order.IsCompleted() {
		return domain.ErrOrderAlreadyCompleted
	}
	if order.IsCancelled() {
		return domain.ErrOrderCancelled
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
	newQuantity := oldQuantity
	if req.Quantity != nil && *req.Quantity > 0 {
		newQuantity = *req.Quantity
	}
	newPrice := target.Price
	if req.Price != nil && *req.Price >= 0 {
		newPrice = *req.Price
	}

	diff := newQuantity - oldQuantity
	if target.PartID > 0 && diff > 0 {
		part, err := s.partRepo.FindByID(ctx, target.PartID)
		if err != nil {
			return classifyPartRepoError(err, fmt.Sprintf("failed to check stock for part %d", target.PartID))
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

	// При увеличении количества синхронно списываем разницу ДО фиксации в БД
	reservedExtra := false
	if diff > 0 && target.PartID > 0 {
		if err := s.partRepo.DecreaseQuantity(ctx, target.PartID, diff, opID); err != nil {
			return classifyPartRepoError(err, fmt.Sprintf("failed to reserve additional stock for part %d", target.PartID))
		}
		reservedExtra = true
	}

	err = repository.RunInTransaction(ctx, s.orderRepo.GetPool(), func(txCtx context.Context) error {
		itemToSave := &domain.OrderItem{
			ID:       target.ID,
			OrderID:  target.OrderID,
			PartID:   target.PartID,
			Quantity: newQuantity,
			Price:    newPrice,
		}
		if s.orderRepo.GetPool() != nil {
			lockedOrder, errLock := s.orderRepo.FindByIDForUpdate(txCtx, orderID)
			if errLock != nil {
				return classifyOrderLookupError(orderID, errLock)
			}
			if lockedOrder.IsCompleted() {
				return domain.ErrOrderAlreadyCompleted
			}
			if lockedOrder.IsCancelled() {
				return domain.ErrOrderCancelled
			}
			lockedItem, errItem := s.orderRepo.FindItemByIDForUpdate(txCtx, orderID, itemID)
			if errItem != nil {
				return domain.NotFoundError{Resource: "order_item", ID: itemID}
			}
			if lockedItem.Quantity != oldQuantity {
				return domain.ConflictError{Resource: "order_item", Message: "order item quantity was modified concurrently"}
			}
			itemToSave = lockedItem
			itemToSave.Quantity = newQuantity
			itemToSave.Price = newPrice
		}

		if err := s.orderRepo.UpdateItem(txCtx, itemToSave); err != nil {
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
		if reservedExtra {
			compOpID := "compensate-" + opID
			if compErr := s.partRepo.IncreaseQuantity(ctx, target.PartID, diff, compOpID); compErr != nil {
				slog.ErrorContext(ctx, "CRITICAL: failed to compensate additional reservation on UpdateOrderItem failure",
					logger.Err(compErr),
					slog.Int64("order_id", orderID),
					slog.Int64("part_id", target.PartID),
					slog.Int("delta", diff))
			}
		}
		return err
	}

	if opID != "" && diff < 0 {
		if err := s.partRepo.IncreaseQuantity(ctx, target.PartID, -diff, opID); err != nil {
			slog.WarnContext(ctx, "Fast-path stock restore failed, Outbox Dispatcher will retry", logger.Err(err))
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
		return classifyOrderLookupError(orderID, err)
	}
	if order.IsCompleted() {
		return domain.ErrOrderAlreadyCompleted
	}
	if order.IsCancelled() {
		return domain.ErrOrderCancelled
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
