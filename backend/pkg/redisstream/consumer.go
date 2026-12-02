package redisstream

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"avtoplaneta/pkg/metrics"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/errgroup"
)

const (
	defaultBatchSize           int64 = 10
	defaultBlockDuration             = 5 * time.Second
	defaultRecoveryPeriod            = 30 * time.Second
	defaultMaxDeliveryAttempts int64 = 5
	defaultMaxRetryBackoff           = 5 * time.Minute
	defaultDLQMaxLen           int64 = 10000

	maxCachedErrors = 10000
	cachedErrorTTL  = time.Hour
	maxDLQErrorLen  = 2048

	// DLQReasonMaxAttempts указывает, что сообщение исчерпало лимит попыток доставки.
	DLQReasonMaxAttempts = "max_attempts"
	// DLQReasonPermanent указывает, что сообщение отклонено как poison pill (ErrPermanent).
	DLQReasonPermanent = "permanent"
)

// ErrPermanent маркер фатальной ошибки обработки (poison pill), при которой ретраи бессмысленны
// и сообщение должно быть немедленно перенаправлено в Dead Letter Queue (DLQ).
var ErrPermanent = errors.New("permanent stream processing error")

// Permanent оборачивает ошибку как фатальную (не подлежащую повторным попыткам).
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrPermanent) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrPermanent, err)
}

// IsPermanent возвращает true, если ошибка или её цепочка помечена как ErrPermanent.
func IsPermanent(err error) bool {
	return errors.Is(err, ErrPermanent)
}

// Handler функция обработки одного входящего сообщения Redis Streams.
type Handler func(ctx context.Context, msg redis.XMessage) error

// MetricsRecorder интерфейс записи метрик обработки сообщений и DLQ.
type MetricsRecorder interface {
	RecordMessageProcessed(stream, group string, durationSec float64)
	RecordMessageFailed(stream, group, kind string, durationSec float64)
	RecordDLQMessage(stream, group, reason string)
}

type streamClient interface {
	XGroupCreateMkStream(ctx context.Context, stream, group, start string) *redis.StatusCmd
	XReadGroup(ctx context.Context, a *redis.XReadGroupArgs) *redis.XStreamSliceCmd
	XAck(ctx context.Context, stream, group string, ids ...string) *redis.IntCmd
	XPendingExt(ctx context.Context, a *redis.XPendingExtArgs) *redis.XPendingExtCmd
	XClaim(ctx context.Context, a *redis.XClaimArgs) *redis.XMessageSliceCmd
	XAdd(ctx context.Context, a *redis.XAddArgs) *redis.StringCmd
	XRangeN(ctx context.Context, stream, start, stop string, count int64) *redis.XMessageSliceCmd
	XDel(ctx context.Context, stream string, ids ...string) *redis.IntCmd
	XLen(ctx context.Context, stream string) *redis.IntCmd
}

// ConsumerConfig конфигурация Consumer Group воркера.
type ConsumerConfig struct {
	Stream              string          // Имя стрима (например, "events:orders")
	Group               string          // Имя Consumer Group (например, "parts-service-group")
	Consumer            string          // Имя консьюмера (по умолчанию: hostname-pid)
	BatchSize           int64           // Размер выборки (по умолчанию: 10)
	BlockDuration       time.Duration   // Длительность блокировки XReadGroup (по умолчанию: 5s)
	RecoveryPeriod      time.Duration   // Базовый интервал проверки PEL и начальный backoff (по умолчанию: 30s)
	MaxRetryBackoff     time.Duration   // Потолок экспоненциального backoff между повторами (по умолчанию: 5m)
	MaxDeliveryAttempts int64           // Число попыток доставки до сброса в DLQ (по умолчанию: 5)
	EnableDLQ           bool            // Отправлять ли сообщения в Dead Letter Queue
	DLQStream           string          // Явное имя DLQ-стрима (по умолчанию: <stream>:<group>:dead)
	DLQMaxLen           int64           // Примерное ограничение длины DLQ MAXLEN ~ N (по умолчанию: 10000; <0 отключает обрезку)
	ReadyChan           <-chan struct{} // Опциональный канал готовности: консьюмер не начинает чтение до получения сигнала
	Logger              *slog.Logger    // Опциональный логгер с контекстом сервиса
	Metrics             MetricsRecorder // Опциональный сборщик метрик (по умолчанию: pkg/metrics)
}

