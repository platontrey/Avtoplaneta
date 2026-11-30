package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/go-elasticsearch/v8/esapi"
	"github.com/prometheus/client_golang/prometheus"
)

var (
	esErrorsTotal = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "avtoplaneta_elasticsearch_errors_total",
			Help: "Total number of Elasticsearch errors",
		},
	)
)

func RecordESError() {
	esErrorsTotal.Inc()
}

func init() {
	prometheus.MustRegister(esErrorsTotal)
}

// Client инкапсулирует подключение к Elasticsearch и реализует ElasticsearchClient.
type Client struct {
	es *elasticsearch.Client
}

// NewClientFromES оборачивает готовый *elasticsearch.Client (удобно для тестов).
func NewClientFromES(es *elasticsearch.Client) *Client {
	return &Client{es: es}
}

// NewClient инициализирует подключение к Elasticsearch и гарантирует наличие индекса parts.
func NewClient(ctx context.Context, url string) (*Client, error) {
	cfg := elasticsearch.Config{
		Addresses: []string{url},
	}

	es, err := elasticsearch.NewClient(cfg)
	if err != nil {
		RecordESError()
		return nil, fmt.Errorf("error creating the client: %w", err)
	}

	res, err := es.Info(es.Info.WithContext(ctx))
	if err != nil {
		RecordESError()
		return nil, fmt.Errorf("error getting response: %w", err)
	}
	defer res.Body.Close()

	if res.IsError() {
		RecordESError()
		return nil, fmt.Errorf("error response: %s", res.String())
	}

	client := &Client{es: es}
	slog.InfoContext(ctx, "Elasticsearch client initialized successfully")

	if err := client.EnsurePartsIndex(ctx); err != nil {
		return nil, err
	}

	return client, nil
}

// SearchParts выполняет поиск запчастей по запросу с детерминированной сортировкой и search_after.
func (c *Client) SearchParts(ctx context.Context, query map[string]interface{}, searchAfter []any, size int) ([]SearchHit, int64, error) {
	if c == nil || c.es == nil {
		return nil, 0, errors.New("elasticsearch client is not initialized")
	}

	queryBody := map[string]interface{}{
		"query": query,
		"size":  size,
		"sort": []map[string]interface{}{
			{"_score": map[string]string{"order": "desc"}},
			{"id": map[string]string{"order": "desc"}},
		},
	}
	if len(searchAfter) > 0 {
		queryBody["search_after"] = searchAfter
	}

	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(queryBody); err != nil {
		RecordESError()
		return nil, 0, fmt.Errorf("error encoding query: %w", err)
	}

	req := esapi.SearchRequest{
		Index: []string{"parts"},
		Body:  &buf,
	}

	res, err := req.Do(ctx, c.es)
	if err != nil {
		RecordESError()
		return nil, 0, fmt.Errorf("error performing search: %w", err)
	}
	defer res.Body.Close()

	if res.IsError() {
		RecordESError()
		return nil, 0, fmt.Errorf("search error response: %s", res.String())
	}

	var result map[string]interface{}
	dec := json.NewDecoder(res.Body)
	dec.UseNumber()
	if err := dec.Decode(&result); err != nil {
		RecordESError()
		return nil, 0, fmt.Errorf("error parsing search response: %w", err)
	}

	hitsMap, ok := result["hits"].(map[string]interface{})
	if !ok {
		return []SearchHit{}, 0, nil
	}

	var total int64
	if totalMap, ok := hitsMap["total"].(map[string]interface{}); ok {
		switch v := totalMap["value"].(type) {
		case json.Number:
			if parsed, err := v.Int64(); err == nil {
				total = parsed
			}
		case float64:
			total = int64(v)
		}
	}

	hitsList, ok := hitsMap["hits"].([]interface{})
	if !ok {
		return []SearchHit{}, total, nil
	}

	hits := make([]SearchHit, 0, len(hitsList))
	for _, hit := range hitsList {
		hitMap, ok := hit.(map[string]interface{})
		if !ok {
			continue
		}

		sourceMap, ok := hitMap["_source"].(map[string]interface{})
		if !ok {
			continue
		}

		sourceData, err := json.Marshal(sourceMap)
		if err != nil {
			continue
		}

		var part ElasticsearchPart
		if err := json.Unmarshal(sourceData, &part); err != nil {
			continue
		}

		sortVals, _ := hitMap["sort"].([]interface{})
		hits = append(hits, SearchHit{
			Part: part,
			Sort: sortVals,
		})
	}

	return hits, total, nil
}
