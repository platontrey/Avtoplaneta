package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"golang.org/x/sync/errgroup"

	"avtoplaneta/pkg/httpserver"
	"avtoplaneta/pkg/logger"
	"avtoplaneta/pkg/redisclient"
	"avtoplaneta/pkg/tracing"
	"orders-service/internal/config"
	"orders-service/internal/events"
	"orders-service/internal/grpc"
	"orders-service/internal/handler"
	"orders-service/internal/outbox"
	"orders-service/internal/repository"
	"orders-service/internal/service"
)

func main() {
	// Оптимизация под количество ядер процессора
	runtime.GOMAXPROCS(runtime.NumCPU())

	gin.SetMode(gin.ReleaseMode)
	_ = godotenv.Load("../../.env")

	cfg := config.LoadConfig()

	// Инициализация структурированного логирования
	logger.Init(logger.Config{
		Level:       cfg.LogLevel,
		Format:      logger.Format(cfg.LogFormat),
		ServiceName: "orders-service",
	})

	// Инициализация OpenTelemetry Distributed Tracing
	tp, err := tracing.InitTracer("orders-service")
	if err != nil {
		slog.Warn("Failed to init tracer for orders-service", logger.Err(err))
	} else {
		defer func() {
			if err := tp.Shutdown(context.Background()); err != nil {
				slog.Warn("Error shutting down tracer provider", logger.Err(err))
			}
		}()
	}

	// Контекст для graceful shutdown
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Инициализация базы данных и миграций
	dbPool, err := repository.InitDB(cfg)
	if err != nil {
		slog.Error("Failed to initialize orders database", logger.Err(err))
		os.Exit(1)
	}
	defer dbPool.Close()

	// Инициализация клиента Redis
	redisClient, err := redisclient.New(cfg.RedisURL, cfg.RedisPassword)
	if err != nil {
		slog.Error("Failed to connect to Redis", logger.Err(err))
		os.Exit(1)
	}
	defer redisClient.Close()

	// gRPC клиент к parts-service
	partsClient, err := grpc.NewPartsGRPCClient(cfg.PartsServiceGRPCURL)
	if err != nil {
		slog.Error(fmt.Sprintf("Failed to connect to parts-service via gRPC at %s", cfg.PartsServiceGRPCURL), logger.Err(err))
		os.Exit(1)
	}
	defer partsClient.Close()

	// Сборка зависимостей (Dependency Injection)
	orderRepo := repository.NewOrderRepository(dbPool)
	partRepo := repository.NewPartRepositoryForOrders(partsClient)
	cacheService := repository.NewCacheService(redisClient)
	eventPublisher := events.NewEventPublisher(redisClient)
	ordersService := service.NewOrdersService(orderRepo, partRepo, cacheService, eventPublisher)
	h := handler.NewHandler(ordersService, eventPublisher)

	// Регистрация readiness проверок (Postgres и Redis)
	h.HealthChecker().AddPinger("postgres", dbPool)
	if redisClient != nil {
		h.HealthChecker().AddReadinessCheck("redis", func(checkCtx context.Context) error {
			return redisClient.Ping(checkCtx).Err()
		})
	}

	// Настройка HTTP роутера Gin
	r := gin.Default()
	r.Use(otelgin.Middleware("orders-service"))
	r.Use(handler.CORSMiddleware())
	handler.SetupRoutes(r, h)

	eventConsumer := events.NewRedisEventConsumer(redisClient, orderRepo, cacheService)
	outboxDispatcher := outbox.NewDispatcher(dbPool, orderRepo, partRepo, redisClient, cacheService)

	// Координированный запуск всех воркеров и серверов с graceful shutdown через errgroup
	g, gCtx := errgroup.WithContext(ctx)

	g.Go(func() error {
		if err := eventConsumer.Start(gCtx); err != nil && !errors.Is(err, context.Canceled) {
			return fmt.Errorf("redis event consumer failed: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		if err := outboxDispatcher.Start(gCtx); err != nil && !errors.Is(err, context.Canceled) {
			return fmt.Errorf("orders outbox dispatcher failed: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		if err := grpc.StartGRPCServer(gCtx, ordersService, eventPublisher, cfg.GRPCPort); err != nil && !errors.Is(err, context.Canceled) {
			return fmt.Errorf("orders-service gRPC server failed: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		return httpserver.Run(gCtx, cfg.Port, r)
	})

	if err := g.Wait(); err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("orders-service stopped with error", logger.Err(err))
		os.Exit(1)
	}
}
