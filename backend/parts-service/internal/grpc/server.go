package grpc

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	partsv1 "avtoplaneta/gen/parts/v1"
	"avtoplaneta/pkg/grpcserver"
	"parts-service/internal/catalog"
	"parts-service/internal/domain"
	"parts-service/internal/service"
)

// partsGRPCServer реализует gRPC-сервер для PartsService
type partsGRPCServer struct {
	partsv1.UnimplementedPartsServiceServer
	service       service.InventoryService
	defectReports *service.DefectReportWorkflow
}

// NewPartsGRPCServer создаёт новый gRPC-сервер.
// Workflow передаётся явно — адаптер не знает ни про каталог, ни про Redis.
func NewPartsGRPCServer(service service.InventoryService, defectReports *service.DefectReportWorkflow) *partsGRPCServer {
	return &partsGRPCServer{
		service:       service,
		defectReports: defectReports,
	}
}

func mapDomainErrorToGRPC(err error, fallbackMsg string) error {
	switch {
	case errors.Is(err, domain.ErrInvalidStockAmount), errors.Is(err, domain.ErrValidation):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrPartNotFound), errors.Is(err, pgx.ErrNoRows):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domain.ErrInsufficientQuantity),
		errors.Is(err, domain.ErrPartAlreadySold),
		errors.Is(err, domain.ErrPartMarkedForDeletion):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		return status.Errorf(codes.Internal, "%s: %v", fallbackMsg, err)
	}
}

// GetInventory возвращает список запчастей с фильтрами
func (s *partsGRPCServer) GetInventory(ctx context.Context, req *partsv1.GetInventoryRequest) (*partsv1.GetInventoryResponse, error) {
	params := domain.InventoryQueryParams{
		Search:             req.GetSearch(),
		Category:           req.GetCategory(),
		Brand:              req.GetBrand(),
		Model:              req.GetModel(),
		Location:           req.GetLocation(),
		Address:            req.GetAddress(),
		Salesman:           req.GetSalesman(),
		Status:             req.GetStatus(),
		HasPhoto:           req.GetHasPhoto(),
		Number:             req.GetNumber(),
		OEMCode:            req.GetOemCode(),
		VIN:                req.GetVin(),
		BodyBrand:          req.GetBodyBrand(),
		EngineBrand:        req.GetEngineBrand(),
		CarReleaseDate:     req.GetCarReleaseDate(),
		CarReleasePeriod:   req.GetCarReleasePeriod(),
		Transmission:       req.GetTransmission(),
		Drive:              req.GetDrive(),
		Condition:          req.GetCondition(),
		Manufacturer:       req.GetManufacturer(),
		Defect:             req.GetDefect(),
		Color:              req.GetColor(),
		MinPrice:           req.GetMinPrice(),
		MaxPrice:           req.GetMaxPrice(),
		MinQuantity:        req.GetMinQuantity(),
		MaxQuantity:        req.GetMaxQuantity(),
		FrontRear:          req.GetFrontRear(),
		LeftRight:          req.GetLeftRight(),
		TopBottom:          req.GetTopBottom(),
		ManufacturerCode:   req.GetManufacturerCode(),
		SupplierCode:       req.GetSupplierCode(),
		TransmissionModel:  req.GetTransmissionModel(),
		WearPercentage:     req.GetWearPercentage(),
		Season:             req.GetSeason(),
		Diameter:           req.GetDiameter(),
		Width:              req.GetWidth(),
		Profile:            req.GetProfile(),
		TireQuantity:       req.GetTireQuantity(),
		Drilling:           req.GetDrilling(),
		Offset:             req.GetOffset(),
		CenterHoleDiameter: req.GetCenterHoleDiameter(),
		TireModel:          req.GetTireModel(),
		Cursor:             strings.TrimSpace(req.GetCursor()),
		Limit:              int(req.GetLimit()),
	}

	if params.Limit <= 0 {
		params.Limit = 50
	}
	if params.Limit > 1000 {
		params.Limit = 1000
	}

	page, err := s.service.GetInventoryWithCount(ctx, params)
	if err != nil {
		if errors.Is(err, domain.ErrValidation) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, status.Errorf(codes.Internal, "не удалось получить инвентарь: %v", err)
	}

	protoParts := make([]*partsv1.Part, len(page.Parts))
	for i := range page.Parts {
		protoParts[i] = page.Parts[i].ToProto()
	}

	return &partsv1.GetInventoryResponse{
		Parts:      protoParts,
		Total:      int32(page.Total),
		Limit:      int32(page.Limit),
		NextCursor: page.NextCursor,
		HasMore:    page.HasMore,
	}, nil
}

