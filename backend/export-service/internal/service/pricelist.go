package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"avtoplaneta/pkg/logger"
	"export-service/internal/config"
	"export-service/internal/domain"
	"export-service/internal/repository"
)

const (
	// PriceListFilename имя файла выгрузки каталога
	PriceListFilename = "pricelist.xml"
	// PriceListMetaName имя файла метаданных последней сборки
	PriceListMetaName = "pricelist.meta.json"
	// PriceListURL публичный URL для скачивания файла
	PriceListURL = "/uploads/" + PriceListFilename

	defaultFlushDebounce = 2 * time.Second
)

// PriceListService управляет жизненным циклом и сборкой XML прайс-листа для Drom.
//
// Сервис использует инкрементальный слепок SnapshotRepository (на базе bbolt),
// позволяя мгновенно собирать 50 000+ офферов без обращения к базе данных parts-service.
type PriceListService struct {
	source        InventorySource
	repo          repository.SnapshotRepository
	config        *config.Config
	buildMu       sync.Mutex
	xmlDirty      atomic.Bool
	flushCh       chan struct{}
	debounceDelay time.Duration
}

// NewPriceListService создает экземпляр PriceListService
func NewPriceListService(source InventorySource, repo repository.SnapshotRepository, cfg *config.Config) *PriceListService {
	return &PriceListService{
		source:        source,
		repo:          repo,
		config:        cfg,
		flushCh:       make(chan struct{}, 1),
		debounceDelay: defaultFlushDebounce,
	}
}

// Path возвращает абсолютный путь к целевому XML файлу
func (s *PriceListService) Path() string {
	return filepath.Join(s.config.ExportDir, PriceListFilename)
}

// MetaPath возвращает путь к JSON файлу метаданных
func (s *PriceListService) MetaPath() string {
	return filepath.Join(s.config.ExportDir, PriceListMetaName)
}

// StartXMLFlusher запускает воркер отложенной пакетной записи XML файла при серии дельта-обновлений.
// При отмене ctx выполняет финальный сброс, если в bbolt остались неотрендеренные изменения.
func (s *PriceListService) StartXMLFlusher(ctx context.Context) error {
	if s.flushCh == nil {
		<-ctx.Done()
		return nil
	}
	delay := s.debounceDelay
	if delay <= 0 {
		delay = defaultFlushDebounce
	}

	var timer *time.Timer
	var timerC <-chan time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()

	for {
		select {
		case <-ctx.Done():
			if err := s.FlushIfDirty(); err != nil {
				slog.WarnContext(ctx, "Ошибка финального сброса XML при завершении export-service", logger.Err(err))
			}
			return nil
		case <-s.flushCh:
			if timer == nil {
				timer = time.NewTimer(delay)
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(delay)
			}
			timerC = timer.C
		case <-timerC:
			timerC = nil
			if err := s.FlushIfDirty(); err != nil {
				slog.ErrorContext(ctx, "Ошибка отложенной записи pricelist.xml", logger.Err(err))
			}
		}
	}
}

func (s *PriceListService) signalFlush() {
	s.xmlDirty.Store(true)
	if s.flushCh == nil {
		return
	}
	select {
	case s.flushCh <- struct{}{}:
	default:
	}
}

// FlushIfDirty записывает полный XML на диск, если были отложенные дельта-изменения в bbolt.
func (s *PriceListService) FlushIfDirty() error {
	if !s.xmlDirty.Load() || s.repo == nil {
		return nil
	}
	s.buildMu.Lock()
	defer s.buildMu.Unlock()

	if !s.xmlDirty.Load() {
		return nil
	}

	count, err := s.repo.WriteFullXML(s.Path())
	if err != nil {
		return fmt.Errorf("записать XML после дельта-обновлений: %w", err)
	}

	s.xmlDirty.Store(false)
	s.writeMeta(domain.PriceListMeta{
		Version:    s.repo.GetVersion(),
		PartsCount: count,
		BuiltAt:    time.Now().UTC().Format(time.RFC3339),
	})
	return nil
}

