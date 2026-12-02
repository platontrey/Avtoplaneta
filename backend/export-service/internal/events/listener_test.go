package events

import (
	"context"
	"testing"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"avtoplaneta/pkg/constants"
	"avtoplaneta/pkg/redisstream"
)

func TestCatalogEventHandler_PoisonPillAndUnrelatedEvents(t *testing.T) {
	h := catalogEventHandler(nil)

	// Событие другого домена (без part_id) не должно падать и не должно попадать в DLQ
	err := h(context.Background(), redis.XMessage{
		ID: "1-0",
		Values: map[string]interface{}{
			"type":     constants.EventOrderCompleted,
			"order_id": "42",
		},
	})
	require.NoError(t, err)

	// Отсутствующий type -> ErrPermanent
	err = h(context.Background(), redis.XMessage{
		ID:     "1-1",
		Values: map[string]interface{}{"part_id": "10"},
	})
	require.Error(t, err)
	require.True(t, redisstream.IsPermanent(err))

	// Некорректный part_id для события каталога -> ErrPermanent
	err = h(context.Background(), redis.XMessage{
		ID: "1-2",
		Values: map[string]interface{}{
			"type":    constants.EventPartIndexRequested,
			"part_id": "bad-id",
		},
	})
	require.Error(t, err)
	require.True(t, redisstream.IsPermanent(err))
}

func TestExportQueue_HandleStreamMessage_PoisonPills(t *testing.T) {
	q := NewExportQueue(nil, nil, nil)

	err := q.handleStreamMessage(context.Background(), redis.XMessage{
		ID:     "2-0",
		Values: map[string]interface{}{},
	})
	require.Error(t, err)
	require.True(t, redisstream.IsPermanent(err))

	err = q.handleStreamMessage(context.Background(), redis.XMessage{
		ID: "2-1",
		Values: map[string]interface{}{
			"payload": "{not-json",
		},
	})
	require.Error(t, err)
	require.True(t, redisstream.IsPermanent(err))
}
