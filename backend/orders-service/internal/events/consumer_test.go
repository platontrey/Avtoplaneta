package events

import (
	"context"
	"testing"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"avtoplaneta/pkg/constants"
	"avtoplaneta/pkg/redisstream"
)

func TestOrdersConsumer_PoisonPillsAndIgnoredEvents(t *testing.T) {
	c := &RedisEventConsumer{}

	// Чужие события (например order_completed) штатно игнорируются
	err := c.processMessage(context.Background(), redis.XMessage{
		ID: "1-0",
		Values: map[string]interface{}{
			"type":     constants.EventOrderCompleted,
			"order_id": "10",
		},
	})
	require.NoError(t, err)

	// Отсутствующий type -> ErrPermanent
	err = c.processMessage(context.Background(), redis.XMessage{
		ID:     "1-1",
		Values: map[string]interface{}{},
	})
	require.Error(t, err)
	require.True(t, redisstream.IsPermanent(err))

	// Битый seller_renamed -> ErrPermanent
	err = c.processMessage(context.Background(), redis.XMessage{
		ID: "1-2",
		Values: map[string]interface{}{
			"type":      constants.EventSellerRenamed,
			"seller_id": "0",
			"name":      "",
		},
	})
	require.Error(t, err)
	require.True(t, redisstream.IsPermanent(err))
}
