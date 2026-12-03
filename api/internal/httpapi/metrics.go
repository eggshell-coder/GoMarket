package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type httpMetrics struct {
	registry           *prometheus.Registry
	requests           *prometheus.CounterVec
	latency            *prometheus.HistogramVec
	stockConflicts     *prometheus.CounterVec
	inventoryConflicts *prometheus.CounterVec
}

type poolStatsSource interface {
	Stat() *pgxpool.Stat
}

func newHTTPMetrics(pool poolStatsSource) *httpMetrics {
	registry := prometheus.NewRegistry()
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "gomarket_http_requests_total",
		Help: "Total HTTP requests handled by the GoMarket API.",
	}, []string{"method", "route", "status"})
	latency := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "gomarket_http_request_duration_seconds",
		Help:    "HTTP request duration in seconds, grouped by method, route, and status.",
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
	}, []string{"method", "route", "status"})
	stockConflicts := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "gomarket_stock_conflicts_total",
		Help: "Inventory adjustments rejected because they would make stock negative.",
	}, []string{"operation"})
	inventoryConflicts := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "gomarket_inventory_conflicts_total",
		Help: "Inventory receipt, adjustment, and supplier operations rejected due to a conflict.",
	}, []string{"operation", "reason"})
	registry.MustRegister(requests, latency, stockConflicts, inventoryConflicts,
		newPGXPoolCollector(pool), prometheus.NewGoCollector(), prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))
	return &httpMetrics{
		registry: registry, requests: requests, latency: latency,
		stockConflicts: stockConflicts, inventoryConflicts: inventoryConflicts,
	}
}

func (metrics *httpMetrics) recordStockConflict() {
	metrics.stockConflicts.WithLabelValues("adjustment").Inc()
}

func (metrics *httpMetrics) recordInventoryConflict(operation, reason string) {
	metrics.inventoryConflicts.WithLabelValues(operation, reason).Inc()
}

func (metrics *httpMetrics) handler() http.Handler {
	return promhttp.HandlerFor(metrics.registry, promhttp.HandlerOpts{EnableOpenMetrics: true})
}

func (metrics *httpMetrics) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		wrapped := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(wrapped, r)

		status := wrapped.Status()
		if status == 0 {
			status = http.StatusOK
		}
		route := chi.RouteContext(r.Context()).RoutePattern()
		if route == "" {
			route = "unmatched"
		}
		method := strings.ToUpper(r.Method)
		if !isKnownHTTPMethod(method) {
			method = "OTHER"
		}
		labels := prometheus.Labels{
			"method": method,
			"route":  route,
			"status": strconv.Itoa(status),
		}
		metrics.requests.With(labels).Inc()
		metrics.latency.With(labels).Observe(time.Since(started).Seconds())
	})
}

func isKnownHTTPMethod(method string) bool {
	switch strings.ToUpper(method) {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}

type pgxPoolCollector struct {
	pool                 poolStatsSource
	connections          *prometheus.Desc
	acquireCount         *prometheus.Desc
	emptyAcquireCount    *prometheus.Desc
	canceledAcquireCount *prometheus.Desc
	emptyAcquireWait     *prometheus.Desc
}

func newPGXPoolCollector(pool poolStatsSource) *pgxPoolCollector {
	return &pgxPoolCollector{
		pool:                 pool,
		connections:          prometheus.NewDesc("gomarket_db_pool_connections", "Current pgx pool connections by state.", []string{"state"}, nil),
		acquireCount:         prometheus.NewDesc("gomarket_db_pool_acquire_total", "Total connection acquisitions from the pgx pool.", nil, nil),
		emptyAcquireCount:    prometheus.NewDesc("gomarket_db_pool_empty_acquire_total", "Connection acquisitions that found no idle connection and had to wait or create one.", nil, nil),
		canceledAcquireCount: prometheus.NewDesc("gomarket_db_pool_canceled_acquire_total", "Connection acquisitions canceled before a connection was returned.", nil, nil),
		emptyAcquireWait:     prometheus.NewDesc("gomarket_db_pool_empty_acquire_wait_seconds_total", "Cumulative time spent waiting during empty pgx pool acquisitions.", nil, nil),
	}
}

func (collector *pgxPoolCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- collector.connections
	ch <- collector.acquireCount
	ch <- collector.emptyAcquireCount
	ch <- collector.canceledAcquireCount
	ch <- collector.emptyAcquireWait
}

func (collector *pgxPoolCollector) Collect(ch chan<- prometheus.Metric) {
	if collector.pool == nil {
		return
	}
	stats := collector.pool.Stat()
	for state, value := range map[string]float64{
		"acquired": float64(stats.AcquiredConns()),
		"idle":     float64(stats.IdleConns()),
		"total":    float64(stats.TotalConns()),
		"max":      float64(stats.MaxConns()),
	} {
		ch <- prometheus.MustNewConstMetric(collector.connections, prometheus.GaugeValue, value, state)
	}
	ch <- prometheus.MustNewConstMetric(collector.acquireCount, prometheus.CounterValue, float64(stats.AcquireCount()))
	ch <- prometheus.MustNewConstMetric(collector.emptyAcquireCount, prometheus.CounterValue, float64(stats.EmptyAcquireCount()))
	ch <- prometheus.MustNewConstMetric(collector.canceledAcquireCount, prometheus.CounterValue, float64(stats.CanceledAcquireCount()))
	ch <- prometheus.MustNewConstMetric(collector.emptyAcquireWait, prometheus.CounterValue, stats.EmptyAcquireWaitTime().Seconds())
}
