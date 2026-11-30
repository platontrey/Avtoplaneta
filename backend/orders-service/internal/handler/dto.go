package handler

// CreateOrderItemRequest входные данные позиции заказа
type CreateOrderItemRequest struct {
	PartID   int64    `json:"part_id"`
	Quantity int      `json:"quantity"`
	Price    *float64 `json:"price,omitempty"`
}

// CreateOrderRequest запрос на создание заказа
type CreateOrderRequest struct {
	CustomerID       int64                    `json:"customer_id"`
	OrderNumber      string                   `json:"order_number"`
	Source           string                   `json:"source"`
	Part             string                   `json:"part"`
	PartID           int64                    `json:"part_id"`
	BuyerNumber      string                   `json:"buyer_number"`
	PaymentStatus    string                   `json:"payment_status"`
	WarehouseStatus  string                   `json:"warehouse_status"`
	DeliveryMethod   string                   `json:"delivery_method"`
	TransportCompany string                   `json:"transport_company"`
	TrackingNumber   string                   `json:"tracking_number"`
	Notes            string                   `json:"notes"`
	Discount         float64                  `json:"discount"`
	QuickSale        bool                     `json:"quick_sale"`
	Items            []CreateOrderItemRequest `json:"items"`
}

// UpdateOrderDetailsRequest запрос на частичное обновление деталей заказа
type UpdateOrderDetailsRequest struct {
	BuyerNumber      *string  `json:"buyer_number,omitempty"`
	OrderNumber      *string  `json:"order_number,omitempty"`
	Source           *string  `json:"source,omitempty"`
	Status           *string  `json:"status,omitempty"`
	PaymentStatus    *string  `json:"payment_status,omitempty"`
	WarehouseStatus  *string  `json:"warehouse_status,omitempty"`
	DeliveryMethod   *string  `json:"delivery_method,omitempty"`
	TransportCompany *string  `json:"transport_company,omitempty"`
	TrackingNumber   *string  `json:"tracking_number,omitempty"`
	Notes            *string  `json:"notes,omitempty"`
	Discount         *float64 `json:"discount,omitempty"`
}

// AddOrderItemRequest запрос на добавление позиции в заказ
type AddOrderItemRequest struct {
	PartID   int64    `json:"part_id"`
	Quantity int      `json:"quantity"`
	Price    *float64 `json:"price,omitempty"`
}

// UpdateOrderItemRequest запрос на редактирование позиции в заказе
type UpdateOrderItemRequest struct {
	Quantity *int     `json:"quantity,omitempty"`
	Price    *float64 `json:"price,omitempty"`
}

// CreateCustomerRequest запрос на создание клиента
type CreateCustomerRequest struct {
	Name            string  `json:"name"`
	Phone           string  `json:"phone"`
	City            string  `json:"city"`
	PreferredTk     string  `json:"preferred_tk"`
	PassportOrInn   string  `json:"passport_or_inn"`
	Category        string  `json:"category"`
	DiscountPercent float64 `json:"discount_percent"`
	Notes           string  `json:"notes"`
}

// UpdateCustomerRequest запрос на обновление клиента
type UpdateCustomerRequest struct {
	Name            string  `json:"name"`
	Phone           string  `json:"phone"`
	City            string  `json:"city"`
	PreferredTk     string  `json:"preferred_tk"`
	PassportOrInn   string  `json:"passport_or_inn"`
	Category        string  `json:"category"`
	DiscountPercent float64 `json:"discount_percent"`
	Notes           string  `json:"notes"`
}
