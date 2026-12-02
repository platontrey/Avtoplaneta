package outbox

import (
	"context"
	"log/slog"
	"time"

	"avtoplaneta/pkg/constants"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/sync/errgroup"
)

// Event представляет единицу события Transactional Outbox
type Event struct {
	ID            int64  `json:"id"`
	AggregateType string `json:"aggregate_type"`
	AggregateID   int64  `json:"aggregate_id"`
	EventType     string `json:"event_type"`
	Payload       []byte `json:"payload"`
	RetryCount    int32  `json:"retry_count"`
}

// Storage интерфейс работы с таблицей outbox_events
type Storage interface {
	FetchPendingOutboxEvents(ctx context.Context, limit int32) ([]Event, error)
	MarkOutboxEventProcessed(ctx context.Context, id int64) error
	MarkOutboxEventFailed(ctx context.Context, id int64, lastErr string) error
	CleanupProcessedOutboxEvents(ctx context.Context) error
}

// TransactionalStorage обязательный интерфейс для выполнения короткой транзакции захвата пачки (Claim-Lease)
// с FOR UPDATE SKIP LOCKED и отпусканием pgx.Tx до начала внешнего сетевого I/O.
type TransactionalStorage interface {
	Storage
	WithTx(tx pgx.Tx) Storage
}

// BatchStorage опциональный интерфейс для пакетной пометки обработанных событий одним SQL-запросом.
type BatchStorage interface {
	MarkOutboxEventsProcessed(ctx context.Context, ids []int64) error
}

// Handler функция обработки отдельного outbox-события
type Handler func(ctx context.Context, event Event) error

// BatchHandler функция пакетной обработки набора outbox-событий.
// Возвращает карту ошибок по ID события; события, отсутствующие в карте (или с nil), считаются обработанными.
type BatchHandler func(ctx context.Context, events []Event) map[int64]error

// MetricsRecorder интерфейс для записи Prometheus метрик диспетчера
type MetricsRecorder interface {
	RecordEventProcessed(eventType string, durationSec float64)
	RecordEventFailed(eventType string, durationSec float64)
}

// PrometheusMetrics адаптер для стандартных Prometheus векторов сервиса
type PrometheusMetrics struct {
	Processed interface {
		WithLabelValues(lvs ...string) prometheus.Counter
	}
	Failed interface {
		WithLabelValues(lvs ...string) prometheus.Counter
	}
	Duration interface {
		WithLabelValues(lvs ...string) prometheus.Observer
	}
}

// RecordEventProcessed записывает успешную обработку события
func (m PrometheusMetrics) RecordEventProcessed(eventType string, durationSec float64) {
	if m.Processed != nil {
		m.Processed.WithLabelValues(eventType).Inc()
	}
	if m.Duration != nil {
		m.Duration.WithLabelValues(eventType).Observe(durationSec)
	}
}

// RecordEventFailed записывает ошибку обработки события
func (m PrometheusMetrics) RecordEventFailed(eventType string, durationSec float64) {
	if m.Failed != nil {
		m.Failed.WithLabelValues(eventType).Inc()
	}
	if m.Duration != nil {
		m.Duration.WithLabelValues(eventType).Observe(durationSec)
	}
}

// Options конфигурационные параметры диспетчера Outbox
type Options struct {
	Name                 string                  // Название сервиса для логирования (например, "Parts", "Orders", "Auth")
	Channel              constants.OutboxChannel // Канал PostgreSQL LISTEN из pkg/constants
	BatchSize            int32                   // Размер пачки выборки (default: 50)
	PollInterval         time.Duration           // Интервал поллинга при отсутствии LISTEN (default: 500ms)
	FallbackPollInterval time.Duration           // Страховочный интервал при активном LISTEN (default: 3s)
	CleanupInterval      time.Duration           // Период запуска очистки старых событий (default: 1h)
	Metrics              MetricsRecorder         // Опциональный сборщик метрик
	Logger               *slog.Logger            // Опциональный логгер с контекстом сервиса
	BatchHandler         BatchHandler            // Опциональный пакетный обработчик при len(events) > 1
}

// Dispatcher управляет надежным циклом Transactional Outbox (LISTEN/NOTIFY, Claim-Lease, поллинг, обработка, retry, cleanup)
type Dispatcher struct {
	pool    *pgxpool.Pool
	storage TransactionalStorage
	handler Handler
	opts    Options
	log     *slog.Logger
}

