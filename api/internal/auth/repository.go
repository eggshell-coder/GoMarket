package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type repository struct {
	pool *pgxpool.Pool
}

func newRepository(pool *pgxpool.Pool) *repository {
	return &repository{pool: pool}
}

func (repo *repository) createUser(ctx context.Context, organizationID int64, email, passwordHash string) (int64, error) {
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, fmt.Errorf("begin registration transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO gomarket.users (organization_id, email, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id`, organizationID, email, passwordHash).Scan(&userID)
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			return 0, ErrEmailAlreadyRegistered
		}
		return 0, fmt.Errorf("insert user: %w", err)
	}

	result, err := tx.Exec(ctx, `
		INSERT INTO gomarket.user_roles (organization_id, user_id, role_id)
		SELECT $1, $2, id
		FROM gomarket.roles
		WHERE role_key = 'normal_user'`, organizationID, userID)
	if err != nil {
		return 0, fmt.Errorf("assign default role: %w", err)
	}
	if result.RowsAffected() != 1 {
		return 0, fmt.Errorf("default normal_user role is missing")
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO gomarket.audit_events
			(organization_id, actor_user_id, action_key, entity_type, entity_id)
		VALUES ($1, $2, 'account.registered', 'user', $2)`, organizationID, userID); err != nil {
		return 0, fmt.Errorf("record registration audit event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit registration: %w", err)
	}
	return userID, nil
}

func (repo *repository) findCredential(ctx context.Context, organizationID int64, email string) (int64, string, bool, error) {
	var userID int64
	var passwordHash string
	var active bool
	err := repo.pool.QueryRow(ctx, `
		SELECT id, password_hash, status = 'active'
		FROM gomarket.users
		WHERE organization_id = $1 AND email = $2`, organizationID, email).
		Scan(&userID, &passwordHash, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", false, ErrInvalidCredentials
	}
	if err != nil {
		return 0, "", false, fmt.Errorf("find login account: %w", err)
	}
	return userID, passwordHash, active, nil
}

func (repo *repository) createSession(ctx context.Context, organizationID, userID int64, familyKey string, tokenHash []byte, expiresAt time.Time) error {
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin login session transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var active bool
	if err := tx.QueryRow(ctx, `
		SELECT status = 'active'
		FROM gomarket.users
		WHERE organization_id = $1 AND id = $2
		FOR UPDATE`, organizationID, userID).Scan(&active); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidCredentials
		}
		return fmt.Errorf("lock login account: %w", err)
	}
	if !active {
		return ErrInvalidCredentials
	}
	if _, err := tx.Exec(ctx, `
		UPDATE gomarket.users SET last_login_at = CURRENT_TIMESTAMP
		WHERE organization_id = $1 AND id = $2`, organizationID, userID); err != nil {
		return fmt.Errorf("update last login time: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO gomarket.refresh_sessions
			(organization_id, user_id, token_hash, family_key, expires_at)
		VALUES ($1, $2, $3, $4, $5)`, organizationID, userID, tokenHash, familyKey, expiresAt); err != nil {
		return fmt.Errorf("create refresh session: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO gomarket.audit_events
			(organization_id, actor_user_id, action_key, entity_type, details)
		VALUES ($1, $2, 'session.login', 'user', jsonb_build_object('session_family', $3::text))`, organizationID, userID, familyKey); err != nil {
		return fmt.Errorf("record login audit event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit login session: %w", err)
	}
	return nil
}

func (repo *repository) rotateSession(ctx context.Context, oldTokenHash, newTokenHash []byte, newExpiresAt time.Time) (int64, int64, string, error) {
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, 0, "", fmt.Errorf("begin refresh transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var oldSessionID, organizationID, userID int64
	var familyKey string
	var userStatus string
	var expiresAt time.Time
	var revokedAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT s.id, s.organization_id, s.user_id, s.family_key, s.expires_at, s.revoked_at, u.status
		FROM gomarket.refresh_sessions AS s
		JOIN gomarket.users AS u
		  ON u.organization_id = s.organization_id AND u.id = s.user_id
		WHERE s.token_hash = $1
		FOR UPDATE OF s, u`, oldTokenHash).
		Scan(&oldSessionID, &organizationID, &userID, &familyKey, &expiresAt, &revokedAt, &userStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, "", ErrInvalidRefreshToken
	}
	if err != nil {
		return 0, 0, "", fmt.Errorf("lock refresh session: %w", err)
	}

	if revokedAt != nil || !expiresAt.After(time.Now()) || userStatus != "active" {
		if _, err := tx.Exec(ctx, `
			UPDATE gomarket.refresh_sessions
			SET revoked_at = COALESCE(revoked_at, CURRENT_TIMESTAMP)
			WHERE organization_id = $1 AND family_key = $2`, organizationID, familyKey); err != nil {
			return 0, 0, "", fmt.Errorf("revoke reused refresh family: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO gomarket.audit_events
				(organization_id, actor_user_id, action_key, entity_type, entity_id, details)
			VALUES ($1, $2, 'session.refresh_reuse_detected', 'refresh_session', $3,
				jsonb_build_object('session_family', $4::text))`, organizationID, userID, oldSessionID, familyKey); err != nil {
			return 0, 0, "", fmt.Errorf("record refresh reuse audit event: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return 0, 0, "", fmt.Errorf("commit refresh reuse revocation: %w", err)
		}
		return 0, 0, "", ErrInvalidRefreshToken
	}

	if _, err := tx.Exec(ctx, `
		UPDATE gomarket.refresh_sessions
		SET revoked_at = CURRENT_TIMESTAMP
		WHERE organization_id = $1 AND id = $2 AND revoked_at IS NULL`, organizationID, oldSessionID); err != nil {
		return 0, 0, "", fmt.Errorf("revoke old refresh session: %w", err)
	}

	var newSessionID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO gomarket.refresh_sessions
			(organization_id, user_id, token_hash, family_key, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id`, organizationID, userID, newTokenHash, familyKey, newExpiresAt).
		Scan(&newSessionID)
	if err != nil {
		return 0, 0, "", fmt.Errorf("create rotated refresh session: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE gomarket.refresh_sessions
		SET replaced_by_session_id = $3
		WHERE organization_id = $1 AND id = $2`, organizationID, oldSessionID, newSessionID); err != nil {
		return 0, 0, "", fmt.Errorf("link rotated refresh session: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO gomarket.audit_events
			(organization_id, actor_user_id, action_key, entity_type, entity_id, details)
		VALUES ($1, $2, 'session.refresh', 'refresh_session', $3,
			jsonb_build_object('session_family', $4::text))`, organizationID, userID, newSessionID, familyKey); err != nil {
		return 0, 0, "", fmt.Errorf("record refresh audit event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, 0, "", fmt.Errorf("commit refresh rotation: %w", err)
	}
	return organizationID, userID, familyKey, nil
}

func (repo *repository) revokeRefreshFamily(ctx context.Context, tokenHash []byte) error {
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin logout transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var organizationID, userID, sessionID int64
	var familyKey string
	err = tx.QueryRow(ctx, `
		SELECT organization_id, user_id, id, family_key
		FROM gomarket.refresh_sessions
		WHERE token_hash = $1
		FOR UPDATE`, tokenHash).Scan(&organizationID, &userID, &sessionID, &familyKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find refresh family for logout: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE gomarket.refresh_sessions
		SET revoked_at = COALESCE(revoked_at, CURRENT_TIMESTAMP)
		WHERE organization_id = $1 AND family_key = $2`, organizationID, familyKey); err != nil {
		return fmt.Errorf("revoke refresh family: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO gomarket.audit_events
			(organization_id, actor_user_id, action_key, entity_type, entity_id,
			 details)
		VALUES ($1, $2, 'session.logout', 'refresh_session', $3,
			jsonb_build_object('session_family', $4::text))`, organizationID, userID, sessionID, familyKey); err != nil {
		return fmt.Errorf("record logout audit event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit logout: %w", err)
	}
	return nil
}

func (repo *repository) sessionFamilyActive(ctx context.Context, organizationID, userID int64, familyKey string) (bool, error) {
	var active bool
	err := repo.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM gomarket.users AS u
			JOIN gomarket.refresh_sessions AS s
			  ON s.organization_id = u.organization_id AND s.user_id = u.id
			WHERE u.organization_id = $1
			  AND u.id = $2
			  AND u.status = 'active'
			  AND s.family_key = $3
			  AND s.revoked_at IS NULL
			  AND s.expires_at > CURRENT_TIMESTAMP
		)`, organizationID, userID, familyKey).Scan(&active)
	if err != nil {
		return false, fmt.Errorf("check active session family: %w", err)
	}
	return active, nil
}

func (repo *repository) hasPermission(ctx context.Context, organizationID, userID int64, permissionKey string) (bool, error) {
	var allowed bool
	err := repo.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM gomarket.user_roles AS ur
			JOIN gomarket.role_permissions AS rp ON rp.role_id = ur.role_id
			WHERE ur.organization_id = $1
			  AND ur.user_id = $2
			  AND rp.permission_key = $3
		)`, organizationID, userID, permissionKey).Scan(&allowed)
	if err != nil {
		return false, fmt.Errorf("check permission: %w", err)
	}
	return allowed, nil
}

func (repo *repository) profile(ctx context.Context, organizationID, userID int64) (Profile, error) {
	var profile Profile
	err := repo.pool.QueryRow(ctx, `
		SELECT u.id, u.organization_id, u.email, u.status, u.created_at,
		       COALESCE(array_agg(r.role_key) FILTER (WHERE r.role_key IS NOT NULL), ARRAY[]::text[])
		FROM gomarket.users AS u
		LEFT JOIN gomarket.user_roles AS ur
		  ON ur.organization_id = u.organization_id AND ur.user_id = u.id
		LEFT JOIN gomarket.roles AS r ON r.id = ur.role_id
		WHERE u.organization_id = $1 AND u.id = $2
		GROUP BY u.id`, organizationID, userID).
		Scan(&profile.ID, &profile.OrganizationID, &profile.Email, &profile.Status, &profile.CreatedAt, &profile.Roles)
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, ErrInvalidAccessToken
	}
	if err != nil {
		return Profile{}, fmt.Errorf("load profile: %w", err)
	}
	return profile, nil
}
