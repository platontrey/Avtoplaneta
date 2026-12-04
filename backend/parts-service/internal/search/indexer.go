package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/go-elasticsearch/v8/esapi"

	"avtoplaneta/pkg/logger"
	"parts-service/internal/domain"
)

func cleanPhotos(photos []string) []string {
	if len(photos) == 0 {
		return nil
	}
	cleaned := make([]string, 0, len(photos))
	for _, p := range photos {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		return nil
	}
	return cleaned
}

func partToESPart(part *domain.Part) ElasticsearchPart {
	if part == nil {
		return ElasticsearchPart{}
	}
	return ElasticsearchPart{
		ID:                 part.ID,
		Name:               strings.TrimSpace(part.Name),
		Quantity:           part.Quantity,
		Description:        strings.TrimSpace(part.Description),
		Category:           strings.TrimSpace(part.Category),
		Price:              part.Price,
		Salesman:           strings.TrimSpace(part.Salesman),
		Location:           strings.TrimSpace(part.Location),
		Address:            strings.TrimSpace(part.Address),
		Status:             part.Status,
		Brand:              strings.TrimSpace(part.Brand),
		Model:              strings.TrimSpace(part.Model),
		Photos:             cleanPhotos(part.Photos),
		ToDeleteAt:         part.ToDeleteAt,
		FrontRear:          strings.TrimSpace(part.FrontRear),
		LeftRight:          strings.TrimSpace(part.LeftRight),
		TopBottom:          strings.TrimSpace(part.TopBottom),
		OEMCode:            strings.TrimSpace(part.OEMCode),
		ManufacturerCode:   strings.TrimSpace(part.ManufacturerCode),
		Manufacturer:       strings.TrimSpace(part.Manufacturer),
		Color:              strings.TrimSpace(part.Color),
		Condition:          strings.TrimSpace(part.Condition),
		BodyBrand:          strings.TrimSpace(part.BodyBrand),
		EngineBrand:        strings.TrimSpace(part.EngineBrand),
		CarReleaseDate:     strings.TrimSpace(part.CarReleaseDate),
		CarReleasePeriod:   strings.TrimSpace(part.CarReleasePeriod),
		Transmission:       strings.TrimSpace(part.Transmission),
		TransmissionModel:  strings.TrimSpace(part.TransmissionModel),
		Drive:              strings.TrimSpace(part.Drive),
		Defect:             strings.TrimSpace(part.Defect),
		Number:             strings.TrimSpace(part.Number),
		SupplierCode:       strings.TrimSpace(part.SupplierCode),
		WearPercentage:     strings.TrimSpace(part.WearPercentage),
		VIN:                strings.TrimSpace(part.VIN),
		Season:             strings.TrimSpace(part.Season),
		Diameter:           strings.TrimSpace(part.Diameter),
		Width:              strings.TrimSpace(part.Width),
		Profile:            strings.TrimSpace(part.Profile),
		TireQuantity:       strings.TrimSpace(part.TireQuantity),
		Drilling:           strings.TrimSpace(part.Drilling),
		Offset:             strings.TrimSpace(part.Offset),
		CenterHoleDiameter: strings.TrimSpace(part.CenterHoleDiameter),
		TireModel:          strings.TrimSpace(part.TireModel),
	}
}

func (c *Client) ensureIndexReady(ctx context.Context) error {
	if c == nil || c.indexed.Load() {
		return nil
	}
	return c.EnsurePartsIndex(ctx)
}

func (c *Client) IndexPart(ctx context.Context, part *domain.Part) error {
	es := c.getES()
	if es == nil {
		if c != nil && c.url != "" {
			return errESNotConnected
		}
		return nil
	}
	if err := c.ensureIndexReady(ctx); err != nil {
		return err
	}

	esPart := partToESPart(part)
	data, err := json.Marshal(esPart)
	if err != nil {
		return fmt.Errorf("error marshaling part: %w", err)
	}

	req := esapi.IndexRequest{
		Index:      "parts",
		DocumentID: fmt.Sprintf("%d", part.ID),
		Body:       bytes.NewReader(data),
		Refresh:    "true",
	}

	res, err := req.Do(ctx, es)
	if err != nil {
		RecordESError()
		return fmt.Errorf("error indexing part: %w", err)
	}
	defer res.Body.Close()

	if res.IsError() {
		RecordESError()
		return fmt.Errorf("error response: %s", res.String())
	}

	return nil
}

func (c *Client) BulkIndexParts(ctx context.Context, parts []domain.Part) error {
	es := c.getES()
	if es == nil {
		if c != nil && c.url != "" && len(parts) > 0 {
			return errESNotConnected
		}
		return nil
	}
	if len(parts) == 0 {
		return nil
	}
	if err := c.ensureIndexReady(ctx); err != nil {
		return err
	}

	const batchSize = 2000
	total := len(parts)

	for i := 0; i < total; i += batchSize {
		end := i + batchSize
		if end > total {
			end = total
		}

		batch := parts[i:end]
		if err := c.indexPartsBatch(ctx, es, batch, i+1, end); err != nil {
			return err
		}

		slog.InfoContext(ctx, "Elasticsearch bulk indexing progress", slog.Int("processed", end), slog.Int("total", total))
	}

	return c.RefreshPartsIndex(ctx)
}

