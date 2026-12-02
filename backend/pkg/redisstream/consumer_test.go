package redisstream

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordedMetrics struct {
	mu        sync.Mutex
	processed int
	failed    []string
	dlq       []string
}

func (m *recordedMetrics) RecordMessageProcessed(_, _ string, _ float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.processed++
}

func (m *recordedMetrics) RecordMessageFailed(_, _, kind string, _ float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failed = append(m.failed, kind)
}

func (m *recordedMetrics) RecordDLQMessage(_, _, reason string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dlq = append(m.dlq, reason)
}

type fakePendingEntry struct {
	consumer   string
	delivered  time.Time
	retryCount int64
}

type fakeStreamClient struct {
	mu          sync.Mutex
	now         time.Time
	seq         int64
	streams     map[string][]redis.XMessage
	pending     map[string]map[string]*fakePendingEntry // group -> id -> entry
	lastXAdd    []*redis.XAddArgs
	failNextAdd error
}

func newFakeStreamClient() *fakeStreamClient {
	return &fakeStreamClient{
		now:     time.Unix(1700000000, 0),
		streams: make(map[string][]redis.XMessage),
		pending: make(map[string]map[string]*fakePendingEntry),
	}
}

func (f *fakeStreamClient) advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

func (f *fakeStreamClient) push(stream string, values map[string]interface{}) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	id := fmt.Sprintf("1700000000000-%d", f.seq)
	f.streams[stream] = append(f.streams[stream], redis.XMessage{
		ID:     id,
		Values: values,
	})
	return id
}

func (f *fakeStreamClient) deliverToPEL(stream, group, consumer, id string, retryCount int64, idle time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pending[group] == nil {
		f.pending[group] = make(map[string]*fakePendingEntry)
	}
	f.pending[group][id] = &fakePendingEntry{
		consumer:   consumer,
		delivered:  f.now.Add(-idle),
		retryCount: retryCount,
	}
}

func (f *fakeStreamClient) XGroupCreateMkStream(ctx context.Context, stream, group, start string) *redis.StatusCmd {
	return redis.NewStatusResult("OK", nil)
}

func (f *fakeStreamClient) XReadGroup(ctx context.Context, a *redis.XReadGroupArgs) *redis.XStreamSliceCmd {
	cmd := redis.NewXStreamSliceCmd(ctx)
	cmd.SetErr(redis.Nil)
	return cmd
}

func (f *fakeStreamClient) XAck(ctx context.Context, stream, group string, ids ...string) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	var acked int64
	if g := f.pending[group]; g != nil {
		for _, id := range ids {
			if _, ok := g[id]; ok {
				delete(g, id)
				acked++
			}
		}
	}
	return redis.NewIntResult(acked, nil)
}

func (f *fakeStreamClient) XPendingExt(ctx context.Context, a *redis.XPendingExtArgs) *redis.XPendingExtCmd {
	f.mu.Lock()
	defer f.mu.Unlock()

	g := f.pending[a.Group]
	var out []redis.XPendingExt
	for _, msg := range f.streams[a.Stream] {
		entry, ok := g[msg.ID]
		if !ok {
			continue
		}
		if a.Start != "" && a.Start != "-" && msg.ID < a.Start {
			continue
		}
		if a.End != "" && a.End != "+" && msg.ID > a.End {
			continue
		}
		idle := f.now.Sub(entry.delivered)
		if a.Idle > 0 && idle < a.Idle {
			continue
		}
		out = append(out, redis.XPendingExt{
			ID:         msg.ID,
			Consumer:   entry.consumer,
			Idle:       idle,
			RetryCount: entry.retryCount,
		})
		if a.Count > 0 && int64(len(out)) >= a.Count {
			break
		}
	}
	cmd := redis.NewXPendingExtCmd(ctx)
	cmd.SetVal(out)
	return cmd
}

func (f *fakeStreamClient) XClaim(ctx context.Context, a *redis.XClaimArgs) *redis.XMessageSliceCmd {
	f.mu.Lock()
	defer f.mu.Unlock()

	g := f.pending[a.Group]
	want := make(map[string]bool, len(a.Messages))
	for _, id := range a.Messages {
		want[id] = true
	}

	var claimed []redis.XMessage
	for _, msg := range f.streams[a.Stream] {
		if !want[msg.ID] {
			continue
		}
		if g != nil {
			if entry, ok := g[msg.ID]; ok {
				entry.consumer = a.Consumer
				entry.delivered = f.now
				entry.retryCount++
			}
		}
		claimed = append(claimed, msg)
	}
	cmd := redis.NewXMessageSliceCmd(ctx)
	cmd.SetVal(claimed)
	return cmd
}