// NewDispatcher создает новый экземпляр диспетчера Outbox.
// Требует TransactionalStorage на этапе компиляции для безопасного захвата пачек Claim-Lease через FOR UPDATE SKIP LOCKED.
func NewDispatcher(pool *pgxpool.Pool, storage TransactionalStorage, handler Handler, opts Options) *Dispatcher {
	if opts.BatchSize <= 0 {
		opts.BatchSize = 50
	}
	if opts.PollInterval <= 0 {
		opts.PollInterval = 500 * time.Millisecond
	}
	if opts.FallbackPollInterval <= 0 {
		opts.FallbackPollInterval = 3 * time.Second
	}
	if opts.CleanupInterval <= 0 {
		opts.CleanupInterval = 1 * time.Hour
	}
	if opts.Name == "" {
		opts.Name = "Outbox"
	}

	logger := opts.Logger
	if logger == nil {
		logger = slog.Default().With(slog.String("component", opts.Name+"-outbox"))
	}

	return &Dispatcher{
		pool:    pool,
		storage: storage,
		handler: handler,
		opts:    opts,
		log:     logger,
	}
}

// Start запускает фоновый воркер очистки, слушатель LISTEN/NOTIFY и основной цикл обработки под контролем errgroup.
func (d *Dispatcher) Start(ctx context.Context) error {
	d.log.InfoContext(ctx, "Starting Transactional Outbox dispatcher", slog.String("name", d.opts.Name))

	g, gCtx := errgroup.WithContext(ctx)

	g.Go(func() error {
		d.startCleanupLoop(gCtx)
		return nil
	})

	notifyCh := make(chan struct{}, 1)
	if d.pool != nil && d.opts.Channel.IsSet() {
		g.Go(func() error {
			d.startNotifyListener(gCtx, notifyCh)
			return nil
		})
	}

	interval := d.opts.PollInterval
	if d.pool != nil && d.opts.Channel.IsSet() {
		interval = d.opts.FallbackPollInterval
	}

	g.Go(func() error {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		// Первоначальный прогон при старте
		d.ProcessPendingEvents(gCtx)

		for {
			select {
			case <-gCtx.Done():
				d.log.InfoContext(gCtx, "Stopping Transactional Outbox dispatcher", slog.String("name", d.opts.Name))
				return nil

			case <-notifyCh:
				d.ProcessPendingEvents(gCtx)

			case <-ticker.C:
				d.ProcessPendingEvents(gCtx)
			}
		}
	})

	return g.Wait()
}

// startNotifyListener слушает PostgreSQL LISTEN на указанном канале с автоматическим переподключением
func (d *Dispatcher) startNotifyListener(ctx context.Context, notifyCh chan<- struct{}) {
	for {
		if ctx.Err() != nil {
			return
		}

		conn, err := d.pool.Acquire(ctx)
		if err != nil {
			d.log.WarnContext(ctx, "Failed to acquire connection for LISTEN, retrying in 2s", slog.Any("error", err))
			if d.waitReconnect(ctx) {
				return
			}
			continue
		}

		_, err = conn.Exec(ctx, "LISTEN "+d.opts.Channel.String())
		if err != nil {
			conn.Release()
			d.log.WarnContext(ctx, "Failed to execute LISTEN, retrying in 2s", slog.Any("error", err))
			if d.waitReconnect(ctx) {
				return
			}
			continue
		}

		d.log.InfoContext(ctx, "Successfully subscribed via PostgreSQL LISTEN", slog.String("channel", d.opts.Channel.String()))
		d.listenConnection(ctx, conn, notifyCh)
	}
}

// waitReconnect ожидает 2 секунды перед повторной попыткой подключения или завершает работу при отмене контекста
func (d *Dispatcher) waitReconnect(ctx context.Context) bool {
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return true
	case <-timer.C:
		return false
	}
}

// listenConnection ожидает уведомления по активному соединению до ошибки или отмены контекста
func (d *Dispatcher) listenConnection(ctx context.Context, conn *pgxpool.Conn, notifyCh chan<- struct{}) {
	defer conn.Release()

	for {
		notification, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			if ctx.Err() == nil {
				d.log.WarnContext(ctx, "Connection lost while waiting for notification, reconnecting...", slog.Any("error", err))
			}
			return
		}

		if notification != nil {
			select {
			case notifyCh <- struct{}{}:
			default:
				// Сигнал уже в очереди
			}
		}
	}
}

// startCleanupLoop периодически удаляет старые обработанные события
func (d *Dispatcher) startCleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(d.opts.CleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := d.storage.CleanupProcessedOutboxEvents(ctx); err != nil {
				d.log.WarnContext(ctx, "Failed to cleanup processed outbox events", slog.Any("error", err))
			} else {
				d.log.DebugContext(ctx, "Cleaned up old processed outbox events")
			}
		}
	}
}

