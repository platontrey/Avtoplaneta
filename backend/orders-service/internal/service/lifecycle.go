package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"avtoplaneta/pkg/constants"
	"avtoplaneta/pkg/logger"
	"orders-service/internal/domain"
	"orders-service/internal/repository"
)

type outboxOrderItemPayload struct {
	PartID      int64  `json:"part_id"`
	Quantity    int    `json:"quantity"`
	OperationID string `json:"operation_id,omitempty"`
}

func classifyPartRepoError(err error, action string) error {
	if err == nil {
		return nil
	}
	if domain.IsValidationError(err) || domain.IsNotFoundError(err) || domain.IsConflictError(err) || domain.IsUnavailableError(err) {
		return err
	}
	var grpcStatusErr interface{ GRPCStatus() *status.Status }
	if errors.As(err, &grpcStatusErr) {
		st := grpcStatusErr.GRPCStatus()
		switch st.Code() {
		case codes.FailedPrecondition, codes.NotFound:
			return domain.ConflictError{Resource: "part", Message: st.Message()}
		case codes.InvalidArgument:
			return domain.ValidationError{Field: "quantity", Message: st.Message()}
		case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted, codes.Aborted:
			return domain.UnavailableError{Service: "parts-service", Message: st.Message()}
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return domain.UnavailableError{Service: "parts-service", Message: err.Error()}
	}
	return fmt.Errorf("%s: %w", action, err)
}

func classifyOrderLookupError(orderID int64, err error) error {
	if err == nil {
		return nil
	}
	if domain.IsNotFoundError(err) || errors.Is(err, pgx.ErrNoRows) {
		return domain.NotFoundError{Resource: "order", ID: orderID}
	}
	return fmt.Errorf("failed to find order %d: %w", orderID, err)
}

func buildOrderStockItems(order *domain.Order) []domain.OrderItem {
	if order == nil {
		return nil
	}
	if len(order.Items) > 0 {
		res := make([]domain.OrderItem, 0, len(order.Items))
		for _, it := range order.Items {
			if it.PartID <= 0 || it.Quantity <= 0 {
				continue
			}
			res = append(res, it)
		}
		return res
	}
	if order.PartID > 0 {
		return []domain.OrderItem{{PartID: order.PartID, Quantity: 1}}
	}
	return nil
}

func (s *ordersService) reserveOrderItemsSync(ctx context.Context, orderID int64, items []domain.OrderItem) error {
	var decreased []domain.OrderItem
	for _, item := range items {
		if item.PartID <= 0 || item.Quantity <= 0 {
			continue
		}
		opID := fmt.Sprintf("create-order-%d-part-%d", orderID, item.PartID)
		if err := s.partRepo.DecreaseQuantity(ctx, item.PartID, item.Quantity, opID); err != nil {
			for i := len(decreased) - 1; i >= 0; i-- {
				comp := decreased[i]
				compOpID := fmt.Sprintf("compensate-create-order-%d-part-%d", orderID, comp.PartID)
				if compErr := s.partRepo.IncreaseQuantity(ctx, comp.PartID, comp.Quantity, compOpID); compErr != nil {
					slog.ErrorContext(ctx, "CRITICAL: failed to compensate part quantity after order creation error",
						logger.Err(compErr),
						slog.Int64("order_id", orderID),
						slog.Int64("part_id", comp.PartID),
						slog.Int("quantity", comp.Quantity))
				}
			}
			return classifyPartRepoError(err, fmt.Sprintf("failed to reserve part %d for order %d", item.PartID, orderID))
		}
		decreased = append(decreased, item)
	}
	return nil
}

func (s *ordersService) compensateItemsSync(ctx context.Context, orderID int64, items []domain.OrderItem) {
	for i := len(items) - 1; i >= 0; i-- {
		item := items[i]
		if item.PartID <= 0 || item.Quantity <= 0 {
			continue
		}
		compOpID := fmt.Sprintf("compensate-create-order-%d-part-%d", orderID, item.PartID)
		if err := s.partRepo.IncreaseQuantity(ctx, item.PartID, item.Quantity, compOpID); err != nil {
			slog.ErrorContext(ctx, "CRITICAL: failed to restore part quantity during order rollback",
				logger.Err(err),
				slog.Int64("order_id", orderID),
				slog.Int64("part_id", item.PartID),
				slog.Int("quantity", item.Quantity))
		}
	}
}

func (s *ordersService) compensateFailedOrder(ctx context.Context, orderID int64) {
	err := repository.RunInTransaction(ctx, s.orderRepo.GetPool(), func(txCtx context.Context) error {
		if err := s.orderRepo.DeleteItemsByOrderID(txCtx, orderID); err != nil {
			return err
		}
		return s.orderRepo.Delete(txCtx, orderID)
	})
	if err != nil {
		slog.ErrorContext(ctx, "CRITICAL: failed to rollback failed order in DB",
			logger.Err(err),
			slog.Int64("order_id", orderID))
	}
}

// GetOrders получает все активные заказы с использованием кеша
func (s *ordersService) GetOrders(ctx context.Context) ([]domain.Order, error) {
	var cacheVersion int64
	var hasVersionedCache bool
	if s.cache != nil {
		cachedOrders, err := s.cache.GetOrders(ctx)
		if err != nil {
			slog.WarnContext(ctx, "Failed to get orders from cache, falling back to database", logger.Err(err))
		} else if cachedOrders != nil {
			slog.InfoContext(ctx, "Returning orders from cache")
			return cachedOrders, nil
		}
		if vc, ok := s.cache.(repository.VersionedCacheService); ok {
			if v, vErr := vc.GetOrdersVersion(ctx); vErr == nil {
				cacheVersion = v
				hasVersionedCache = true
			} else {
				slog.WarnContext(ctx, "Failed to read orders cache version", logger.Err(vErr))
			}
		}
	}

	orders, err := s.orderRepo.FindActive(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get orders from database", logger.Err(err))
		return nil, fmt.Errorf("failed to get orders from database: %w", err)
	}

	s.enrichOrders(ctx, orders, true)

	if s.cache != nil {
		if hasVersionedCache {
			if err := s.cache.(repository.VersionedCacheService).SetOrdersIfVersion(ctx, orders, cacheVersion); err != nil {
				slog.WarnContext(ctx, "Failed to cache orders with version check", logger.Err(err))
			}
		} else if err := s.cache.SetOrders(ctx, orders); err != nil {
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

// CreateOrder создает новый заказ с обязательным синхронным резервированием остатков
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

	// Агрегируем дублирующиеся PartID во избежание конфликта идемпотентности operation_id
	aggregatedQty := make(map[int64]int, len(req.Items))
	orderedPartIDs := make([]int64, 0, len(req.Items))
	priceOverrides := make(map[int64]*float64, len(req.Items))

	for _, item := range req.Items {
		if item.Quantity < 0 {
			return nil, domain.ValidationError{Field: "quantity", Message: "quantity cannot be negative"}
		}
		if item.Price != nil && *item.Price < 0 {
			return nil, domain.ValidationError{Field: "price", Message: "price cannot be negative"}
		}
		qty := item.Quantity
		if qty == 0 {
			qty = 1
		}
		if _, exists := aggregatedQty[item.PartID]; !exists {
			orderedPartIDs = append(orderedPartIDs, item.PartID)
			priceOverrides[item.PartID] = item.Price
		}
		aggregatedQty[item.PartID] += qty
	}

	resolvedItems := make([]resolvedItem, 0, len(orderedPartIDs))
	var locations []string
	seenLoc := make(map[string]bool)
	var partNames []string

	for _, partID := range orderedPartIDs {
		reqQty := aggregatedQty[partID]
		part, err := s.partRepo.FindByID(ctx, partID)
		if err != nil {
			slog.ErrorContext(ctx, "Failed to get part for order item", logger.Err(err), slog.Int64("part_id", partID))
			var grpcStatusErr interface{ GRPCStatus() *status.Status }
			if errors.As(err, &grpcStatusErr) && grpcStatusErr.GRPCStatus().Code() == codes.NotFound {
				return nil, domain.NotFoundError{Resource: "part", ID: partID}
			}
			return nil, classifyPartRepoError(err, fmt.Sprintf("failed to get part information for part %d", partID))
		}

		if part.Quantity <= 0 {
			return nil, domain.ValidationError{
				Field:   "quantity",
				Message: fmt.Sprintf("деталь '%s' (ID %d) не может быть оформлена в заказ: количество на складе %d (нет в наличии)", part.Name, part.ID, part.Quantity),
			}
		}

		if part.Quantity < reqQty {
			return nil, domain.ValidationError{
				Field:   "quantity",
				Message: fmt.Sprintf("деталь '%s' (ID %d) не может быть оформлена в заказ: запрошено %d, на складе %d", part.Name, part.ID, reqQty, part.Quantity),
			}
		}

		itemPrice := part.Price
		if override := priceOverrides[partID]; override != nil && *override >= 0 {
			itemPrice = *override
		}

		resolvedItems = append(resolvedItems, resolvedItem{
			partID:   partID,
			quantity: reqQty,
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
		if err := s.orderRepo.CreateOutboxEvent(txCtx, "order", order.ID, constants.EventOrderCreated, payload); err != nil {
			return fmt.Errorf("failed to create order_created outbox event: %w", err)
		}

		var errLoad error
		completeOrder, errLoad = s.orderRepo.FindWithItemsByID(txCtx, order.ID)
		return errLoad
	})
	if err != nil {
		return nil, err
	}

	// Строгое синхронное резервирование остатков; при отказе компенсируем и не оставляем заказ без списания.
	if err := s.reserveOrderItemsSync(ctx, completeOrder.ID, completeOrder.Items); err != nil {
		s.compensateFailedOrder(ctx, completeOrder.ID)
		return nil, err
	}

	// Если быстрая продажа, сразу завершаем заказ
	if req.QuickSale {
		if err := s.CompleteOrder(ctx, completeOrder.ID); err != nil {
			s.compensateItemsSync(ctx, completeOrder.ID, completeOrder.Items)
			s.compensateFailedOrder(ctx, completeOrder.ID)
			return nil, fmt.Errorf("order #%d quick sale completion failed: %w", completeOrder.ID, err)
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
	case "cancelled", "Отменен", "Отменён", "Возврат":
		text := st
		if st == "cancelled" {
			text = "Отменен"
		}
		return "cancelled", text, "", "", true
	default:
		return "", "", "", "", false
	}
}

func (s *ordersService) cancelOrder(ctx context.Context, order *domain.Order, updates map[string]interface{}) error {
	stockItems := buildOrderStockItems(order)
	itemsPayload := make([]outboxOrderItemPayload, 0, len(stockItems))
	for _, it := range stockItems {
		itemsPayload = append(itemsPayload, outboxOrderItemPayload{
			PartID:      it.PartID,
			Quantity:    it.Quantity,
			OperationID: fmt.Sprintf("cancel-order-%d-part-%d", order.ID, it.PartID),
		})
	}

	err := repository.RunInTransaction(ctx, s.orderRepo.GetPool(), func(txCtx context.Context) error {
		if err := s.orderRepo.Update(txCtx, order.ID, updates); err != nil {
			return err
		}

		if len(itemsPayload) > 0 {
			payload, err := json.Marshal(map[string]interface{}{
				"order_id":      order.ID,
				"items":         itemsPayload,
				"was_completed": false,
			})
			if err != nil {
				return fmt.Errorf("failed to marshal order_cancelled outbox payload: %w", err)
			}
			if err := s.orderRepo.CreateOutboxEvent(txCtx, "order", order.ID, constants.EventOrderCancelled, payload); err != nil {
				return fmt.Errorf("failed to create order_cancelled outbox event: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Fast-path: возвращаем остатки на склад (Outbox гарантирует повтор при сбое)
	for _, it := range itemsPayload {
		if err := s.partRepo.IncreaseQuantity(ctx, it.PartID, it.Quantity, it.OperationID); err != nil {
			slog.WarnContext(ctx, "Fast-path restore on order cancel failed, Outbox Dispatcher will retry",
				logger.Err(err),
				slog.Int64("order_id", order.ID),
				slog.Int64("part_id", it.PartID))
		}
	}

	if s.cache != nil {
		if err := s.cache.InvalidateOrders(ctx); err != nil {
			slog.WarnContext(ctx, "Failed to invalidate orders cache after cancelling order", logger.Err(err))
		}
	}

	return nil
}

// UpdateOrderStatus обновляет статус заказа
func (s *ordersService) UpdateOrderStatus(ctx context.Context, orderID int64, status string) error {
	canonical, statusText, warehouseStatus, paymentStatus, ok := normalizeOrderStatus(status)
	if !ok {
		return domain.ValidationError{Field: "status", Message: "invalid status"}
	}

	order, err := s.orderRepo.FindWithItemsByID(ctx, orderID)
	if err != nil {
		return classifyOrderLookupError(orderID, err)
	}
	if err := order.CanTransitionTo(canonical); err != nil {
		return err
	}

	if canonical == domain.OrderStatusCompleted {
		return s.CompleteOrder(ctx, orderID)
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

	if canonical == domain.OrderStatusCancelled {
		return s.cancelOrder(ctx, order, updates)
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
	order, err := s.orderRepo.FindWithItemsByID(ctx, orderID)
	if err != nil {
		return nil, classifyOrderLookupError(orderID, err)
	}
	if order.IsCompleted() {
		return nil, domain.ErrOrderAlreadyCompleted
	}
	if order.IsCancelled() {
		return nil, domain.ErrOrderCancelled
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
	targetStatus := ""
	if req.Status != nil && strings.TrimSpace(*req.Status) != "" {
		canonical, statusText, _, _, ok := normalizeOrderStatus(*req.Status)
		if !ok {
			return nil, domain.ValidationError{Field: "status", Message: "invalid status"}
		}
		if err := order.CanTransitionTo(canonical); err != nil {
			return nil, err
		}
		targetStatus = canonical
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
		if req.Status == nil || strings.TrimSpace(*req.Status) == "" {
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
				targetStatus = domain.OrderStatusCompleted
				updates["status"] = domain.OrderStatusCompleted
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
		if tn != "" && (req.Status == nil || strings.TrimSpace(*req.Status) == "") && targetStatus == "" {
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

	switch targetStatus {
	case domain.OrderStatusCompleted:
		// Сохраняем сопутствующие поля (трек-номер, заметки и др.), а само завершение проводим строго через CompleteOrder
		delete(updates, "status")
		delete(updates, "status_text")
		delete(updates, "warehouse_status")
		delete(updates, "payment_status")
		if len(updates) > 0 {
			if err := s.orderRepo.Update(ctx, orderID, updates); err != nil {
				return nil, err
			}
		}
		if err := s.CompleteOrder(ctx, orderID); err != nil {
			return nil, err
		}
	case domain.OrderStatusCancelled:
		if err := s.cancelOrder(ctx, order, updates); err != nil {
			return nil, err
		}
	default:
		if err := s.orderRepo.Update(ctx, orderID, updates); err != nil {
			return nil, err
		}
		if s.cache != nil {
			if err := s.cache.InvalidateOrders(ctx); err != nil {
				slog.WarnContext(ctx, "Failed to invalidate orders cache after updating order details", logger.Err(err))
			}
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

// CompleteOrder завершает заказ:
// 1) Идемпотентный синхронный контроль списания до коммита БД (предотвращает выдачу с несписанным остатком);
// 2) Запись CompleteRecord + SalesHistory + Outbox(order_completed с items) в единой транзакции для гарантированной доставки.
func (s *ordersService) CompleteOrder(ctx context.Context, orderID int64) error {
	slog.InfoContext(ctx, "Starting order completion", slog.Int64("order_id", orderID))

	order, err := s.orderRepo.FindWithItemsByID(ctx, orderID)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to find order for completion", logger.Err(err), slog.Int64("order_id", orderID))
		return classifyOrderLookupError(orderID, err)
	}

	if err := order.CanBeCompleted(); err != nil {
		return err
	}

	stockItems := buildOrderStockItems(order)
	ensureItems := make([]domain.OrderStockItem, 0, len(stockItems))
	outboxItems := make([]outboxOrderItemPayload, 0, len(stockItems))

	// Синхронная идемпотентная сверка и досписание недостающих остатков ДО фиксации завершения заказа в БД.
	for _, item := range stockItems {
		ensureItems = append(ensureItems, domain.OrderStockItem{
			PartID:   item.PartID,
			Quantity: item.Quantity,
		})
		outboxItems = append(outboxItems, outboxOrderItemPayload{
			PartID:   item.PartID,
			Quantity: item.Quantity,
		})
	}
	if len(ensureItems) > 0 {
		if _, err := s.partRepo.EnsureOrderStockDeducted(ctx, orderID, ensureItems); err != nil {
			return classifyPartRepoError(err, fmt.Sprintf("failed to reconcile stock before completing order %d", orderID))
		}
	}

	order.RecalculateTotal()
	totalAmount := order.TotalAmount

	// Атомарно завершаем заказ, фиксируем выручку и пишем Outbox-событие со списком позиций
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
			"items":    outboxItems,
		})
		if err != nil {
			return fmt.Errorf("failed to marshal order_completed outbox payload: %w", err)
		}
		return s.orderRepo.CreateOutboxEvent(txCtx, "order", orderID, constants.EventOrderCompleted, payload)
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

// DeleteOrder удаляет заказ и возвращает списанные детали на склад (и уведомляет об откате выручки, если заказ был завершён)
func (s *ordersService) DeleteOrder(ctx context.Context, orderID int64) error {
	slog.InfoContext(ctx, "Starting order deletion", slog.Int64("order_id", orderID))

	order, err := s.orderRepo.FindWithItemsByID(ctx, orderID)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to find order for deletion", logger.Err(err), slog.Int64("order_id", orderID))
		return classifyOrderLookupError(orderID, err)
	}

	wasCompleted := order.IsCompleted()
	wasCancelled := order.IsCancelled()
	stockItems := buildOrderStockItems(order)

	var itemsPayload []outboxOrderItemPayload
	// Если заказ уже был отменён ранее, остатки уже возвращены при отмене — повторный возврат запрещён.
	if !wasCancelled {
		for _, it := range stockItems {
			itemsPayload = append(itemsPayload, outboxOrderItemPayload{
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

		if len(itemsPayload) > 0 || wasCompleted {
			payload, err := json.Marshal(map[string]interface{}{
				"order_id":      orderID,
				"items":         itemsPayload,
				"was_completed": wasCompleted,
			})
			if err != nil {
				return fmt.Errorf("failed to marshal order_deleted outbox payload: %w", err)
			}
			if err := s.orderRepo.CreateOutboxEvent(txCtx, "order", orderID, constants.EventOrderDeleted, payload); err != nil {
				return fmt.Errorf("failed to create order_deleted outbox event: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return err
	}

	// Fast-path: восстанавливаем списанные остатки на складе в parts-service
	for _, item := range itemsPayload {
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