// GetPart возвращает запчасть по ID
func (s *partsGRPCServer) GetPart(ctx context.Context, req *partsv1.GetPartRequest) (*partsv1.GetPartResponse, error) {
	part, err := s.service.GetPartByID(ctx, req.GetId())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "запчасть не найдена: %v", err)
	}
	return &partsv1.GetPartResponse{Part: part.ToProto()}, nil
}

// DuplicatePart дублирует существующую запчасть без фото
func (s *partsGRPCServer) DuplicatePart(ctx context.Context, req *partsv1.DuplicatePartRequest) (*partsv1.DuplicatePartResponse, error) {
	part, err := s.service.DuplicatePart(ctx, req.GetId())
	if err != nil {
		return nil, mapDomainErrorToGRPC(err, "ошибка дублирования запчасти")
	}
	return &partsv1.DuplicatePartResponse{Part: part.ToProto()}, nil
}

// DecreasePartQuantity уменьшает количество запчастей
func (s *partsGRPCServer) DecreasePartQuantity(ctx context.Context, req *partsv1.DecreasePartQuantityRequest) (*partsv1.DecreasePartQuantityResponse, error) {
	err := s.service.DecreasePartQuantity(ctx, req.GetId(), int(req.GetAmount()), req.GetOperationId())
	if err != nil {
		return nil, mapDomainErrorToGRPC(err, "ошибка уменьшения количества")
	}

	part, err := s.service.GetPartByID(ctx, req.GetId())
	if err != nil {
		return &partsv1.DecreasePartQuantityResponse{Success: true}, nil
	}
	return &partsv1.DecreasePartQuantityResponse{Success: true, NewQuantity: int32(part.Quantity)}, nil
}

// IncreasePartQuantity увеличивает количество запчастей
func (s *partsGRPCServer) IncreasePartQuantity(ctx context.Context, req *partsv1.IncreasePartQuantityRequest) (*partsv1.IncreasePartQuantityResponse, error) {
	err := s.service.IncreasePartQuantity(ctx, req.GetId(), int(req.GetAmount()), req.GetOperationId())
	if err != nil {
		return nil, mapDomainErrorToGRPC(err, "ошибка увеличения количества")
	}

	part, err := s.service.GetPartByID(ctx, req.GetId())
	if err != nil {
		return &partsv1.IncreasePartQuantityResponse{Success: true}, nil
	}
	return &partsv1.IncreasePartQuantityResponse{Success: true, NewQuantity: int32(part.Quantity)}, nil
}

// EnsureOrderStockDeducted идемпотентно сверяет нетто-списание по заказу и досписывает недостающую дельту.
func (s *partsGRPCServer) EnsureOrderStockDeducted(ctx context.Context, req *partsv1.EnsureOrderStockDeductedRequest) (*partsv1.EnsureOrderStockDeductedResponse, error) {
	items := make([]domain.OrderStockItem, 0, len(req.GetItems()))
	for _, item := range req.GetItems() {
		items = append(items, domain.OrderStockItem{
			PartID:   item.GetPartId(),
			Quantity: int(item.GetQuantity()),
		})
	}
	deducted, err := s.service.EnsureOrderStockDeducted(ctx, req.GetOrderId(), items)
	if err != nil {
		return nil, mapDomainErrorToGRPC(err, "ошибка сверки остатков заказа")
	}
	return &partsv1.EnsureOrderStockDeductedResponse{
		Success:       true,
		DeductedItems: int32(deducted),
	}, nil
}

