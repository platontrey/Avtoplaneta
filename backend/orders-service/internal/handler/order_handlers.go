package handler

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"avtoplaneta/pkg/authcontext"
	"avtoplaneta/pkg/logger"
	"orders-service/internal/domain"
)

func writeOrderError(c *gin.Context, err error, fallbackMsg string) {
	switch {
	case domain.IsNotFoundError(err):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case domain.IsValidationError(err):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case domain.IsConflictError(err),
		errors.Is(err, domain.ErrOrderAlreadyCompleted),
		errors.Is(err, domain.ErrOrderCancelled),
		errors.Is(err, domain.ErrInvalidStatusTransition),
		errors.Is(err, domain.ErrOrderEmpty):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case domain.IsUnavailableError(err):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": fallbackMsg})
	}
}

func isOperatorRestrictedOrderStatus(raw string) bool {
	switch strings.TrimSpace(raw) {
	case "completed", "green", "Выдан клиенту", "Выдан / Завершён", "Завершён",
		"cancelled", "Отменен", "Отменён", "Возврат":
		return true
	default:
		return false
	}
}

// GetOrdersHandler обрабатывает запрос на получение заказов (активных или завершённых по ?state=completed)
func (h *Handler) GetOrdersHandler(c *gin.Context) {
	ctx := c.Request.Context()
	state := c.Query("state")

	var (
		orders []domain.Order
		err    error
	)
	if state == "completed" {
		orders, err = h.ordersService.GetCompletedOrders(ctx)
	} else {
		orders, err = h.ordersService.GetOrders(ctx)
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch orders"})
		return
	}

	user, ok := authcontext.FromRequest(c.Request)
	if ok && user.IsAuthenticated() {
		// Для роли оператора склада (WMS) маскируем коммерческие данные (цены, скидки, общую сумму)
		if user.Role == "operator" {
			for i := range orders {
				orders[i].TotalAmount = 0
				orders[i].Discount = 0
				for j := range orders[i].Items {
					orders[i].Items[j].Price = 0
				}
			}
		}
	}

	c.JSON(http.StatusOK, orders)
}

// GetCompletedOrdersHandler обрабатывает запрос на получение истории завершённых заказов
func (h *Handler) GetCompletedOrdersHandler(c *gin.Context) {
	ctx := c.Request.Context()
	orders, err := h.ordersService.GetCompletedOrders(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch completed orders"})
		return
	}

	user, ok := authcontext.FromRequest(c.Request)
	if ok && user.IsAuthenticated() {
		if user.Role == "operator" {
			for i := range orders {
				orders[i].TotalAmount = 0
				orders[i].Discount = 0
				for j := range orders[i].Items {
					orders[i].Items[j].Price = 0
				}
			}
		}
	}

	c.JSON(http.StatusOK, orders)
}

// CreateOrderHandler создает новый заказ (или проводит быструю продажу)
func (h *Handler) CreateOrderHandler(c *gin.Context) {
	ctx := c.Request.Context()
	var req CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request data"})
		return
	}

	user, ok := authcontext.FromRequest(c.Request)
	if !ok || !user.IsAuthenticated() {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	if user.Role == "operator" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Операторы склада не могут создавать заказы"})
		return
	}

	items := make([]domain.CreateOrderItemInput, len(req.Items))
	for i, it := range req.Items {
		items[i] = domain.CreateOrderItemInput{
			PartID:   it.PartID,
			Quantity: it.Quantity,
			Price:    it.Price,
		}
	}

	input := domain.CreateOrderInput{
		CustomerID:       req.CustomerID,
		OrderNumber:      req.OrderNumber,
		Source:           req.Source,
		Part:             req.Part,
		PartID:           req.PartID,
		BuyerNumber:      req.BuyerNumber,
		PaymentStatus:    req.PaymentStatus,
		WarehouseStatus:  req.WarehouseStatus,
		DeliveryMethod:   req.DeliveryMethod,
		TransportCompany: req.TransportCompany,
		TrackingNumber:   req.TrackingNumber,
		Notes:            req.Notes,
		Discount:         req.Discount,
		QuickSale:        req.QuickSale,
		Items:            items,
	}

	order, err := h.ordersService.CreateOrder(ctx, input, user.ID, user.Name)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create order",
			slog.Int64("user_id", user.ID),
			slog.String("user_name", user.Name),
			slog.String("buyer_number", req.BuyerNumber),
			slog.String("order_number", req.OrderNumber),
			slog.Int("items_count", len(req.Items)),
			logger.Err(err),
		)

		writeOrderError(c, err, "Failed to create order")
		return
	}

	actionName := "create_order"
	if req.QuickSale {
		actionName = "quick_sale_order"
	}
	h.logUserActivity(ctx, c, actionName, "order", fmt.Sprintf("Created order for buyer: %s", order.BuyerNumber), &order.ID)

	c.JSON(http.StatusCreated, order)
}

