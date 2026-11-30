package main

import (
	"context"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"export-service/internal/config"
	"export-service/internal/domain"
	"export-service/internal/repository"
	"export-service/internal/service"
)

// fakeSource считает обращения к зависимости InventorySource
type fakeSource struct {
	mu          sync.Mutex
	version     string
	versionErr  error
	parts       []domain.Part
	partsErr    error
	inns        map[int64]string
	innsErr     error
	versionHits int
	partsHits   int
}

func (s *fakeSource) InventoryVersion(context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.versionHits++
	return s.version, s.versionErr
}

func (s *fakeSource) PartsForExport(context.Context) ([]domain.Part, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.partsHits++
	if s.partsErr != nil {
		return nil, s.partsErr
	}
	out := make([]domain.Part, len(s.parts))
	copy(out, s.parts)
	return out, nil
}

func (s *fakeSource) GetPart(_ context.Context, partID int64) (*domain.Part, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.parts {
		if p.ID == partID {
			copyPart := p
			return &copyPart, nil
		}
	}
	return nil, errors.New("деталь не найдена")
}

func (s *fakeSource) SellerINNs(context.Context) (map[int64]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inns, s.innsErr
}

func newTestPriceListService(t *testing.T, source service.InventorySource) *service.PriceListService {
	t.Helper()
	dir := t.TempDir()
	store, err := repository.NewBoltSnapshotRepository(filepath.Join(dir, "catalog.db"))
	if err != nil {
		t.Fatalf("NewBoltSnapshotRepository: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return service.NewPriceListService(source, store, &config.Config{ExportDir: dir})
}

// Первый вызов собирает файл, второй при том же отпечатке склада не должен вычитывать запчасти заново
func TestBuildSkipsWhenInventoryUnchanged(t *testing.T) {
	source := &fakeSource{
		version: "17-42",
		parts:   []domain.Part{{Name: "Деталь", Status: true, Quantity: 1, Photos: []string{"/part.jpg"}}},
	}
	svc := newTestPriceListService(t, source)

	if _, rebuilt, err := svc.Build(context.Background()); err != nil || !rebuilt {
		t.Fatalf("первая сборка: rebuilt=%v err=%v", rebuilt, err)
	}
	if _, rebuilt, err := svc.Build(context.Background()); err != nil || rebuilt {
		t.Fatalf("вторая сборка должна была пропуститься: rebuilt=%v err=%v", rebuilt, err)
	}
	if source.partsHits != 1 {
		t.Fatalf("склад вычитан %d раз вместо одного", source.partsHits)
	}
}

// Отпечаток изменился — склад менялся, и файл пересобирается
func TestBuildRebuildsWhenInventoryChanged(t *testing.T) {
	source := &fakeSource{
		version: "17-42",
		parts:   []domain.Part{{Name: "Деталь", Status: true, Quantity: 1, Photos: []string{"/part.jpg"}}},
	}
	svc := newTestPriceListService(t, source)

	if _, _, err := svc.Build(context.Background()); err != nil {
		t.Fatalf("первая сборка: %v", err)
	}
	source.version = "18-43"
	if _, rebuilt, err := svc.Build(context.Background()); err != nil || !rebuilt {
		t.Fatalf("после изменения склада ожидалась пересборка: rebuilt=%v err=%v", rebuilt, err)
	}
}

// Файл удалили, а отпечаток остался. Прайс-лист должен собраться снова.
func TestBuildRebuildsWhenFileMissing(t *testing.T) {
	source := &fakeSource{
		version: "17-42",
		parts:   []domain.Part{{Name: "Деталь", Status: true, Quantity: 1, Photos: []string{"/part.jpg"}}},
	}
	svc := newTestPriceListService(t, source)

	if _, _, err := svc.Build(context.Background()); err != nil {
		t.Fatalf("первая сборка: %v", err)
	}
	if err := os.Remove(svc.Path()); err != nil {
		t.Fatalf("удалить прайс-лист: %v", err)
	}
	if _, rebuilt, err := svc.Build(context.Background()); err != nil || !rebuilt {
		t.Fatalf("пропавший файл должен собираться заново: rebuilt=%v err=%v", rebuilt, err)
	}
}

// Отпечаток не прочитался — сборка выполняется безусловно
func TestBuildProceedsWhenVersionUnavailable(t *testing.T) {
	source := &fakeSource{
		versionErr: errors.New("parts-service недоступен"),
		parts:      []domain.Part{{Name: "Деталь", Status: true, Quantity: 1, Photos: []string{"/part.jpg"}}},
	}
	svc := newTestPriceListService(t, source)

	if _, rebuilt, err := svc.Build(context.Background()); err != nil || !rebuilt {
		t.Fatalf("без отпечатка ожидалась безусловная сборка: rebuilt=%v err=%v", rebuilt, err)
	}
	if _, rebuilt, err := svc.Build(context.Background()); err != nil || !rebuilt {
		t.Fatalf("без отпечатка пропуск невозможен: rebuilt=%v err=%v", rebuilt, err)
	}
}

// ИНН продавцов недоступен — сборка выдерживает сбой auth-service
func TestBuildSurvivesMissingSellerDirectory(t *testing.T) {
	source := &fakeSource{
		version: "17-42",
		parts:   []domain.Part{{Name: "Деталь", SellerID: 5, Status: true, Quantity: 1, Photos: []string{"/part.jpg"}}},
		innsErr: errors.New("auth-service недоступен"),
	}
	svc := newTestPriceListService(t, source)

	meta, rebuilt, err := svc.Build(context.Background())
	if err != nil || !rebuilt {
		t.Fatalf("сборка должна была пройти: rebuilt=%v err=%v", rebuilt, err)
	}
	if meta.PartsCount != 1 {
		t.Fatalf("ожидалась 1 запчасть, получено %d", meta.PartsCount)
	}
	if _, err := os.Stat(svc.Path()); err != nil {
		t.Fatalf("файл прайс-листа не создан: %v", err)
	}
}

// Ошибка загрузки из parts-service не затирает существующий pricelist.xml
func TestBuildDoesNotOverwriteXMLWhenPartsFetchFails(t *testing.T) {
	source := &fakeSource{
		version: "v1",
		parts:   []domain.Part{{ID: 1, Name: "Бампер", Status: true, Quantity: 1, Photos: []string{"/a.jpg"}}},
	}
	svc := newTestPriceListService(t, source)

	if _, _, err := svc.Build(context.Background()); err != nil {
		t.Fatalf("первая сборка: %v", err)
	}
	origBytes, err := os.ReadFile(svc.Path())
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	source.mu.Lock()
	source.version = "v2"
	source.partsErr = errors.New("grpc timeout")
	source.mu.Unlock()

	if _, _, err := svc.Build(context.Background()); err == nil {
		t.Fatal("ожидалась ошибка при недоступности PartsForExport")
	}

	afterBytes, err := os.ReadFile(svc.Path())
	if err != nil {
		t.Fatalf("ReadFile after failed build: %v", err)
	}
	if string(afterBytes) != string(origBytes) {
		t.Fatal("pricelist.xml был поврежден или перезаписан при ошибке PartsForExport")
	}
}

// Дельта-обновление и удаление синхронизируются с Build и отражаются при FlushIfDirty
func TestDeltaUpdateAndConcurrentBuild(t *testing.T) {
	source := &fakeSource{
		version: "v1",
		parts: []domain.Part{
			{ID: 1, Name: "Фара", Status: true, Quantity: 2, Price: 1000, Photos: []string{"/1.jpg"}},
			{ID: 2, Name: "Капот", Status: true, Quantity: 1, Price: 5000, Photos: []string{"/2.jpg"}},
		},
	}
	svc := newTestPriceListService(t, source)

	if _, _, err := svc.Build(context.Background()); err != nil {
		t.Fatalf("initial build: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		source.mu.Lock()
		source.parts[0].Price = 2500
		source.mu.Unlock()
		_ = svc.UpdatePartInSnapshot(context.Background(), 1)
		_ = svc.DeletePartFromSnapshot(context.Background(), 2)
	}()
	go func() {
		defer wg.Done()
		_, _, _ = svc.Build(context.Background())
	}()
	wg.Wait()

	// Применяем финальные дельты последовательно и сбрасываем XML
	if err := svc.UpdatePartInSnapshot(context.Background(), 1); err != nil {
		t.Fatalf("UpdatePartInSnapshot: %v", err)
	}
	if err := svc.DeletePartFromSnapshot(context.Background(), 2); err != nil {
		t.Fatalf("DeletePartFromSnapshot: %v", err)
	}
	if err := svc.FlushIfDirty(); err != nil {
		t.Fatalf("FlushIfDirty: %v", err)
	}

	xmlBytes, err := os.ReadFile(svc.Path())
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var parsed domain.YMLCatalog
	if err := xml.Unmarshal(xmlBytes, &parsed); err != nil {
		t.Fatalf("xml.Unmarshal: %v", err)
	}
	if len(parsed.Shop.Offers) != 1 || parsed.Shop.Offers[0].Price != 2500 {
		t.Fatalf("неожиданные офферы после дельта-сброса: %+v", parsed.Shop.Offers)
	}
}