func (f *fakeStreamClient) XAdd(ctx context.Context, a *redis.XAddArgs) *redis.StringCmd {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.lastXAdd = append(f.lastXAdd, a)
	if f.failNextAdd != nil {
		err := f.failNextAdd
		f.failNextAdd = nil
		return redis.NewStringResult("", err)
	}

	f.seq++
	id := fmt.Sprintf("1700000001000-%d", f.seq)
	vals, _ := a.Values.(map[string]interface{})
	copied := make(map[string]interface{}, len(vals))
	for k, v := range vals {
		copied[k] = v
	}
	f.streams[a.Stream] = append(f.streams[a.Stream], redis.XMessage{
		ID:     id,
		Values: copied,
	})
	return redis.NewStringResult(id, nil)
}

func (f *fakeStreamClient) XRangeN(ctx context.Context, stream, start, stop string, count int64) *redis.XMessageSliceCmd {
	f.mu.Lock()
	defer f.mu.Unlock()

	var out []redis.XMessage
	for _, msg := range f.streams[stream] {
		if start != "" && start != "-" && msg.ID < start {
			continue
		}
		if stop != "" && stop != "+" && msg.ID > stop {
			continue
		}
		out = append(out, msg)
		if count > 0 && int64(len(out)) >= count {
			break
		}
	}
	cmd := redis.NewXMessageSliceCmd(ctx)
	cmd.SetVal(out)
	return cmd
}

func (f *fakeStreamClient) XDel(ctx context.Context, stream string, ids ...string) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()

	del := make(map[string]bool, len(ids))
	for _, id := range ids {
		del[id] = true
	}
	var kept []redis.XMessage
	var removed int64
	for _, msg := range f.streams[stream] {
		if del[msg.ID] {
			removed++
			continue
		}
		kept = append(kept, msg)
	}
	f.streams[stream] = kept
	return redis.NewIntResult(removed, nil)
}

func (f *fakeStreamClient) XLen(ctx context.Context, stream string) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	return redis.NewIntResult(int64(len(f.streams[stream])), nil)
}

func TestNewConsumerGroupWorker_Defaults(t *testing.T) {
	handler := func(ctx context.Context, msg redis.XMessage) error {
		return nil
	}

	worker := NewConsumerGroupWorker(nil, handler, ConsumerConfig{
		Stream: "test:stream",
		Group:  "test-group",
	})

	assert.NotNil(t, worker)
	assert.Equal(t, int64(10), worker.cfg.BatchSize)
	assert.Equal(t, 5*time.Second, worker.cfg.BlockDuration)
	assert.Equal(t, 30*time.Second, worker.cfg.RecoveryPeriod)
	assert.Equal(t, 5*time.Minute, worker.cfg.MaxRetryBackoff)
	assert.Equal(t, int64(5), worker.cfg.MaxDeliveryAttempts)
	assert.Equal(t, int64(10000), worker.cfg.DLQMaxLen)
	assert.Equal(t, "test:stream:test-group:dead", worker.DLQStreamName())
	assert.NotEmpty(t, worker.cfg.Consumer)
}