// UpdateOrderStatusHandler обновляет статус заказа
func (h *Handler) UpdateOrderStatusHandler(c *gin.Context) {
	ctx := c.Request.Context()
	orderIDStr := c.Param("id")
	orderID, err := strconv.ParseInt(orderIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid order ID"})
		return
	}

	var req struct {
		Status string `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request data"})
		return
	}

	if user, ok := authcontext.FromRequest(c.Request); ok && user.Role == "operator" {
		if isOperatorRestrictedOrderStatus(req.Status) {
			c.JSON(http.StatusForbidden, gin.H{"error": "Операторы склада не могут завершать или отменять заказы"})
			return
		}
	}

	if err := h.ordersService.UpdateOrderStatus(ctx, orderID, req.Status); err != nil {
		writeOrderError(c, err, "Failed to update order status")
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Order status updated"})
}

// UpdateOrderDetailsHandler обновляет детали заказа (оплата, склад, доставка, ТК, трек-номер, заметки, скидка)
func (h *Handler) UpdateOrderDetailsHandler(c *gin.Context) {
	ctx := c.Request.Context()
	orderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid order ID"})
		return
	}

	var req UpdateOrderDetailsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request data"})
		return
	}

	user, ok := authcontext.FromRequest(c.Request)
	if ok && user.Role == "operator" {
		if req.Status != nil && isOperatorRestrictedOrderStatus(*req.Status) {
			c.JSON(http.StatusForbidden, gin.H{"error": "Операторы склада не могут завершать или отменять заказы"})
			return
		}
		if req.WarehouseStatus != nil && strings.TrimSpace(*req.WarehouseStatus) == "shipped" {
			c.JSON(http.StatusForbidden, gin.H{"error": "Операторы склада не могут переводить заказ в отгруженный/завершённый статус"})
			return
		}
		// Оператор склада может менять только промежуточный складской статус и заметки, но не финансовые данные
		req.PaymentStatus = nil
		req.Discount = nil
	}

	input := domain.UpdateOrderDetailsInput{
		BuyerNumber:      req.BuyerNumber,
		OrderNumber:      req.OrderNumber,
		Source:           req.Source,
		Status:           req.Status,
		PaymentStatus:    req.PaymentStatus,
		WarehouseStatus:  req.WarehouseStatus,
		DeliveryMethod:   req.DeliveryMethod,
		TransportCompany: req.TransportCompany,
		TrackingNumber:   req.TrackingNumber,
		Notes:            req.Notes,
		Discount:         req.Discount,
	}

	updated, err := h.ordersService.UpdateOrderDetails(ctx, orderID, input)
	if err != nil {
		writeOrderError(c, err, "Failed to update order")
		return
	}

	c.JSON(http.StatusOK, updated)
}

// CompleteOrderHandler завершает заказ
func (h *Handler) CompleteOrderHandler(c *gin.Context) {
	ctx := c.Request.Context()
	orderIDStr := c.Param("id")
	orderID, err := strconv.ParseInt(orderIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid order ID"})
		return
	}

	user, ok := authcontext.FromRequest(c.Request)
	if ok && user.Role == "operator" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Операторы склада не могут завершать заказы и производить списание"})
		return
	}

	if err := h.ordersService.CompleteOrder(ctx, orderID); err != nil {
		writeOrderError(c, err, "Failed to complete order")
		return
	}

	h.logUserActivity(ctx, c, "complete_order", "order", fmt.Sprintf("Completed order: %d", orderID), &orderID)

	c.JSON(http.StatusOK, gin.H{"message": "Order completed successfully"})
}

// DeleteOrderHandler удаляет заказ
func (h *Handler) DeleteOrderHandler(c *gin.Context) {
	ctx := c.Request.Context()
	orderIDStr := c.Param("id")
	orderID, err := strconv.ParseInt(orderIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid order ID"})
		return
	}

	user, ok := authcontext.FromRequest(c.Request)
	if !ok || !user.IsAdmin() {
		c.JSON(http.StatusForbidden, gin.H{"error": "Только администратор может удалять заказы"})
		return
	}

	if err := h.ordersService.DeleteOrder(ctx, orderID); err != nil {
		writeOrderError(c, err, "Failed to delete order")
		return
	}

	h.logUserActivity(ctx, c, "delete_order", "order", fmt.Sprintf("Deleted order: %d", orderID), &orderID)

	c.JSON(http.StatusOK, gin.H{"message": "Order deleted successfully"})
}

// AddOrderItemHandler добавляет позицию в заказ
func (h *Handler) AddOrderItemHandler(c *gin.Context) {
	ctx := c.Request.Context()
	orderIDStr := c.Param("id")
	orderID, err := strconv.ParseInt(orderIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid order ID"})
		return
	}

	user, ok := authcontext.FromRequest(c.Request)
	if ok && user.Role == "operator" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Операторы склада не могут изменять состав позиций заказа"})
		return
	}

	var req AddOrderItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request data"})
		return
	}

	input := domain.AddOrderItemInput{
		PartID:   req.PartID,
		Quantity: req.Quantity,
		Price:    req.Price,
	}

	if err := h.ordersService.AddOrderItem(ctx, orderID, input); err != nil {
		slog.ErrorContext(ctx, "Failed to add item to order",
			slog.Int64("order_id", orderID),
			slog.Int64("part_id", req.PartID),
			slog.Int("quantity", req.Quantity),
			logger.Err(err),
		)

		writeOrderError(c, err, "Failed to add item to order")
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Item added to order"})
}

// UpdateOrderItemHandler обновляет количество или цену позиции в заказе
func (h *Handler) UpdateOrderItemHandler(c *gin.Context) {
	ctx := c.Request.Context()
	orderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid order ID"})
		return
	}
	itemID, err := strconv.ParseInt(c.Param("itemId"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid item ID"})
		return
	}

	user, ok := authcontext.FromRequest(c.Request)
	if ok && user.Role == "operator" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Операторы склада не могут редактировать позиции заказа"})
		return
	}

	var req UpdateOrderItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request data"})
		return
	}

	input := domain.UpdateOrderItemInput{
		Quantity: req.Quantity,
		Price:    req.Price,
	}

	if err := h.ordersService.UpdateOrderItem(ctx, orderID, itemID, input); err != nil {
		writeOrderError(c, err, "Failed to update order item")
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Order item updated"})
}

// DeleteOrderItemHandler удаляет позицию из заказа
func (h *Handler) DeleteOrderItemHandler(c *gin.Context) {
	ctx := c.Request.Context()
	orderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid order ID"})
		return
	}
	itemID, err := strconv.ParseInt(c.Param("itemId"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid item ID"})
		return
	}

	user, ok := authcontext.FromRequest(c.Request)
	if ok && user.Role == "operator" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Операторы склада не могут удалять позиции заказа"})
		return
	}

	if err := h.ordersService.DeleteOrderItem(ctx, orderID, itemID); err != nil {
		writeOrderError(c, err, "Failed to delete order item")
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Order item deleted"})
}
