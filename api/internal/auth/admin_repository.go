package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (repo *repository) listManagedUsers(ctx context.Context, org int64, search, status string, page, perPage int) (ManagedUserPage, error) {
	pattern := "%"
	if search != "" {
		pattern = escapeAdminSearch(search) + "%"
	}
	var total int64
	if err := repo.pool.QueryRow(ctx, `SELECT count(*) FROM gomarket.users WHERE organization_id=$1 AND ($2='' OR status=$2) AND ($3='' OR email LIKE $4 ESCAPE '\')`, org, status, search, pattern).Scan(&total); err != nil {
		return ManagedUserPage{}, fmt.Errorf("count managed users: %w", err)
	}
	offset := int64(page-1) * int64(perPage)
	rows, err := repo.pool.Query(ctx, `
		SELECT u.id, u.email, u.status, u.created_at, u.last_login_at,
		       COALESCE(roles.keys, ARRAY[]::text[]), COALESCE(scopes.ids, ARRAY[]::bigint[])
		FROM gomarket.users AS u
		LEFT JOIN LATERAL (
			SELECT array_agg(r.role_key ORDER BY r.role_key) AS keys
			FROM gomarket.user_roles AS ur JOIN gomarket.roles AS r ON r.id=ur.role_id
			WHERE ur.organization_id=u.organization_id AND ur.user_id=u.id
		) AS roles ON TRUE
		LEFT JOIN LATERAL (
			SELECT array_agg(s.warehouse_id ORDER BY s.warehouse_id) AS ids
			FROM gomarket.user_warehouse_scopes AS s
			WHERE s.organization_id=u.organization_id AND s.user_id=u.id
		) AS scopes ON TRUE
		WHERE u.organization_id=$1 AND ($2='' OR u.status=$2)
		  AND ($3='' OR u.email LIKE $4 ESCAPE '\')
		ORDER BY lower(u.email), u.id LIMIT $5 OFFSET $6`, org, status, search, pattern, perPage, offset)
	if err != nil {
		return ManagedUserPage{}, fmt.Errorf("list managed users: %w", err)
	}
	defer rows.Close()
	items := make([]ManagedUser, 0, perPage)
	for rows.Next() {
		var item ManagedUser
		if err := rows.Scan(&item.ID, &item.Email, &item.Status, &item.CreatedAt, &item.LastLoginAt, &item.Roles, &item.WarehouseIDs); err != nil {
			return ManagedUserPage{}, fmt.Errorf("scan managed user: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ManagedUserPage{}, fmt.Errorf("iterate managed users: %w", err)
	}
	totalPages := (total + int64(perPage) - 1) / int64(perPage)
	return ManagedUserPage{Items: items, Page: page, PerPage: perPage, TotalItems: total, TotalPages: totalPages}, nil
}

func (repo *repository) listManagedRoles(ctx context.Context) ([]ManagedRole, error) {
	rows, err := repo.pool.Query(ctx, `SELECT r.role_key,r.display_name,COALESCE(array_agg(rp.permission_key ORDER BY rp.permission_key) FILTER (WHERE rp.permission_key IS NOT NULL),ARRAY[]::text[]) FROM gomarket.roles r LEFT JOIN gomarket.role_permissions rp ON rp.role_id=r.id GROUP BY r.id ORDER BY r.role_key`)
	if err != nil {
		return nil, fmt.Errorf("list managed roles: %w", err)
	}
	defer rows.Close()
	items := make([]ManagedRole, 0, 3)
	for rows.Next() {
		var item ManagedRole
		if err := rows.Scan(&item.Key, &item.Name, &item.Permissions); err != nil {
			return nil, fmt.Errorf("scan managed role: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate managed roles: %w", err)
	}
	return items, nil
}

func (repo *repository) createManagedUser(ctx context.Context, actor Principal, requestID, email, passwordHash, roleKey string, warehouseIDs []int64) (ManagedUser, error) {
	if roleKey != "manager" && len(warehouseIDs) > 0 {
		return ManagedUser{}, ErrAdminInvalidInput
	}
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return ManagedUser{}, fmt.Errorf("begin managed user creation: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = validateWarehouseIDs(ctx, tx, actor.OrganizationID, warehouseIDs); err != nil {
		return ManagedUser{}, err
	}
	var userID int64
	err = tx.QueryRow(ctx, `INSERT INTO gomarket.users(organization_id,email,password_hash) VALUES($1,$2,$3) RETURNING id`, actor.OrganizationID, email, passwordHash).Scan(&userID)
	if err != nil {
		if uniqueViolationAuth(err) {
			return ManagedUser{}, ErrEmailAlreadyRegistered
		}
		return ManagedUser{}, fmt.Errorf("insert managed user: %w", err)
	}
	result, err := tx.Exec(ctx, `INSERT INTO gomarket.user_roles(organization_id,user_id,role_id,assigned_by_user_id) SELECT $1,$2,r.id,$3 FROM gomarket.roles r WHERE r.role_key=$4`, actor.OrganizationID, userID, actor.UserID, roleKey)
	if err != nil {
		return ManagedUser{}, fmt.Errorf("assign initial role: %w", err)
	}
	if result.RowsAffected() != 1 {
		return ManagedUser{}, fmt.Errorf("role not found: %s", roleKey)
	}
	for _, warehouseID := range warehouseIDs {
		if _, err = tx.Exec(ctx, `INSERT INTO gomarket.user_warehouse_scopes(organization_id,user_id,warehouse_id,granted_by_user_id) VALUES($1,$2,$3,$4)`, actor.OrganizationID, userID, warehouseID, actor.UserID); err != nil {
			return ManagedUser{}, fmt.Errorf("assign initial warehouse scope: %w", err)
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO gomarket.audit_events(organization_id,actor_user_id,action_key,entity_type,entity_id,request_id,details) VALUES($1,$2,'user.created','user',$3,$4,jsonb_build_object('email',$5::text,'role_key',$6::text,'warehouse_ids',$7::bigint[]))`, actor.OrganizationID, actor.UserID, userID, requestID, email, roleKey, warehouseIDs); err != nil {
		return ManagedUser{}, fmt.Errorf("audit managed user creation: %w", err)
	}
	item, err := loadManagedUser(ctx, tx, actor.OrganizationID, userID)
	if err != nil {
		return ManagedUser{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return ManagedUser{}, fmt.Errorf("commit managed user creation: %w", err)
	}
	return item, nil
}

func (repo *repository) setManagedUserRoles(ctx context.Context, actor Principal, requestID string, userID int64, roleKeys []string) (ManagedUser, error) {
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return ManagedUser{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = lockAdminRoleChanges(ctx, tx, actor.OrganizationID); err != nil {
		return ManagedUser{}, err
	}
	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM gomarket.users WHERE organization_id=$1 AND id=$2 FOR UPDATE`, actor.OrganizationID, userID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ManagedUser{}, ErrAdminNotFound
	}
	if err != nil {
		return ManagedUser{}, fmt.Errorf("lock managed user: %w", err)
	}
	var hasAdmin bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM gomarket.user_roles ur JOIN gomarket.roles r ON r.id=ur.role_id WHERE ur.organization_id=$1 AND ur.user_id=$2 AND r.role_key='admin')`, actor.OrganizationID, userID).Scan(&hasAdmin); err != nil {
		return ManagedUser{}, err
	}
	wantsAdmin := containsRole(roleKeys, "admin")
	if hasAdmin && status == "active" && !wantsAdmin {
		var otherAdmins int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM gomarket.users u JOIN gomarket.user_roles ur ON ur.organization_id=u.organization_id AND ur.user_id=u.id JOIN gomarket.roles r ON r.id=ur.role_id WHERE u.organization_id=$1 AND u.status='active' AND r.role_key='admin' AND u.id<>$2`, actor.OrganizationID, userID).Scan(&otherAdmins); err != nil {
			return ManagedUser{}, err
		}
		if otherAdmins == 0 {
			return ManagedUser{}, ErrLastAdministrator
		}
	}
	var found int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM gomarket.roles WHERE role_key=ANY($1::text[])`, roleKeys).Scan(&found); err != nil {
		return ManagedUser{}, err
	}
	if found != len(roleKeys) {
		return ManagedUser{}, ErrAdminInvalidInput
	}
	if _, err = tx.Exec(ctx, `DELETE FROM gomarket.user_roles WHERE organization_id=$1 AND user_id=$2`, actor.OrganizationID, userID); err != nil {
		return ManagedUser{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO gomarket.user_roles(organization_id,user_id,role_id,assigned_by_user_id) SELECT $1,$2,r.id,$3 FROM gomarket.roles r WHERE r.role_key=ANY($4::text[])`, actor.OrganizationID, userID, actor.UserID, roleKeys); err != nil {
		return ManagedUser{}, fmt.Errorf("replace user roles: %w", err)
	}
	if !containsRole(roleKeys, "manager") {
		if _, err = tx.Exec(ctx, `DELETE FROM gomarket.user_warehouse_scopes WHERE organization_id=$1 AND user_id=$2`, actor.OrganizationID, userID); err != nil {
			return ManagedUser{}, fmt.Errorf("remove scopes from non-manager: %w", err)
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO gomarket.audit_events(organization_id,actor_user_id,action_key,entity_type,entity_id,request_id,details) VALUES($1,$2,'user.roles_changed','user',$3,$4,jsonb_build_object('role_keys',$5::text[]))`, actor.OrganizationID, actor.UserID, userID, requestID, roleKeys); err != nil {
		return ManagedUser{}, err
	}
	item, err := loadManagedUser(ctx, tx, actor.OrganizationID, userID)
	if err != nil {
		return ManagedUser{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return ManagedUser{}, fmt.Errorf("commit role assignment: %w", err)
	}
	return item, nil
}

func (repo *repository) setManagedUserAccess(ctx context.Context, actor Principal, requestID string, userID int64, roleKeys []string, warehouseIDs []int64) (ManagedUser, error) {
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return ManagedUser{}, fmt.Errorf("begin managed access update: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = lockAdminRoleChanges(ctx, tx, actor.OrganizationID); err != nil {
		return ManagedUser{}, err
	}
	if containsRole(roleKeys, "manager") {
		if err = validateWarehouseIDs(ctx, tx, actor.OrganizationID, warehouseIDs); err != nil {
			return ManagedUser{}, err
		}
	}
	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM gomarket.users WHERE organization_id=$1 AND id=$2 FOR UPDATE`, actor.OrganizationID, userID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ManagedUser{}, ErrAdminNotFound
	}
	if err != nil {
		return ManagedUser{}, fmt.Errorf("lock managed user access: %w", err)
	}
	before, err := loadManagedUser(ctx, tx, actor.OrganizationID, userID)
	if err != nil {
		return ManagedUser{}, err
	}
	var hasAdmin bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM gomarket.user_roles ur JOIN gomarket.roles r ON r.id=ur.role_id WHERE ur.organization_id=$1 AND ur.user_id=$2 AND r.role_key='admin')`, actor.OrganizationID, userID).Scan(&hasAdmin); err != nil {
		return ManagedUser{}, err
	}
	if hasAdmin && status == "active" && !containsRole(roleKeys, "admin") {
		var otherAdmins int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM gomarket.users u JOIN gomarket.user_roles ur ON ur.organization_id=u.organization_id AND ur.user_id=u.id JOIN gomarket.roles r ON r.id=ur.role_id WHERE u.organization_id=$1 AND u.status='active' AND r.role_key='admin' AND u.id<>$2`, actor.OrganizationID, userID).Scan(&otherAdmins); err != nil {
			return ManagedUser{}, err
		}
		if otherAdmins == 0 {
			return ManagedUser{}, ErrLastAdministrator
		}
	}
	var found int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM gomarket.roles WHERE role_key=ANY($1::text[])`, roleKeys).Scan(&found); err != nil {
		return ManagedUser{}, err
	}
	if found != len(roleKeys) {
		return ManagedUser{}, ErrAdminInvalidInput
	}
	if _, err = tx.Exec(ctx, `DELETE FROM gomarket.user_roles WHERE organization_id=$1 AND user_id=$2`, actor.OrganizationID, userID); err != nil {
		return ManagedUser{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO gomarket.user_roles(organization_id,user_id,role_id,assigned_by_user_id) SELECT $1,$2,r.id,$3 FROM gomarket.roles r WHERE r.role_key=ANY($4::text[])`, actor.OrganizationID, userID, actor.UserID, roleKeys); err != nil {
		return ManagedUser{}, fmt.Errorf("replace user roles: %w", err)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM gomarket.user_warehouse_scopes WHERE organization_id=$1 AND user_id=$2`, actor.OrganizationID, userID); err != nil {
		return ManagedUser{}, err
	}
	for _, warehouseID := range warehouseIDs {
		if _, err = tx.Exec(ctx, `INSERT INTO gomarket.user_warehouse_scopes(organization_id,user_id,warehouse_id,granted_by_user_id) VALUES($1,$2,$3,$4)`, actor.OrganizationID, userID, warehouseID, actor.UserID); err != nil {
			return ManagedUser{}, fmt.Errorf("replace warehouse scope: %w", err)
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO gomarket.audit_events(organization_id,actor_user_id,action_key,entity_type,entity_id,request_id,details) VALUES($1,$2,'user.access_changed','user',$3,$4,jsonb_build_object('previous_role_keys',$5::text[],'role_keys',$6::text[],'previous_warehouse_ids',$7::bigint[],'warehouse_ids',$8::bigint[]))`, actor.OrganizationID, actor.UserID, userID, requestID, before.Roles, roleKeys, before.WarehouseIDs, warehouseIDs); err != nil {
		return ManagedUser{}, fmt.Errorf("audit access update: %w", err)
	}
	item, err := loadManagedUser(ctx, tx, actor.OrganizationID, userID)
	if err != nil {
		return ManagedUser{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return ManagedUser{}, fmt.Errorf("commit managed access update: %w", err)
	}
	return item, nil
}

