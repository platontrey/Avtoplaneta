package grpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	ordersv1 "avtoplaneta/gen/orders/v1"
	"avtoplaneta/pkg/grpcserver"
	"orders-service/internal/domain"
	"orders-service/internal/service"
)

// ordersGRPCServer реализует gRPC-сервер для OrdersService
type ordersGRPCServer struct {
	ordersv1.UnimplementedOrdersServiceServer
	service   service.OrdersService
	publisher domain.EventPublisher
}

// NewOrdersGRPCServer создаёт новый gRPC-сервер
func NewOrdersGRPCServer(service service.OrdersService, publisher domain.EventPublisher) *ordersGRPCServer {
	return &ordersGRPCServer{
		service:   service,
		publisher: publisher,
	}
}

func mapOrderGRPCError(err error, fallbackMsg string) error {
	switch {
	case domain.IsNotFoundError(err):
		return status.Errorf(codes.NotFound, "%v", err)
	case domain.IsValidationError(err):
		return status.Errorf(codes.InvalidArgument, "%v", err)
	case domain.IsConflictError(err),
		errors.Is(err, domain.ErrOrderAlreadyCompleted),
		errors.Is(err, domain.ErrOrderCancelled),
		errors.Is(err, domain.ErrInvalidStatusTransition),
		errors.Is(err, domain.ErrOrderEmpty):
		return status.Errorf(codes.FailedPrecondition, "%v", err)
	case domain.IsUnavailableError(err):
		return status.Errorf(codes.Unavailable, "%v", err)
	default:
		return status.Error(codes.Internal, fallbackMsg)
	}
}

// CreateOrder создаёт новый заказ
func (s *ordersGRPCServer) CreateOrder(ctx context.Context, req *ordersv1.CreateOrderRequest) (*ordersv1.CreateOrderResponse, error) {
	createReq := domain.CreateOrderInput{
		CustomerID:  req.GetCustomerId(),
		Part:        req.GetPart(),
		PartID:      req.GetPartId(),
		BuyerNumber: req.GetBuyerNumber(),
	}

	for _, item := range req.GetItems() {
		createReq.Items = append(createReq.Items, domain.CreateOrderItemInput{
			PartID:   item.GetPartId(),
			Quantity: int(item.GetQuantity()),
		})
	}

	order, err := s.service.CreateOrder(ctx, createReq, req.GetSellerId(), "")
	if err != nil {
		return nil, mapOrderGRPCError(err, "не удалось создать заказ")
	}

	return &ordersv1.CreateOrderResponse{Order: order.ToProto()}, nil
}

// GetOrders возвращает список заказов
func (s *ordersGRPCServer) GetOrders(ctx context.Context, req *ordersv1.GetOrdersRequest) (*ordersv1.GetOrdersResponse, error) {
	orders, err := s.service.GetOrders(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, "не удалось получить заказы")
	}

	protoOrders := make([]*ordersv1.Order, len(orders))
	for i := range orders {
		protoOrders[i] = orders[i].ToProto()
	}

	return &ordersv1.GetOrdersResponse{
		Orders: protoOrders,
		Total:  int32(len(orders)),
	}, nil
}

// UpdateOrderStatus обновляет статус заказа
func (s *ordersGRPCServer) UpdateOrderStatus(ctx context.Context, req *ordersv1.UpdateOrderStatusRequest) (*ordersv1.UpdateOrderStatusResponse, error) {
	if err := s.service.UpdateOrderStatus(ctx, req.GetId(), req.GetStatus()); err != nil {
		return nil, mapOrderGRPCError(err, "не удалось обновить статус заказа")
	}

	return &ordersv1.UpdateOrderStatusResponse{
		Order: &ordersv1.Order{Id: req.GetId(), Status: req.GetStatus()},
	}, nil
}

// CompleteOrder завершает заказ
func (s *ordersGRPCServer) CompleteOrder(ctx context.Context, req *ordersv1.CompleteOrderRequest) (*ordersv1.CompleteOrderResponse, error) {
	if err := s.service.CompleteOrder(ctx, req.GetId()); err != nil {
		return nil, mapOrderGRPCError(err, "не удалось завершить заказ")
	}

	return &ordersv1.CompleteOrderResponse{
		Order: &ordersv1.Order{Id: req.GetId(), Status: "green"},
	}, nil
}

// DeleteOrder удаляет заказ
func (s *ordersGRPCServer) DeleteOrder(ctx context.Context, req *ordersv1.DeleteOrderRequest) (*ordersv1.DeleteOrderResponse, error) {
	if err := s.service.DeleteOrder(ctx, req.GetId()); err != nil {
		return nil, mapOrderGRPCError(err, "не удалось удалить заказ")
	}

	return &ordersv1.DeleteOrderResponse{}, nil
}

// AddOrderItem добавляет позицию в заказ
func (s *ordersGRPCServer) AddOrderItem(ctx context.Context, req *ordersv1.AddOrderItemRequest) (*ordersv1.AddOrderItemResponse, error) {
	addReq := domain.AddOrderItemInput{
		PartID:   req.GetPartId(),
		Quantity: int(req.GetQuantity()),
	}

	if err := s.service.AddOrderItem(ctx, req.GetOrderId(), addReq); err != nil {
		return nil, mapOrderGRPCError(err, "не удалось добавить позицию")
	}

	return &ordersv1.AddOrderItemResponse{
		Order: &ordersv1.Order{Id: req.GetOrderId()},
	}, nil
}

// GetMonthlySales возвращает продажи по месяцам
func (s *ordersGRPCServer) GetMonthlySales(ctx context.Context, req *ordersv1.GetMonthlySalesRequest) (*ordersv1.GetMonthlySalesResponse, error) {
	sales, err := s.service.GetMonthlySales(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, "не удалось получить продажи")
	}

	entries := make([]*ordersv1.MonthlySalesEntry, len(sales))
	for i, ms := range sales {
		entries[i] = &ordersv1.MonthlySalesEntry{
			Month: ms.Month,
			Sales: ms.Sales,
		}
	}

	return &ordersv1.GetMonthlySalesResponse{Entries: entries}, nil
}

// ─── Helpers ────────────────────────────────────────────────────────────────

func orderToProto(o *domain.Order) *ordersv1.Order {
	return o.ToProto()
}

// ─── gRPC Server Startup ────────────────────────────────────────────────────

// StartGRPCServer запускает gRPC-сервер на указанном порту с поддержкой graceful shutdown
func StartGRPCServer(ctx context.Context, service service.OrdersService, publisher domain.EventPublisher, port string) error {
	srv := grpcserver.New("orders.v1.OrdersService", port)
	ordersv1.RegisterOrdersServiceServer(srv.RawServer(), NewOrdersGRPCServer(service, publisher))
	return srv.Run(ctx)
}
