package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/gomarket/api/internal/auth"
	"example.com/gomarket/api/internal/catalog"
	"example.com/gomarket/api/internal/config"
	"example.com/gomarket/api/internal/database"
	"example.com/gomarket/api/internal/httpapi"
	"example.com/gomarket/api/internal/inventory"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)
	if err := run(logger); err != nil {
		logger.Error("api_stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	pool, err := database.NewPool(cfg.DatabaseURL, cfg.DatabaseMaxConnections)
	if err != nil {
		return err
	}
	defer pool.Close()
	authService, err := auth.NewService(pool, cfg.OrganizationID, cfg.AccessTokenSecret)
	if err != nil {
		return err
	}
	catalogService, err := catalog.NewService(pool)
	if err != nil {
		return err
	}
	inventoryService, err := inventory.NewService(pool)
	if err != nil {
		return err
	}

	server := &http.Server{
		Addr: cfg.HTTPAddress,
		Handler: httpapi.NewRouterWithOptions(pool, logger, httpapi.RouterOptions{
			ReadinessCheckTimeout: cfg.ReadinessCheckTimeout,
			AuthService:           authService,
			AppOrigin:             cfg.AppOrigin,
			SecureCookies:         cfg.SecureCookies,
			TrustedProxyCIDRs:     cfg.TrustedProxyCIDRs,
			CatalogService:        catalogService,
			InventoryService:      inventoryService,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	shutdownSignals, stopSignalNotifications := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM,
	)
	defer stopSignalNotifications()

	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("http_server_starting", "address", cfg.HTTPAddress)
		if serveErr := server.ListenAndServe(); !errors.Is(serveErr, http.ErrServerClosed) {
			serverErrors <- serveErr
		}
	}()

	select {
	case err := <-serverErrors:
		return err
	case <-shutdownSignals.Done():
		logger.Info("http_server_shutdown_started")
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancelShutdown()
	if err := server.Shutdown(shutdownCtx); err != nil {
		_ = server.Close()
		return err
	}
	logger.Info("http_server_shutdown_complete")
	return nil
}
