package redisstream

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/errgroup"
)

// Handler функция обработки одного входящего сообщения Redis Streams
type Handler func(ctx context.Context, msg redis.XMessage) error

// ConsumerConfig конфигурация Consumer Group воркера
type ConsumerConfig struct {
	Stream              string          // Имя стрима (например, "events:orders")
	Group               string          // Имя Consumer Group (например, "parts-service-group")
	Consumer            string          // Имя консьюмера (по умолчанию: hostname-pid)
	BatchSize           int64           // Размер выборки (по умолчанию: 10)
	BlockDuration       time.Duration   // Длительность блокировки XReadGroup (по умолчанию: 5s)
	RecoveryPeriod      time.Duration   // Периодичность проверки зависших сообщений PEL (по умолчанию: 30s)
	MaxDeliveryAttempts int64           // Число попыток доставки до сброса в DLQ (по умолчанию: 5)
	EnableDLQ           bool            // Отправлять ли сообщения в Dead Letter Queue (<stream>:dead)
	ReadyChan           <-chan struct{} // Опциональный канал готовности: консьюмер не начинает чтение до получения сигнала
	Logger              *slog.Logger    // Опциональный логгер с контекстом сервиса
}

// ConsumerGroupWorker реализует надежную At-Least-Once обработку сообщений из Redis Streams
type ConsumerGroupWorker struct {
	client  *redis.Client
	handler Handler
	cfg     ConsumerConfig
	log     *slog.Logger
}

// NewConsumerGroupWorker создает настроенный воркер
func NewConsumerGroupWorker(client *redis.Client, handler Handler, cfg ConsumerConfig) *ConsumerGroupWorker {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 10
	}
	if cfg.BlockDuration <= 0 {
		cfg.BlockDuration = 5 * time.Second
	}
	if cfg.RecoveryPeriod <= 0 {
		cfg.RecoveryPeriod = 30 * time.Second
	}
	if cfg.MaxDeliveryAttempts <= 0 {
		cfg.MaxDeliveryAttempts = 5
	}
	if cfg.Consumer == "" {
		hostname, _ := os.Hostname()
		if hostname == "" {
			hostname = "worker"
		}
		cfg.Consumer = fmt.Sprintf("%s-%d", hostname, os.Getpid())
	}

	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default().With(
			slog.String("component", "redis-consumer"),
			slog.String("stream", cfg.Stream),
			slog.String("group", cfg.Group),
		)
	}

	return &ConsumerGroupWorker{
		client:  client,
		handler: handler,
		cfg:     cfg,
		log:     logger,
	}
}

// Start запускает цикл прослушивания сообщений и фоновое восстановление PEL
func (w *ConsumerGroupWorker) Start(ctx context.Context) error {
	if w.client == nil {
		w.log.WarnContext(ctx, "Redis client is nil, skipping consumer worker")
		return nil
	}

	// 1. Создаем Consumer Group с начала стрима ("0"), чтобы не терять сообщения, отправленные до инициализации группы
	err := w.client.XGroupCreateMkStream(ctx, w.cfg.Stream, w.cfg.Group, "0").Err()
	if err != nil && !strings.Contains(err.Error(), "BUSYGROUP") {
		w.log.ErrorContext(ctx, "Failed to create consumer group", slog.Any("error", err))
		return fmt.Errorf("redis stream create group: %w", err)
	}

	w.log.InfoContext(ctx, "Starting Redis Streams consumer", slog.String("worker", w.cfg.Consumer))

	// Если задан ReadyChan, блокируем вычитку до получения сигнала готовности сервиса
	if w.cfg.ReadyChan != nil {
		w.log.InfoContext(ctx, "Waiting for service readiness before starting Redis consumer...")
		select {
		case <-ctx.Done():
			return nil
		case <-w.cfg.ReadyChan:
			w.log.InfoContext(ctx, "Service reported readiness, starting consumer stream processing")
		}
	}

	// 2. Первоначальное восстановление зависших сообщений перед запуском основного цикла
	w.recoverPendingMessages(ctx)

	g, gCtx := errgroup.WithContext(ctx)

	// 3. Фоновый цикл восстановления зависших сообщений (PEL) всех подов через XAUTOCLAIM
	g.Go(func() error {
		w.startRecoveryLoop(gCtx)
		return nil
	})

	// 4. Основной цикл вычитки новых сообщений (">")
	g.Go(func() error {
		for {
			select {
			case <-gCtx.Done():
				w.log.InfoContext(gCtx, "Stopping Redis Streams consumer")
				return nil

			default:
				streams, err := w.client.XReadGroup(gCtx, &redis.XReadGroupArgs{
					Group:    w.cfg.Group,
					Consumer: w.cfg.Consumer,
					Streams:  []string{w.cfg.Stream, ">"},
					Count:    w.cfg.BatchSize,
					Block:    w.cfg.BlockDuration,
				}).Result()

				if err != nil && !errors.Is(err, redis.Nil) {
					if gCtx.Err() != nil {
						return nil
					}
					w.log.ErrorContext(gCtx, "Failed to read from Redis Streams", slog.Any("error", err))
					timer := time.NewTimer(time.Second)
					select {
					case <-gCtx.Done():
						timer.Stop()
						return nil
					case <-timer.C:
					}
					continue
				}

				for _, stream := range streams {
					w.processStreamMessages(gCtx, stream.Messages)
				}
			}
		}
	})

	return g.Wait()
}

func (w *ConsumerGroupWorker) processStreamMessages(ctx context.Context, messages []redis.XMessage) {
	for _, msg := range messages {
		if ctx.Err() != nil {
			return
		}
		w.processSingleStreamMessage(ctx, msg)
	}
}

