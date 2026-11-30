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

	authv1 "avtoplaneta/gen/auth/v1"
	"avtoplaneta/pkg/ginmw"
	"avtoplaneta/pkg/grpcclient"
	"avtoplaneta/pkg/httpserver"
	"avtoplaneta/pkg/logger"
	"avtoplaneta/pkg/redisclient"
	"avtoplaneta/pkg/tracing"
	"messaging-service/internal/config"
	messaginggrpc "messaging-service/internal/grpc"
	"messaging-service/internal/handler"
	"messaging-service/internal/repository"
	"messaging-service/internal/service"
)

func main() {
	// Установка количества OS-тредов для оптимизации под доступное количество ядер
	runtime.GOMAXPROCS(runtime.NumCPU())

	_ = godotenv.Load("../../.env")
	cfg := config.LoadConfig()

	logFmt := logger.FormatJSON
	if cfg.NodeEnv != "production" {
		logFmt = logger.FormatText
	}
	logger.Init(logger.Config{
		Level:       cfg.LogLevel,
		Format:      logFmt,
		ServiceName: "messaging-service",
	})

	// Инициализация OpenTelemetry Distributed Tracing
	tp, err := tracing.InitTracer("messaging-service")
	if err != nil {
		slog.Warn("Failed to init tracer for messaging-service", logger.Err(err))
	} else {
		defer func() {
			if err := tp.Shutdown(context.Background()); err != nil {
				slog.Error("Error shutting down tracer provider", logger.Err(err))
			}
		}()
	}

	// Контекст для graceful shutdown всего сервиса
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// Инициализация PostgreSQL и миграций
	dbPool, err := repository.InitDB(ctx, cfg)
	if err != nil {
		slog.Error("Failed to initialize database", logger.Err(err))
		os.Exit(1)
	}
	defer dbPool.Close()

	// Инициализация Redis
	redisClient, err := redisclient.New(cfg.RedisURL, cfg.RedisPassword)
	if err != nil {
		slog.Error("Failed to connect to Redis", logger.Err(err))
		os.Exit(1)
	}
	defer redisClient.Close()

	// gRPC клиент для auth-service (опционально с HTTP fallback)
	var authClient authv1.AuthServiceClient
	authConn, err := grpcclient.NewClient(cfg.AuthGRPCAddr)
	if err != nil {
		slog.Warn("Failed to create gRPC connection to auth-service", logger.Err(err), slog.String("addr", cfg.AuthGRPCAddr))
	} else {
		defer authConn.Close()
		authClient = authv1.NewAuthServiceClient(authConn)
		slog.Info("Connected to auth-service via gRPC", slog.String("addr", cfg.AuthGRPCAddr))
	}

	// Сборка зависимостей (Dependency Injection)
	repo := repository.NewMessagingRepository(dbPool)
	svc := service.NewMessagingService(repo, redisClient, cfg.DromSessionFile)
	hub := handler.NewHub()
	h := handler.NewHandler(svc, hub, authClient, cfg)

	h.HealthChecker().AddPinger("postgres", dbPool)
	h.HealthChecker().AddReadinessCheck("redis", func(checkCtx context.Context) error {
		return redisClient.Ping(checkCtx).Err()
	})

	r := gin.Default()
	r.Use(otelgin.Middleware("messaging-service"))
	r.Use(ginmw.CORS())

	// Static file serving for uploads
	r.Static("/uploads", "./uploads")
	r.Static("/api/messaging/uploads", "./uploads")
	r.Static("/api/v1/messaging/uploads", "./uploads")

	handler.SetupRoutes(r, h)

	g, gCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		return hub.Run(gCtx)
	})
	g.Go(func() error {
		if err := messaginggrpc.StartGRPCServer(gCtx, svc, cfg.GRPCPort); err != nil && !errors.Is(err, context.Canceled) {
			return fmt.Errorf("gRPC server failed: %w", err)
		}
		return nil
	})
	g.Go(func() error {
		if err := httpserver.Run(gCtx, cfg.Port, r); err != nil && !errors.Is(err, context.Canceled) {
			return fmt.Errorf("HTTP server failed: %w", err)
		}
		return nil
	})

	if err := g.Wait(); err != nil {
		slog.Error("Messaging service exited with error", logger.Err(err))
		os.Exit(1)
	}
}
