package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/go-elasticsearch/v8/esapi"
	"github.com/prometheus/client_golang/prometheus"

	"avtoplaneta/pkg/logger"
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

var errESNotConnected = errors.New("elasticsearch client is not initialized")

// Client инкапсулирует подключение к Elasticsearch и реализует ElasticsearchClient.
// Поддерживает ленивое подключение и автоматическое восстановление связи в фоне.
type Client struct {
	url     string
	esPtr   atomic.Pointer[elasticsearch.Client]
	connMu  sync.Mutex
	indexed atomic.Bool
}

// NewClientFromES оборачивает готовый *elasticsearch.Client (удобно для тестов).
func NewClientFromES(es *elasticsearch.Client) *Client {
	c := &Client{}
	if es != nil {
		c.esPtr.Store(es)
		c.indexed.Store(true)
	}
	return c
}

// NewLazyClient создаёт клиент без немедленного блокирующего подключения к Elasticsearch.
// До успешного EnsureConnected методы поиска возвращают ошибку, активируя fallback в PostgreSQL.
func NewLazyClient(url string) *Client {
	return &Client{
		url: strings.TrimSpace(url),
	}
}

// NewClient инициализирует подключение к Elasticsearch и гарантирует наличие индекса parts.
func NewClient(ctx context.Context, url string) (*Client, error) {
	c := NewLazyClient(url)
	if err := c.EnsureConnected(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Client) getES() *elasticsearch.Client {
	if c == nil {
		return nil
	}
	return c.esPtr.Load()
}

// IsConnected возвращает true, если клиент подключён и индекс parts проверен.
func (c *Client) IsConnected() bool {
	return c != nil && c.esPtr.Load() != nil && c.indexed.Load()
}

func (c *Client) ping(ctx context.Context) error {
	es := c.getES()
	if es == nil {
		return errESNotConnected
	}
	res, err := es.Info(es.Info.WithContext(ctx))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.IsError() {
		return fmt.Errorf("error response: %s", res.String())
	}
	return nil
}

// EnsureConnected устанавливает подключение к Elasticsearch и гарантирует наличие индекса parts.
func (c *Client) EnsureConnected(ctx context.Context) error {
	if c == nil || c.url == "" {
		return errESNotConnected
	}

	c.connMu.Lock()
	defer c.connMu.Unlock()

	if es := c.esPtr.Load(); es != nil {
		if err := c.ping(ctx); err == nil {
			if !c.indexed.Load() {
				if err := ensurePartsIndexWithClient(ctx, es); err != nil {
					RecordESError()
					return err
				}
				c.indexed.Store(true)
			}
			return nil
		}
		c.indexed.Store(false)
	}

	cfg := elasticsearch.Config{
		Addresses: []string{c.url},
	}

	es, err := elasticsearch.NewClient(cfg)
	if err != nil {
		RecordESError()
		return fmt.Errorf("error creating the client: %w", err)
	}

	res, err := es.Info(es.Info.WithContext(ctx))
	if err != nil {
		RecordESError()
		return fmt.Errorf("error getting response: %w", err)
	}
	defer res.Body.Close()

	if res.IsError() {
		RecordESError()
		return fmt.Errorf("error response: %s", res.String())
	}

	if err := ensurePartsIndexWithClient(ctx, es); err != nil {
		RecordESError()
		return err
	}

	c.esPtr.Store(es)
	c.indexed.Store(true)
	slog.InfoContext(ctx, "Elasticsearch client initialized successfully", slog.String("url", c.url))
	return nil
}

// StartReconnectLoop поддерживает подключение к Elasticsearch в фоне с экспоненциальным backoff.
func (c *Client) StartReconnectLoop(ctx context.Context) {
	if c == nil || c.url == "" {
		return
	}

	backoff := 2 * time.Second
	const maxBackoff = 30 * time.Second
	const healthyInterval = 30 * time.Second

	for {
		wait := healthyInterval
		if !c.IsConnected() {
			reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := c.EnsureConnected(reqCtx)
			cancel()
			if err != nil {
				slog.WarnContext(ctx, "Elasticsearch connection attempt failed, retrying in background",
					slog.Duration("retry_in", backoff),
					logger.Err(err))
				wait = backoff
				backoff *= 2
				if backoff > maxBackoff {
					backoff = maxBackoff
				}
			} else {
				backoff = 2 * time.Second
				wait = healthyInterval
			}
		} else {
			reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			err := c.ping(reqCtx)
			cancel()
			if err != nil {
				slog.WarnContext(ctx, "Elasticsearch health ping failed, scheduling reconnect check", logger.Err(err))
				c.indexed.Store(false)
				backoff = 2 * time.Second
				wait = backoff
			}
		}

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

type esSearchResponse struct {
	Hits struct {
		Total struct {
			Value int64 `json:"value"`
		} `json:"total"`
		Hits []struct {
			Source ElasticsearchPart `json:"_source"`
			Sort   []any             `json:"sort"`
		} `json:"hits"`
	} `json:"hits"`
}

// SearchParts выполняет поиск запчастей по запросу с детерминированной сортировкой и search_after.
func (c *Client) SearchParts(ctx context.Context, query map[string]interface{}, searchAfter []any, size int) ([]SearchHit, int64, error) {
	es := c.getES()
	if es == nil {
		return nil, 0, errESNotConnected
	}

	queryBody := map[string]interface{}{
		"_source": []string{"id"},
		"query":   query,
		"size":    size,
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

	res, err := req.Do(ctx, es)
	if err != nil {
		RecordESError()
		return nil, 0, fmt.Errorf("error performing search: %w", err)
	}
	defer res.Body.Close()

	if res.IsError() {
		RecordESError()
		return nil, 0, fmt.Errorf("search error response: %s", res.String())
	}

	var decoded esSearchResponse
	dec := json.NewDecoder(res.Body)
	dec.UseNumber()
	if err := dec.Decode(&decoded); err != nil {
		RecordESError()
		return nil, 0, fmt.Errorf("error parsing search response: %w", err)
	}

	rawHits := decoded.Hits.Hits
	hits := make([]SearchHit, len(rawHits))
	for i := range rawHits {
		hits[i] = SearchHit{
			Part: rawHits[i].Source,
			Sort: rawHits[i].Sort,
		}
	}

	return hits, decoded.Hits.Total.Value, nil
}
