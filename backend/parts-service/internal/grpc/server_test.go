package grpc

import (
	"context"
	"net/url"
	"testing"
	"time"

	partsv1 "avtoplaneta/gen/parts/v1"
	"github.com/gin-gonic/gin"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/grpc-ecosystem/grpc-gateway/v2/utilities"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"parts-service/internal/catalog"
	"parts-service/internal/domain"
	"parts-service/internal/service"
)

type inventoryParamsCaptureService struct {
	params        domain.InventoryQueryParams
	parts         []domain.Part
	err           error
	decreaseErr   error
	increaseErr   error
	totalEarnings float64
}

func (s *inventoryParamsCaptureService) GetInventory(_ context.Context, params domain.InventoryQueryParams) ([]domain.Part, error) {
	s.params = params
	return []domain.Part{{
		PartCore:           domain.PartCore{ID: 1, Name: "Test"},
		PartSpecifications: domain.PartSpecifications{CarReleasePeriod: "2001-2007"},
	}}, nil
}

func (s *inventoryParamsCaptureService) GetInventoryWithCount(_ context.Context, params domain.InventoryQueryParams) (domain.InventoryPage, error) {
	s.params = params
	if s.err != nil {
		return domain.InventoryPage{}, s.err
	}
	return domain.InventoryPage{
		Parts: []domain.Part{{
			PartCore:           domain.PartCore{ID: 1, Name: "Test"},
			PartSpecifications: domain.PartSpecifications{CarReleasePeriod: "2001-2007"},
		}},
		Total:      1,
		Limit:      params.Limit,
		NextCursor: "next-cursor-token",
		HasMore:    true,
	}, nil
}

func (s *inventoryParamsCaptureService) AddPart(_ context.Context, part *domain.Part) (*domain.Part, error) {
	copyOfPart := *part
	copyOfPart.ID = int64(len(s.parts) + 1)
	s.parts = append(s.parts, copyOfPart)
	return &copyOfPart, nil
}

func (s *inventoryParamsCaptureService) DuplicatePart(_ context.Context, id int64) (*domain.Part, error) {
	for _, p := range s.parts {
		if p.ID == id {
			dup := p
			dup.ID = int64(len(s.parts) + 1)
			dup.Photos = []string{}
			dup.Photo = ""
			s.parts = append(s.parts, dup)
			return &dup, nil
		}
	}
	return nil, domain.ErrPartNotFound
}

func (s *inventoryParamsCaptureService) snapshot() []domain.Part {
	return append([]domain.Part(nil), s.parts...)
}

func (s *inventoryParamsCaptureService) AddPartsBatch(_ context.Context, parts []domain.Part) ([]domain.Part, error) {
	for i := range parts {
		parts[i].ID = int64(len(s.parts) + 1)
		s.parts = append(s.parts, parts[i])
	}
	return parts, nil
}

