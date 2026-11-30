package grpc

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "avtoplaneta/gen/auth/v1"
	ordersv1 "avtoplaneta/gen/orders/v1"
	"avtoplaneta/pkg/env"
	"avtoplaneta/pkg/grpcclient"
	"avtoplaneta/pkg/logger"
	"parts-service/internal/domain"
)

var (
	authGRPCClient   authv1.AuthServiceClient
	ordersGRPCClient ordersv1.OrdersServiceClient
	authConn         *grpc.ClientConn
	ordersConn       *grpc.ClientConn
)

// InitGRPCClients инициализирует подключения к auth-service и orders-service
func InitGRPCClients() {
	authAddr := env.String("AUTH_GRPC_ADDR", "localhost:9083")
	ordersAddr := env.String("ORDERS_GRPC_ADDR", "localhost:9082")

	var err error
	authConn, err = grpcclient.NewClient(authAddr)
	if err != nil {
		slog.Error("Failed to create auth gRPC connection", logger.Err(err))
	} else {
		authGRPCClient = authv1.NewAuthServiceClient(authConn)
		slog.Info("gRPC client to auth-service initialized", slog.String("addr", authAddr))
	}

	ordersConn, err = grpcclient.NewClient(ordersAddr)
	if err != nil {
		slog.Error("Failed to create orders gRPC connection", logger.Err(err))
	} else {
		ordersGRPCClient = ordersv1.NewOrdersServiceClient(ordersConn)
		slog.Info("gRPC client to orders-service initialized", slog.String("addr", ordersAddr))
	}
}

// CloseGRPCClients закрывает все открытые gRPC соединения
func CloseGRPCClients() {
	if authConn != nil {
		authConn.Close()
	}
	if ordersConn != nil {
		ordersConn.Close()
	}
}

// GetAuthClient возвращает клиент auth-service
func GetAuthClient() authv1.AuthServiceClient {
	return authGRPCClient
}

// GetOrdersClient возвращает клиент orders-service
func GetOrdersClient() ordersv1.OrdersServiceClient {
	return ordersGRPCClient
}

// LogUserActivityGRPC логирует активность пользователя в auth-service
func LogUserActivityGRPC(ctx context.Context, userIDStr, userName, userEmail, action, resourceType, details string, resourceID int64) {
	if authGRPCClient == nil {
		slog.WarnContext(ctx, "auth gRPC client not initialized, skipping activity log")
		return
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	req := &authv1.LogActivityRequest{
		Action:       action,
		ResourceType: resourceType,
		ResourceId:   resourceID,
		Details:      details,
		UserName:     userName,
		UserEmail:    userEmail,
	}

	if uid, err := strconv.ParseInt(userIDStr, 10, 64); err == nil {
		req.UserId = uid
	}

	if _, err := authGRPCClient.LogActivity(ctx, req); err != nil {
		st := status.Convert(err)
		slog.WarnContext(ctx, "Failed to log activity via gRPC",
			slog.String("code", st.Code().String()),
			slog.String("message", st.Message()))
	}
}

// GetMonthlySalesGRPC запрашивает месячные продажи из orders-service
func GetMonthlySalesGRPC(ctx context.Context) ([]domain.MonthlySales, error) {
	if ordersGRPCClient == nil {
		return nil, errGRPCNotInitialized()
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	resp, err := ordersGRPCClient.GetMonthlySales(ctx, &ordersv1.GetMonthlySalesRequest{})
	if err != nil {
		st := status.Convert(err)
		if st.Code() == codes.Unavailable {
			slog.WarnContext(ctx, "orders-service is unavailable via gRPC")
			return nil, errGRPCNotInitialized()
		}
		slog.WarnContext(ctx, "Failed to fetch monthly sales via gRPC",
			slog.String("code", st.Code().String()),
			slog.String("message", st.Message()))
		return nil, err
	}

	sales := make([]domain.MonthlySales, len(resp.Entries))
	for i, e := range resp.Entries {
		sales[i] = domain.MonthlySales{
			Month: e.Month,
			Sales: e.Sales,
		}
	}

	return sales, nil
}

func errGRPCNotInitialized() error {
	return status.Error(codes.Unavailable, "gRPC client not initialized")
}