// AddPart добавляет новую запчасть
func (s *partsGRPCServer) AddPart(ctx context.Context, req *partsv1.AddPartRequest) (*partsv1.AddPartResponse, error) {
	part := &domain.Part{
		PartCore: domain.PartCore{
			Name:        req.GetName(),
			Quantity:    int(req.GetQuantity()),
			Description: req.GetDescription(),
			Category:    req.GetCategory(),
			Price:       req.GetPrice(),
			Salesman:    req.GetSalesman(),
			Location:    req.GetLocation(),
			Address:     req.GetAddress(),
			Status:      req.GetStatus(),
			Brand:       req.GetBrand(),
			Model:       req.GetModel(),
			SellerID:    req.GetSellerId(),
			VIN:         req.GetVin(),
		},
		PartSpecifications: domain.PartSpecifications{
			BodyBrand:         req.GetBodyBrand(),
			EngineBrand:       req.GetEngineBrand(),
			CarReleaseDate:    req.GetCarReleaseDate(),
			CarReleasePeriod:  req.GetCarReleasePeriod(),
			FrontRear:         req.GetFrontRear(),
			LeftRight:         req.GetLeftRight(),
			TopBottom:         req.GetTopBottom(),
			Number:            req.GetNumber(),
			Manufacturer:      req.GetManufacturer(),
			ManufacturerCode:  req.GetManufacturerCode(),
			OEMCode:           req.GetOemCode(),
			Color:             req.GetColor(),
			Condition:         req.GetCondition(),
			SupplierCode:      req.GetSupplierCode(),
			Defect:            req.GetDefect(),
			Transmission:      req.GetTransmission(),
			TransmissionModel: req.GetTransmissionModel(),
			Drive:             req.GetDrive(),
			WearPercentage:    req.GetWearPercentage(),
		},
		PartTireSpecifications: domain.PartTireSpecifications{
			Season:             req.GetSeason(),
			Diameter:           req.GetDiameter(),
			Width:              req.GetWidth(),
			Profile:            req.GetProfile(),
			TireQuantity:       req.GetTireQuantity(),
			Drilling:           req.GetDrilling(),
			Offset:             req.GetOffset(),
			CenterHoleDiameter: req.GetCenterHoleDiameter(),
			TireModel:          req.GetTireModel(),
		},
	}

	created, err := s.service.AddPart(ctx, part)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "не удалось добавить запчасть: %v", err)
	}

	return &partsv1.AddPartResponse{Part: partToProto(created)}, nil
}

