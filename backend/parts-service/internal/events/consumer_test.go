package events

import (
	"context"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	partsv1 "avtoplaneta/gen/parts/v1"
	"avtoplaneta/pkg/constants"
	"avtoplaneta/pkg/redisstream"
	"parts-service/internal/domain"
)

type mockInventoryService struct {
	updatedEarnings  float64
	lastOrderID      int64
	reversedOrderIDs []int64
	renamedSellerID  int64
	renamedName      string
	getPartCalls     int
	partByID         *domain.Part
}

func (m *mockInventoryService) GetInventory(context.Context, domain.InventoryQueryParams) ([]domain.Part, error) {
	return nil, nil
}
func (m *mockInventoryService) GetInventoryWithCount(context.Context, domain.InventoryQueryParams) (domain.InventoryPage, error) {
	return domain.InventoryPage{}, nil
}
func (m *mockInventoryService) AddPart(context.Context, *domain.Part) (*domain.Part, error) {
	return nil, nil
}
func (m *mockInventoryService) AddPartsBatch(context.Context, []domain.Part) ([]domain.Part, error) {
	return nil, nil
}
func (m *mockInventoryService) UpdatePart(context.Context, int64, map[string]interface{}) error {
	return nil
}
func (m *mockInventoryService) DeletePart(context.Context, int64) error         { return nil }
func (m *mockInventoryService) MarkPartForDeletion(context.Context, int64) error { return nil }
func (m *mockInventoryService) CleanupExpiredParts(context.Context, time.Time) error {
	return nil
}
func (m *mockInventoryService) GetStatistics(context.Context) (domain.InventoryStatistics, error) {
	return domain.InventoryStatistics{}, nil
}
func (m *mockInventoryService) InventoryVersion(context.Context) (string, error)  { return "", nil }
func (m *mockInventoryService) StatisticsVersion(context.Context) (string, error) { return "", nil }
func (m *mockInventoryService) RenameSeller(_ context.Context, id int64, name string) ([]domain.Part, error) {
	m.renamedSellerID = id
	m.renamedName = name
	return nil, nil
}
func (m *mockInventoryService) PartsForExport(context.Context) ([]domain.Part, error) {
	return nil, nil
}
func (m *mockInventoryService) BulkDeleteParts(context.Context, []int64) error { return nil }
func (m *mockInventoryService) BulkDeletePartsWithProto(context.Context, *partsv1.BulkDeletePartsRequest) (int, error) {
	return 0, nil
}
func (m *mockInventoryService) DuplicatePart(context.Context, int64) (*domain.Part, error) {
	return nil, nil
}
func (m *mockInventoryService) BulkUpdateParts(context.Context, *partsv1.BulkUpdatePartsRequest) (int, error) {
	return 0, nil
}
func (m *mockInventoryService) DeleteZeroQuantityPartsBySupplier(context.Context, string) (int64, error) {
	return 0, nil
}
func (m *mockInventoryService) GetSupplierCodes(context.Context) ([]string, error) { return nil, nil }
func (m *mockInventoryService) GetNextSupplierCode(context.Context) (string, error) { return "1", nil }
func (m *mockInventoryService) PeekNextSupplierCode(context.Context) (string, error) { return "1", nil }
func (m *mockInventoryService) GetShelves(context.Context) ([]domain.Shelf, error) { return nil, nil }
func (m *mockInventoryService) CreateShelf(context.Context, string) (*domain.Shelf, error) {
	return nil, nil
}
func (m *mockInventoryService) DeleteShelf(context.Context, int64) error { return nil }
func (m *mockInventoryService) UploadPartPhoto(context.Context, int64, *gin.Context) (string, error) {
	return "", nil
}
func (m *mockInventoryService) DeletePartPhoto(context.Context, int64, string) error { return nil }
func (m *mockInventoryService) SavePhotoFromBytes(context.Context, int64, []byte) (string, error) {
	return "", nil
}
func (m *mockInventoryService) GetPartByID(context.Context, int64) (*domain.Part, error) {
	m.getPartCalls++
	return m.partByID, nil
}
func (m *mockInventoryService) DecreasePartQuantity(context.Context, int64, int, string) error {
	return nil
}
func (m *mockInventoryService) IncreasePartQuantity(context.Context, int64, int, string) error {
	return nil
}
func (m *mockInventoryService) EnsureOrderStockDeducted(context.Context, int64, []domain.OrderStockItem) (int, error) {
	return 0, nil
}
func (m *mockInventoryService) GetTotalEarnings(context.Context) (float64, error) {
	return m.updatedEarnings, nil
}
func (m *mockInventoryService) UpdateEarnings(_ context.Context, amount float64) error {
	m.updatedEarnings += amount
	return nil
}
func (m *mockInventoryService) UpdateEarningsForOrder(_ context.Context, orderID int64, amount float64) error {
	m.lastOrderID = orderID
	m.updatedEarnings += amount
	return nil
}
func (m *mockInventoryService) ReverseEarningsForOrder(_ context.Context, orderID int64) error {
	m.reversedOrderIDs = append(m.reversedOrderIDs, orderID)
	return nil
}
func (m *mockInventoryService) ReindexAllParts(context.Context) error { return nil }
func (m *mockInventoryService) SetMonthlySalesProvider(func(context.Context) ([]domain.MonthlySales, error)) {
}