func buildBulkPayload(ctx context.Context, parts []domain.Part) bytes.Buffer {
	var buf bytes.Buffer
	for i := range parts {
		part := &parts[i]
		meta := fmt.Sprintf(`{"index":{"_index":"parts","_id":"%d"}}`+"\n", part.ID)
		buf.WriteString(meta)

		esPart := partToESPart(part)
		docBytes, err := json.Marshal(esPart)
		if err != nil {
			slog.WarnContext(ctx, "Failed to serialize part for Elasticsearch bulk payload", slog.Int64("part_id", part.ID), logger.Err(err))
			continue
		}
		buf.Write(docBytes)
		buf.WriteByte('\n')
	}
	return buf
}

type bulkItemOp struct {
	Status int `json:"status"`
	Error  struct {
		Type   string `json:"type"`
		Reason string `json:"reason"`
	} `json:"error"`
}

type bulkResponseBody struct {
	Errors bool                    `json:"errors"`
	Items  []map[string]bulkItemOp `json:"items"`
}

func (c *Client) indexPartsBatch(ctx context.Context, es *elasticsearch.Client, batch []domain.Part, startIdx, endIdx int) error {
	buf := buildBulkPayload(ctx, batch)
	req := esapi.BulkRequest{
		Index: "parts",
		Body:  &buf,
	}

	res, err := req.Do(ctx, es)
	if err != nil {
		RecordESError()
		return fmt.Errorf("ошибка отправки bulk-запроса (%d-%d): %w", startIdx, endIdx, err)
	}
	defer res.Body.Close()

	if res.IsError() {
		RecordESError()
		return fmt.Errorf("ошибка Elasticsearch при bulk-индексации (%d-%d): %s", startIdx, endIdx, res.String())
	}

	var bulkRes bulkResponseBody
	if err := json.NewDecoder(res.Body).Decode(&bulkRes); err != nil {
		slog.WarnContext(ctx, "Failed to decode Elasticsearch bulk response", logger.Err(err))
		return nil
	}

	if bulkRes.Errors {
		logBulkErrors(ctx, bulkRes.Items)
	}
	return nil
}

func logBulkErrors(ctx context.Context, items []map[string]bulkItemOp) {
	errCount := 0
	for _, item := range items {
		for _, op := range item {
			if op.Error.Reason == "" {
				continue
			}
			errCount++
			if errCount <= 5 {
				RecordESError()
				slog.WarnContext(ctx, "Elasticsearch document indexing error",
					slog.Int("status", op.Status),
					slog.String("error_type", op.Error.Type),
					slog.String("reason", op.Error.Reason))
			}
		}
	}
	if errCount > 5 {
		slog.WarnContext(ctx, "Elasticsearch bulk batch had additional indexing errors", slog.Int("total_errors", errCount))
	}
}

func (c *Client) DeletePartFromIndex(ctx context.Context, partID int64) error {
	es := c.getES()
	if es == nil {
		if c != nil && c.url != "" {
			return errESNotConnected
		}
		return nil
	}

	req := esapi.DeleteRequest{
		Index:      "parts",
		DocumentID: fmt.Sprintf("%d", partID),
		Refresh:    "true",
	}

	res, err := req.Do(ctx, es)
	if err != nil {
		RecordESError()
		return fmt.Errorf("error deleting part: %w", err)
	}
	defer res.Body.Close()

	if res.IsError() && res.StatusCode != 404 {
		RecordESError()
		return fmt.Errorf("error response: %s", res.String())
	}

	return nil
}

func (c *Client) BulkDeletePartsFromIndex(ctx context.Context, ids []int64) error {
	es := c.getES()
	if es == nil {
		if c != nil && c.url != "" && len(ids) > 0 {
			return errESNotConnected
		}
		return nil
	}
	if len(ids) == 0 {
		return nil
	}

	const batchSize = 2000
	total := len(ids)

	for i := 0; i < total; i += batchSize {
		end := i + batchSize
		if end > total {
			end = total
		}

		var buf bytes.Buffer
		for _, id := range ids[i:end] {
			buf.WriteString(fmt.Sprintf(`{"delete":{"_index":"parts","_id":"%d"}}`+"\n", id))
		}

		req := esapi.BulkRequest{
			Index: "parts",
			Body:  &buf,
		}

		res, err := req.Do(ctx, es)
		if err != nil {
			RecordESError()
			return fmt.Errorf("ошибка отправки bulk-delete запроса (%d-%d): %w", i+1, end, err)
		}
		_ = res.Body.Close()
	}

	return c.RefreshPartsIndex(ctx)
}