// UpdatePart обновляет запчасть
func (s *partsGRPCServer) UpdatePart(ctx context.Context, req *partsv1.UpdatePartRequest) (*partsv1.UpdatePartResponse, error) {
	updates := make(map[string]interface{})

	if req.Name != nil {
		updates["name"] = req.GetName()
	}
	if req.Quantity != nil {
		updates["quantity"] = int(req.GetQuantity())
	}
	if req.Description != nil {
		updates["description"] = req.GetDescription()
	}
	if req.Category != nil {
		updates["category"] = req.GetCategory()
	}
	if req.Price != nil {
		updates["price"] = req.GetPrice()
	}
	if req.Salesman != nil {
		updates["salesman"] = req.GetSalesman()
	}
	if req.Location != nil {
		updates["location"] = req.GetLocation()
	}
	if req.Address != nil {
		updates["address"] = req.GetAddress()
	}
	if req.Status != nil {
		updates["status"] = req.GetStatus()
	}
	if req.Brand != nil {
		updates["brand"] = req.GetBrand()
	}
	if req.Model != nil {
		updates["model"] = req.GetModel()
	}
	if req.SellerId != nil {
		updates["seller_id"] = req.GetSellerId()
	}
	if req.Vin != nil {
		updates["vin"] = req.GetVin()
	}
	// Specifications
	if req.BodyBrand != nil {
		updates["body_brand"] = req.GetBodyBrand()
	}
	if req.EngineBrand != nil {
		updates["engine_brand"] = req.GetEngineBrand()
	}
	if req.CarReleaseDate != nil {
		updates["car_release_date"] = req.GetCarReleaseDate()
	}
	if req.CarReleasePeriod != nil {
		updates["car_release_period"] = req.GetCarReleasePeriod()
	}
	if req.FrontRear != nil {
		updates["front_rear"] = req.GetFrontRear()
	}
	if req.LeftRight != nil {
		updates["left_right"] = req.GetLeftRight()
	}
	if req.TopBottom != nil {
		updates["top_bottom"] = req.GetTopBottom()
	}
	if req.Number != nil {
		updates["number"] = req.GetNumber()
	}
	if req.Manufacturer != nil {
		updates["manufacturer"] = req.GetManufacturer()
	}
	if req.ManufacturerCode != nil {
		updates["manufacturer_code"] = req.GetManufacturerCode()
	}
	if req.OemCode != nil {
		updates["oem_code"] = req.GetOemCode()
	}
	if req.Color != nil {
		updates["color"] = req.GetColor()
	}
	if req.Condition != nil {
		updates["condition"] = req.GetCondition()
	}
	if req.SupplierCode != nil {
		updates["supplier_code"] = req.GetSupplierCode()
	}
	if req.Defect != nil {
		updates["defect"] = req.GetDefect()
	}
	if req.Transmission != nil {
		updates["transmission"] = req.GetTransmission()
	}
	if req.TransmissionModel != nil {
		updates["transmission_model"] = req.GetTransmissionModel()
	}
	if req.Drive != nil {
		updates["drive"] = req.GetDrive()
	}
	if req.WearPercentage != nil {
		updates["wear_percentage"] = req.GetWearPercentage()
	}
	// Tire specifications
	if req.Season != nil {
		updates["season"] = req.GetSeason()
	}
	if req.Diameter != nil {
		updates["diameter"] = req.GetDiameter()
	}
	if req.Width != nil {
		updates["width"] = req.GetWidth()
	}
	if req.Profile != nil {
		updates["profile"] = req.GetProfile()
	}
	if req.TireQuantity != nil {
		updates["tire_quantity"] = req.GetTireQuantity()
	}
	if req.Drilling != nil {
		updates["drilling"] = req.GetDrilling()
	}
	if req.Offset != nil {
		updates["offset"] = req.GetOffset()
	}
	if req.CenterHoleDiameter != nil {
		updates["center_hole_diameter"] = req.GetCenterHoleDiameter()
	}
	if req.TireModel != nil {
		updates["tire_model"] = req.GetTireModel()
	}

	if len(updates) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "нет полей для обновления")
	}

	if err := s.service.UpdatePart(ctx, req.GetId(), updates); err != nil {
		return nil, mapDomainErrorToGRPC(err, "не удалось обновить запчасть")
	}

	// Возвращаем обновлённую запчасть
	updated, err := s.service.GetPartByID(ctx, req.GetId())
	if err != nil {
		return nil, mapDomainErrorToGRPC(err, "запчасть обновлена, но не удалось получить результат")
	}

	return &partsv1.UpdatePartResponse{Part: updated.ToProto()}, nil
}

// DeletePart удаляет запчасть
func (s *partsGRPCServer) DeletePart(ctx context.Context, req *partsv1.DeletePartRequest) (*partsv1.DeletePartResponse, error) {
	if err := s.service.DeletePart(ctx, req.GetId()); err != nil {
		return nil, mapDomainErrorToGRPC(err, "не удалось удалить запчасть")
	}
	return &partsv1.DeletePartResponse{}, nil
}

// MarkPartForDeletion отмечает запчасть для отложенного удаления
func (s *partsGRPCServer) MarkPartForDeletion(ctx context.Context, req *partsv1.MarkPartForDeletionRequest) (*partsv1.MarkPartForDeletionResponse, error) {
	if err := s.service.MarkPartForDeletion(ctx, req.GetId()); err != nil {
		return nil, mapDomainErrorToGRPC(err, "не удалось отметить запчасть для удаления")
	}

	part, err := s.service.GetPartByID(ctx, req.GetId())
	if err != nil {
		return nil, mapDomainErrorToGRPC(err, "не удалось получить запчасть")
	}

	return &partsv1.MarkPartForDeletionResponse{Part: part.ToProto()}, nil
}