// DLQMessage представление сообщения из Dead Letter Queue.
type DLQMessage struct {
	ID         string                 `json:"id"`
	OriginalID string                 `json:"original_id"`
	Stream     string                 `json:"stream"`
	Group      string                 `json:"group"`
	Consumer   string                 `json:"consumer"`
	Error      string                 `json:"error"`
	Reason     string                 `json:"reason"`
	Attempts   int64                  `json:"attempts"`
	FailedAt   string                 `json:"failed_at"`
	Payload    map[string]interface{} `json:"payload"`
}

// ReplayOptions параметры перепроигрывания сообщений из DLQ.
type ReplayOptions struct {
	StartID       string // Начальный ID в DLQ-стриме (по умолчанию "-")
	EndID         string // Конечный ID в DLQ-стриме (по умолчанию "+")
	BatchSize     int64  // Размер батча чтения (по умолчанию 50)
	MaxMessages   int64  // Максимум сообщений за один прогон (0 = без ограничения)
	KeepOnSuccess bool   // Если true, не удалять успешно перепроигранное сообщение из DLQ
	DryRun        bool   // Если true, только подсчитывает подходящие сообщения без вызова handler и XDEL
}

// ReplayFailure описание ошибки перепроигрывания конкретного сообщения из DLQ.
type ReplayFailure struct {
	DLQID      string `json:"dlq_id"`
	OriginalID string `json:"original_id"`
	Error      string `json:"error"`
}

// ReplayResult итоговая статистика перепроигрывания DLQ.
type ReplayResult struct {
	Scanned   int64           `json:"scanned"`
	Matched   int64           `json:"matched"`
	Succeeded int64           `json:"succeeded"`
	Failed    int64           `json:"failed"`
	Skipped   int64           `json:"skipped"`
	Failures  []ReplayFailure `json:"failures,omitempty"`
}

type cachedError struct {
	err       string
	updatedAt time.Time
}

// ConsumerGroupWorker реализует надежную At-Least-Once обработку сообщений из Redis Streams
// с изоляцией DLQ по группам, экспоненциальным backoff, немедленным отсевом poison pills и replay.
type ConsumerGroupWorker struct {
	client  streamClient
	handler Handler
	cfg     ConsumerConfig
	log     *slog.Logger
	metrics MetricsRecorder

	errMu      sync.Mutex
	lastErrors map[string]cachedError
}

// NewConsumerGroupWorker создает настроенный воркер.
func NewConsumerGroupWorker(client *redis.Client, handler Handler, cfg ConsumerConfig) *ConsumerGroupWorker {
	var sc streamClient
	if client != nil {
		sc = client
	}
	return newConsumerGroupWorkerWithClient(sc, handler, cfg)
}

func newConsumerGroupWorkerWithClient(client streamClient, handler Handler, cfg ConsumerConfig) *ConsumerGroupWorker {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = defaultBatchSize
	}
	if cfg.BlockDuration <= 0 {
		cfg.BlockDuration = defaultBlockDuration
	}
	if cfg.RecoveryPeriod <= 0 {
		cfg.RecoveryPeriod = defaultRecoveryPeriod
	}
	if cfg.MaxRetryBackoff == 0 {
		if cfg.RecoveryPeriod > defaultMaxRetryBackoff {
			cfg.MaxRetryBackoff = cfg.RecoveryPeriod
		} else {
			cfg.MaxRetryBackoff = defaultMaxRetryBackoff
		}
	} else if cfg.MaxRetryBackoff < 0 {
		cfg.MaxRetryBackoff = cfg.RecoveryPeriod
	}
	if cfg.MaxDeliveryAttempts <= 0 {
		cfg.MaxDeliveryAttempts = defaultMaxDeliveryAttempts
	}
	if cfg.DLQMaxLen == 0 {
		cfg.DLQMaxLen = defaultDLQMaxLen
	}
	if cfg.Consumer == "" {
		hostname, _ := os.Hostname()
		if hostname == "" {
			hostname = "worker"
		}
		cfg.Consumer = fmt.Sprintf("%s-%d", hostname, os.Getpid())
	}
	if cfg.DLQStream == "" {
		if cfg.Group != "" {
			cfg.DLQStream = fmt.Sprintf("%s:%s:dead", cfg.Stream, cfg.Group)
		} else {
			cfg.DLQStream = cfg.Stream + ":dead"
		}
	}

	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default().With(
			slog.String("component", "redis-consumer"),
			slog.String("stream", cfg.Stream),
			slog.String("group", cfg.Group),
		)
	}

	recorder := cfg.Metrics
	if recorder == nil {
		recorder = metrics.NewStreamMetrics()
	}

	return &ConsumerGroupWorker{
		client:     client,
		handler:    handler,
		cfg:        cfg,
		log:        logger,
		metrics:    recorder,
		lastErrors: make(map[string]cachedError),
	}
}

