package service

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	partsv1 "avtoplaneta/gen/parts/v1"
	"parts-service/internal/catalog"
	"parts-service/internal/config"
	"parts-service/internal/domain"
	"parts-service/internal/search"
)

type threadSafePhotoRepo struct {
	MockPartRepository
	mu        sync.Mutex
	part      domain.Part
	updateErr error
}

func (r *threadSafePhotoRepo) FindByID(_ context.Context, id int64) (*domain.Part, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id != r.part.ID {
		return nil, pgx.ErrNoRows
	}
	cp := r.part
	cp.Photos = append(domain.StringArray(nil), r.part.Photos...)
	return &cp, nil
}

func (r *threadSafePhotoRepo) UpdatePartPhotos(_ context.Context, id int64, photos domain.StringArray) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.updateErr != nil {
		return r.updateErr
	}
	if id != r.part.ID {
		return pgx.ErrNoRows
	}
	r.part.Photos = append(domain.StringArray(nil), photos...)
	return nil
}

type supplierPhotoDeleterRepo struct {
	MockPartRepository
	deletedSupplier string
	deletedIDs      []int64
	deletedPhotos   []domain.StringArray
}

func (r *supplierPhotoDeleterRepo) DeleteZeroQuantityPartsWithPhotos(_ context.Context, supplierCode string) ([]int64, []domain.StringArray, error) {
	r.deletedSupplier = supplierCode
	return r.deletedIDs, r.deletedPhotos, nil
}

func newEdgeTestService(repo *MockPartRepository, es search.ElasticsearchClient) InventoryService {
	repo.On("GetTotalEarnings", mock.Anything).Return(0.0, nil).Maybe()
	return NewInventoryService(repo, es, &config.Config{}, nil)
}

func minimalPNGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func TestBulkUpdateParts_Validation(t *testing.T) {
	mockRepo := new(MockPartRepository)
	svc := newEdgeTestService(mockRepo, nil)

	negQty := int32(-1)
	_, err := svc.BulkUpdateParts(context.Background(), &partsv1.BulkUpdatePartsRequest{
		Scope: &partsv1.BulkUpdateScope{
			Type: partsv1.BulkScopeType_BULK_SCOPE_TYPE_IDS,
			Ids:  []int64{1},
		},
		Operations: &partsv1.BulkFieldOperations{Quantity: &negQty},
	})
	require.ErrorIs(t, err, domain.ErrValidation)

	_, err = svc.BulkUpdateParts(context.Background(), &partsv1.BulkUpdatePartsRequest{
		Scope: &partsv1.BulkUpdateScope{
			Type: partsv1.BulkScopeType_BULK_SCOPE_TYPE_IDS,
			Ids:  []int64{1},
		},
		Operations: &partsv1.BulkFieldOperations{
			Price: &partsv1.BulkPriceOperation{Mode: partsv1.PriceOperationMode_PRICE_OPERATION_MODE_SET, Value: -50},
		},
	})
	require.ErrorIs(t, err, domain.ErrValidation)

	_, err = svc.BulkUpdateParts(context.Background(), &partsv1.BulkUpdatePartsRequest{
		Scope: &partsv1.BulkUpdateScope{
			Type: partsv1.BulkScopeType_BULK_SCOPE_TYPE_IDS,
			Ids:  []int64{1},
		},
		Operations: &partsv1.BulkFieldOperations{
			Price: &partsv1.BulkPriceOperation{Mode: partsv1.PriceOperationMode_PRICE_OPERATION_MODE_PERCENT, Value: -120},
		},
	})
	require.ErrorIs(t, err, domain.ErrValidation)

	// Legacy parts validation via ProcessPartUpdates
	_, err = svc.BulkUpdateParts(context.Background(), &partsv1.BulkUpdatePartsRequest{
		Parts: []*partsv1.BulkUpdatePartData{
			{Id: 10, Fields: map[string]string{"price": "-10"}},
		},
	})
	require.ErrorIs(t, err, domain.ErrValidation)

	// Negative offset discount is permitted and clamped in SQL
	offsetReq := &partsv1.BulkUpdatePartsRequest{
		Scope: &partsv1.BulkUpdateScope{
			Type: partsv1.BulkScopeType_BULK_SCOPE_TYPE_IDS,
			Ids:  []int64{1},
		},
		Operations: &partsv1.BulkFieldOperations{
			Price: &partsv1.BulkPriceOperation{Mode: partsv1.PriceOperationMode_PRICE_OPERATION_MODE_OFFSET, Value: -500},
		},
	}
	mockRepo.On("BulkUpdateWithProto", mock.Anything, offsetReq, mock.Anything).Return([]domain.Part{{PartCore: domain.PartCore{ID: 1}}}, nil).Once()
	updated, err := svc.BulkUpdateParts(context.Background(), offsetReq)
	require.NoError(t, err)
	assert.Equal(t, 1, updated)
	mockRepo.AssertExpectations(t)
}