func (s *inventoryParamsCaptureService) UpdatePart(context.Context, int64, map[string]interface{}) error {
	return nil
}
func (s *inventoryParamsCaptureService) DeletePart(context.Context, int64) error            { return nil }
func (s *inventoryParamsCaptureService) MarkPartForDeletion(context.Context, int64) error   { return nil }
func (s *inventoryParamsCaptureService) CleanupExpiredParts(context.Context, time.Time) error {
	return nil
}
func (s *inventoryParamsCaptureService) GetStatistics(context.Context) (domain.InventoryStatistics, error) {
	return domain.InventoryStatistics{}, nil
}
func (s *inventoryParamsCaptureService) InventoryVersion(context.Context) (string, error) {
	return "", nil
}
func (s *inventoryParamsCaptureService) StatisticsVersion(context.Context) (string, error) {
	return "", nil
}
func (s *inventoryParamsCaptureService) RenameSeller(context.Context, int64, string) ([]domain.Part, error) {
	return nil, nil
}
func (s *inventoryParamsCaptureService) PartsForExport(context.Context) ([]domain.Part, error) {
	return nil, nil
}
func (s *inventoryParamsCaptureService) BulkDeleteParts(context.Context, []int64) error { return nil }
func (s *inventoryParamsCaptureService) BulkDeletePartsWithProto(context.Context, *partsv1.BulkDeletePartsRequest) (int, error) {
	return 0, nil
}
func (s *inventoryParamsCaptureService) BulkUpdateParts(context.Context, *partsv1.BulkUpdatePartsRequest) (int, error) {
	return 0, nil
}
func (s *inventoryParamsCaptureService) DeleteZeroQuantityPartsBySupplier(context.Context, string) (int64, error) {
	return 0, nil
}
func (s *inventoryParamsCaptureService) GetSupplierCodes(context.Context) ([]string, error) {
	return nil, nil
}
func (s *inventoryParamsCaptureService) GetNextSupplierCode(context.Context) (string, error) {
	return "1", nil
}
func (s *inventoryParamsCaptureService) PeekNextSupplierCode(context.Context) (string, error) {
	return "1", nil
}
func (s *inventoryParamsCaptureService) GetShelves(context.Context) ([]domain.Shelf, error) {
	return nil, nil
}
func (s *inventoryParamsCaptureService) CreateShelf(context.Context, string) (*domain.Shelf, error) {
	return nil, nil
}
func (s *inventoryParamsCaptureService) DeleteShelf(context.Context, int64) error { return nil }
func (s *inventoryParamsCaptureService) UploadPartPhoto(context.Context, int64, *gin.Context) (string, error) {
	return "", nil
}
func (s *inventoryParamsCaptureService) DeletePartPhoto(context.Context, int64, string) error {
	return nil
}
func (s *inventoryParamsCaptureService) SavePhotoFromBytes(context.Context, int64, []byte) (string, error) {
	return "", nil
}
func (s *inventoryParamsCaptureService) GetPartByID(context.Context, int64) (*domain.Part, error) {
	return nil, nil
}
func (s *inventoryParamsCaptureService) DecreasePartQuantity(context.Context, int64, int, string) error {
	return s.decreaseErr
}
func (s *inventoryParamsCaptureService) IncreasePartQuantity(context.Context, int64, int, string) error {
	return s.increaseErr
}
func (s *inventoryParamsCaptureService) EnsureOrderStockDeducted(context.Context, int64, []domain.OrderStockItem) (int, error) {
	return 0, s.decreaseErr
}
func (s *inventoryParamsCaptureService) GetTotalEarnings(context.Context) (float64, error) {
	return s.totalEarnings, nil
}
func (s *inventoryParamsCaptureService) UpdateEarnings(_ context.Context, amount float64) error {
	s.totalEarnings += amount
	return nil
}
func (s *inventoryParamsCaptureService) UpdateEarningsForOrder(_ context.Context, _ int64, amount float64) error {
	s.totalEarnings += amount
	return nil
}
func (s *inventoryParamsCaptureService) ReverseEarningsForOrder(context.Context, int64) error {
	return nil
}
func (s *inventoryParamsCaptureService) ReindexAllParts(context.Context) error { return nil }
func (s *inventoryParamsCaptureService) SetMonthlySalesProvider(func(context.Context) ([]domain.MonthlySales, error)) {
}

func TestPartsGRPCServerGetInventoryForwardsEveryFilter(t *testing.T) {
	service := &inventoryParamsCaptureService{}
	server := NewPartsGRPCServer(service, nil)

	response, err := server.GetInventory(context.Background(), &partsv1.GetInventoryRequest{
		Search:             "search",
		Category:           "category",
		Brand:              "brand",
		Model:              "model",
		Location:           "location",
		Address:            "address",
		Salesman:           "salesman",
		Status:             "true",
		HasPhoto:           "with",
		Number:             "number",
		OemCode:            "oem",
		Vin:                "vin",
		BodyBrand:          "body",
		EngineBrand:        "engine",
		CarReleaseDate:     "2004",
		CarReleasePeriod:   "2001-2007",
		Transmission:       "АКПП",
		Drive:              "Полный",
		Condition:          "Б/у",
		Manufacturer:       "manufacturer",
		Defect:             "defect",
		Color:              "color",
		MinPrice:           "100",
		MaxPrice:           "200",
		MinQuantity:        "1",
		MaxQuantity:        "2",
		FrontRear:          "Передний",
		LeftRight:          "Левый",
		TopBottom:          "Верхний",
		ManufacturerCode:   "manufacturer-code",
		SupplierCode:       "supplier-code",
		TransmissionModel:  "U660E",
		WearPercentage:     "10",
		Season:             "Зима",
		Diameter:           "17",
		Width:              "225",
		Profile:            "55",
		TireQuantity:       "4",
		Drilling:           "5x114.3",
		Offset:             "45",
		CenterHoleDiameter: "60.1",
		TireModel:          "model-name",
		Cursor:             "cursor-2",
		Limit:              100,
	})
	require.NoError(t, err)

	require.Equal(t, domain.InventoryQueryParams{
		Search:             "search",
		Category:           "category",
		Brand:              "brand",
		Model:              "model",
		Location:           "location",
		Address:            "address",
		Salesman:           "salesman",
		Status:             "true",
		HasPhoto:           "with",
		Number:             "number",
		OEMCode:            "oem",
		VIN:                "vin",
		BodyBrand:          "body",
		EngineBrand:        "engine",
		CarReleaseDate:     "2004",
		CarReleasePeriod:   "2001-2007",
		Transmission:       "АКПП",
		Drive:              "Полный",
		Condition:          "Б/у",
		Manufacturer:       "manufacturer",
		Defect:             "defect",
		Color:              "color",
		MinPrice:           "100",
		MaxPrice:           "200",
		MinQuantity:        "1",
		MaxQuantity:        "2",
		FrontRear:          "Передний",
		LeftRight:          "Левый",
		TopBottom:          "Верхний",
		ManufacturerCode:   "manufacturer-code",
		SupplierCode:       "supplier-code",
		TransmissionModel:  "U660E",
		WearPercentage:     "10",
		Season:             "Зима",
		Diameter:           "17",
		Width:              "225",
		Profile:            "55",
		TireQuantity:       "4",
		Drilling:           "5x114.3",
		Offset:             "45",
		CenterHoleDiameter: "60.1",
		TireModel:          "model-name",
		Cursor:             "cursor-2",
		Limit:              100,
	}, service.params)
	require.Len(t, response.GetParts(), 1)
	require.Equal(t, "2001-2007", response.GetParts()[0].GetCarReleasePeriod())
	require.Equal(t, "next-cursor-token", response.GetNextCursor())
	require.True(t, response.GetHasMore())
}