// DLQStreamName возвращает имя DLQ-стрима для данной группы консьюмеров.
func (w *ConsumerGroupWorker) DLQStreamName() string {
	return w.cfg.DLQStream
}

// Start запускает цикл прослушивания сообщений и фоновое восстановление PEL.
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

	w.log.InfoContext(ctx, "Starting Redis Streams consumer",
		slog.String("worker", w.cfg.Consumer),
		slog.String("dlq_stream", w.cfg.DLQStream),
	)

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

	// 3. Фоновый цикл восстановления зависших сообщений (PEL) всех подов с учетом backoff
	g.Go(func() error {
		w.startRecoveryLoop(gCtx)
		return nil
	})

	// 4. Основной цикл вычитки новых сообщений (">")
	g.Go(func() error {
		return w.runReadLoop(gCtx)
	})

	return g.Wait()
}

func (w *ConsumerGroupWorker) runReadLoop(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			w.log.InfoContext(ctx, "Stopping Redis Streams consumer")
			return nil
		}

		streams, err := w.client.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group:    w.cfg.Group,
			Consumer: w.cfg.Consumer,
			Streams:  []string{w.cfg.Stream, ">"},
			Count:    w.cfg.BatchSize,
			Block:    w.cfg.BlockDuration,
		}).Result()

		if err != nil && !errors.Is(err, redis.Nil) {
			if ctx.Err() != nil {
				return nil
			}
			w.log.ErrorContext(ctx, "Failed to read from Redis Streams", slog.Any("error", err))
			if !waitOrCancel(ctx, time.Second) {
				return nil
			}
			continue
		}

		for _, stream := range streams {
			w.processStreamMessages(ctx, stream.Messages)
		}
	}
}

func waitOrCancel(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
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
	start := time.Now()
	err := w.handler(ctx, msg)
	elapsed := time.Since(start).Seconds()

	if err == nil {
		w.clearLastError(msg.ID)
		w.metrics.RecordMessageProcessed(w.cfg.Stream, w.cfg.Group, elapsed)
		w.ackMessage(ctx, msg.ID, "Failed to ACK stream message")
		return
	}

	permanent := IsPermanent(err)
	if permanent {
		w.metrics.RecordMessageFailed(w.cfg.Stream, w.cfg.Group, DLQReasonPermanent, elapsed)
	} else {
		w.metrics.RecordMessageFailed(w.cfg.Stream, w.cfg.Group, "transient", elapsed)
	}

	if permanent || w.cfg.MaxDeliveryAttempts <= 1 {
		reason := DLQReasonMaxAttempts
		if permanent {
			reason = DLQReasonPermanent
		}
		w.handleDLQAndAck(ctx, msg, err, 1, reason)
		return
	}

	w.recordLastError(msg.ID, err)
	w.log.ErrorContext(ctx, "Failed to process stream message, leaving in PEL",
		slog.Any("error", err),
		slog.String("message_id", msg.ID),
		slog.Int64("attempt", 1),
	)
}

// startRecoveryLoop периодически запускает перехват и обработку зависших сообщений.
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

