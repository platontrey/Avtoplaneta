package domain

import (
	"errors"
	"math"
)

var (
	ErrOrderAlreadyCompleted   = errors.New("order is already completed")
	ErrOrderCancelled          = errors.New("order is cancelled")
	ErrOrderEmpty              = errors.New("order has no items to complete")
	ErrInvalidStatusTransition = errors.New("invalid order status transition")
)

const (
	OrderStatusNew        = "new"
	OrderStatusProcessing = "processing"
	OrderStatusReady      = "ready"
	OrderStatusCompleted  = "completed"
	OrderStatusCancelled  = "cancelled"
	OrderStatusRed        = "red"
	OrderStatusBrown      = "brown"
	OrderStatusYellow     = "yellow"
	OrderStatusGreen      = "green"
)

// RecalculateTotal рассчитывает и обновляет итоговую стоимость заказа с учетом скидки
func (o *Order) RecalculateTotal() {
	var subtotal float64
	for _, item := range o.Items {
		subtotal += item.Price * float64(item.Quantity)
	}
	o.TotalAmount = math.Max(subtotal-o.Discount, 0)
}

// IsCompleted возвращает true, если заказ завершен (completed/green) или помечен как удаленный
func (o *Order) IsCompleted() bool {
	return o.Status == OrderStatusCompleted || o.Status == OrderStatusGreen || o.AutoDeleted
}

// IsCancelled возвращает true, если заказ отменён
func (o *Order) IsCancelled() bool {
	return o.Status == OrderStatusCancelled || o.Status == "Отменен" || o.Status == "Возврат"
}

// CanTransitionTo проверяет допустимость перехода заказа в целевой статус
func (o *Order) CanTransitionTo(targetStatus string) error {
	if o.IsCompleted() {
		return ErrOrderAlreadyCompleted
	}
	if o.IsCancelled() {
		return ErrOrderCancelled
	}

	switch targetStatus {
	case OrderStatusNew, OrderStatusProcessing, OrderStatusReady, OrderStatusCompleted, OrderStatusCancelled,
		OrderStatusRed, OrderStatusBrown, OrderStatusYellow, OrderStatusGreen:
		return nil
	default:
		return ErrInvalidStatusTransition
	}
}

// CanBeCompleted проверяет, готов ли заказ к завершению (списанию)
func (o *Order) CanBeCompleted() error {
	if o.IsCompleted() {
		return ErrOrderAlreadyCompleted
	}
	if o.IsCancelled() {
		return ErrOrderCancelled
	}
	if len(o.Items) == 0 && o.PartID <= 0 {
		return ErrOrderEmpty
	}
	return nil
}