func (w *ConsumerGroupWorker) processSingleStreamMessage(ctx context.Context, msg redis.XMessage) {
	if err := w.handler(ctx, msg); err != nil {
		w.log.ErrorContext(ctx, "Failed to process stream message, leaving in PEL",
			slog.Any("error", err),
			slog.String("message_id", msg.ID),
		)
		return
	}

	if err := w.client.XAck(ctx, w.cfg.Stream, w.cfg.Group, msg.ID).Err(); err != nil {
		w.log.ErrorContext(ctx, "Failed to ACK stream message",
			slog.Any("error", err),
			slog.String("message_id", msg.ID),
		)
	}
}

// startRecoveryLoop периодически запускает перехват и обработку зависших сообщений
func (w *ConsumerGroupWorker) startRecoveryLoop(ctx context.Context) {
	ticker := time.NewTicker(w.cfg.RecoveryPeriod)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.recoverPendingMessages(ctx)
		}
	}
}

// recoverPendingMessages перехватывает зависшие сообщения любого консьюмера в группе через XAUTOCLAIM
func (w *ConsumerGroupWorker) recoverPendingMessages(ctx context.Context) {
	minIdle := w.cfg.RecoveryPeriod
	if minIdle < 5*time.Second {
		minIdle = 5 * time.Second
	}

	start := "0-0"
	for {
		if ctx.Err() != nil {
			return
		}

		messages, nextStart, err := w.client.XAutoClaim(ctx, &redis.XAutoClaimArgs{
			Stream:   w.cfg.Stream,
			Group:    w.cfg.Group,
			Consumer: w.cfg.Consumer,
			MinIdle:  minIdle,
			Start:    start,
			Count:    w.cfg.BatchSize,
		}).Result()
		if err != nil {
			if !errors.Is(err, redis.Nil) && ctx.Err() == nil {
				w.log.ErrorContext(ctx, "Failed to auto-claim pending messages from Redis PEL", slog.Any("error", err))
			}
			return
		}

		for _, msg := range messages {
			if ctx.Err() != nil {
				return
			}
			w.recoverSingleMessage(ctx, msg)
		}

		if nextStart == "" || nextStart == "0-0" || len(messages) == 0 {
			return
		}
		start = nextStart
	}
}

func (w *ConsumerGroupWorker) recoverSingleMessage(ctx context.Context, msg redis.XMessage) {
	w.log.InfoContext(ctx, "Recovering pending message from PEL", slog.String("message_id", msg.ID))

	deliveryCount := w.getDeliveryCount(ctx, msg.ID)
	if deliveryCount > w.cfg.MaxDeliveryAttempts {
		w.log.WarnContext(ctx, "Message exceeded max delivery attempts",
			slog.String("message_id", msg.ID),
			slog.Int64("delivery_count", deliveryCount),
			slog.Int64("max_attempts", w.cfg.MaxDeliveryAttempts),
		)

		if w.cfg.EnableDLQ {
			if err := w.sendToDLQ(ctx, msg, fmt.Errorf("exceeded max delivery attempts (%d)", deliveryCount)); err != nil {
				// Не подтверждаем сообщение в основном стриме, пока оно надёжно не записано в DLQ
				return
			}
		}

		if err := w.client.XAck(ctx, w.cfg.Stream, w.cfg.Group, msg.ID).Err(); err != nil {
			w.log.ErrorContext(ctx, "Failed to ACK DLQ message",
				slog.Any("error", err),
				slog.String("message_id", msg.ID),
			)
		}
		return
	}

	if err := w.handler(ctx, msg); err != nil {
		w.log.ErrorContext(ctx, "Failed to process recovered message",
			slog.Any("error", err),
			slog.String("message_id", msg.ID),
		)
		return
	}

	if err := w.client.XAck(ctx, w.cfg.Stream, w.cfg.Group, msg.ID).Err(); err != nil {
		w.log.ErrorContext(ctx, "Failed to acknowledge recovered message",
			slog.Any("error", err),
			slog.String("message_id", msg.ID),
		)
	}
}

// getDeliveryCount возвращает число попыток доставки через XPendingExt
func (w *ConsumerGroupWorker) getDeliveryCount(ctx context.Context, messageID string) int64 {
	pending, err := w.client.XPendingExt(ctx, &redis.XPendingExtArgs{
		Stream: w.cfg.Stream,
		Group:  w.cfg.Group,
		Start:  messageID,
		End:    messageID,
		Count:  1,
	}).Result()

	if err != nil || len(pending) == 0 {
		return 1
	}

	return pending[0].RetryCount
}

// sendToDLQ отправляет зависшее сообщение в Dead Letter Queue (<stream>:dead)
func (w *ConsumerGroupWorker) sendToDLQ(ctx context.Context, msg redis.XMessage, procErr error) error {
	dlqValues := make(map[string]interface{}, len(msg.Values)+3)
	for k, v := range msg.Values {
		dlqValues[k] = v
	}
	dlqValues["dlq_error"] = procErr.Error()
	dlqValues["dlq_time"] = time.Now().Format(time.RFC3339)
	dlqValues["original_id"] = msg.ID

	dlqStream := w.cfg.Stream + ":dead"
	err := w.client.XAdd(ctx, &redis.XAddArgs{
		Stream: dlqStream,
		Values: dlqValues,
	}).Err()

	if err != nil {
		w.log.ErrorContext(ctx, "Failed to publish message to DLQ",
			slog.Any("error", err),
			slog.String("original_id", msg.ID),
			slog.String("dlq_stream", dlqStream),
		)
		return err
	}

	w.log.InfoContext(ctx, "Message successfully routed to DLQ",
		slog.String("original_id", msg.ID),
		slog.String("dlq_stream", dlqStream),
	)
	return nil
}
