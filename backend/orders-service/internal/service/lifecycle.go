package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"avtoplaneta/pkg/logger"
	"orders-service/internal/domain"
	"orders-service/internal/repository"
)

// GetOrders получает все активные заказы с использованием кеша
func (s *ordersService) GetOrders(ctx context.Context) ([]domain.Order, error) {
	if s.cache != nil {
		cachedOrders, err := s.cache.GetOrders(ctx)
		if err != nil {
			slog.WarnContext(ctx, "Failed to get orders from cache, falling back to database", logger.Err(err))
		} else if cachedOrders != nil {
			slog.InfoContext(ctx, "Returning orders from cache")
			return cachedOrders, nil
		}
	}

	orders, err := s.orderRepo.FindActive(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get orders from database", logger.Err(err))
		return nil, fmt.Errorf("failed to get orders from database: %w", err)
	}

	s.enrichOrders(ctx, orders, true)

	if s.cache != nil {
		if err := s.cache.SetOrders(ctx, orders); err != nil {
			slog.WarnContext(ctx, "Failed to cache orders", logger.Err(err))
		}
	}

	return orders, nil
}

// GetCompletedOrders получает завершённые заказы (историю продаж)
func (s *ordersService) GetCompletedOrders(ctx context.Context) ([]domain.Order, error) {
	orders, err := s.orderRepo.FindCompleted(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get completed orders from database", logger.Err(err))
		return nil, fmt.Errorf("failed to get completed orders from database: %w", err)
	}

	s.enrichOrders(ctx, orders, false)
	return orders, nil
}

