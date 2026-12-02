package search

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	elasticsearch "github.com/elastic/go-elasticsearch/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"parts-service/internal/domain"
)

func TestPartToESPart(t *testing.T) {
	p := domain.Part{
		PartCore: domain.PartCore{
			ID:          42,
			Name:        "Тормозной диск",
			Quantity:    2,
			Description: "Оригинальный диск",
			Category:    "Тормозная система",
			Price:       3500.50,
			Brand:       "Toyota",
			Model:       "Camry",
			Photos:      domain.StringArray{"https://example.com/photo1.jpg"},
			Address:     "A1-05",
		},
		PartSpecifications: domain.PartSpecifications{
			OEMCode: "43512-33140",
		},
	}

	es := partToESPart(&p)
	assert.Equal(t, p.ID, es.ID)
	assert.Equal(t, p.Name, es.Name)
	assert.Equal(t, p.Quantity, es.Quantity)
	assert.Equal(t, p.Description, es.Description)
	assert.Equal(t, p.Category, es.Category)
	assert.Equal(t, p.Price, es.Price)
	assert.Equal(t, p.Brand, es.Brand)
	assert.Equal(t, p.Model, es.Model)
	assert.Equal(t, []string(p.Photos), es.Photos)
	assert.Equal(t, p.OEMCode, es.OEMCode)
	assert.Equal(t, p.Address, es.Address)
}

func TestBulkIndexParts_NilClient(t *testing.T) {
	var nilClient *Client

	err := nilClient.BulkIndexParts(context.Background(), []domain.Part{{PartCore: domain.PartCore{ID: 1, Name: "Test"}}})
	assert.NoError(t, err)

	err = nilClient.RefreshPartsIndex(context.Background())
	assert.NoError(t, err)

	emptyClient := NewClientFromES(nil)
	err = emptyClient.BulkIndexParts(context.Background(), []domain.Part{{PartCore: domain.PartCore{ID: 1, Name: "Test"}}})
	assert.NoError(t, err)
}

func TestBulkIndexParts_Empty(t *testing.T) {
	client := NewClientFromES(nil)
	err := client.BulkIndexParts(context.Background(), nil)
	assert.NoError(t, err)

	err = client.BulkIndexParts(context.Background(), []domain.Part{})
	assert.NoError(t, err)
}

func TestBulkIndexParts_MockServer(t *testing.T) {
	bulkCalled := false
	refreshCalled := false
	var receivedBody string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-elastic-product", "Elasticsearch")
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/_bulk") {
			bulkCalled = true
			bodyBytes, _ := io.ReadAll(r.Body)
			receivedBody = string(bodyBytes)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"took": 5, "errors": false, "items": []}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/_refresh") {
			refreshCalled = true
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"_shards": {"total": 1, "successful": 1, "failed": 0}}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer ts.Close()

	es, err := elasticsearch.NewClient(elasticsearch.Config{
		Addresses: []string{ts.URL},
	})
	require.NoError(t, err)

	searchClient := NewClientFromES(es)

	parts := []domain.Part{
		{PartCore: domain.PartCore{ID: 101, Name: "Фара левая", Price: 5000}},
		{PartCore: domain.PartCore{ID: 102, Name: "Фара правая", Price: 5200}},
	}

	err = searchClient.BulkIndexParts(context.Background(), parts)
	assert.NoError(t, err)
	assert.True(t, bulkCalled, "Bulk API must be invoked")
	assert.True(t, refreshCalled, "IndicesRefresh must be invoked after bulk indexing")

	assert.Contains(t, receivedBody, `{"index":{"_index":"parts","_id":"101"}}`)
	assert.Contains(t, receivedBody, `"name":"Фара левая"`)
	assert.Contains(t, receivedBody, `{"index":{"_index":"parts","_id":"102"}}`)
	assert.Contains(t, receivedBody, `"name":"Фара правая"`)
}