// Build выполняет сборку XML прайс-листа только при реальных изменениях каталога.
// Возвращает метаданные, флаг факта пересборки и ошибку.
func (s *PriceListService) Build(ctx context.Context) (domain.PriceListMeta, bool, error) {
	s.buildMu.Lock()
	defer s.buildMu.Unlock()

	// Сначала запрашиваем отпечаток склада (дешевый агрегирующий запрос)
	version, versionErr := s.source.InventoryVersion(ctx)
	if versionErr != nil {
		version = ""
	}

	if s.repo != nil {
		repoCount := s.repo.Count()
		repoVersion := s.repo.GetVersion()

		// 1. Слепок актуален и файл на диске существует -> пересборка не требуется
		if repoCount > 0 && version != "" && repoVersion == version {
			if _, statErr := os.Stat(s.Path()); statErr == nil && !s.xmlDirty.Load() {
				meta := domain.PriceListMeta{
					Version:    version,
					PartsCount: repoCount,
					BuiltAt:    time.Now().UTC().Format(time.RFC3339),
				}
				return meta, false, nil
			}
			// Файл отсутствует или ожидал отложенного сброса -> сбрасываем из bbolt без gRPC
			count, writeErr := s.repo.WriteFullXML(s.Path())
			if writeErr == nil {
				s.xmlDirty.Store(false)
				meta := domain.PriceListMeta{
					Version:    version,
					PartsCount: count,
					BuiltAt:    time.Now().UTC().Format(time.RFC3339),
				}
				s.writeMeta(meta)
				return meta, true, nil
			}
		}

		// 2. Если слепок пуст или склад изменился -> полная первоначальная загрузка слепка
		if repoCount == 0 || (version != "" && repoVersion != version) {
			parts, err := s.source.PartsForExport(ctx)
			if err != nil {
				return domain.PriceListMeta{}, false, fmt.Errorf("получить запчасти для слепка: %w", err)
			}
			sellerINNs, err := s.source.SellerINNs(ctx)
			if err != nil {
				sellerINNs = map[int64]string{}
			}

			if err := s.repo.BulkLoad(parts, sellerINNs, s.config.BaseImageURL, version); err != nil {
				return domain.PriceListMeta{}, false, fmt.Errorf("загрузить каталог в слепок: %w", err)
			}

			count, err := s.repo.WriteFullXML(s.Path())
			if err != nil {
				return domain.PriceListMeta{}, false, fmt.Errorf("сохранить XML из слепка: %w", err)
			}

			s.xmlDirty.Store(false)
			meta := domain.PriceListMeta{
				Version:    version,
				PartsCount: count,
				BuiltAt:    time.Now().UTC().Format(time.RFC3339),
			}
			s.writeMeta(meta)
			return meta, true, nil
		}
	}

	// Резервный путь без актуальной версии слепка
	if version != "" {
		if meta, err := s.readMeta(); err == nil && meta.Version == version {
			if _, err := os.Stat(s.Path()); err == nil && !s.xmlDirty.Load() {
				return meta, false, nil
			}
		}
	}

	xmlData, count, err := s.generateLocked(ctx)
	if err != nil {
		return domain.PriceListMeta{}, false, err
	}

	if err := writeFileAtomic(s.Path(), xmlData, 0o644); err != nil {
		return domain.PriceListMeta{}, false, fmt.Errorf("сохранить XML: %w", err)
	}

	s.xmlDirty.Store(false)
	metaVersion := version
	if metaVersion == "" && s.repo != nil {
		metaVersion = s.repo.GetVersion()
	}
	meta := domain.PriceListMeta{
		Version:    metaVersion,
		PartsCount: count,
		BuiltAt:    time.Now().UTC().Format(time.RFC3339),
	}
	s.writeMeta(meta)

	return meta, true, nil
}

// UpdatePartInSnapshot точечно запрашивает одну деталь и обновляет её оффер в слепке.
// Запись полного XML на диск выполняется с дебаунсом через StartXMLFlusher (или при вызове FlushIfDirty).
func (s *PriceListService) UpdatePartInSnapshot(ctx context.Context, partID int64) error {
	if s.repo == nil {
		return nil
	}

	s.buildMu.Lock()
	part, err := s.source.GetPart(ctx, partID)
	if err != nil {
		s.buildMu.Unlock()
		return fmt.Errorf("запросить обновленную деталь %d: %w", partID, err)
	}

	sellerINNs, err := s.source.SellerINNs(ctx)
	if err != nil {
		sellerINNs = map[int64]string{}
	}

	if err := s.repo.SaveOffer(*part, sellerINNs[part.SellerID], s.config.BaseImageURL); err != nil {
		s.buildMu.Unlock()
		return fmt.Errorf("обновить оффер в слепке: %w", err)
	}
	s.buildMu.Unlock()

	if s.flushCh == nil {
		s.xmlDirty.Store(true)
		return s.FlushIfDirty()
	}
	s.signalFlush()
	return nil
}

// DeletePartFromSnapshot удаляет деталь из локального слепка и планирует обновление XML.
func (s *PriceListService) DeletePartFromSnapshot(ctx context.Context, partID int64) error {
	if s.repo == nil {
		return nil
	}

	s.buildMu.Lock()
	if err := s.repo.DeleteOffer(partID); err != nil {
		s.buildMu.Unlock()
		return fmt.Errorf("удалить оффер из слепка: %w", err)
	}
	s.buildMu.Unlock()

	if s.flushCh == nil {
		s.xmlDirty.Store(true)
		return s.FlushIfDirty()
	}
	s.signalFlush()
	return nil
}

// Generate собирает XML в памяти без записи на диск
func (s *PriceListService) Generate(ctx context.Context) ([]byte, int, error) {
	s.buildMu.Lock()
	defer s.buildMu.Unlock()
	return s.generateLocked(ctx)
}

func (s *PriceListService) generateLocked(ctx context.Context) ([]byte, int, error) {
	if s.repo != nil && s.repo.Count() > 0 {
		return s.repo.GenerateFullXMLBytes()
	}

	parts, err := s.source.PartsForExport(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("получить запчасти для прайс-листа: %w", err)
	}

	sellerINNs, err := s.source.SellerINNs(ctx)
	if err != nil {
		sellerINNs = map[int64]string{}
	}

	xmlData, err := GenerateXMLPriceList(parts, sellerINNs, s.config.BaseImageURL)
	if err != nil {
		return nil, 0, fmt.Errorf("сгенерировать XML: %w", err)
	}

	return xmlData, len(parts), nil
}

func writeFileAtomic(targetPath string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("создать директорию выгрузки: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(targetPath)+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (s *PriceListService) writeMeta(meta domain.PriceListMeta) {
	if payload, err := json.Marshal(meta); err == nil {
		_ = writeFileAtomic(s.MetaPath(), payload, 0o644)
	}
}

func (s *PriceListService) readMeta() (domain.PriceListMeta, error) {
	payload, err := os.ReadFile(s.MetaPath())
	if err != nil {
		return domain.PriceListMeta{}, err
	}
	var meta domain.PriceListMeta
	if err := json.Unmarshal(payload, &meta); err != nil {
		return domain.PriceListMeta{}, err
	}
	return meta, nil
}