// CreateOrder создает новый заказ
func (s *ordersService) CreateOrder(ctx context.Context, req domain.CreateOrderInput, userID int64, userName string) (*domain.Order, error) {
	if len(req.Items) == 0 {
		return nil, domain.ValidationError{Field: "items", Message: "at least one part must be selected"}
	}

	buyerNumber := strings.TrimSpace(req.BuyerNumber)
	if buyerNumber == "" {
		if req.QuickSale {
			buyerNumber = "Самовывоз"
		} else {
			return nil, domain.ValidationError{Field: "buyer_number", Message: "buyer number is required"}
		}
	}

	type resolvedItem struct {
		partID   int64
		quantity int
		price    float64
		name     string
		location string
	}

	resolvedItems := make([]resolvedItem, 0, len(req.Items))
	var locations []string
	seenLoc := make(map[string]bool)
	var partNames []string

	for _, item := range req.Items {
		if item.Quantity <= 0 {
			item.Quantity = 1
		}
		part, err := s.partRepo.FindByID(ctx, item.PartID)
		if err != nil {
			slog.ErrorContext(ctx, "Failed to get part for order item", logger.Err(err), slog.Int64("part_id", item.PartID))
			return nil, fmt.Errorf("failed to get part information for part %d: %w", item.PartID, err)
		}

		if part.Quantity <= 0 {
			return nil, domain.ValidationError{
				Field:   "quantity",
				Message: fmt.Sprintf("деталь '%s' (ID %d) не может быть оформлена в заказ: количество на складе %d (нет в наличии)", part.Name, part.ID, part.Quantity),
			}
		}

		if part.Quantity < item.Quantity {
			return nil, domain.ValidationError{
				Field:   "quantity",
				Message: fmt.Sprintf("деталь '%s' (ID %d) не может быть оформлена в заказ: запрошено %d, на складе %d", part.Name, part.ID, item.Quantity, part.Quantity),
			}
		}

		itemPrice := part.Price
		if item.Price != nil && *item.Price >= 0 {
			itemPrice = *item.Price
		}

		resolvedItems = append(resolvedItems, resolvedItem{
			partID:   item.PartID,
			quantity: item.Quantity,
			price:    itemPrice,
			name:     part.Name,
			location: part.Location,
		})

		if part.Location != "" && !seenLoc[part.Location] {
			seenLoc[part.Location] = true
			locations = append(locations, part.Location)
		}
		if part.Name != "" {
			partNames = append(partNames, part.Name)
		}
	}

	primaryPartID := req.PartID
	if primaryPartID == 0 && len(resolvedItems) > 0 {
		primaryPartID = resolvedItems[0].partID
	}

	partDisplay := strings.TrimSpace(req.Part)
	if partDisplay == "" && len(partNames) > 0 {
		partDisplay = strings.Join(partNames, ", ")
	}

	paymentStatus := strings.TrimSpace(req.PaymentStatus)
	if paymentStatus == "" {
		if req.QuickSale {
			paymentStatus = "paid"
		} else {
			paymentStatus = "unpaid"
		}
	}

	warehouseStatus := strings.TrimSpace(req.WarehouseStatus)
	if warehouseStatus == "" {
		if req.QuickSale {
			warehouseStatus = "packed"
		} else {
			warehouseStatus = "pending"
		}
	}

	deliveryMethod := strings.TrimSpace(req.DeliveryMethod)
	if deliveryMethod == "" {
		deliveryMethod = "pickup"
	}

	source := strings.TrimSpace(req.Source)
	if source == "" {
		if req.QuickSale {
			source = "pickup"
		} else {
			source = "drom"
		}
	}

	initialStatus := "processing"
	if req.QuickSale {
		initialStatus = "ready"
	}

	customerID := s.resolveCustomerForOrder(ctx, req, buyerNumber)

	now := time.Now()
	order := &domain.Order{
		CustomerID:       customerID,
		OrderNumber:      strings.TrimSpace(req.OrderNumber),
		Source:           source,
		SellerID:         userID,
		Seller:           userName,
		Part:             partDisplay,
		PartID:           primaryPartID,
		Location:         strings.Join(locations, ", "),
		BuyerNumber:      buyerNumber,
		Status:           initialStatus,
		StatusText:       initialStatus,
		PaymentStatus:    paymentStatus,
		WarehouseStatus:  warehouseStatus,
		DeliveryMethod:   deliveryMethod,
		TransportCompany: strings.TrimSpace(req.TransportCompany),
		TrackingNumber:   strings.TrimSpace(req.TrackingNumber),
		Notes:            strings.TrimSpace(req.Notes),
		Discount:         math.Max(req.Discount, 0),
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	var completeOrder *domain.Order
	err := repository.RunInTransaction(ctx, s.orderRepo.GetPool(), func(txCtx context.Context) error {
		if err := s.orderRepo.Create(txCtx, order); err != nil {
			slog.ErrorContext(ctx, "Failed to create order in database", logger.Err(err))
			return fmt.Errorf("failed to create order: %w", err)
		}

		for _, rItem := range resolvedItems {
			orderItem := &domain.OrderItem{
				OrderID:          order.ID,
				PartID:           rItem.partID,
				PartName:         rItem.name,
				PartNameSnapshot: rItem.name,
				Quantity:         rItem.quantity,
				Price:            rItem.price,
			}

			if err := s.orderRepo.CreateItem(txCtx, orderItem); err != nil {
				slog.ErrorContext(ctx, "Failed to create order item in database", logger.Err(err))
				return fmt.Errorf("failed to create order item: %w", err)
			}
		}

		payload, err := json.Marshal(map[string]interface{}{
			"order_id": order.ID,
		})
		if err != nil {
			return fmt.Errorf("failed to marshal order_created outbox payload: %w", err)
		}
		if err := s.orderRepo.CreateOutboxEvent(txCtx, "order", order.ID, "order_created", payload); err != nil {
			return fmt.Errorf("failed to create order_created outbox event: %w", err)
		}

		var errLoad error
		completeOrder, errLoad = s.orderRepo.FindWithItemsByID(txCtx, order.ID)
		return errLoad
	})
	if err != nil {
		return nil, err
	}

	// Сразу при создании заказа списываем остатки запчастей со склада (Fast-path).
	// Outbox dispatcher дополнительно гарантирует списание при сетевых сбоях.
	for _, item := range completeOrder.Items {
		if item.PartID <= 0 {
			continue
		}
		opID := fmt.Sprintf("create-order-%d-part-%d", completeOrder.ID, item.PartID)
		if err := s.partRepo.DecreaseQuantity(ctx, item.PartID, item.Quantity, opID); err != nil {
			slog.WarnContext(ctx, "Fast-path decrease failed, Outbox Dispatcher will retry", logger.Err(err), slog.Int64("part_id", item.PartID))
		}
	}

	// Если быстрая продажа, сразу завершаем заказ
	if req.QuickSale {
		if err := s.CompleteOrder(ctx, completeOrder.ID); err != nil {
			return nil, fmt.Errorf("order created (#%d), but failed to complete quick sale: %w", completeOrder.ID, err)
		}
		if updated, errLoad := s.orderRepo.FindWithItemsByID(ctx, completeOrder.ID); errLoad == nil {
			completeOrder = updated
		}
	}

	ordersSlice := []domain.Order{*completeOrder}
	s.enrichOrders(ctx, ordersSlice, !req.QuickSale)
	*completeOrder = ordersSlice[0]

	if s.cache != nil {
		if err := s.cache.InvalidateOrders(ctx); err != nil {
			slog.WarnContext(ctx, "Failed to invalidate orders cache after creating order", logger.Err(err))
		}
	}

	return completeOrder, nil
}

// normalizeOrderStatus приводит канонические и legacy-статусы заказа к единому стандарту БД (миграция 000008).
func normalizeOrderStatus(raw string) (canonical string, statusText string, warehouseStatus string, paymentStatus string, ok bool) {
	st := strings.TrimSpace(raw)
	switch st {
	case "new":
		return "new", "Новый", "pending", "", true
	case "processing", "red", "brown", "yellow", "Принят в обработку", "Упаковывается":
		text := st
		if st == "processing" {
			text = "Принят в обработку"
		}
		return "processing", text, "", "", true
	case "Ожидает предоплаты":
		return "processing", "Ожидает предоплаты", "", "unpaid", true
	case "Оплачен":
		return "processing", "Оплачен", "", "paid", true
	case "На фотофиксации":
		return "processing", "На фотофиксации", "inspecting", "", true
	case "Перемещение между складами":
		return "processing", "Перемещение между складами", "picking", "", true
	case "Отправлен":
		return "processing", "Отправлен", "shipped", "", true
	case "Проверен":
		return "ready", "Проверен", "packed", "", true
	case "ready", "Готов к выдаче":
		return "ready", "Готов к выдаче", "packed", "", true
	case "completed", "green", "Выдан клиенту", "Выдан / Завершён", "Завершён":
		return "completed", "Выдан / Завершён", "shipped", "paid", true
	case "cancelled", "Отменен", "Возврат":
		text := st
		if st == "cancelled" {
			text = "Отменен"
		}
		return "cancelled", text, "", "", true
	default:
		return "", "", "", "", false
	}
}

// UpdateOrderStatus обновляет статус заказа
func (s *ordersService) UpdateOrderStatus(ctx context.Context, orderID int64, status string) error {
	canonical, statusText, warehouseStatus, paymentStatus, ok := normalizeOrderStatus(status)
	if !ok {
		return domain.ValidationError{Field: "status", Message: "invalid status"}
	}

	updates := map[string]interface{}{
		"status":      canonical,
		"status_text": statusText,
	}
	if warehouseStatus != "" {
		updates["warehouse_status"] = warehouseStatus
	}
	if paymentStatus != "" {
		updates["payment_status"] = paymentStatus
	}

	if err := s.orderRepo.Update(ctx, orderID, updates); err != nil {
		return err
	}

	if s.cache != nil {
		if err := s.cache.InvalidateOrders(ctx); err != nil {
			slog.WarnContext(ctx, "Failed to invalidate orders cache after updating status", logger.Err(err))
		}
	}

	return nil
}

// UpdateOrderDetails обновляет реквизиты сделки
func (s *ordersService) UpdateOrderDetails(ctx context.Context, orderID int64, req domain.UpdateOrderDetailsInput) (*domain.Order, error) {
	if _, err := s.orderRepo.FindByID(ctx, orderID); err != nil {
		return nil, domain.NotFoundError{Resource: "order", ID: orderID}
	}

	updates := make(map[string]interface{})
	if req.BuyerNumber != nil {
		updates["buyer_number"] = strings.TrimSpace(*req.BuyerNumber)
	}
	if req.OrderNumber != nil {
		updates["order_number"] = strings.TrimSpace(*req.OrderNumber)
	}
	if req.Source != nil {
		updates["source"] = strings.TrimSpace(*req.Source)
	}
	if req.Status != nil && strings.TrimSpace(*req.Status) != "" {
		canonical, statusText, _, _, ok := normalizeOrderStatus(*req.Status)
		if !ok {
			return nil, domain.ValidationError{Field: "status", Message: "invalid status"}
		}
		updates["status"] = canonical
		updates["status_text"] = statusText
	}
	if req.PaymentStatus != nil {
		updates["payment_status"] = strings.TrimSpace(*req.PaymentStatus)
	}
	if req.WarehouseStatus != nil {
		ws := strings.TrimSpace(*req.WarehouseStatus)
		switch ws {
		case "transfer":
			ws = "picking"
		case "ready":
			ws = "packed"
		case "":
			ws = "pending"
		}
		updates["warehouse_status"] = ws
		if req.Status == nil {
			switch ws {
			case "pending":
				updates["status"] = "new"
				updates["status_text"] = "В очереди на сборку"
			case "inspecting":
				updates["status"] = "processing"
				updates["status_text"] = "На осмотре / фото"
			case "picking":
				updates["status"] = "processing"
				updates["status_text"] = "В процессе сборки"
			case "packed":
				updates["status"] = "ready"
				updates["status_text"] = "Собран / Готов к выдаче"
			case "shipped":
				updates["status"] = "completed"
				updates["status_text"] = "Выдан / Отгружен"
			}
		}
	}
	if req.DeliveryMethod != nil {
		updates["delivery_method"] = strings.TrimSpace(*req.DeliveryMethod)
	}
	if req.TransportCompany != nil {
		updates["transport_company"] = strings.TrimSpace(*req.TransportCompany)
	}
	if req.TrackingNumber != nil {
		tn := strings.TrimSpace(*req.TrackingNumber)
		updates["tracking_number"] = tn
		if tn != "" && req.Status == nil {
			updates["status"] = "processing"
			updates["status_text"] = "Отправлен"
		}
	}
	if req.Notes != nil {
		updates["notes"] = strings.TrimSpace(*req.Notes)
	}
	if req.Discount != nil {
		updates["discount"] = math.Max(*req.Discount, 0)
	}

	if err := s.orderRepo.Update(ctx, orderID, updates); err != nil {
		return nil, err
	}

	if s.cache != nil {
		if err := s.cache.InvalidateOrders(ctx); err != nil {
			slog.WarnContext(ctx, "Failed to invalidate orders cache after updating order details", logger.Err(err))
		}
	}

	updated, err := s.orderRepo.FindWithItemsByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	slice := []domain.Order{*updated}
	s.enrichOrders(ctx, slice, !updated.AutoDeleted)
	return &slice[0], nil
}

// CompleteOrder завершает заказ (остатки уже списаны при создании заказа)
func (s *ordersService) CompleteOrder(ctx context.Context, orderID int64) error {
	slog.InfoContext(ctx, "Starting order completion", slog.Int64("order_id", orderID))

	order, err := s.orderRepo.FindWithItemsByID(ctx, orderID)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to find order for completion", logger.Err(err), slog.Int64("order_id", orderID))
		return domain.NotFoundError{Resource: "order", ID: orderID}
	}

	order.RecalculateTotal()
	totalAmount := order.TotalAmount

	// 1. Атомарно завершаем заказ и создаем Outbox-событие в единой транзакции
	err = repository.RunInTransaction(ctx, s.orderRepo.GetPool(), func(txCtx context.Context) error {
		if err := s.orderRepo.CompleteRecord(txCtx, orderID); err != nil {
			return err
		}

		month := time.Now().Format("2006-01")
		salesHistory := &domain.SalesHistory{
			Month:     month,
			Sales:     totalAmount,
			CreatedAt: time.Now(),
		}
		if err := s.orderRepo.CreateSalesHistory(txCtx, salesHistory); err != nil {
			return fmt.Errorf("failed to create sales history entry: %w", err)
		}

		payload, err := json.Marshal(map[string]interface{}{
			"order_id": orderID,
			"amount":   totalAmount,
		})
		if err != nil {
			return fmt.Errorf("failed to marshal order_completed outbox payload: %w", err)
		}
		return s.orderRepo.CreateOutboxEvent(txCtx, "order", orderID, "order_completed", payload)
	})
	if err != nil {
		return err
	}

	if s.cache != nil {
		if err := s.cache.InvalidateOrders(ctx); err != nil {
			slog.WarnContext(ctx, "Failed to invalidate orders cache after completing order", logger.Err(err))
		}
	}

	slog.InfoContext(ctx, "Order completed successfully",
		slog.Int64("order_id", orderID),
		slog.Float64("amount", totalAmount))

	return nil
}