func TestProcessMessageOrderCompleted(t *testing.T) {
	svc := &mockInventoryService{}
	consumer := &RedisEventConsumer{
		service: svc,
	}

	msg := redis.XMessage{
		ID: "1-0",
		Values: map[string]interface{}{
			"type":     "order_completed",
			"order_id": "123",
			"amount":   "450.50",
		},
	}

	err := consumer.processMessage(context.Background(), msg)
	require.NoError(t, err)
	require.Equal(t, int64(123), svc.lastOrderID)
	require.Equal(t, 450.50, svc.updatedEarnings)
}

func TestProcessMessageOrderReversed(t *testing.T) {
	svc := &mockInventoryService{}
	consumer := &RedisEventConsumer{
		service: svc,
	}

	// Незавершённый заказ не откатывает выручку
	err := consumer.processMessage(context.Background(), redis.XMessage{
		ID: "1-1",
		Values: map[string]interface{}{
			"type":          constants.EventOrderDeleted,
			"order_id":      "10",
			"was_completed": "false",
		},
	})
	require.NoError(t, err)
	require.Empty(t, svc.reversedOrderIDs)

	// Завершённый отменённый/удалённый заказ откатывает выручку
	err = consumer.processMessage(context.Background(), redis.XMessage{
		ID: "1-2",
		Values: map[string]interface{}{
			"type":          constants.EventOrderCancelled,
			"order_id":      "20",
			"was_completed": "true",
		},
	})
	require.NoError(t, err)
	require.Equal(t, []int64{20}, svc.reversedOrderIDs)
}

func TestProcessMessageSellerRenamed(t *testing.T) {
	svc := &mockInventoryService{}
	consumer := &RedisEventConsumer{
		service: svc,
	}

	msg := redis.XMessage{
		ID: "2-0",
		Values: map[string]interface{}{
			"type":      "seller_renamed",
			"seller_id": "42",
			"name":      "New Seller Name",
		},
	}

	err := consumer.processMessage(context.Background(), msg)
	require.NoError(t, err)
	require.Equal(t, int64(42), svc.renamedSellerID)
	require.Equal(t, "New Seller Name", svc.renamedName)
}

func TestProcessMessageOutboxSourceSkipped(t *testing.T) {
	svc := &mockInventoryService{}
	consumer := &RedisEventConsumer{
		service: svc,
	}

	err := consumer.processMessage(context.Background(), redis.XMessage{
		ID: "5-0",
		Values: map[string]interface{}{
			"type":    constants.EventPartIndexRequested,
			"part_id": "101",
			"source":  "outbox",
		},
	})
	require.NoError(t, err)
	require.Equal(t, 0, svc.getPartCalls)

	err = consumer.processMessage(context.Background(), redis.XMessage{
		ID: "6-0",
		Values: map[string]interface{}{
			"type":    constants.EventPartDeleteRequested,
			"part_id": "101",
			"source":  "outbox",
		},
	})
	require.NoError(t, err)
}

func TestProcessMessagePartIndexRequested_SoldPartSkippedWithoutError(t *testing.T) {
	svc := &mockInventoryService{
		partByID: &domain.Part{
			PartCore: domain.PartCore{
				ID:       777,
				Name:     "Проданная деталь",
				Quantity: constants.PartQuantitySold,
			},
		},
	}
	consumer := &RedisEventConsumer{
		service: svc,
	}

	err := consumer.processMessage(context.Background(), redis.XMessage{
		ID: "7-0",
		Values: map[string]interface{}{
			"type":    constants.EventPartIndexRequested,
			"part_id": "777",
		},
	})
	require.NoError(t, err)
	require.Equal(t, 1, svc.getPartCalls)
}

func TestProcessMessageUnknownAndIgnored(t *testing.T) {
	consumer := &RedisEventConsumer{}

	err := consumer.processMessage(context.Background(), redis.XMessage{
		ID: "3-0",
		Values: map[string]interface{}{
			"type": "unknown_type",
		},
	})
	require.NoError(t, err)

	err = consumer.processMessage(context.Background(), redis.XMessage{
		ID: "4-0",
		Values: map[string]interface{}{
			"type": "defect_report_created",
		},
	})
	require.NoError(t, err)
}

func TestProcessMessagePoisonPillsReturnPermanent(t *testing.T) {
	consumer := &RedisEventConsumer{service: &mockInventoryService{}}

	cases := []struct {
		name   string
		values map[string]interface{}
	}{
		{
			name:   "missing type",
			values: map[string]interface{}{"order_id": "1"},
		},
		{
			name:   "order_completed missing order_id",
			values: map[string]interface{}{"type": constants.EventOrderCompleted, "amount": "10"},
		},
		{
			name:   "order_completed invalid order_id",
			values: map[string]interface{}{"type": constants.EventOrderCompleted, "order_id": "bad", "amount": "10"},
		},
		{
			name:   "order_completed invalid amount",
			values: map[string]interface{}{"type": constants.EventOrderCompleted, "order_id": "10", "amount": "NaN-bad"},
		},
		{
			name:   "seller_renamed invalid payload",
			values: map[string]interface{}{"type": constants.EventSellerRenamed, "seller_id": "0", "name": ""},
		},
		{
			name:   "part_index_requested invalid part_id",
			values: map[string]interface{}{"type": constants.EventPartIndexRequested, "part_id": "xyz"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := consumer.processMessage(context.Background(), redis.XMessage{
				ID:     "9-0",
				Values: tc.values,
			})
			require.Error(t, err)
			require.True(t, redisstream.IsPermanent(err))
		})
	}
}