// UploadPartPhoto — streaming upload фото
func (s *partsGRPCServer) UploadPartPhoto(stream partsv1.PartsService_UploadPartPhotoServer) error {
	var partID int64
	var fileData []byte

	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return status.Errorf(codes.Internal, "ошибка чтения stream: %v", err)
		}
		partID = chunk.GetPartId()
		fileData = append(fileData, chunk.GetData()...)
	}

	if partID == 0 {
		return status.Errorf(codes.InvalidArgument, "part_id обязателен")
	}

	// Сохраняем файл
	photoPath, err := s.service.SavePhotoFromBytes(stream.Context(), partID, fileData)
	if err != nil {
		return status.Errorf(codes.Internal, "не удалось сохранить фото: %v", err)
	}

	// Получаем обновлённую запчасть
	part, err := s.service.GetPartByID(stream.Context(), partID)
	if err != nil {
		return status.Errorf(codes.Internal, "фото сохранено, но не удалось получить запчасть: %v", err)
	}

	return stream.SendAndClose(&partsv1.UploadPartPhotoResponse{
		PhotoUrl: photoPath,
		Part:     part.ToProto(),
	})
}

// DeletePartPhoto удаляет фото запчасти
func (s *partsGRPCServer) DeletePartPhoto(ctx context.Context, req *partsv1.DeletePartPhotoRequest) (*partsv1.DeletePartPhotoResponse, error) {
	if err := s.service.DeletePartPhoto(ctx, req.GetPartId(), req.GetPhotoUrl()); err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось удалить фото: %v", err)
	}
	return &partsv1.DeletePartPhotoResponse{}, nil
}

// GetStatistics возвращает статистику
func (s *partsGRPCServer) GetStatistics(ctx context.Context, req *partsv1.GetStatisticsRequest) (*partsv1.GetStatisticsResponse, error) {
	stats, err := s.service.GetStatistics(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось получить статистику: %v", err)
	}

	categories := make([]*partsv1.CategoryCount, len(stats.Categories))
	for i, c := range stats.Categories {
		categories[i] = &partsv1.CategoryCount{
			Name:  c.Name,
			Count: int32(c.Count),
		}
	}

	monthlySales := make([]*partsv1.MonthlySales, len(stats.MonthlySales))
	for i, ms := range stats.MonthlySales {
		monthlySales[i] = &partsv1.MonthlySales{
			Month: ms.Month,
			Sales: ms.Sales,
		}
	}

	return &partsv1.GetStatisticsResponse{
		TotalParts:     int32(stats.TotalParts),
		TotalQuantity:  int32(stats.TotalQuantity),
		TotalValue:     stats.TotalValue,
		TotalEarnings:  stats.TotalEarnings,
		Categories:     categories,
		MonthlySales:   monthlySales,
		PartsGrowth:    stats.PartsGrowth,
		QuantityGrowth: stats.QuantityGrowth,
		ValueGrowth:    stats.ValueGrowth,
		EarningsGrowth: stats.EarningsGrowth,
	}, nil
}

// UpdateEarnings обновляет заработок
func (s *partsGRPCServer) UpdateEarnings(ctx context.Context, req *partsv1.UpdateEarningsRequest) (*partsv1.UpdateEarningsResponse, error) {
	if err := s.service.UpdateEarnings(ctx, req.GetAmount()); err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось обновить заработок: %v", err)
	}
	total, err := s.service.GetTotalEarnings(ctx)
	if err != nil {
		return &partsv1.UpdateEarningsResponse{TotalEarnings: req.GetAmount()}, nil
	}
	return &partsv1.UpdateEarningsResponse{TotalEarnings: total}, nil
}