// recoverPendingMessages проверяет PEL через XPendingExt (не сжигая счетчик попыток),
// применяет экспоненциальный backoff и забирает только готовые к повтору сообщения через XClaim.
func (w *ConsumerGroupWorker) recoverPendingMessages(ctx context.Context) {
	minIdle := w.cfg.RecoveryPeriod
	if minIdle <= 0 {
		minIdle = 5 * time.Second
	}

	start := "-"
	for ctx.Err() == nil {
		pending, err := w.client.XPendingExt(ctx, &redis.XPendingExtArgs{
			Stream: w.cfg.Stream,
			Group:  w.cfg.Group,
			Idle:   minIdle,
			Start:  start,
			End:    "+",
			Count:  w.cfg.BatchSize,
		}).Result()
		if err != nil {
			if !errors.Is(err, redis.Nil) && ctx.Err() == nil {
				w.log.ErrorContext(ctx, "Failed to inspect pending messages from Redis PEL", slog.Any("error", err))
			}
			return
		}
		if len(pending) == 0 {
			return
		}

		if !w.claimAndRecoverBatch(ctx, minIdle, pending) {
			return
		}
		if int64(len(pending)) < w.cfg.BatchSize {
			return
		}

		nextStart := incrementStreamID(pending[len(pending)-1].ID)
		if nextStart == "" || nextStart == start {
			return
		}
		start = nextStart
	}
}

func (w *ConsumerGroupWorker) claimAndRecoverBatch(ctx context.Context, minIdle time.Duration, pending []redis.XPendingExt) bool {
	eligibleIDs, preClaimCounts := w.filterEligiblePending(minIdle, pending)
	if len(eligibleIDs) == 0 {
		return true
	}

	claimed, err := w.client.XClaim(ctx, &redis.XClaimArgs{
		Stream:   w.cfg.Stream,
		Group:    w.cfg.Group,
		Consumer: w.cfg.Consumer,
		MinIdle:  minIdle,
		Messages: eligibleIDs,
	}).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) && ctx.Err() == nil {
			w.log.ErrorContext(ctx, "Failed to claim pending messages from Redis PEL", slog.Any("error", err))
		}
		return false
	}

	for _, msg := range claimed {
		if ctx.Err() != nil {
			return false
		}
		if msg.ID == "" {
			continue
		}
		w.recoverSingleMessage(ctx, msg, preClaimCounts[msg.ID])
	}
	return true
}

func (w *ConsumerGroupWorker) filterEligiblePending(minIdle time.Duration, pending []redis.XPendingExt) ([]string, map[string]int64) {
	eligibleIDs := make([]string, 0, len(pending))
	preClaimCounts := make(map[string]int64, len(pending))

	for _, entry := range pending {
		if entry.RetryCount <= w.cfg.MaxDeliveryAttempts && entry.Idle < w.retryBackoff(minIdle, entry.RetryCount) {
			continue
		}
		eligibleIDs = append(eligibleIDs, entry.ID)
		preClaimCounts[entry.ID] = entry.RetryCount
	}
	return eligibleIDs, preClaimCounts
}

func (w *ConsumerGroupWorker) retryBackoff(base time.Duration, priorAttempts int64) time.Duration {
	if priorAttempts <= 1 {
		return base
	}
	shift := priorAttempts - 1
	if shift > 10 {
		shift = 10
	}
	backoff := base
	for i := int64(0); i < shift; i++ {
		if backoff >= w.cfg.MaxRetryBackoff {
			return w.cfg.MaxRetryBackoff
		}
		backoff *= 2
	}
	if backoff > w.cfg.MaxRetryBackoff {
		return w.cfg.MaxRetryBackoff
	}
	return backoff
}

