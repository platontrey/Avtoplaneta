package search

import (
	"context"
	"time"

	"parts-service/internal/domain"
)

// SearchHit содержит найденную запчасть из Elasticsearch и вектор сортировки для search_after.
type SearchHit struct {
	Part ElasticsearchPart
	Sort []any
}

// ElasticsearchClient определяет интерфейс для работы с Elasticsearch
type ElasticsearchClient interface {
	IndexPart(ctx context.Context, part *domain.Part) error
	BulkIndexParts(ctx context.Context, parts []domain.Part) error
	DeletePartFromIndex(ctx context.Context, partID int64) error
	SearchParts(ctx context.Context, query map[string]interface{}, searchAfter []any, size int) ([]SearchHit, int64, error)
}

type ElasticsearchPart struct {
	ID                 int64      `json:"id"`
	Name               string     `json:"name"`
	Quantity           int        `json:"quantity"`
	Description        string     `json:"description"`
	Category           string     `json:"category"`
	Price              float64    `json:"price"`
	Salesman           string     `json:"salesman"`
	Location           string     `json:"location"`
	Address            string     `json:"address"`
	Status             bool       `json:"status"`
	Brand              string     `json:"brand"`
	Model              string     `json:"model"`
	Photos             []string   `json:"photos"`
	ToDeleteAt         *time.Time `json:"to_delete_at,omitempty"`
	FrontRear          string     `json:"front_rear,omitempty"`
	LeftRight          string     `json:"left_right,omitempty"`
	TopBottom          string     `json:"top_bottom,omitempty"`
	OEMCode            string     `json:"oem_code,omitempty"`
	ManufacturerCode   string     `json:"manufacturer_code,omitempty"`
	Manufacturer       string     `json:"manufacturer,omitempty"`
	Color              string     `json:"color,omitempty"`
	Condition          string     `json:"condition,omitempty"`
	BodyBrand          string     `json:"body_brand,omitempty"`
	EngineBrand        string     `json:"engine_brand,omitempty"`
	CarReleaseDate     string     `json:"car_release_date,omitempty"`
	CarReleasePeriod   string     `json:"car_release_period,omitempty"`
	Transmission       string     `json:"transmission,omitempty"`
	TransmissionModel  string     `json:"transmission_model,omitempty"`
	Drive              string     `json:"drive,omitempty"`
	Defect             string     `json:"defect,omitempty"`
	Number             string     `json:"number,omitempty"`
	SupplierCode       string     `json:"supplier_code,omitempty"`
	WearPercentage     string     `json:"wear_percentage,omitempty"`
	VIN                string     `json:"vin,omitempty"`
	Season             string     `json:"season,omitempty"`
	Diameter           string     `json:"diameter,omitempty"`
	Width              string     `json:"width,omitempty"`
	Profile            string     `json:"profile,omitempty"`
	TireQuantity       string     `json:"tire_quantity,omitempty"`
	Drilling           string     `json:"drilling,omitempty"`
	Offset             string     `json:"offset,omitempty"`
	CenterHoleDiameter string     `json:"center_hole_diameter,omitempty"`
	TireModel          string     `json:"tire_model,omitempty"`
}
