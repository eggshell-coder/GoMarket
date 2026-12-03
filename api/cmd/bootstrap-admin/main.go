package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"os"
	"strconv"
	"strings"

	"example.com/gomarket/api/internal/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := bootstrap(context.Background()); err != nil {
		logger.Error("admin_bootstrap_failed", "error", err)
		os.Exit(1)
	}
	logger.Info("admin_bootstrap_complete")
}

func bootstrap(ctx context.Context) error {
	databaseURL := strings.TrimSpace(os.Getenv("BOOTSTRAP_DATABASE_URL"))
	if databaseURL == "" {
		return fmt.Errorf("BOOTSTRAP_DATABASE_URL is required")
	}
	organizationID, err := strconv.ParseInt(strings.TrimSpace(os.Getenv("AUTH_ORGANIZATION_ID")), 10, 64)
	if err != nil || organizationID < 1 {
		return fmt.Errorf("AUTH_ORGANIZATION_ID must be a positive integer")
	}
	email := strings.ToLower(strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_EMAIL")))
	password := os.Getenv("BOOTSTRAP_ADMIN_PASSWORD")
	if email == "" || len(password) < 12 || len(password) > 128 {
		return fmt.Errorf("BOOTSTRAP_ADMIN_EMAIL and a 12–128 byte BOOTSTRAP_ADMIN_PASSWORD are required")
	}
	parsedEmail, err := mail.ParseAddress(email)
	if err != nil || parsedEmail.Address != email {
		return fmt.Errorf("BOOTSTRAP_ADMIN_EMAIL must be a valid email address")
	}
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("hash bootstrap password: %w", err)
	}

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping PostgreSQL: %w", err)
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin bootstrap transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('gomarket-initial-admin:' || $1::bigint::text, 0))`, organizationID); err != nil {
		return fmt.Errorf("lock admin bootstrap: %w", err)
	}
	var adminExists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM gomarket.user_roles AS ur
			JOIN gomarket.roles AS r ON r.id = ur.role_id
			WHERE ur.organization_id = $1 AND r.role_key = 'admin'
		)`, organizationID).Scan(&adminExists); err != nil {
		return fmt.Errorf("check existing administrator: %w", err)
	}
	if adminExists {
		return fmt.Errorf("an administrator already exists for organization %d", organizationID)
	}
	var userID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO gomarket.users (organization_id, email, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id`, organizationID, email, passwordHash).Scan(&userID)
	if err != nil {
		return fmt.Errorf("create administrator account: %w", err)
	}
	result, err := tx.Exec(ctx, `
		INSERT INTO gomarket.user_roles (organization_id, user_id, role_id)
		SELECT $1, $2, id FROM gomarket.roles WHERE role_key = 'admin'`, organizationID, userID)
	if err != nil {
		return fmt.Errorf("assign administrator role: %w", err)
	}
	if result.RowsAffected() != 1 {
		return errors.New("admin reference role is missing; apply schema migration first")
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO gomarket.audit_events
			(organization_id, actor_user_id, action_key, entity_type, entity_id)
		VALUES ($1, $2, 'account.initial_admin_bootstrapped', 'user', $2)`, organizationID, userID); err != nil {
		return fmt.Errorf("record bootstrap audit event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit administrator bootstrap: %w", err)
	}
	return nil
}