func (w *ConsumerGroupWorker) recoverSingleMessage(ctx context.Context, msg redis.XMessage, preClaimCount int64) {
	// Если до этого XClaim счетчик уже превышал лимит (например, при crash-loop подов без возврата ошибки),
	// не вызываем handler повторно, а сразу переносим в DLQ с сохраненной последней ошибкой.
	if preClaimCount > w.cfg.MaxDeliveryAttempts {
		lastErr, ok := w.getLastError(msg.ID)
		var dlqErr error
		if ok {
			dlqErr = fmt.Errorf("exceeded max delivery attempts (%d): %s", preClaimCount, lastErr)
		} else {
			dlqErr = fmt.Errorf("exceeded max delivery attempts (%d; last handler error unavailable on this instance)", preClaimCount)
		}
		w.log.WarnContext(ctx, "Pending message already exceeded max delivery attempts",
			slog.String("message_id", msg.ID),
			slog.Int64("delivery_count", preClaimCount),
			slog.Int64("max_attempts", w.cfg.MaxDeliveryAttempts),
		)
		w.handleDLQAndAck(ctx, msg, dlqErr, preClaimCount, DLQReasonMaxAttempts)
		return
	}

	deliveryCount := preClaimCount + 1
	if preClaimCount <= 0 {
		deliveryCount = w.getDeliveryCount(ctx, msg.ID)
	}

	w.log.InfoContext(ctx, "Recovering pending message from PEL",
		slog.String("message_id", msg.ID),
		slog.Int64("attempt", deliveryCount),
	)

	start := time.Now()
	err := w.handler(ctx, msg)
	elapsed := time.Since(start).Seconds()

	if err == nil {
		w.clearLastError(msg.ID)
		w.metrics.RecordMessageProcessed(w.cfg.Stream, w.cfg.Group, elapsed)
		w.ackMessage(ctx, msg.ID, "Failed to acknowledge recovered message")
		return
	}

	permanent := IsPermanent(err)
	if permanent {
		w.metrics.RecordMessageFailed(w.cfg.Stream, w.cfg.Group, DLQReasonPermanent, elapsed)
		w.handleDLQAndAck(ctx, msg, err, deliveryCount, DLQReasonPermanent)
		return
	}

	w.metrics.RecordMessageFailed(w.cfg.Stream, w.cfg.Group, "transient", elapsed)
	if deliveryCount >= w.cfg.MaxDeliveryAttempts {
		dlqErr := fmt.Errorf("exceeded max delivery attempts (%d): %w", deliveryCount, err)
		w.handleDLQAndAck(ctx, msg, dlqErr, deliveryCount, DLQReasonMaxAttempts)
		return
	}

	w.recordLastError(msg.ID, err)
	w.log.ErrorContext(ctx, "Failed to process recovered message",
		slog.Any("error", err),
		slog.String("message_id", msg.ID),
		slog.Int64("attempt", deliveryCount),
		slog.Int64("max_attempts", w.cfg.MaxDeliveryAttempts),
	)
}

func (w *ConsumerGroupWorker) handleDLQAndAck(ctx context.Context, msg redis.XMessage, procErr error, attempts int64, reason string) {
	if w.cfg.EnableDLQ {
		if err := w.sendToDLQ(ctx, msg, procErr, attempts, reason); err != nil {
			// Не подтверждаем сообщение в основном стриме, пока оно надежно не записано в DLQ
			w.recordLastError(msg.ID, procErr)
			return
		}
	}

	w.clearLastError(msg.ID)
	w.ackMessage(ctx, msg.ID, "Failed to ACK DLQ message")
}

func (w *ConsumerGroupWorker) ackMessage(ctx context.Context, messageID string, errMsg string) {
	if err := w.client.XAck(ctx, w.cfg.Stream, w.cfg.Group, messageID).Err(); err != nil {
		w.log.ErrorContext(ctx, errMsg,
			slog.Any("error", err),
			slog.String("message_id", messageID),
		)
	}
}

// getDeliveryCount возвращает число попыток доставки через XPendingExt.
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

// sendToDLQ отправляет дефектное/зависшее сообщение в изолированный DLQ-стрим группы.
func (w *ConsumerGroupWorker) sendToDLQ(ctx context.Context, msg redis.XMessage, procErr error, attempts int64, reason string) error {
	errText := "unknown error"
	if procErr != nil {
		errText = truncateString(procErr.Error(), maxDLQErrorLen)
	}

	dlqValues := make(map[string]interface{}, len(msg.Values)+8)
	for k, v := range msg.Values {
		dlqValues[k] = v
	}
	dlqValues["dlq_error"] = errText
	dlqValues["dlq_reason"] = reason
	dlqValues["dlq_attempts"] = strconv.FormatInt(attempts, 10)
	dlqValues["dlq_stream"] = w.cfg.Stream
	dlqValues["dlq_group"] = w.cfg.Group
	dlqValues["dlq_consumer"] = w.cfg.Consumer
	dlqValues["dlq_time"] = time.Now().UTC().Format(time.RFC3339Nano)
	dlqValues["original_id"] = msg.ID

	addArgs := &redis.XAddArgs{
		Stream: w.cfg.DLQStream,
		Values: dlqValues,
	}
	if w.cfg.DLQMaxLen > 0 {
		addArgs.MaxLen = w.cfg.DLQMaxLen
		addArgs.Approx = true
	}

	dlqID, err := w.client.XAdd(ctx, addArgs).Result()
	if err != nil {
		w.log.ErrorContext(ctx, "Failed to publish message to DLQ",
			slog.Any("error", err),
			slog.String("original_id", msg.ID),
			slog.String("dlq_stream", w.cfg.DLQStream),
			slog.String("reason", reason),
		)
		return err
	}

	w.metrics.RecordDLQMessage(w.cfg.Stream, w.cfg.Group, reason)
	w.log.ErrorContext(ctx, "Message routed to DLQ",
		slog.String("dlq_id", dlqID),
		slog.String("original_id", msg.ID),
		slog.String("dlq_stream", w.cfg.DLQStream),
		slog.String("reason", reason),
		slog.Int64("attempts", attempts),
		slog.String("dlq_error", errText),
	)
	return nil
}