func TestConsumerGroupWorker_NilClient_NoPanic(t *testing.T) {
	handler := func(ctx context.Context, msg redis.XMessage) error {
		return nil
	}

	worker := NewConsumerGroupWorker(nil, handler, ConsumerConfig{
		Stream: "test:stream",
		Group:  "test-group",
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	err := worker.Start(ctx)
	assert.NoError(t, err)
}

func TestConsumerGroupWorker_PermanentError_ImmediateDLQ(t *testing.T) {
	fake := newFakeStreamClient()
	met := &recordedMetrics{}
	calls := 0

	w := newConsumerGroupWorkerWithClient(fake, func(ctx context.Context, msg redis.XMessage) error {
		calls++
		return Permanent(errors.New(`invalid order_id "abc"`))
	}, ConsumerConfig{
		Stream:    "events:orders",
		Group:     "parts-service-group",
		Consumer:  "worker-1",
		EnableDLQ: true,
		DLQMaxLen: 5000,
		Metrics:   met,
	})

	id := fake.push("events:orders", map[string]interface{}{
		"type":     "order_completed",
		"order_id": "abc",
	})
	fake.deliverToPEL("events:orders", "parts-service-group", "worker-1", id, 1, 0)

	w.processSingleStreamMessage(context.Background(), redis.XMessage{
		ID: id,
		Values: map[string]interface{}{
			"type":     "order_completed",
			"order_id": "abc",
		},
	})

	assert.Equal(t, 1, calls)
	assert.Empty(t, fake.pending["parts-service-group"])

	dlqLen, err := w.DLQLength(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(1), dlqLen)
	require.Len(t, fake.lastXAdd, 1)
	assert.Equal(t, "events:orders:parts-service-group:dead", fake.lastXAdd[0].Stream)
	assert.Equal(t, int64(5000), fake.lastXAdd[0].MaxLen)
	assert.True(t, fake.lastXAdd[0].Approx)

	msgs, err := w.InspectDLQ(context.Background(), "-", 10)
	require.NoError(t, err)
	require.Len(t, msgs, 1)
	assert.Equal(t, id, msgs[0].OriginalID)
	assert.Equal(t, "events:orders", msgs[0].Stream)
	assert.Equal(t, "parts-service-group", msgs[0].Group)
	assert.Equal(t, "worker-1", msgs[0].Consumer)
	assert.Equal(t, DLQReasonPermanent, msgs[0].Reason)
	assert.Equal(t, int64(1), msgs[0].Attempts)
	assert.Contains(t, msgs[0].Error, `invalid order_id "abc"`)
	assert.Equal(t, "order_completed", msgs[0].Payload["type"])

	assert.Equal(t, []string{DLQReasonPermanent}, met.failed)
	assert.Equal(t, []string{DLQReasonPermanent}, met.dlq)
}

func TestConsumerGroupWorker_TransientRetries_BackoffAndRealErrorInDLQ(t *testing.T) {
	fake := newFakeStreamClient()
	met := &recordedMetrics{}
	attempt := 0

	w := newConsumerGroupWorkerWithClient(fake, func(ctx context.Context, msg redis.XMessage) error {
		attempt++
		return fmt.Errorf("db timeout on attempt %d", attempt)
	}, ConsumerConfig{
		Stream:              "events:orders",
		Group:               "orders-service-group",
		Consumer:            "worker-1",
		RecoveryPeriod:      20 * time.Millisecond,
		MaxRetryBackoff:     80 * time.Millisecond,
		MaxDeliveryAttempts: 3,
		EnableDLQ:           true,
		Metrics:             met,
	})

	payload := map[string]interface{}{"type": "seller_renamed", "seller_id": "7"}
	id := fake.push("events:orders", payload)
	fake.deliverToPEL("events:orders", "orders-service-group", "worker-1", id, 1, 0)

	// Attempt 1 via XReadGroup
	w.processSingleStreamMessage(context.Background(), redis.XMessage{ID: id, Values: payload})
	assert.Equal(t, 1, attempt)
	assert.Len(t, fake.pending["orders-service-group"], 1)

	// Before 20ms minIdle -> skipped without burning retry count
	fake.advance(10 * time.Millisecond)
	w.recoverPendingMessages(context.Background())
	assert.Equal(t, 1, attempt)
	assert.Equal(t, int64(1), fake.pending["orders-service-group"][id].retryCount)

	// After 20ms total idle (1*base) -> attempt 2 runs
	fake.advance(15 * time.Millisecond)
	w.recoverPendingMessages(context.Background())
	assert.Equal(t, 2, attempt)
	assert.Equal(t, int64(2), fake.pending["orders-service-group"][id].retryCount)

	// After 25ms idle -> backoff for RetryCount=2 requires 40ms (2*base) -> skipped!
	fake.advance(25 * time.Millisecond)
	w.recoverPendingMessages(context.Background())
	assert.Equal(t, 2, attempt)
	assert.Equal(t, int64(2), fake.pending["orders-service-group"][id].retryCount)

	// After +20ms (total 45ms >= 40ms) -> attempt 3 runs -> hits MaxDeliveryAttempts (3) -> DLQ!
	fake.advance(20 * time.Millisecond)
	w.recoverPendingMessages(context.Background())
	assert.Equal(t, 3, attempt)
	assert.Empty(t, fake.pending["orders-service-group"])

	msgs, err := w.InspectDLQ(context.Background(), "-", 10)
	require.NoError(t, err)
	require.Len(t, msgs, 1)
	assert.Equal(t, DLQReasonMaxAttempts, msgs[0].Reason)
	assert.Equal(t, int64(3), msgs[0].Attempts)
	assert.Contains(t, msgs[0].Error, "db timeout on attempt 3")
	assert.Equal(t, []string{DLQReasonMaxAttempts}, met.dlq)
}

func TestConsumerGroupWorker_CrashLoopPreExceeded_UsesCachedError(t *testing.T) {
	fake := newFakeStreamClient()
	met := &recordedMetrics{}
	handlerCalled := false

	w := newConsumerGroupWorkerWithClient(fake, func(ctx context.Context, msg redis.XMessage) error {
		handlerCalled = true
		return nil
	}, ConsumerConfig{
		Stream:              "events:orders",
		Group:               "parts-service-group",
		Consumer:            "worker-1",
		RecoveryPeriod:      10 * time.Millisecond,
		MaxDeliveryAttempts: 5,
		EnableDLQ:           true,
		Metrics:             met,
	})

	id := fake.push("events:orders", map[string]interface{}{"type": "order_completed"})
	fake.deliverToPEL("events:orders", "parts-service-group", "worker-1", id, 6, 20*time.Millisecond)
	w.recordLastError(id, errors.New("upstream ES 503"))

	w.recoverPendingMessages(context.Background())

	assert.False(t, handlerCalled)
	assert.Empty(t, fake.pending["parts-service-group"])

	msgs, err := w.InspectDLQ(context.Background(), "-", 10)
	require.NoError(t, err)
	require.Len(t, msgs, 1)
	assert.Equal(t, int64(6), msgs[0].Attempts)
	assert.Contains(t, msgs[0].Error, "upstream ES 503")
}

func TestConsumerGroupWorker_DLQPublishFailure_KeepsMessageInPEL(t *testing.T) {
	fake := newFakeStreamClient()
	fake.failNextAdd = errors.New("redis OOM")

	w := newConsumerGroupWorkerWithClient(fake, func(ctx context.Context, msg redis.XMessage) error {
		return Permanent(errors.New("bad payload"))
	}, ConsumerConfig{
		Stream:    "events:orders",
		Group:     "parts-service-group",
		Consumer:  "worker-1",
		EnableDLQ: true,
		Metrics:   &recordedMetrics{},
	})

	id := fake.push("events:orders", map[string]interface{}{"type": "broken"})
	fake.deliverToPEL("events:orders", "parts-service-group", "worker-1", id, 1, 0)

	w.processSingleStreamMessage(context.Background(), redis.XMessage{
		ID:     id,
		Values: map[string]interface{}{"type": "broken"},
	})

	assert.Contains(t, fake.pending["parts-service-group"], id)
	dlqLen, err := w.DLQLength(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(0), dlqLen)
}

func TestConsumerGroupWorker_InspectAndReplayDLQ(t *testing.T) {
	fake := newFakeStreamClient()
	met := &recordedMetrics{}

	var replayed []redis.XMessage
	w := newConsumerGroupWorkerWithClient(fake, func(ctx context.Context, msg redis.XMessage) error {
		replayed = append(replayed, msg)
		if msg.Values["order_id"] == "200" {
			return errors.New("still failing")
		}
		return nil
	}, ConsumerConfig{
		Stream:    "events:orders",
		Group:     "parts-service-group",
		Consumer:  "worker-1",
		EnableDLQ: true,
		Metrics:   met,
	})

	dlqStream := w.DLQStreamName()
	fake.push(dlqStream, map[string]interface{}{
		"type":         "order_completed",
		"order_id":     "100",
		"amount":       "50.0",
		"dlq_group":    "parts-service-group",
		"dlq_error":    "transient",
		"dlq_reason":   "max_attempts",
		"dlq_attempts": "5",
		"original_id":  "169999-0",
	})
	fake.push(dlqStream, map[string]interface{}{
		"type":        "order_completed",
		"order_id":    "200",
		"dlq_group":   "parts-service-group",
		"original_id": "169999-1",
	})
	fake.push(dlqStream, map[string]interface{}{
		"type":        "seller_renamed",
		"dlq_group":   "other-group",
		"original_id": "169999-2",
	})

	dryRes, err := w.ReplayDLQ(context.Background(), ReplayOptions{DryRun: true})
	require.NoError(t, err)
	assert.Equal(t, int64(3), dryRes.Scanned)
	assert.Equal(t, int64(2), dryRes.Matched)
	assert.Equal(t, int64(1), dryRes.Skipped)
	assert.Empty(t, replayed)

	res, err := w.ReplayDLQ(context.Background(), ReplayOptions{})
	require.NoError(t, err)
	assert.Equal(t, int64(2), res.Matched)
	assert.Equal(t, int64(1), res.Succeeded)
	assert.Equal(t, int64(1), res.Failed)
	assert.Equal(t, int64(1), res.Skipped)
	require.Len(t, res.Failures, 1)
	assert.Equal(t, "169999-1", res.Failures[0].OriginalID)

	require.Len(t, replayed, 2)
	assert.Equal(t, "169999-0", replayed[0].ID)
	assert.NotContains(t, replayed[0].Values, "dlq_error")
	assert.NotContains(t, replayed[0].Values, "dlq_group")
	assert.NotContains(t, replayed[0].Values, "original_id")
	assert.Equal(t, "100", replayed[0].Values["order_id"])

	dlqLen, err := w.DLQLength(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(2), dlqLen)
}
