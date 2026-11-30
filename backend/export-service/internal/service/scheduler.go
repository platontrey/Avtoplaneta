package service

import (
	"context"
	"log/slog"
	"time"

	"golang.org/x/sync/errgroup"

	"avtoplaneta/pkg/logger"
)

const priceListCheckInterval = time.Hour

// StartPriceListScheduler периодически проверяет актуальность XML прайс-листа и пересобирает его при изменениях.
// Вызов блокирует текущую горутину до отмены контекста.
func StartPriceListScheduler(ctx context.Context, svc *PriceListService, readyChan chan struct{}) error {
	slog.InfoContext(ctx, "Планировщик прайс-листа запущен")

	g, gCtx := errgroup.WithContext(ctx)

	// Асинхронно добиваемся первичной сборки слепка, если parts-service был временно недоступен
	g.Go(func() error {
		for {
			select {
			case <-gCtx.Done():
				return nil
			default:
			}
			meta, rebuilt, err := svc.Build(gCtx)
			if err == nil {
				if rebuilt {
					slog.InfoContext(gCtx, "XML прайс-лист успешно инициализирован при старте", slog.Int("parts_count", meta.PartsCount))
				}
				if readyChan != nil {
					select {
					case <-readyChan:
					default:
						close(readyChan)
					}
				}
				return nil
			}
			slog.WarnContext(gCtx, "parts-service еще не готов для первичной сборки слепка, повтор через 5 секунд...", logger.Err(err))
			select {
			case <-gCtx.Done():
				return nil
			case <-time.After(5 * time.Second):
			}
		}
	})

	g.Go(func() error {
		ticker := time.NewTicker(priceListCheckInterval)
		defer ticker.Stop()

		for {
			select {
			case <-gCtx.Done():
				slog.InfoContext(gCtx, "Планировщик прайс-листа остановлен")
				return nil
			case <-ticker.C:
				rebuildIfStale(gCtx, svc)
			}
		}
	})

	return g.Wait()
}

func rebuildIfStale(ctx context.Context, svc *PriceListService) {
	meta, rebuilt, err := svc.Build(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Не удалось собрать XML прайс-лист по расписанию", logger.Err(err))
		return
	}
	if !rebuilt {
		slog.DebugContext(ctx, "XML прайс-лист актуален, плановая пересборка пропущена")
		return
	}

	slog.InfoContext(ctx, "XML прайс-лист пересобран по расписанию", slog.Int("parts_count", meta.PartsCount))
}
