package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"golang.org/x/sync/errgroup"

	"avtoplaneta/pkg/httpserver"
	"avtoplaneta/pkg/logger"
	"avtoplaneta/pkg/redisclient"
	"avtoplaneta/pkg/tracing"
	"parts-service/internal/catalog"
	"parts-service/internal/config"
	"parts-service/internal/events"
	"parts-service/internal/grpc"
	"parts-service/internal/handler"
	"parts-service/internal/outbox"
	"parts-service/internal/repository"
	"parts-service/internal/search"
	"parts-service/internal/service"
)

func main() {
	reindexFlag := flag.Bool("reindex", false, "Пересоздать схему и переиндексировать все видимые запчасти в Elasticsearch при старте")
	reindexOnlyFlag := flag.Bool("reindex-only", false, "Пересоздать схему, переиндексировать все видимые запчасти в Elasticsearch и завершить работу")
	flag.Parse()

	runtime.GOMAXPROCS(runtime.NumCPU())

	gin.SetMode(gin.ReleaseMode)
	_ = godotenv.Load("../../.env")

	cfg := config.LoadConfig()

	// Инициализация структурированного логирования
	logger.Init(logger.Config{
		Level:       cfg.LogLevel,
		Format:      logger.Format(cfg.LogFormat),
		ServiceName: "parts-service",
	})

	tp, err := tracing.InitTracer("parts-service")
	if err != nil {
		slog.Error("failed to initialize tracer", logger.Err(err))
		os.Exit(1)
	}
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			slog.Error("failed to shutdown tracer", logger.Err(err))
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	dbPool, err := repository.InitDB(cfg)
	if err != nil {
		slog.Error("Failed to initialize database", logger.Err(err))
		os.Exit(1)
	}
	defer dbPool.Close()

	redisClient, err := redisclient.New(cfg.RedisURL, cfg.RedisPassword)
	if err != nil {
		slog.Error("Failed to connect to Redis", logger.Err(err))
		os.Exit(1)
	}
	defer redisClient.Close()

	grpc.InitGRPCClients()
	defer grpc.CloseGRPCClients()

	// Инициализация Elasticsearch без пересоздания существующего индекса при старте
	// Клиент поддерживает фоновый реконнект, поэтому при недоступности ES на старте сервис запускается
	// с PostgreSQL fallback и автоматически включает ES после его поднятия.
	var esClient search.ElasticsearchClient
	var lazyES *search.Client
	if cfg.ElasticsearchURL != "" {
		lazyES = search.NewLazyClient(cfg.ElasticsearchURL)
		initESCtx, cancelES := context.WithTimeout(ctx, 5*time.Second)
		if err := lazyES.EnsureConnected(initESCtx); err != nil {
			slog.Warn("Elasticsearch is unavailable at startup, running with PostgreSQL fallback and background reconnect", logger.Err(err))
		}
		cancelES()
		esClient = lazyES
	}

	// Сборка зависимостей (Dependency Injection)
	repo := repository.NewPartRepository(dbPool)
	userDir := service.NewUserDirectory(grpc.GetAuthClient())
	svc := service.NewInventoryService(repo, esClient, cfg, userDir)
	svc.SetMonthlySalesProvider(grpc.GetMonthlySalesGRPC)

	if *reindexFlag || *reindexOnlyFlag {
		if err := runExplicitReindex(ctx, lazyES, svc); err != nil {
			slog.Error("Explicit Elasticsearch reindex failed", logger.Err(err))
			if *reindexOnlyFlag {
				os.Exit(1)
			}
		} else if *reindexOnlyFlag {
			slog.Info("Explicit Elasticsearch reindex completed, exiting cleanly")
			return
		}
	}

	partCatalog, err := catalog.LoadPartCatalog()
	if err != nil {
		slog.Error("Failed to load parts catalog", logger.Err(err))
		os.Exit(1)
	}
	vehicleCatalog, err := catalog.LoadVehicleCatalog()
	if err != nil {
		slog.Error("Failed to load vehicle catalog", logger.Err(err))
		os.Exit(1)
	}
	defectReports := service.NewDefectReportWorkflow(partCatalog, svc)
	h := handler.NewHandler(svc, partCatalog, vehicleCatalog, defectReports)

	// Регистрация readiness проверок (Postgres и Redis)
	h.HealthChecker().AddPinger("postgres", dbPool)
	if redisClient != nil {
		h.HealthChecker().AddReadinessCheck("redis", func(checkCtx context.Context) error {
			return redisClient.Ping(checkCtx).Err()
		})
	}

	// Запуск gRPC-сервера
	grpcPort := os.Getenv("GRPC_PORT")
	if grpcPort == "" {
		grpcPort = "9081"
	}

	// Настройка HTTP роутера
	r := gin.Default()
	r.Use(otelgin.Middleware("parts-service"))
	r.Use(handler.CORSMiddleware())
	handler.SetupRoutes(r, h)

	g, gCtx := errgroup.WithContext(ctx)

	// Фоновая очистка просроченных деталей раз в 15 минут (to_delete_at <= NOW())
	g.Go(func() error {
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-gCtx.Done():
				return nil
			case <-ticker.C:
				if err := svc.CleanupExpiredParts(gCtx, time.Now()); err != nil && !errors.Is(err, context.Canceled) {
					slog.WarnContext(gCtx, "Background expired parts cleanup failed", logger.Err(err))
				}
			}
		}
	})

	g.Go(func() error {
		if err := grpc.StartGRPCServer(gCtx, svc, defectReports, grpcPort); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("gRPC server failed", logger.Err(err))
			return err
		}
		return nil
	})

	if lazyES != nil {
		g.Go(func() error {
			lazyES.StartReconnectLoop(gCtx)
			return nil
		})
	}

	// Запуск потребителя событий Redis Streams
	eventConsumer := events.NewEventConsumer(redisClient, svc, esClient)
	g.Go(func() error {
		if err := eventConsumer.Start(gCtx); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("Redis event consumer error", logger.Err(err))
			return err
		}
		return nil
	})

	// Запуск Transactional Outbox диспетчера с LISTEN/NOTIFY для суб-миллисекундной синхронизации ES и кэша
	outboxDispatcher := outbox.NewDispatcher(dbPool, repo, esClient, redisClient)
	g.Go(func() error {
		if err := outboxDispatcher.Start(gCtx); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("Outbox dispatcher error", logger.Err(err))
			return err
		}
		return nil
	})

	// Запуск HTTP-сервера с поддержкой TLS и graceful shutdown
	g.Go(func() error {
		return httpserver.Run(gCtx, cfg.Port, r)
	})

	if err := g.Wait(); err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("parts-service stopped with error", logger.Err(err))
		os.Exit(1)
	}
}

func runExplicitReindex(ctx context.Context, lazyES *search.Client, svc service.InventoryService) error {
	if lazyES == nil || !lazyES.IsConnected() {
		return errors.New("elasticsearch client is not connected")
	}
	slog.Info("Running explicit Elasticsearch index recreation and full reindex")
	if err := lazyES.RecreatePartsIndex(ctx); err != nil {
		return err
	}
	return svc.ReindexAllParts(ctx)
}