// ProcessPendingEvents вычитывает и обрабатывает пачки событий до опустошения очереди.
// Для исключения удержания pgx.Tx / строковых блокировок поверх внешнего I/O используется
// двухфазный Claim-Lease: короткая транзакция захвата -> обработка вне транзакции -> фиксация статуса.
func (d *Dispatcher) ProcessPendingEvents(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}

		events, err := d.claimBatch(ctx)
		if err != nil {
			d.log.ErrorContext(ctx, "Failed to claim pending events", slog.Any("error", err))
			return
		}

		if len(events) == 0 {
			return
		}

		if d.opts.BatchHandler != nil && len(events) > 1 {
			d.processEventBatch(ctx, d.storage, events)
		} else {
			for _, event := range events {
				if ctx.Err() != nil {
					return
				}
				d.processSingleEvent(ctx, d.storage, event)
			}
		}

		// Если пачка меньше лимита, значит очередь исчерпана
		if len(events) < int(d.opts.BatchSize) {
			return
		}
	}
}

func (d *Dispatcher) claimBatch(ctx context.Context) ([]Event, error) {
	if d.pool == nil {
		return d.storage.FetchPendingOutboxEvents(ctx, d.opts.BatchSize)
	}

	claimCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	tx, err := d.pool.Begin(claimCtx)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	events, err := d.storage.WithTx(tx).FetchPendingOutboxEvents(claimCtx, d.opts.BatchSize)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(claimCtx); err != nil {
		return nil, err
	}

	return events, nil
}

// processSingleEvent обрабатывает отдельное событие вне транзакции БД, фиксирует метрики и обновляет статус.
func (d *Dispatcher) processSingleEvent(ctx context.Context, storage Storage, event Event) {
	start := time.Now()
	err := d.handler(ctx, event)
	duration := time.Since(start).Seconds()

	if err != nil {
		if d.opts.Metrics != nil {
			d.opts.Metrics.RecordEventFailed(event.EventType, duration)
		}
		d.log.ErrorContext(ctx, "Failed to process outbox event",
			slog.Any("error", err),
			slog.Int64("event_id", event.ID),
			slog.String("event_type", event.EventType),
			slog.Int64("aggregate_id", event.AggregateID),
			slog.String("aggregate_type", event.AggregateType),
		)

		if markErr := storage.MarkOutboxEventFailed(ctx, event.ID, err.Error()); markErr != nil {
			d.log.ErrorContext(ctx, "Failed to mark event as failed",
				slog.Any("error", markErr),
				slog.Int64("event_id", event.ID),
			)
		}
		return
	}

	if d.opts.Metrics != nil {
		d.opts.Metrics.RecordEventProcessed(event.EventType, duration)
	}
	if markErr := storage.MarkOutboxEventProcessed(ctx, event.ID); markErr != nil {
		d.log.ErrorContext(ctx, "Failed to mark event as processed",
			slog.Any("error", markErr),
			slog.Int64("event_id", event.ID),
		)
	}
}

// processEventBatch обрабатывает пачку событий через BatchHandler, записывает метрики и пакетно фиксирует статус.
func (d *Dispatcher) processEventBatch(ctx context.Context, storage Storage, events []Event) {
	start := time.Now()
	errs := d.opts.BatchHandler(ctx, events)
	perEventDuration := time.Since(start).Seconds() / float64(len(events))

	succeededIDs := make([]int64, 0, len(events))
	for _, event := range events {
		if err := errs[event.ID]; err != nil {
			if d.opts.Metrics != nil {
				d.opts.Metrics.RecordEventFailed(event.EventType, perEventDuration)
			}
			d.log.ErrorContext(ctx, "Failed to process outbox event in batch",
				slog.Any("error", err),
				slog.Int64("event_id", event.ID),
				slog.String("event_type", event.EventType),
				slog.Int64("aggregate_id", event.AggregateID),
				slog.String("aggregate_type", event.AggregateType),
			)
			if markErr := storage.MarkOutboxEventFailed(ctx, event.ID, err.Error()); markErr != nil {
				d.log.ErrorContext(ctx, "Failed to mark event as failed",
					slog.Any("error", markErr),
					slog.Int64("event_id", event.ID),
				)
			}
			continue
		}

		if d.opts.Metrics != nil {
			d.opts.Metrics.RecordEventProcessed(event.EventType, perEventDuration)
		}
		succeededIDs = append(succeededIDs, event.ID)
	}

	if len(succeededIDs) == 0 {
		return
	}

	if batchStore, ok := storage.(BatchStorage); ok {
		if markErr := batchStore.MarkOutboxEventsProcessed(ctx, succeededIDs); markErr != nil {
			d.log.ErrorContext(ctx, "Failed to batch mark events as processed",
				slog.Any("error", markErr),
				slog.Int("count", len(succeededIDs)),
			)
		}
		return
	}

	for _, id := range succeededIDs {
		if markErr := storage.MarkOutboxEventProcessed(ctx, id); markErr != nil {
			d.log.ErrorContext(ctx, "Failed to mark event as processed",
				slog.Any("error", markErr),
				slog.Int64("event_id", id),
			)
		}
	}
}