func TestPartsGRPCServerGetInventoryInvalidCursor(t *testing.T) {
	svc := &inventoryParamsCaptureService{
		err: domain.NewDomainError(domain.ErrValidation, "некорректный курсор пагинации"),
	}
	server := NewPartsGRPCServer(svc, nil)

	_, err := server.GetInventory(context.Background(), &partsv1.GetInventoryRequest{
		Cursor: "bad-cursor",
	})
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok)
	require.Equal(t, codes.InvalidArgument, st.Code())
}

func TestPartsGRPCServerDecreaseQuantityErrorMappingAndUpdateEarningsTotal(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantCode codes.Code
	}{
		{"invalid_amount", domain.ErrInvalidStockAmount, codes.InvalidArgument},
		{"not_found", domain.ErrPartNotFound, codes.NotFound},
		{"insufficient", domain.ErrInsufficientQuantity, codes.FailedPrecondition},
		{"marked_for_deletion", domain.ErrPartMarkedForDeletion, codes.FailedPrecondition},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &inventoryParamsCaptureService{decreaseErr: tc.err}
			srv := NewPartsGRPCServer(svc, nil)
			_, err := srv.DecreasePartQuantity(context.Background(), &partsv1.DecreasePartQuantityRequest{
				Id: 1, Amount: 1, OperationId: "op-1",
			})
			require.Error(t, err)
			require.Equal(t, tc.wantCode, status.Code(err))
		})
	}

	svc := &inventoryParamsCaptureService{totalEarnings: 1000}
	srv := NewPartsGRPCServer(svc, nil)
	resp, err := srv.UpdateEarnings(context.Background(), &partsv1.UpdateEarningsRequest{Amount: 250})
	require.NoError(t, err)
	require.Equal(t, 1250.0, resp.GetTotalEarnings())
}

func TestInventoryGatewayContractAcceptsAdvancedQueryParameters(t *testing.T) {
	request := &partsv1.GetInventoryRequest{}
	err := runtime.PopulateQueryParameters(request, url.Values{
		"car_release_period":   {"2001-2007"},
		"transmission":         {"АКПП"},
		"transmission_model":   {"U660E"},
		"manufacturer_code":    {"M-1"},
		"center_hole_diameter": {"60.1"},
		"hasPhoto":             {"with"},
		"cursor":               {"abc-cursor"},
	}, &utilities.DoubleArray{})
	require.NoError(t, err)
	require.Equal(t, "2001-2007", request.GetCarReleasePeriod())
	require.Equal(t, "АКПП", request.GetTransmission())
	require.Equal(t, "U660E", request.GetTransmissionModel())
	require.Equal(t, "M-1", request.GetManufacturerCode())
	require.Equal(t, "60.1", request.GetCenterHoleDiameter())
	require.Equal(t, "with", request.GetHasPhoto())
	require.Equal(t, "abc-cursor", request.GetCursor())
}