// DeleteOrder удаляет заказ и возвращает списанные детали на склад
func (s *ordersService) DeleteOrder(ctx context.Context, orderID int64) error {
	slog.InfoContext(ctx, "Starting order deletion", slog.Int64("order_id", orderID))

	order, err := s.orderRepo.FindWithItemsByID(ctx, orderID)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to find order for deletion", logger.Err(err), slog.Int64("order_id", orderID))
		return domain.NotFoundError{Resource: "order", ID: orderID}
	}

	type deletedItemPayload struct {
		PartID   int64 `json:"part_id"`
		Quantity int   `json:"quantity"`
	}
	var itemsPayload []deletedItemPayload
	for _, it := range order.Items {
		if it.PartID > 0 {
			itemsPayload = append(itemsPayload, deletedItemPayload{
				PartID:   it.PartID,
				Quantity: it.Quantity,
			})
		}
	}

	err = repository.RunInTransaction(ctx, s.orderRepo.GetPool(), func(txCtx context.Context) error {
		if err := s.orderRepo.DeleteItemsByOrderID(txCtx, orderID); err != nil {
			return fmt.Errorf("failed to delete order items for order %d: %w", orderID, err)
		}

		if err := s.orderRepo.Delete(txCtx, orderID); err != nil {
			return fmt.Errorf("failed to delete order %d: %w", orderID, err)
		}

		if len(itemsPayload) > 0 {
			payload, err := json.Marshal(map[string]interface{}{
				"order_id": orderID,
				"items":    itemsPayload,
			})
			if err != nil {
				return fmt.Errorf("failed to marshal order_deleted outbox payload: %w", err)
			}
			if err := s.orderRepo.CreateOutboxEvent(txCtx, "order", orderID, "order_deleted", payload); err != nil {
				return fmt.Errorf("failed to create order_deleted outbox event: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return err
	}

	// Fast-path: восстанавливаем списанные остатки на складе в parts-service
	for _, item := range order.Items {
		if item.PartID <= 0 {
			continue
		}
		opID := fmt.Sprintf("delete-order-%d-part-%d", orderID, item.PartID)
		if err := s.partRepo.IncreaseQuantity(ctx, item.PartID, item.Quantity, opID); err != nil {
			slog.WarnContext(ctx, "Fast-path restore failed, Outbox Dispatcher will retry", logger.Err(err), slog.Int64("part_id", item.PartID))
		}
	}

	if s.cache != nil {
		if err := s.cache.InvalidateOrders(ctx); err != nil {
			slog.WarnContext(ctx, "Failed to invalidate orders cache after deleting order", logger.Err(err))
		}
	}

	return nil
}

// GetMonthlySales получает продажи по месяцам
func (s *ordersService) GetMonthlySales(ctx context.Context) ([]domain.MonthlySales, error) {
	return s.orderRepo.GetMonthlySales(ctx)
}
