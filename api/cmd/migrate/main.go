package main

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	migrate "github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(); err != nil {
		logger.Error("database_migration_failed", "error", err)
		os.Exit(1)
	}
	logger.Info("database_migration_complete")
}

func run() error {
	databaseURL := strings.TrimSpace(os.Getenv("MIGRATIONS_DATABASE_URL"))
	if databaseURL == "" {
		return fmt.Errorf("MIGRATIONS_DATABASE_URL is required; use a migration-owner connection, not the API runtime role")
	}
	migrationsPath := strings.TrimSpace(os.Getenv("MIGRATIONS_DIR"))
	if migrationsPath == "" {
		migrationsPath = "../db/migrations"
	}
	absolutePath, err := filepath.Abs(migrationsPath)
	if err != nil {
		return fmt.Errorf("resolve migrations directory: %w", err)
	}
	sourceURL := migrationSourceURL(absolutePath, runtime.GOOS == "windows")

	runner, err := migrate.New(sourceURL, databaseURL)
	if err != nil {
		return fmt.Errorf("create migration runner: %w", err)
	}
	defer func() { _, _ = runner.Close() }()

	if err := runner.Up(); err != nil && err != migrate.ErrNoChange {
		version, dirty, versionErr := runner.Version()
		if versionErr != nil && versionErr != migrate.ErrNilVersion {
			return fmt.Errorf("apply migrations (%v); inspect migration state: %w", err, versionErr)
		}
		return fmt.Errorf("apply migrations at version %d (dirty=%t): %w", version, dirty, err)
	}
	return nil
}

func migrationSourceURL(absolutePath string, windows bool) string {
	sourcePath := absolutePath
	if windows {
		// filepath.ToSlash follows the host OS, which makes Windows-path tests
		// fail when they run on Unix (and vice versa). Normalize according to
		// the path's target platform instead.
		sourcePath = strings.ReplaceAll(sourcePath, `\`, "/")
	} else {
		sourcePath = filepath.ToSlash(sourcePath)
	}
	if windows && len(sourcePath) >= 2 && sourcePath[1] == ':' {
		// golang-migrate's file driver joins URL host and path. Keep the drive
		// letter as the host so it receives E:/path rather than /E:/path.
		volume := sourcePath[:2]
		relativeToVolume := strings.TrimPrefix(sourcePath[2:], "/")
		return (&url.URL{Scheme: "file", Host: volume, Path: "/" + relativeToVolume}).String()
	}
	return (&url.URL{Scheme: "file", Path: sourcePath}).String()
}