// DLQLength возвращает текущее количество сообщений в DLQ-стриме группы.
func (w *ConsumerGroupWorker) DLQLength(ctx context.Context) (int64, error) {
	if w.client == nil {
		return 0, errors.New("redis client is nil")
	}
	return w.client.XLen(ctx, w.cfg.DLQStream).Result()
}

// InspectDLQ возвращает сообщения из DLQ-стрима, начиная с start (по умолчанию "-").
func (w *ConsumerGroupWorker) InspectDLQ(ctx context.Context, start string, count int64) ([]DLQMessage, error) {
	if w.client == nil {
		return nil, errors.New("redis client is nil")
	}
	if start == "" {
		start = "-"
	}
	if count <= 0 {
		count = 50
	}

	raw, err := w.client.XRangeN(ctx, w.cfg.DLQStream, start, "+", count).Result()
	if err != nil {
		return nil, fmt.Errorf("inspect DLQ %s: %w", w.cfg.DLQStream, err)
	}

	out := make([]DLQMessage, 0, len(raw))
	for _, msg := range raw {
		out = append(out, parseDLQMessage(msg))
	}
	return out, nil
}

// ReplayDLQ повторно прогоняет сообщения из DLQ-стрима через handler данной группы
// без повторной отправки в общий основной стрим (чтобы не дублировать обработку в других группах).
func (w *ConsumerGroupWorker) ReplayDLQ(ctx context.Context, opts ReplayOptions) (ReplayResult, error) {
	var result ReplayResult
	if w.client == nil {
		return result, errors.New("redis client is nil")
	}
	if w.handler == nil {
		return result, errors.New("handler is nil")
	}

	cursor := defaultIfEmpty(opts.StartID, "-")
	endID := defaultIfEmpty(opts.EndID, "+")
	batchSize := opts.BatchSize
	if batchSize <= 0 {
		batchSize = 50
	}

	for {
		if err := ctx.Err(); err != nil {
			return result, err
		}

		fetchCount, done := nextReplayFetchCount(batchSize, opts.MaxMessages, result.Matched)
		if done {
			return result, nil
		}

		entries, err := w.client.XRangeN(ctx, w.cfg.DLQStream, cursor, endID, fetchCount).Result()
		if err != nil {
			return result, fmt.Errorf("read DLQ %s for replay: %w", w.cfg.DLQStream, err)
		}
		if len(entries) == 0 {
			return result, nil
		}

		if err := w.replayDLQBatch(ctx, entries, opts, &result); err != nil {
			return result, err
		}
		if int64(len(entries)) < fetchCount {
			return result, nil
		}

		nextCursor := incrementStreamID(entries[len(entries)-1].ID)
		if nextCursor == "" || nextCursor == cursor {
			return result, nil
		}
		cursor = nextCursor
	}
}

func (w *ConsumerGroupWorker) replayDLQBatch(ctx context.Context, entries []redis.XMessage, opts ReplayOptions, result *ReplayResult) error {
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		w.replayDLQEntry(ctx, entry, opts, result)
	}
	return nil
}