func TestPartsGRPCServerAddPartKeepsCarReleasePeriod(t *testing.T) {
	service := &inventoryParamsCaptureService{}
	server := NewPartsGRPCServer(service, nil)

	created, err := server.AddPart(context.Background(), &partsv1.AddPartRequest{
		Name:             "Test part",
		CarReleasePeriod: "2001-2007",
	})
	require.NoError(t, err)
	require.Equal(t, "2001-2007", created.GetPart().GetCarReleasePeriod())
	require.Equal(t, "2001-2007", service.snapshot()[0].CarReleasePeriod)
}

func TestPartsGRPCServerQueuesPreparedDefectReport(t *testing.T) {
	mockSvc := &inventoryParamsCaptureService{}
	cat, err := catalog.LoadPartCatalog()
	require.NoError(t, err)
	server := NewPartsGRPCServer(mockSvc, service.NewDefectReportWorkflow(cat, mockSvc))

	response, err := server.CreateDefectReport(context.Background(), &partsv1.CreateDefectReportRequest{
		Brand:             "Toyota",
		Model:             "Camry",
		Year:              "2015",
		Vin:               "TESTVIN",
		CarReleasePeriod:  "2011-2017",
		BodyBrand:         "XV50",
		EngineBrand:       "2AR-FE",
		Transmission:      "АКПП",
		TransmissionModel: "U660E",
		Drive:             "Передний",
		SelectedParts: []*partsv1.DefectReportPart{{
			Name:     "Бампер",
			Category: "Кузов снаружи",
		}},
	})
	require.NoError(t, err)
	require.EqualValues(t, 1, response.GetPartsQueued())
	require.NotEmpty(t, response.GetMessage())
	created := mockSvc.snapshot()
	require.Len(t, created, 1, "gRPC adapter must create parts directly via service")

	part := created[0]
	require.Equal(t, "TESTVIN", part.VIN)
	require.Equal(t, "2015", part.CarReleaseDate)
	require.Equal(t, "2011-2017", part.CarReleasePeriod)
	require.Equal(t, "XV50", part.BodyBrand)
	require.Equal(t, "2AR-FE", part.EngineBrand)
	require.Equal(t, "АКПП", part.Transmission)
	require.Equal(t, "U660E", part.TransmissionModel)
	require.Equal(t, "Передний", part.Drive)
}

func TestPartsGRPCServerDuplicatePart(t *testing.T) {
	svc := &inventoryParamsCaptureService{}
	server := NewPartsGRPCServer(svc, nil)

	created, err := server.AddPart(context.Background(), &partsv1.AddPartRequest{
		Name:  "Test duplicate part",
		Brand: "Toyota",
		Model: "Camry",
	})
	require.NoError(t, err)

	dup, err := server.DuplicatePart(context.Background(), &partsv1.DuplicatePartRequest{
		Id: created.GetPart().GetId(),
	})
	require.NoError(t, err)
	require.NotEqual(t, created.GetPart().GetId(), dup.GetPart().GetId())
	require.Equal(t, created.GetPart().GetName(), dup.GetPart().GetName())
	require.Empty(t, dup.GetPart().GetPhotos())
}

func TestPartsGRPCServerEnsureOrderStockDeducted(t *testing.T) {
	t.Run("Success", func(t *testing.T) {
		svc := &inventoryParamsCaptureService{}
		srv := NewPartsGRPCServer(svc, nil)
		resp, err := srv.EnsureOrderStockDeducted(context.Background(), &partsv1.EnsureOrderStockDeductedRequest{
			OrderId: 123,
			Items: []*partsv1.OrderStockItem{
				{PartId: 10, Quantity: 2},
			},
		})
		require.NoError(t, err)
		require.True(t, resp.GetSuccess())
	})

	t.Run("MapsDomainErrors", func(t *testing.T) {
		cases := []struct {
			name     string
			err      error
			wantCode codes.Code
		}{
			{"not_found", domain.ErrPartNotFound, codes.NotFound},
			{"insufficient", domain.ErrInsufficientQuantity, codes.FailedPrecondition},
			{"marked_for_deletion", domain.ErrPartMarkedForDeletion, codes.FailedPrecondition},
			{"already_sold", domain.ErrPartAlreadySold, codes.FailedPrecondition},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				svc := &inventoryParamsCaptureService{decreaseErr: tc.err}
				srv := NewPartsGRPCServer(svc, nil)
				_, err := srv.EnsureOrderStockDeducted(context.Background(), &partsv1.EnsureOrderStockDeductedRequest{
					OrderId: 123,
					Items: []*partsv1.OrderStockItem{
						{PartId: 10, Quantity: 1},
					},
				})
				require.Error(t, err)
				require.Equal(t, tc.wantCode, status.Code(err))
			})
		}
	})
}
