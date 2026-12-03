package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/gomarket/api/internal/inventory"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestHTTPMetricsUseBoundedRouteAndMethodLabels(t *testing.T) {
	metrics := newHTTPMetrics(nil)
	router := chi.NewRouter()
	router.Use(metrics.middleware)
	router.Handle("/api/v1/products/{productID}", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/products/123", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}

	scrape := httptest.NewRecorder()
	metrics.handler().ServeHTTP(scrape, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := scrape.Body.String()
	if !strings.Contains(body, `gomarket_http_requests_total{method="GET",route="/api/v1/products/{productID}",status="503"} 1`) {
		t.Fatalf("request counter did not contain normalized labels:\n%s", body)
	}
	if !strings.Contains(body, "gomarket_http_request_duration_seconds_bucket") {
		t.Fatalf("latency histogram missing from scrape:\n%s", body)
	}
	if isKnownHTTPMethod("BREW") {
		t.Fatal("unknown methods must map to the bounded OTHER label")
	}
}

func TestMetricsExposePoolHealthAndConflictCounters(t *testing.T) {
	config, err := pgxpool.ParseConfig("postgres://gomarket:test@127.0.0.1:1/gomarket?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	config.MaxConns = 7
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	metrics := newHTTPMetrics(pool)
	metrics.recordStockConflict()
	metrics.recordInventoryConflict("receipt", "idempotency_key_reused")
	scrape := httptest.NewRecorder()
	metrics.handler().ServeHTTP(scrape, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := scrape.Body.String()
	for _, expected := range []string{
		`gomarket_db_pool_connections{state="acquired"} 0`,
		`gomarket_db_pool_connections{state="idle"} 0`,
		`gomarket_db_pool_connections{state="max"} 7`,
		`gomarket_db_pool_empty_acquire_total 0`,
		`gomarket_stock_conflicts_total{operation="adjustment"} 1`,
		`gomarket_inventory_conflicts_total{operation="receipt",reason="idempotency_key_reused"} 1`,
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("metrics output is missing %q", expected)
		}
	}
}

func TestInventoryConflictMetricsSeparateStockAndIdempotencyRejections(t *testing.T) {
	metrics := newHTTPMetrics(nil)
	handler := inventoryHandler{metrics: metrics}
	stockResponse := httptest.NewRecorder()
	handler.domainError(stockResponse, httptest.NewRequest(http.MethodPost, "/api/v1/inventory/adjustments", nil), inventory.ErrInsufficientStock, "inventory_adjustment_failed")
	if stockResponse.Code != http.StatusConflict {
		t.Fatalf("stock conflict status = %d, want %d", stockResponse.Code, http.StatusConflict)
	}
	idempotencyResponse := httptest.NewRecorder()
	handler.domainError(idempotencyResponse, httptest.NewRequest(http.MethodPost, "/api/v1/inventory/receipts", nil), inventory.ErrIdempotencyConflict, "inventory_receipt_failed")
	if idempotencyResponse.Code != http.StatusConflict {
		t.Fatalf("idempotency conflict status = %d, want %d", idempotencyResponse.Code, http.StatusConflict)
	}

	scrape := httptest.NewRecorder()
	metrics.handler().ServeHTTP(scrape, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := scrape.Body.String()
	if !strings.Contains(body, `gomarket_stock_conflicts_total{operation="adjustment"} 1`) {
		t.Fatalf("stock conflict counter missing:\n%s", body)
	}
	if !strings.Contains(body, `gomarket_inventory_conflicts_total{operation="receipt",reason="idempotency_key_reused"} 1`) {
		t.Fatalf("idempotency conflict counter missing:\n%s", body)
	}
}
