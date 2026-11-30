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
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"golang.org/x/sync/errgroup"

	partsv1 "avtoplaneta/gen/parts/v1"
	"avtoplaneta/pkg/grpcclient"
	"avtoplaneta/pkg/httpserver"
	"avtoplaneta/pkg/logger"
	"avtoplaneta/pkg/redisclient"
	"avtoplaneta/pkg/tracing"

	"auth-service/internal/config"
	grpcserver "auth-service/internal/grpc"
	"auth-service/internal/handler"
	"auth-service/internal/outbox"
	"auth-service/internal/repository"
	"auth-service/internal/security"
	"auth-service/internal/service"
)

func main() {
	runtime.GOMAXPROCS(runtime.NumCPU())

	logFmt := logger.FormatJSON
	if os.Getenv("NODE_ENV") != "production" {
		logFmt = logger.FormatText
	}
	logger.Init(logger.Config{
		Level:       os.Getenv("LOG_LEVEL"),
		Format:      logFmt,
		ServiceName: "auth-service",
	})

	// Инициализация трассировки OpenTelemetry
	tp, err := tracing.InitTracer("auth-service")
	if err != nil {
		slog.Error("Failed to initialize OpenTelemetry tracer", logger.Err(err))
		os.Exit(1)
	}
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			slog.Error("Failed to shutdown tracer", logger.Err(err))
		}
	}()

	gin.SetMode(gin.ReleaseMode)

	// Контекст для graceful shutdown всего сервиса
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// Загрузка конфигурации
	cfg := config.LoadConfig()

	// Подключение к базе данных PostgreSQL
	dbPool, err := repository.InitDB(ctx, cfg)
	if err != nil {
		slog.Error("Failed to initialize database", logger.Err(err))
		os.Exit(1)
	}
	defer dbPool.Close()

	// Инициализация репозиториев
	userRepo := repository.NewUserRepository(dbPool)
	activityRepo := repository.NewActivityLogRepository(dbPool)

	// Создание дефолтного администратора при первом запуске
	repository.CreateDefaultUser(ctx, userRepo)

	// Сессии и безопасность
	sessionStore, err := security.NewCookieSessionStore(cfg.SessionSecret)
	if err != nil {
		slog.Error("Failed to initialize cookie session store", logger.Err(err))
		os.Exit(1)
	}

	csrfManager := security.NewCSRFManager()
	security.InitGoogleOAuth("")
	rateLimiter := security.NewMemoryRateLimiter()

	// Подключение к Redis для публикации событий пользователей
	var redisClient *redis.Client
	if cfg.RedisURL != "" {
		rdb, err := redisclient.New(cfg.RedisURL, "")
		if err != nil {
			slog.Warn("Failed to connect to Redis for user events", logger.Err(err))
		} else {
			redisClient = rdb
			defer rdb.Close()
		}
	}

	// Сервисный слой
	authService := service.NewAuthService(
		userRepo,
		activityRepo,
		sessionStore,
		rateLimiter,
		csrfManager,
	)

	// HTTP Handler с явным DI
	h := handler.NewHandler(authService, sessionStore, csrfManager, userRepo, cfg)

	// Регистрация readiness проверок (Postgres и Redis)
	h.HealthChecker().AddPinger("postgres", dbPool)
	if redisClient != nil {
		h.HealthChecker().AddReadinessCheck("redis", func(checkCtx context.Context) error {
			return redisClient.Ping(checkCtx).Err()
		})
	}

	// Подключение к parts-service по gRPC
	if cfg.PartsGRPCAddr != "" {
		partsConn, err := grpcclient.NewClient(cfg.PartsGRPCAddr)
		if err != nil {
			slog.Warn("Failed to create gRPC connection to parts-service", logger.Err(err))
		} else {
			h.SetPartsClient(partsv1.NewPartsServiceClient(partsConn))
			slog.Info("Connected to parts-service via gRPC", slog.String("addr", cfg.PartsGRPCAddr))
			defer partsConn.Close()
		}
	}

	grpcPort := os.Getenv("GRPC_PORT")
	if grpcPort == "" {
		grpcPort = "9083"
	}

	// Настройка HTTP сервера
	r := gin.Default()
	r.Use(otelgin.Middleware("auth-service"))
	if err := r.SetTrustedProxies(cfg.TrustedProxyList()); err != nil {
		slog.Error("Failed to configure trusted proxies", logger.Err(err))
		os.Exit(1)
	}
	r.Use(h.CSRFMiddleware)

	handler.SetupRoutes(r, h)

	outboxDispatcher := outbox.NewDispatcher(dbPool, userRepo, redisClient)

	// Координированный запуск Outbox, gRPC и HTTP сервера через errgroup
	g, gCtx := errgroup.WithContext(ctx)

	g.Go(func() error {
		return csrfManager.StartCleanup(gCtx)
	})

	g.Go(func() error {
		if err := outboxDispatcher.Start(gCtx); err != nil && !errors.Is(err, context.Canceled) {
			return fmt.Errorf("auth outbox dispatcher failed: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		if err := grpcserver.StartGRPCServer(gCtx, authService, sessionStore, cfg, grpcPort); err != nil && !errors.Is(err, context.Canceled) {
			return fmt.Errorf("failed to run gRPC server: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		return httpserver.Run(gCtx, cfg.Port, r)
	})

	if err := g.Wait(); err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("auth-service stopped with error", logger.Err(err))
		os.Exit(1)
	}
}