func TestIndexPart_EnsuresSchemaBeforeIndexing(t *testing.T) {
	var createCalled atomic.Bool
	var docCalled atomic.Bool

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-elastic-product", "Elasticsearch")
		w.Header().Set("Content-Type", "application/json")
		switch {
		case (r.Method == http.MethodHead || r.Method == http.MethodGet) && r.URL.Path == "/parts":
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPut && r.URL.Path == "/parts":
			createCalled.Store(true)
			bodyBytes, _ := io.ReadAll(r.Body)
			assert.Contains(t, string(bodyBytes), "custom_russian_index")
			assert.Contains(t, string(bodyBytes), "code_normalizer")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"acknowledged":true}`))
		case strings.HasPrefix(r.URL.Path, "/parts/_doc/"):
			assert.True(t, createCalled.Load(), "index with schema must be created before indexing a document")
			docCalled.Store(true)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"result":"created"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	es, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{ts.URL}})
	require.NoError(t, err)

	client := NewLazyClient(ts.URL)
	client.esPtr.Store(es) // имитируем подключение до завершения EnsurePartsIndex (indexed == false)

	err = client.IndexPart(context.Background(), &domain.Part{PartCore: domain.PartCore{ID: 55, Name: "Фара"}})
	require.NoError(t, err)
	assert.True(t, createCalled.Load())
	assert.True(t, docCalled.Load())
	assert.True(t, client.IsConnected())
}

func TestCreatePartsIndexWithMapping_FailsOnSchema400AndHandlesAlreadyExists(t *testing.T) {
	t.Run("fails loudly on schema validation 400", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-elastic-product", "Elasticsearch")
			w.Header().Set("Content-Type", "application/json")
			switch {
			case (r.Method == http.MethodHead || r.Method == http.MethodGet) && r.URL.Path == "/parts":
				w.WriteHeader(http.StatusNotFound)
			case r.Method == http.MethodPut && r.URL.Path == "/parts":
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"type":"illegal_argument_exception","reason":"Invalid synonym rule"},"status":400}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer ts.Close()

		es, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{ts.URL}})
		require.NoError(t, err)

		client := NewLazyClient(ts.URL)
		client.esPtr.Store(es)
		err = client.EnsurePartsIndex(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "illegal_argument_exception")
		assert.False(t, client.indexed.Load())
	})

	t.Run("handles concurrent resource_already_exists_exception 400", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-elastic-product", "Elasticsearch")
			w.Header().Set("Content-Type", "application/json")
			switch {
			case (r.Method == http.MethodHead || r.Method == http.MethodGet) && r.URL.Path == "/parts":
				w.WriteHeader(http.StatusNotFound)
			case r.Method == http.MethodPut && r.URL.Path == "/parts":
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"root_cause":[{"type":"resource_already_exists_exception"}],"type":"resource_already_exists_exception"},"status":400}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer ts.Close()

		es, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{ts.URL}})
		require.NoError(t, err)

		client := NewLazyClient(ts.URL)
		client.esPtr.Store(es)
		err = client.EnsurePartsIndex(context.Background())
		require.NoError(t, err)
		assert.True(t, client.indexed.Load())
	})
}

func TestBuildPartsIndexMapping_SynonymsBeforeRussianStop(t *testing.T) {
	mappingJSON, err := buildPartsIndexMapping()
	require.NoError(t, err)

	var parsed struct {
		Settings struct {
			Analysis struct {
				Analyzer map[string]struct {
					Filter []string `json:"filter"`
				} `json:"analyzer"`
			} `json:"analysis"`
		} `json:"settings"`
	}
	require.NoError(t, json.Unmarshal([]byte(mappingJSON), &parsed))
	filters := parsed.Settings.Analysis.Analyzer["custom_russian_search"].Filter
	assert.Equal(t, []string{"lowercase", "auto_synonyms", "russian_stop", "russian_stemmer"}, filters)
}

func TestSearchParts_UsesDeterministicSortAndSearchAfter(t *testing.T) {
	var receivedQuery map[string]interface{}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-elastic-product", "Elasticsearch")
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/_search") {
			dec := json.NewDecoder(r.Body)
			dec.UseNumber()
			_ = dec.Decode(&receivedQuery)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"hits": {
					"total": {"value": 42},
					"hits": [
						{
							"_source": {"id": 9007199254740993, "name": "Бампер", "quantity": 1},
							"sort": [12.5, 9007199254740993]
						}
					]
				}
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer ts.Close()

	es, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{ts.URL}})
	require.NoError(t, err)

	client := NewClientFromES(es)
	searchAfter := []any{json.Number("15.25"), json.Number("9007199254740999")}
	hits, total, err := client.SearchParts(context.Background(), map[string]interface{}{"match_all": map[string]interface{}{}}, searchAfter, 21)
	require.NoError(t, err)
	require.Equal(t, int64(42), total)
	require.Len(t, hits, 1)
	assert.Equal(t, int64(9007199254740993), hits[0].Part.ID)
	assert.Equal(t, []any{json.Number("12.5"), json.Number("9007199254740993")}, hits[0].Sort)

	_, hasFrom := receivedQuery["from"]
	assert.False(t, hasFrom, "ES query must use search_after instead of from")
	assert.Equal(t, searchAfter, receivedQuery["search_after"])
	assert.NotNil(t, receivedQuery["sort"])
	assert.Equal(t, []any{"id"}, receivedQuery["_source"])
}

func TestLazyClient_AutoReconnectAndSearch(t *testing.T) {
	var ready atomic.Bool

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-elastic-product", "Elasticsearch")
		w.Header().Set("Content-Type", "application/json")
		if !ready.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"version":{"number":"9.0.0"}}`))
		case (r.Method == http.MethodHead || r.Method == http.MethodGet) && r.URL.Path == "/parts":
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/_search"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"hits":{"total":{"value":1},"hits":[{"_source":{"id":77},"sort":[5.0,77]}]}}`))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer ts.Close()

	client := NewLazyClient(ts.URL)
	err := client.EnsureConnected(context.Background())
	require.Error(t, err)
	assert.False(t, client.IsConnected())

	// До подключения SearchParts должен возвращать ошибку (активирует fallback в PG)
	_, _, err = client.SearchParts(context.Background(), map[string]interface{}{"match_all": map[string]interface{}{}}, nil, 10)
	require.Error(t, err)

	// До подключения IndexPart при заданном URL должен возвращать ошибку для ретрая Outbox
	err = client.IndexPart(context.Background(), &domain.Part{PartCore: domain.PartCore{ID: 77, Name: "Фара"}})
	require.Error(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		client.StartReconnectLoop(ctx)
		close(done)
	}()

	ready.Store(true)
	require.Eventually(t, func() bool {
		return client.IsConnected()
	}, 5*time.Second, 50*time.Millisecond)

	hits, total, err := client.SearchParts(context.Background(), map[string]interface{}{"match_all": map[string]interface{}{}}, nil, 10)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, hits, 1)
	assert.Equal(t, int64(77), hits[0].Part.ID)

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("StartReconnectLoop did not stop on context cancel")
	}
}