func defectReportRequestFromProto(req *partsv1.CreateDefectReportRequest) catalog.DefectReportRequest {
	year, _ := strconv.Atoi(req.GetYear())
	mileage, _ := strconv.Atoi(req.GetMileage())
	selectedParts := req.GetSelectedParts()
	report := catalog.DefectReportRequest{
		Brand:             req.GetBrand(),
		Model:             req.GetModel(),
		Year:              year,
		CarReleasePeriod:  req.GetCarReleasePeriod(),
		VIN:               req.GetVin(),
		Mileage:           mileage,
		Description:       req.GetDescription(),
		EngineBrand:       req.GetEngineBrand(),
		BodyBrand:         req.GetBodyBrand(),
		InteriorColor:     req.GetInteriorColor(),
		BodyColor:         req.GetBodyColor(),
		Transmission:      req.GetTransmission(),
		TransmissionModel: req.GetTransmissionModel(),
		Drive:             req.GetDrive(),
		CatalogVersion:    req.GetCatalogVersion(),
		SellerName:        req.GetSalesman(),
		SellerID:          req.GetSellerId(),
		SelectedParts:     make([]catalog.DefectReportPart, 0, len(selectedParts)),
	}

	for _, part := range selectedParts {
		report.SelectedParts = append(report.SelectedParts, catalog.DefectReportPart{
			Name:               part.GetName(),
			Category:           part.GetCategory(),
			Description:        part.GetDescription(),
			Quantity:           int(part.GetQuantity()),
			Price:              part.GetPrice(),
			Location:           part.GetLocation(),
			Address:            part.GetAddress(),
			BodyBrand:          part.GetBodyBrand(),
			EngineBrand:        part.GetEngineBrand(),
			CarReleaseDate:     part.GetCarReleaseDate(),
			CarReleasePeriod:   part.GetCarReleasePeriod(),
			FrontRear:          part.GetFrontRear(),
			LeftRight:          part.GetLeftRight(),
			TopBottom:          part.GetTopBottom(),
			Number:             part.GetNumber(),
			Manufacturer:       part.GetManufacturer(),
			ManufacturerCode:   part.GetManufacturerCode(),
			OEMCode:            part.GetOemCode(),
			Color:              part.GetColor(),
			Condition:          part.GetCondition(),
			SupplierCode:       part.GetSupplierCode(),
			Defect:             part.GetDefect(),
			Transmission:       part.GetTransmission(),
			TransmissionModel:  part.GetTransmissionModel(),
			Drive:              part.GetDrive(),
			WearPercentage:     part.GetWearPercentage(),
			Season:             part.GetSeason(),
			Diameter:           part.GetDiameter(),
			Width:              part.GetWidth(),
			Profile:            part.GetProfile(),
			TireQuantity:       part.GetTireQuantity(),
			Drilling:           part.GetDrilling(),
			Offset:             part.GetOffset(),
			CenterHoleDiameter: part.GetCenterHoleDiameter(),
			TireModel:          part.GetTireModel(),
			VIN:                part.GetVin(),
		})
	}

	return report
}

// defectReportPartToProto — обратное преобразование для preview.
func defectReportPartToProto(part catalog.DefectReportPart) *partsv1.DefectReportPart {
	return &partsv1.DefectReportPart{
		Name:               part.Name,
		Category:           part.Category,
		Description:        part.Description,
		Quantity:           int32(part.Quantity),
		Price:              part.Price,
		Location:           part.Location,
		Address:            part.Address,
		BodyBrand:          part.BodyBrand,
		EngineBrand:        part.EngineBrand,
		CarReleaseDate:     part.CarReleaseDate,
		CarReleasePeriod:   part.CarReleasePeriod,
		FrontRear:          part.FrontRear,
		LeftRight:          part.LeftRight,
		TopBottom:          part.TopBottom,
		Number:             part.Number,
		Manufacturer:       part.Manufacturer,
		ManufacturerCode:   part.ManufacturerCode,
		OemCode:            part.OEMCode,
		Color:              part.Color,
		Condition:          part.Condition,
		SupplierCode:       part.SupplierCode,
		Defect:             part.Defect,
		Transmission:       part.Transmission,
		TransmissionModel:  part.TransmissionModel,
		Drive:              part.Drive,
		WearPercentage:     part.WearPercentage,
		Season:             part.Season,
		Diameter:           part.Diameter,
		Width:              part.Width,
		Profile:            part.Profile,
		TireQuantity:       part.TireQuantity,
		Drilling:           part.Drilling,
		Offset:             part.Offset,
		CenterHoleDiameter: part.CenterHoleDiameter,
		TireModel:          part.TireModel,
		Vin:                part.VIN,
	}
}