func (w *ConsumerGroupWorker) replayDLQEntry(ctx context.Context, entry redis.XMessage, opts ReplayOptions, result *ReplayResult) {
	result.Scanned++

	parsed := parseDLQMessage(entry)
	// На случай использования общего DLQStream: не трогаем сообщения чужих групп.
	if parsed.Group != "" && w.cfg.Group != "" && parsed.Group != w.cfg.Group {
		result.Skipped++
		return
	}

	result.Matched++
	if opts.DryRun {
		return
	}

	replayID := defaultIfEmpty(parsed.OriginalID, entry.ID)
	cleanMsg := redis.XMessage{
		ID:     replayID,
		Values: parsed.Payload,
	}

	if err := w.handler(ctx, cleanMsg); err != nil {
		result.Failed++
		result.Failures = append(result.Failures, ReplayFailure{
			DLQID:      entry.ID,
			OriginalID: replayID,
			Error:      err.Error(),
		})
		w.log.ErrorContext(ctx, "DLQ replay failed for message",
			slog.String("dlq_id", entry.ID),
			slog.String("original_id", replayID),
			slog.Any("error", err),
		)
		return
	}

	result.Succeeded++
	if opts.KeepOnSuccess {
		return
	}

	if err := w.client.XDel(ctx, w.cfg.DLQStream, entry.ID).Err(); err != nil {
		w.log.ErrorContext(ctx, "Failed to delete replayed message from DLQ",
			slog.String("dlq_id", entry.ID),
			slog.String("dlq_stream", w.cfg.DLQStream),
			slog.Any("error", err),
		)
	}
}

func nextReplayFetchCount(batchSize, maxMessages, matched int64) (int64, bool) {
	if maxMessages <= 0 {
		return batchSize, false
	}
	remaining := maxMessages - matched
	if remaining <= 0 {
		return 0, true
	}
	if remaining < batchSize {
		return remaining, false
	}
	return batchSize, false
}

func defaultIfEmpty(val, fallback string) string {
	if val == "" {
		return fallback
	}
	return val
}

func (w *ConsumerGroupWorker) recordLastError(messageID string, err error) {
	if err == nil || messageID == "" {
		return
	}
	now := time.Now()
	errText := truncateString(err.Error(), maxDLQErrorLen)

	w.errMu.Lock()
	defer w.errMu.Unlock()

	if len(w.lastErrors) >= maxCachedErrors {
		w.pruneCachedErrorsLocked(now)
	}

	w.lastErrors[messageID] = cachedError{
		err:       errText,
		updatedAt: now,
	}
}

func (w *ConsumerGroupWorker) pruneCachedErrorsLocked(now time.Time) {
	for k, v := range w.lastErrors {
		if now.Sub(v.updatedAt) > cachedErrorTTL {
			delete(w.lastErrors, k)
		}
	}
	if len(w.lastErrors) < maxCachedErrors {
		return
	}
	removed := 0
	for k := range w.lastErrors {
		delete(w.lastErrors, k)
		removed++
		if removed >= maxCachedErrors/4 {
			return
		}
	}
}

func (w *ConsumerGroupWorker) getLastError(messageID string) (string, bool) {
	w.errMu.Lock()
	defer w.errMu.Unlock()

	entry, ok := w.lastErrors[messageID]
	if !ok {
		return "", false
	}
	return entry.err, true
}

func (w *ConsumerGroupWorker) clearLastError(messageID string) {
	if messageID == "" {
		return
	}
	w.errMu.Lock()
	delete(w.lastErrors, messageID)
	w.errMu.Unlock()
}

func parseDLQMessage(msg redis.XMessage) DLQMessage {
	res := DLQMessage{
		ID:      msg.ID,
		Payload: make(map[string]interface{}, len(msg.Values)),
	}

	for k, v := range msg.Values {
		switch k {
		case "original_id":
			res.OriginalID = stringField(v)
		case "dlq_stream":
			res.Stream = stringField(v)
		case "dlq_group":
			res.Group = stringField(v)
		case "dlq_consumer":
			res.Consumer = stringField(v)
		case "dlq_error":
			res.Error = stringField(v)
		case "dlq_reason":
			res.Reason = stringField(v)
		case "dlq_time":
			res.FailedAt = stringField(v)
		case "dlq_attempts":
			if s := stringField(v); s != "" {
				res.Attempts, _ = strconv.ParseInt(s, 10, 64)
			}
		default:
			res.Payload[k] = v
		}
	}
	return res
}

func stringField(v interface{}) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

func incrementStreamID(id string) string {
	parts := strings.SplitN(id, "-", 2)
	if len(parts) != 2 {
		return ""
	}
	seq, err := strconv.ParseUint(parts[1], 10, 64)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%s-%d", parts[0], seq+1)
}

func truncateString(s string, maxLen int) string {
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	const ellipsis = "...(truncated)"
	if maxLen <= len(ellipsis) {
		return s[:maxLen]
	}
	return s[:maxLen-len(ellipsis)] + ellipsis
}