func TestBulkDeletePartsWithProto_RequiresConfirmationForEmptyFilter(t *testing.T) {
	mockRepo := new(MockPartRepository)
	svc := newEdgeTestService(mockRepo, nil)

	_, err := svc.BulkDeletePartsWithProto(context.Background(), &partsv1.BulkDeletePartsRequest{
		Scope: &partsv1.BulkUpdateScope{
			Type: partsv1.BulkScopeType_BULK_SCOPE_TYPE_FILTER,
		},
	})
	require.ErrorIs(t, err, ErrEntireCatalogConfirmationRequired)
}

func TestDefectReportDedupKey_DiffersBySelectedParts(t *testing.T) {
	reqA := &catalog.DefectReportRequest{
		SellerID: 10,
		Brand:    "Toyota",
		Model:    "Camry",
		Year:     2018,
		SelectedParts: []catalog.DefectReportPart{
			{Name: "Капот", Category: "Кузов", Quantity: 1, Price: 15000},
		},
	}
	reqB := &catalog.DefectReportRequest{
		SellerID: 10,
		Brand:    "Toyota",
		Model:    "Camry",
		Year:     2018,
		SelectedParts: []catalog.DefectReportPart{
			{Name: "Бампер", Category: "Кузов", Quantity: 1, Price: 12000},
		},
	}

	assert.NotEqual(t, defectReportDedupKey(reqA), defectReportDedupKey(reqB))
}

func TestDeleteZeroQuantityPartsBySupplier_CleansUpPhotoFiles(t *testing.T) {
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	require.NoError(t, os.MkdirAll("./uploads", 0755))
	p1 := "./uploads/sup_part_1.jpg"
	p2 := "./uploads/sup_part_2.jpg"
	require.NoError(t, os.WriteFile(p1, []byte("img1"), 0644))
	require.NoError(t, os.WriteFile(p2, []byte("img2"), 0644))

	repo := &supplierPhotoDeleterRepo{
		deletedIDs:    []int64{101, 102},
		deletedPhotos: []domain.StringArray{{"/uploads/sup_part_1.jpg"}, {"/uploads/sup_part_2.jpg"}},
	}
	repo.On("GetTotalEarnings", mock.Anything).Return(0.0, nil).Maybe()
	svc := NewInventoryService(repo, nil, &config.Config{}, nil)

	count, err := svc.DeleteZeroQuantityPartsBySupplier(context.Background(), "SUP-42")
	require.NoError(t, err)
	assert.Equal(t, int64(2), count)
	assert.Equal(t, "SUP-42", repo.deletedSupplier)

	_, err = os.Stat(p1)
	assert.True(t, os.IsNotExist(err))
	_, err = os.Stat(p2)
	assert.True(t, os.IsNotExist(err))
}

func TestDeletePhotoFile_PathTraversalProtection(t *testing.T) {
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	require.NoError(t, os.MkdirAll("./uploads", 0755))
	validFile := filepath.Join("./uploads", "ok.jpg")
	require.NoError(t, os.WriteFile(validFile, []byte("ok"), 0644))

	secretFile := filepath.Join(tmpDir, "secret.txt")
	require.NoError(t, os.WriteFile(secretFile, []byte("keep"), 0644))

	for _, bad := range []string{"/../../etc/passwd", "../secret.txt", "/uploads/../secret.txt", "//etc/passwd", "/uploads/."} {
		err := DeletePhotoFile(bad)
		require.ErrorIs(t, err, domain.ErrValidation, "path %q should be rejected", bad)
	}

	// Внешние URL и пустые строки безопасно игнорируются
	assert.NoError(t, DeletePhotoFile(""))
	assert.NoError(t, DeletePhotoFile("https://cdn.example.com/a.jpg"))

	// Валидный файл внутри uploads удаляется
	require.NoError(t, DeletePhotoFile("/uploads/ok.jpg"))
	_, err := os.Stat(validFile)
	assert.True(t, os.IsNotExist(err))

	// Файл вне uploads нетронут
	_, err = os.Stat(secretFile)
	assert.NoError(t, err)
}

func TestDeletePhoto_DeletesDiskFilesOnlyAfterDBCommit(t *testing.T) {
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	require.NoError(t, os.MkdirAll("./uploads", 0755))
	diskFile := filepath.Join("./uploads", "keep_on_err.jpg")
	require.NoError(t, os.WriteFile(diskFile, []byte("img"), 0644))

	repo := &threadSafePhotoRepo{
		part: domain.Part{
			PartCore: domain.PartCore{
				ID:     7,
				Photos: domain.StringArray{"/uploads/keep_on_err.jpg"},
			},
		},
		updateErr: errors.New("db connection lost"),
	}

	err := DeletePhoto(context.Background(), 7, "/uploads/keep_on_err.jpg", repo)
	require.Error(t, err)
	_, statErr := os.Stat(diskFile)
	assert.NoError(t, statErr, "file on disk MUST NOT be removed if DB update failed")

	// Missing part maps to ErrPartNotFound
	err = DeletePhoto(context.Background(), 999, "", repo)
	require.ErrorIs(t, err, domain.ErrPartNotFound)

	// After DB error clears, deletion commits DB and cleans up file
	repo.updateErr = nil
	err = DeletePhoto(context.Background(), 7, "/uploads/keep_on_err.jpg", repo)
	require.NoError(t, err)
	assert.Empty(t, repo.part.Photos)
	_, statErr = os.Stat(diskFile)
	assert.True(t, os.IsNotExist(statErr))
}