// PreviewDefectReport возвращает набор запчастей, который создаст CreateDefectReport,
// ничего не записывая и не публикуя. Набор строит сервер по каталогу.
func (s *partsGRPCServer) PreviewDefectReport(ctx context.Context, req *partsv1.PreviewDefectReportRequest) (*partsv1.PreviewDefectReportResponse, error) {
	report := catalog.DefectReportRequest{
		Brand:             req.GetBrand(),
		Model:             req.GetModel(),
		CarReleasePeriod:  req.GetCarReleasePeriod(),
		VIN:               req.GetVin(),
		Description:       req.GetDescription(),
		EngineBrand:       req.GetEngineBrand(),
		BodyBrand:         req.GetBodyBrand(),
		InteriorColor:     req.GetInteriorColor(),
		BodyColor:         req.GetBodyColor(),
		Transmission:      req.GetTransmission(),
		TransmissionModel: req.GetTransmissionModel(),
		Drive:             req.GetDrive(),
		CatalogVersion:    req.GetCatalogVersion(),
	}
	report.Year, _ = strconv.Atoi(req.GetYear())
	report.Mileage, _ = strconv.Atoi(req.GetMileage())

	prepared, err := s.defectReports.Preview(ctx, report)
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "не удалось построить дефектную ведомость: %v", err)
	}

	parts := make([]*partsv1.DefectReportPart, 0, len(prepared.SelectedParts))
	for _, part := range prepared.SelectedParts {
		parts = append(parts, defectReportPartToProto(part))
	}

	return &partsv1.PreviewDefectReportResponse{
		CatalogVersion: prepared.CatalogVersion,
		Total:          int32(len(parts)),
		Parts:          parts,
	}, nil
}

// CreateDefectReport пакетно и синхронно создает дефектную ведомость
func (s *partsGRPCServer) CreateDefectReport(ctx context.Context, req *partsv1.CreateDefectReportRequest) (*partsv1.CreateDefectReportResponse, error) {
	report := defectReportRequestFromProto(req)
	createdParts, err := s.defectReports.Create(ctx, &report, true)
	if err != nil {
		if service.DefectReportUnavailable(err) {
			return nil, status.Errorf(codes.Unavailable, "дефектные ведомости временно недоступны: %v", err)
		}
		return nil, status.Errorf(codes.Internal, "не удалось создать дефектную ведомость: %v", err)
	}

	return &partsv1.CreateDefectReportResponse{
		PartsCreated: int32(len(createdParts)),
		PartsQueued:  int32(len(createdParts)),
		Message:      "Дефектная ведомость успешно обработана",
	}, nil
}

// BulkDeleteParts массовое удаление
func (s *partsGRPCServer) BulkDeleteParts(ctx context.Context, req *partsv1.BulkDeletePartsRequest) (*partsv1.BulkDeletePartsResponse, error) {
	deletedCount, err := s.service.BulkDeletePartsWithProto(ctx, req)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось массово удалить запчасти: %v", err)
	}

	return &partsv1.BulkDeletePartsResponse{DeletedCount: int32(deletedCount)}, nil
}

// BulkUpdateParts массовое обновление
func (s *partsGRPCServer) BulkUpdateParts(ctx context.Context, req *partsv1.BulkUpdatePartsRequest) (*partsv1.BulkUpdatePartsResponse, error) {
	count, err := s.service.BulkUpdateParts(ctx, req)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось массово обновить запчасти: %v", err)
	}

	return &partsv1.BulkUpdatePartsResponse{UpdatedCount: int32(count)}, nil
}

// GetSupplierCodes возвращает коды поставщиков
func (s *partsGRPCServer) GetSupplierCodes(ctx context.Context, req *partsv1.GetSupplierCodesRequest) (*partsv1.GetSupplierCodesResponse, error) {
	supplierCodes, err := s.service.GetSupplierCodes(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось получить коды поставщиков: %v", err)
	}
	return &partsv1.GetSupplierCodesResponse{Codes: supplierCodes}, nil
}