func (repo *repository) setManagedUserScopes(ctx context.Context, actor Principal, requestID string, userID int64, warehouseIDs []int64) (ManagedUser, error) {
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return ManagedUser{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = lockAdminRoleChanges(ctx, tx, actor.OrganizationID); err != nil {
		return ManagedUser{}, err
	}
	var lockedUserID int64
	err = tx.QueryRow(ctx, `SELECT id FROM gomarket.users WHERE organization_id=$1 AND id=$2 FOR UPDATE`, actor.OrganizationID, userID).Scan(&lockedUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ManagedUser{}, ErrAdminNotFound
	}
	if err != nil {
		return ManagedUser{}, err
	}
	var manager bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM gomarket.user_roles ur JOIN gomarket.roles r ON r.id=ur.role_id WHERE ur.organization_id=$1 AND ur.user_id=$2 AND r.role_key='manager')`, actor.OrganizationID, userID).Scan(&manager)
	if err != nil {
		return ManagedUser{}, err
	}
	if !manager {
		var exists bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM gomarket.users WHERE organization_id=$1 AND id=$2)`, actor.OrganizationID, userID).Scan(&exists); err != nil {
			return ManagedUser{}, err
		}
		if !exists {
			return ManagedUser{}, ErrAdminNotFound
		}
		return ManagedUser{}, ErrAdminInvalidInput
	}
	if err = validateWarehouseIDs(ctx, tx, actor.OrganizationID, warehouseIDs); err != nil {
		return ManagedUser{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM gomarket.user_warehouse_scopes WHERE organization_id=$1 AND user_id=$2`, actor.OrganizationID, userID); err != nil {
		return ManagedUser{}, err
	}
	for _, warehouseID := range warehouseIDs {
		if _, err = tx.Exec(ctx, `INSERT INTO gomarket.user_warehouse_scopes(organization_id,user_id,warehouse_id,granted_by_user_id) VALUES($1,$2,$3,$4)`, actor.OrganizationID, userID, warehouseID, actor.UserID); err != nil {
			return ManagedUser{}, fmt.Errorf("replace warehouse scope: %w", err)
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO gomarket.audit_events(organization_id,actor_user_id,action_key,entity_type,entity_id,request_id,details) VALUES($1,$2,'user.warehouse_scopes_changed','user',$3,$4,jsonb_build_object('warehouse_ids',$5::bigint[]))`, actor.OrganizationID, actor.UserID, userID, requestID, warehouseIDs); err != nil {
		return ManagedUser{}, err
	}
	item, err := loadManagedUser(ctx, tx, actor.OrganizationID, userID)
	if err != nil {
		return ManagedUser{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return ManagedUser{}, fmt.Errorf("commit warehouse scope update: %w", err)
	}
	return item, nil
}

func (repo *repository) setManagedUserStatus(ctx context.Context, actor Principal, requestID string, userID int64, nextStatus string) (ManagedUser, error) {
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return ManagedUser{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = lockAdminRoleChanges(ctx, tx, actor.OrganizationID); err != nil {
		return ManagedUser{}, err
	}
	var current string
	err = tx.QueryRow(ctx, `SELECT status FROM gomarket.users WHERE organization_id=$1 AND id=$2 FOR UPDATE`, actor.OrganizationID, userID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return ManagedUser{}, ErrAdminNotFound
	}
	if err != nil {
		return ManagedUser{}, err
	}
	if current == nextStatus {
		item, err := loadManagedUser(ctx, tx, actor.OrganizationID, userID)
		if err != nil {
			return ManagedUser{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return ManagedUser{}, err
		}
		return item, nil
	}
	var admin bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM gomarket.user_roles ur JOIN gomarket.roles r ON r.id=ur.role_id WHERE ur.organization_id=$1 AND ur.user_id=$2 AND r.role_key='admin')`, actor.OrganizationID, userID).Scan(&admin); err != nil {
		return ManagedUser{}, err
	}
	if current == "active" && nextStatus != "active" && admin {
		var others int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM gomarket.users u JOIN gomarket.user_roles ur ON ur.organization_id=u.organization_id AND ur.user_id=u.id JOIN gomarket.roles r ON r.id=ur.role_id WHERE u.organization_id=$1 AND u.status='active' AND r.role_key='admin' AND u.id<>$2`, actor.OrganizationID, userID).Scan(&others); err != nil {
			return ManagedUser{}, err
		}
		if others == 0 {
			return ManagedUser{}, ErrLastAdministrator
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE gomarket.users SET status=$3 WHERE organization_id=$1 AND id=$2`, actor.OrganizationID, userID, nextStatus); err != nil {
		return ManagedUser{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE gomarket.refresh_sessions SET revoked_at=COALESCE(revoked_at,CURRENT_TIMESTAMP) WHERE organization_id=$1 AND user_id=$2`, actor.OrganizationID, userID); err != nil {
		return ManagedUser{}, fmt.Errorf("revoke prior user sessions on status change: %w", err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO gomarket.audit_events(organization_id,actor_user_id,action_key,entity_type,entity_id,request_id,details) VALUES($1,$2,'user.status_changed','user',$3,$4,jsonb_build_object('from',$5::text,'to',$6::text))`, actor.OrganizationID, actor.UserID, userID, requestID, current, nextStatus); err != nil {
		return ManagedUser{}, err
	}
	item, err := loadManagedUser(ctx, tx, actor.OrganizationID, userID)
	if err != nil {
		return ManagedUser{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return ManagedUser{}, fmt.Errorf("commit user status change: %w", err)
	}
	return item, nil
}

func validateWarehouseIDs(ctx context.Context, tx pgx.Tx, org int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	var found int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM gomarket.warehouses WHERE organization_id=$1 AND status='active' AND id=ANY($2::bigint[])`, org, ids).Scan(&found); err != nil {
		return err
	}
	if found != len(ids) {
		return ErrAdminInvalidInput
	}
	return nil
}
func loadManagedUser(ctx context.Context, tx pgx.Tx, org, userID int64) (ManagedUser, error) {
	var item ManagedUser
	err := tx.QueryRow(ctx, `SELECT u.id,u.email,u.status,u.created_at,u.last_login_at,COALESCE((SELECT array_agg(r.role_key ORDER BY r.role_key) FROM gomarket.user_roles ur JOIN gomarket.roles r ON r.id=ur.role_id WHERE ur.organization_id=u.organization_id AND ur.user_id=u.id),ARRAY[]::text[]),COALESCE((SELECT array_agg(s.warehouse_id ORDER BY s.warehouse_id) FROM gomarket.user_warehouse_scopes s WHERE s.organization_id=u.organization_id AND s.user_id=u.id),ARRAY[]::bigint[]) FROM gomarket.users u WHERE u.organization_id=$1 AND u.id=$2`, org, userID).Scan(&item.ID, &item.Email, &item.Status, &item.CreatedAt, &item.LastLoginAt, &item.Roles, &item.WarehouseIDs)
	if errors.Is(err, pgx.ErrNoRows) {
		return ManagedUser{}, ErrAdminNotFound
	}
	if err != nil {
		return ManagedUser{}, fmt.Errorf("load managed user: %w", err)
	}
	return item, nil
}
func lockAdminRoleChanges(ctx context.Context, tx pgx.Tx, org int64) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('gomarket-admin-role-changes:'||$1::bigint::text,0))`, org)
	if err != nil {
		return fmt.Errorf("lock admin role changes: %w", err)
	}
	return nil
}
func containsRole(keys []string, key string) bool {
	for _, candidate := range keys {
		if candidate == key {
			return true
		}
	}
	return false
}
func escapeAdminSearch(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}
func uniqueViolationAuth(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