func TestSavePhotoFromBytes_ConcurrentUploadsNoLostUpdates(t *testing.T) {
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	repo := &threadSafePhotoRepo{
		part: domain.Part{PartCore: domain.PartCore{ID: 55}},
	}
	imgData := minimalPNGBytes(t)

	var wg sync.WaitGroup
	paths := make([]string, 2)
	errs := make([]error, 2)

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			paths[idx], errs[idx] = SavePhotoFromBytes(context.Background(), 55, imgData, repo)
		}(i)
	}
	wg.Wait()

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	assert.NotEqual(t, paths[0], paths[1])
	assert.Len(t, repo.part.Photos, 2)
	assert.Contains(t, repo.part.Photos, paths[0])
	assert.Contains(t, repo.part.Photos, paths[1])
}

func TestGetInventoryWithCount_StaleElasticsearchDocsPaginationAndTotal(t *testing.T) {
	t.Run("single page adjusts total when stale docs are filtered by PG", func(t *testing.T) {
		mockRepo := new(MockPartRepository)
		mockES := new(MockElasticsearchClient)
		svc := newEdgeTestService(mockRepo, mockES)

		validPart := domain.Part{PartCore: domain.PartCore{ID: 1, Name: "Фара", Quantity: 1}}
		mockES.On("SearchParts", mock.Anything, mock.Anything, ([]any)(nil), 11).Return([]search.SearchHit{
			{Part: search.ElasticsearchPart{ID: 1}, Sort: []any{float64(2), int64(1)}},
			{Part: search.ElasticsearchPart{ID: 2}, Sort: []any{float64(1), int64(2)}},
		}, int64(2), nil).Once()
		mockRepo.On("FindWithFilters", mock.Anything, mock.Anything, int64(0), 0).Return([]domain.Part{validPart}, nil).Once()

		page, err := svc.GetInventoryWithCount(context.Background(), domain.InventoryQueryParams{Search: "Фара", Limit: 10})
		require.NoError(t, err)
		assert.Len(t, page.Parts, 1)
		assert.Equal(t, int64(1), page.Total)
		assert.False(t, page.HasMore)
		mockES.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
	})

	t.Run("underfilled page refills via search_after and subtracts stale hits", func(t *testing.T) {
		mockRepo := new(MockPartRepository)
		mockES := new(MockElasticsearchClient)
		svc := newEdgeTestService(mockRepo, mockES)

		p1 := domain.Part{PartCore: domain.PartCore{ID: 10, Name: "Капот 1", Quantity: 1}}
		p3 := domain.Part{PartCore: domain.PartCore{ID: 12, Name: "Капот 3", Quantity: 1}}

		// Batch 1 (need 2 => searchSize 3): returns 3 hits (10, 11, 12), totalES=3; 11 is stale in PG.
		mockES.On("SearchParts", mock.Anything, mock.Anything, ([]any)(nil), 3).Return([]search.SearchHit{
			{Part: search.ElasticsearchPart{ID: 10}, Sort: []any{float64(3), int64(10)}},
			{Part: search.ElasticsearchPart{ID: 11}, Sort: []any{float64(2), int64(11)}},
			{Part: search.ElasticsearchPart{ID: 12}, Sort: []any{float64(1), int64(12)}},
		}, int64(3), nil).Once()
		mockRepo.On("FindWithFilters", mock.Anything, mock.MatchedBy(func(f map[string]interface{}) bool {
			ids, ok := f["ids_in"].([]int64)
			return ok && len(ids) == 2 && ids[0] == 10 && ids[1] == 11
		}), int64(0), 0).Return([]domain.Part{p1}, nil).Once()

		// Batch 2 (need 1 => searchSize 2, after [2, 11]): returns 1 hit (12) and no more.
		mockES.On("SearchParts", mock.Anything, mock.Anything, []any{float64(2), int64(11)}, 2).Return([]search.SearchHit{
			{Part: search.ElasticsearchPart{ID: 12}, Sort: []any{float64(1), int64(12)}},
		}, int64(3), nil).Once()
		mockRepo.On("FindWithFilters", mock.Anything, mock.MatchedBy(func(f map[string]interface{}) bool {
			ids, ok := f["ids_in"].([]int64)
			return ok && len(ids) == 1 && ids[0] == 12
		}), int64(0), 0).Return([]domain.Part{p3}, nil).Once()

		page, err := svc.GetInventoryWithCount(context.Background(), domain.InventoryQueryParams{Search: "Капот", Limit: 2})
		require.NoError(t, err)
		require.Len(t, page.Parts, 2)
		assert.Equal(t, int64(10), page.Parts[0].ID)
		assert.Equal(t, int64(12), page.Parts[1].ID)
		assert.Equal(t, int64(2), page.Total)
		assert.False(t, page.HasMore)
		mockES.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
	})
}