// DeleteZeroQuantityParts удаляет запчасти с нулевым количеством
func (s *partsGRPCServer) DeleteZeroQuantityParts(ctx context.Context, req *partsv1.DeleteZeroQuantityPartsRequest) (*partsv1.DeleteZeroQuantityPartsResponse, error) {
	count, err := s.service.DeleteZeroQuantityPartsBySupplier(ctx, req.GetSupplierCode())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось удалить запчасти: %v", err)
	}
	return &partsv1.DeleteZeroQuantityPartsResponse{DeletedCount: int32(count)}, nil
}

// GetShelves возвращает список полок склада
func (s *partsGRPCServer) GetShelves(ctx context.Context, _ *partsv1.GetShelvesRequest) (*partsv1.GetShelvesResponse, error) {
	shelves, err := s.service.GetShelves(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось получить список полок: %v", err)
	}
	protoShelves := make([]*partsv1.Shelf, len(shelves))
	for i, sh := range shelves {
		shCopy := sh
		protoShelves[i] = shCopy.ToProto()
	}
	return &partsv1.GetShelvesResponse{Shelves: protoShelves}, nil
}

// CreateShelf создает новую полку склада
func (s *partsGRPCServer) CreateShelf(ctx context.Context, req *partsv1.CreateShelfRequest) (*partsv1.CreateShelfResponse, error) {
	name := strings.TrimSpace(req.GetName())
	if name == "" {
		return nil, status.Error(codes.InvalidArgument, "название полки не может быть пустым")
	}
	shelf, err := s.service.CreateShelf(ctx, name)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось создать полку: %v", err)
	}
	return &partsv1.CreateShelfResponse{Shelf: shelf.ToProto()}, nil
}

// DeleteShelf удаляет полку склада
func (s *partsGRPCServer) DeleteShelf(ctx context.Context, req *partsv1.DeleteShelfRequest) (*partsv1.DeleteShelfResponse, error) {
	if req.GetId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "некорректный идентификатор полки")
	}
	if err := s.service.DeleteShelf(ctx, req.GetId()); err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось удалить полку: %v", err)
	}
	return &partsv1.DeleteShelfResponse{Success: true}, nil
}

// ─── Helpers ────────────────────────────────────────────────────────────────

func partToProto(p *domain.Part) *partsv1.Part {
	return p.ToProto()
}

// ─── gRPC Server Startup ────────────────────────────────────────────────────

// StartGRPCServer запускает gRPC-сервер на указанном порту с поддержкой graceful shutdown
func StartGRPCServer(ctx context.Context, service service.InventoryService, defectReports *service.DefectReportWorkflow, port string) error {
	srv := grpcserver.New("parts.v1.PartsService", port)
	partsv1.RegisterPartsServiceServer(srv.RawServer(), NewPartsGRPCServer(service, defectReports))
	return srv.Run(ctx)
}

// ListPartsForExport отдаёт запчасти потоком: их больше ста тысяч, и в один
// gRPC-ответ они не помещаются. Потребитель — export-service, который собирает
// из них прайс-лист для Drom.
func (s *partsGRPCServer) ListPartsForExport(_ *partsv1.ListPartsForExportRequest, stream partsv1.PartsService_ListPartsForExportServer) error {
	parts, err := s.service.PartsForExport(stream.Context())
	if err != nil {
		return status.Errorf(codes.Internal, "не удалось получить запчасти для выгрузки: %v", err)
	}

	for i := range parts {
		if err := stream.Send(&partsv1.ListPartsForExportResponse{Part: partToProto(&parts[i])}); err != nil {
			return err
		}
	}
	return nil
}

// InventoryVersion отдаёт отпечаток состояния склада — тот же, что уходит в
// ETag обычных HTTP-ответов. Нужен, чтобы export-service мог спросить «менялось
// ли что-нибудь» одной дешёвой строкой, не вычитывая весь склад потоком.
func (s *partsGRPCServer) InventoryVersion(ctx context.Context, _ *partsv1.InventoryVersionRequest) (*partsv1.InventoryVersionResponse, error) {
	version, err := s.service.InventoryVersion(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось получить отпечаток склада: %v", err)
	}
	return &partsv1.InventoryVersionResponse{Version: version}, nil
}
