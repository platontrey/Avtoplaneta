package search

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/elastic/go-elasticsearch/v8/esapi"

	"avtoplaneta/pkg/logger"
	"parts-service/internal/catalog"
)

//go:embed schema.json.tmpl
var partsIndexSchemaTemplate string

func buildPartsIndexMapping() (string, error) {
	synonymsList := catalog.LoadSynonyms()
	synonymsJSON, err := json.Marshal(synonymsList)
	if err != nil {
		return "", fmt.Errorf("failed to marshal synonyms: %w", err)
	}
	return fmt.Sprintf(partsIndexSchemaTemplate, string(synonymsJSON)), nil
}

// EnsurePartsIndex создаёт индекс parts в Elasticsearch только если он отсутствует,
// не удаляя существующий рабочий индекс при рестарте сервиса.
func (c *Client) EnsurePartsIndex(ctx context.Context) error {
	if c == nil || c.es == nil {
		return nil
	}

	existsReq := esapi.IndicesExistsRequest{
		Index: []string{"parts"},
	}
	existsRes, err := existsReq.Do(ctx, c.es)
	if existsRes != nil {
		defer func() {
			_ = existsRes.Body.Close()
		}()
	}
	if err != nil {
		return fmt.Errorf("failed to check parts index existence: %w", err)
	}
	if existsRes.StatusCode == 200 {
		slog.InfoContext(ctx, "Elasticsearch parts index already exists, keeping existing index")
		return nil
	}

	return c.createPartsIndexWithMapping(ctx)
}

// RecreatePartsIndex принудительно удаляет и пересоздаёт индекс parts для полной административной переиндексации.
func (c *Client) RecreatePartsIndex(ctx context.Context) error {
	if c == nil || c.es == nil {
		return nil
	}

	existsReq := esapi.IndicesExistsRequest{
		Index: []string{"parts"},
	}
	existsRes, err := existsReq.Do(ctx, c.es)
	if err == nil && existsRes != nil && existsRes.StatusCode == 200 {
		_ = existsRes.Body.Close()
		slog.InfoContext(ctx, "Deleting parts index for explicit recreation")
		deleteReq := esapi.IndicesDeleteRequest{
			Index: []string{"parts"},
		}
		delRes, delErr := deleteReq.Do(ctx, c.es)
		if delErr == nil && delRes != nil {
			_ = delRes.Body.Close()
		} else if delErr != nil {
			return fmt.Errorf("failed to delete parts index: %w", delErr)
		}
	} else if existsRes != nil {
		_ = existsRes.Body.Close()
	}

	return c.createPartsIndexWithMapping(ctx)
}

func (c *Client) createPartsIndexWithMapping(ctx context.Context) error {
	mapping, err := buildPartsIndexMapping()
	if err != nil {
		return err
	}

	req := esapi.IndicesCreateRequest{
		Index: "parts",
		Body:  strings.NewReader(mapping),
	}

	res, err := req.Do(ctx, c.es)
	if err != nil {
		return fmt.Errorf("error creating index: %w", err)
	}
	defer func() {
		if closeErr := res.Body.Close(); closeErr != nil {
			slog.WarnContext(ctx, "Error closing Elasticsearch response body", logger.Err(closeErr))
		}
	}()

	if res.IsError() && res.StatusCode != 400 { // 400 means index already exists
		return fmt.Errorf("error response: %s", res.String())
	}

	slog.InfoContext(ctx, "Parts index created successfully")
	return nil
}

// RefreshPartsIndex выполняет refresh индекса parts для немедленной доступности изменений в поиске
func (c *Client) RefreshPartsIndex(ctx context.Context) error {
	if c == nil || c.es == nil {
		return nil
	}

	req := esapi.IndicesRefreshRequest{
		Index: []string{"parts"},
	}

	res, err := req.Do(ctx, c.es)
	if err != nil {
		RecordESError()
		return fmt.Errorf("ошибка при выполнении refresh индекса: %w", err)
	}
	defer res.Body.Close()

	if res.IsError() {
		RecordESError()
		return fmt.Errorf("ошибка при выполнении refresh индекса: статус %s", res.Status())
	}

	return nil
}
