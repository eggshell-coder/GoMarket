package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"time"

	"example.com/gomarket/api/internal/auth"
	"example.com/gomarket/api/internal/catalog"
	"example.com/gomarket/api/internal/inventory"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type databasePinger interface {
	Ping(context.Context) error
}

type RouterOptions struct {
	ReadinessCheckTimeout time.Duration
	AuthService           *auth.Service
	AppOrigin             string
	SecureCookies         bool
	TrustedProxyCIDRs     []*net.IPNet
	CatalogService        *catalog.Service
	InventoryService      *inventory.Service
}

func NewRouter(database databasePinger, logger *slog.Logger) http.Handler {
	return NewRouterWithOptions(database, logger, RouterOptions{
		ReadinessCheckTimeout: 2 * time.Second,
	})
}

func NewRouterWithOptions(database databasePinger, logger *slog.Logger, options RouterOptions) http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	var poolStats poolStatsSource
	if source, ok := database.(poolStatsSource); ok {
		poolStats = source
	}
	metrics := newHTTPMetrics(poolStats)
	router.Use(metrics.middleware)
	router.Use(cors(options.AppOrigin))
	router.Use(requestLogger(logger))
	router.Use(panicRecovery(logger))
	router.Use(middleware.Timeout(15 * time.Second))
	router.Handle("/metrics", metrics.handler())

	router.Get("/health/live", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	router.Get("/health/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), options.ReadinessCheckTimeout)
		defer cancel()
		if err := database.Ping(ctx); err != nil {
			logger.WarnContext(ctx, "readiness_check_failed", "request_id", middleware.GetReqID(r.Context()))
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	if options.AuthService != nil {
		authHandler := newAuthHandler(options.AuthService, logger, options.AppOrigin, options.SecureCookies)
		limiter := newFixedWindowLimiter(10, time.Minute, 10_000)
		router.Route("/api/v1", func(api chi.Router) {
			api.With(limiter.middleware("register", logger, options.TrustedProxyCIDRs)).Post("/auth/register", authHandler.register)
			api.With(limiter.middleware("login", logger, options.TrustedProxyCIDRs)).Post("/auth/login", authHandler.login)
			api.Post("/auth/refresh", authHandler.refresh)
			api.Post("/auth/logout", authHandler.logout)
			api.Group(func(protected chi.Router) {
				protected.Use(authentication(authHandler.service, logger))
				protected.With(requirePermission(authHandler.service, "profile.read_own", logger)).Get("/users/me", authHandler.profile)
				if options.CatalogService != nil {
					catalogHandler := newCatalogHandler(options.CatalogService, logger)
					protected.With(requirePermission(authHandler.service, "catalog.category.read", logger)).Get("/categories", catalogHandler.listCategories)
					protected.With(requirePermission(authHandler.service, "catalog.category.manage", logger)).Post("/categories", catalogHandler.createCategory)
					protected.With(requirePermission(authHandler.service, "catalog.category.manage", logger)).Put("/categories/{categoryID}", catalogHandler.updateCategory)
					protected.With(requirePermission(authHandler.service, "catalog.category.manage", logger)).Post("/categories/{categoryID}/archive", catalogHandler.archiveCategory)
					protected.With(requirePermission(authHandler.service, "catalog.product.read", logger)).Get("/products", catalogHandler.listProducts)
					protected.With(requirePermission(authHandler.service, "catalog.product.read", logger)).Get("/products/{productID}", catalogHandler.getProduct)
					protected.With(requirePermission(authHandler.service, "catalog.product.create", logger)).Post("/products", catalogHandler.createProduct)
					protected.With(requirePermission(authHandler.service, "catalog.product.update", logger)).Put("/products/{productID}", catalogHandler.updateProduct)
					protected.With(requirePermission(authHandler.service, "catalog.product.archive", logger)).Post("/products/{productID}/archive", catalogHandler.archiveProduct)
				}
				if options.InventoryService != nil {
					inventoryHandler := newInventoryHandler(options.InventoryService, logger, metrics)
					protected.With(requirePermission(authHandler.service, "inventory.read", logger)).Get("/warehouses", inventoryHandler.listWarehouses)
					protected.With(requirePermission(authHandler.service, "inventory.receive", logger)).Get("/suppliers", inventoryHandler.listSuppliers)
					protected.With(requirePermission(authHandler.service, "suppliers.manage", logger)).Post("/suppliers", inventoryHandler.createSupplier)
					protected.With(requirePermission(authHandler.service, "inventory.receive", logger)).Post("/inventory/receipts", inventoryHandler.receive)
					protected.With(requirePermission(authHandler.service, "inventory.adjust", logger)).Post("/inventory/adjustments", inventoryHandler.adjust)
					protected.With(requirePermission(authHandler.service, "inventory.read", logger)).Get("/inventory/balances", inventoryHandler.balances)
					protected.With(requirePermission(authHandler.service, "inventory.read", logger)).Get("/inventory/movements", inventoryHandler.movements)
					protected.With(requirePermission(authHandler.service, "audit.read", logger)).Get("/audit-events", inventoryHandler.auditEvents)
				}
				admin := newAdminHandler(authHandler.service, logger)
				protected.With(requirePermission(authHandler.service, "users.manage", logger)).Get("/admin/users", admin.listUsers)
				protected.With(limiter.middleware("admin-user-create", logger, options.TrustedProxyCIDRs), requirePermission(authHandler.service, "users.manage", logger)).Post("/admin/users", admin.createUser)
				protected.With(requirePermission(authHandler.service, "users.manage", logger)).Patch("/admin/users/{userID}", admin.setStatus)
				protected.With(requirePermission(authHandler.service, "roles.assign", logger)).Get("/admin/roles", admin.listRoles)
				protected.With(requirePermission(authHandler.service, "roles.assign", logger)).Put("/admin/users/{userID}/roles", admin.setRoles)
				protected.With(requirePermission(authHandler.service, "warehouse_scopes.manage", logger)).Put("/admin/users/{userID}/warehouse-scopes", admin.setScopes)
				protected.With(requirePermission(authHandler.service, "roles.assign", logger), requirePermission(authHandler.service, "warehouse_scopes.manage", logger)).Put("/admin/users/{userID}/access", admin.setAccess)
			})
		})
	}

	return router
}

func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()
			tracked := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(tracked, r)
			status := tracked.Status()
			if status == 0 {
				status = http.StatusOK
			}
			logger.InfoContext(r.Context(), "http_request",
				"request_id", middleware.GetReqID(r.Context()),
				"method", r.Method,
				"path", r.URL.Path,
				"status", status,
				"duration_ms", time.Since(started).Milliseconds(),
			)
		})
	}
}

func panicRecovery(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tracked := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.ErrorContext(r.Context(), "http_handler_panic",
						"request_id", middleware.GetReqID(r.Context()),
						"panic", recovered,
						"stack", string(debug.Stack()),
					)
					if tracked.Status() == 0 {
						writeJSON(tracked, http.StatusInternalServerError, map[string]any{
							"error": map[string]string{
								"code":       "internal_error",
								"message":    "An unexpected error occurred.",
								"request_id": middleware.GetReqID(r.Context()),
							},
						})
					}
				}
			}()
			next.ServeHTTP(tracked, r)
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		// The response may already be committed; keep the failure visible to logs
		// without attempting to append a second response body.
		slog.Error("encode_http_response_failed", "error", err)
	}
}
