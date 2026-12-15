// Package constants содержит общесистемные доменные константы и инварианты Avtoplaneta
package constants

// DefaultPublicOrigin канонический публичный домен Avtoplaneta по умолчанию
const DefaultPublicOrigin = "https://avtoplaneta70.ru"

// Инварианты количества деталей на складе (Inventory Invariants)
const (
	// PartQuantitySold маркер полностью проданной/списанной детали (-1).
	// Такие детали сокрыты из поисковой выдачи, каталогов и XML-выгрузок.
	PartQuantitySold = -1

	// PartQuantityDefective маркер дефектных ведомостей / спецпозиций (0).
	// ВАЖНО: согласно AGENTS.md, детали с quantity == 0 ОБЯЗАНЫ оставаться
	// видимыми в поиске, UI и выгрузках (WHERE quantity >= 0).
	PartQuantityDefective = 0
)

// Роли пользователей в системе (User Roles)
const (
	RoleAdmin    = "admin"
	RoleManager  = "manager"
	RoleOperator = "operator"
)

// Статусы заказов (Order Statuses)
const (
	OrderStatusPending    = "pending"
	OrderStatusProcessing = "processing"
	OrderStatusCompleted  = "completed"
	OrderStatusCancelled  = "cancelled"
)

// Стримы брокера Redis Streams
const (
	StreamOrdersEvents = "events:orders"
	StreamPartsEvents  = "events:parts"
)

// OutboxChannel закрытый тип канала PostgreSQL LISTEN / NOTIFY для Transactional Outbox.
// Неэкспортируемое поле гарантирует на этапе компиляции, что нельзя передать произвольную строку.
type OutboxChannel struct {
	value string
}

// String возвращает строковое имя канала PostgreSQL LISTEN/NOTIFY
func (c OutboxChannel) String() string {
	return c.value
}

// IsSet возвращает true, если канал задан
func (c OutboxChannel) IsSet() bool {
	return c.value != ""
}

// Каналы PostgreSQL LISTEN / NOTIFY для Transactional Outbox
var (
	OutboxChannelParts  = OutboxChannel{value: "outbox_events_channel"}
	OutboxChannelOrders = OutboxChannel{value: "orders_outbox_channel"}
	OutboxChannelAuth   = OutboxChannel{value: "auth_outbox_channel"}
)

// Типы событий Transactional Outbox и Redis Streams для запчастей
const (
	EventPartCreated         = "part_created"
	EventPartUpdated         = "part_updated"
	EventPartPhotosUpdated   = "part_photos_updated"
	EventPartDeleted         = "part_deleted"
	EventPartIndexRequested  = "part_index_requested"
	EventPartDeleteRequested = "part_delete_requested"
)

// Типы событий Transactional Outbox и Redis Streams для заказов и пользователей
const (
	EventOrderCreated     = "order_created"
	EventOrderDeleted     = "order_deleted"
	EventOrderCompleted   = "order_completed"
	EventOrderCancelled   = "order_cancelled"
	EventOrderItemAdded   = "order_item_added"
	EventOrderItemUpdated = "order_item_updated"
	EventOrderItemDeleted = "order_item_deleted"
	EventUserAction       = "user_action"
	EventSellerRenamed    = "seller_renamed"
)

// IsVisiblePart возвращает true, если деталь должна отображаться в каталоге/поиске
func IsVisiblePart(quantity int32) bool {
	return quantity >= PartQuantityDefective
}

// IsValidRole проверяет корректность роли
func IsValidRole(role string) bool {
	switch role {
	case RoleAdmin, RoleManager, RoleOperator:
		return true
	default:
		return false
	}
}
