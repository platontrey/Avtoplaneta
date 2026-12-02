package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"avtoplaneta/pkg/constants"
	"avtoplaneta/pkg/logger"
	"avtoplaneta/pkg/redisstream"
	"export-service/internal/service"
)

const (
	partsEventsStream = constants.StreamOrdersEvents
	exportEventsGroup = "export-catalog-sync-group"
)

// StartCatalogEventListener подписывается на поток изменений склада из parts-service
// через надежный инфраструктурный воркер pkg/redisstream с поддержкой ReadyChan и DLQ.
func StartCatalogEventListener(ctx context.Context, client *redis.Client, svc *service.PriceListService, readyChan <-chan struct{}) error {
	if client == nil {
		slog.InfoContext(ctx, "Redis не подключен: инкрементальный слушатель событий каталога отключен")
		return nil
	}

	worker := redisstream.NewConsumerGroupWorker(client, catalogEventHandler(svc), redisstream.ConsumerConfig{
		Stream:              partsEventsStream,
		Group:               exportEventsGroup,
		RecoveryPeriod:      30 * time.Second,
		MaxDeliveryAttempts: 5,
		EnableDLQ:           true,
		ReadyChan:           readyChan,
	})

	if err := worker.Start(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("catalog event listener failed: %w", err)
	}
	return nil
}

func catalogEventHandler(svc *service.PriceListService) redisstream.Handler {
	return func(ctx context.Context, msg redis.XMessage) error {
		eventType, ok := msg.Values["type"].(string)
		if !ok || strings.TrimSpace(eventType) == "" {
			return redisstream.Permanent(fmt.Errorf("missing or empty event type in message %s", msg.ID))
		}

		switch eventType {
		case constants.EventPartIndexRequested, constants.EventPartDeleteRequested:
			partIDStr, _ := msg.Values["part_id"].(string)
			partID, parseErr := strconv.ParseInt(strings.TrimSpace(partIDStr), 10, 64)
			if parseErr != nil || partID <= 0 {
				return redisstream.Permanent(fmt.Errorf("invalid part_id %q for event %s: %v", partIDStr, eventType, parseErr))
			}

			if eventType == constants.EventPartIndexRequested {
				if updateErr := svc.UpdatePartInSnapshot(ctx, partID); updateErr != nil {
					slog.WarnContext(ctx, "Ошибка инкрементального обновления детали в слепке",
						logger.Err(updateErr),
						slog.Int64("part_id", partID),
					)
					return updateErr
				}
				slog.InfoContext(ctx, "Деталь точечно обновлена в слепке", slog.Int64("part_id", partID))
				return nil
			}

			if delErr := svc.DeletePartFromSnapshot(ctx, partID); delErr != nil {
				slog.WarnContext(ctx, "Ошибка удаления детали из слепка",
					logger.Err(delErr),
					slog.Int64("part_id", partID),
				)
				return delErr
			}
			slog.InfoContext(ctx, "Деталь точечно удалена из слепка", slog.Int64("part_id", partID))
			return nil

		default:
			// События других доменов (order_completed, seller_renamed и т.д.) не касаются слепка прайс-листа.
			return nil
		}
	}
}
