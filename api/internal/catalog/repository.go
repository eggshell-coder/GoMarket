package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"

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

func (repo *repository) listCategories(ctx context.Context, organizationID int64) ([]Category, error) {
	rows, err := repo.pool.Query(ctx, `
		SELECT id, parent_category_id, name, description, status, created_at, updated_at
		FROM gomarket.categories
		WHERE organization_id = $1 AND status = 'active'
		ORDER BY lower(name), id`, organizationID)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()

	items := make([]Category, 0)
	for rows.Next() {
		var item Category
		if err := rows.Scan(&item.ID, &item.ParentCategoryID, &item.Name, &item.Description, &item.Status, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate categories: %w", err)
	}
	return items, nil
}

func (repo *repository) createCategory(ctx context.Context, principal Principal, name string, description *string, parentID *int64) (Category, error) {
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Category{}, fmt.Errorf("begin category creation: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockCategoryTree(ctx, tx, principal.OrganizationID); err != nil {
		return Category{}, err
	}
	if parentID != nil {
		var status string
		if err := tx.QueryRow(ctx, `
			SELECT status FROM gomarket.categories
			WHERE organization_id = $1 AND id = $2
			FOR SHARE`, principal.OrganizationID, *parentID).Scan(&status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return Category{}, ErrNotFound
			}
			return Category{}, fmt.Errorf("read parent category: %w", err)
		}
		if status != "active" {
			return Category{}, ErrInvalidInput
		}
	}
	var item Category
	err = tx.QueryRow(ctx, `
		INSERT INTO gomarket.categories
			(organization_id, parent_category_id, name, description)
		VALUES ($1, $2, $3, NULLIF($4, ''))
		RETURNING id, parent_category_id, name, description, status, created_at, updated_at`,
		principal.OrganizationID, parentID, name, dereference(description)).
		Scan(&item.ID, &item.ParentCategoryID, &item.Name, &item.Description, &item.Status, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return Category{}, ErrConflict
		}
		return Category{}, fmt.Errorf("insert category: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO gomarket.audit_events
			(organization_id, actor_user_id, action_key, entity_type, entity_id, details)
		VALUES ($1, $2, 'category.created', 'category', $3,
			jsonb_build_object('name', $4::text))`, principal.OrganizationID, principal.UserID, item.ID, item.Name); err != nil {
		return Category{}, fmt.Errorf("record category audit event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Category{}, fmt.Errorf("commit category creation: %w", err)
	}
	return item, nil
}

func (repo *repository) updateCategory(ctx context.Context, principal Principal, categoryID int64, name string, description *string, parentID *int64) (Category, error) {
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Category{}, fmt.Errorf("begin category update: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockCategoryTree(ctx, tx, principal.OrganizationID); err != nil {
		return Category{}, err
	}
	if parentID != nil {
		var status string
		if err := tx.QueryRow(ctx, `
			SELECT status FROM gomarket.categories
			WHERE organization_id = $1 AND id = $2 AND id <> $3
			FOR SHARE`, principal.OrganizationID, *parentID, categoryID).Scan(&status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return Category{}, ErrNotFound
			}
			return Category{}, fmt.Errorf("read parent category: %w", err)
		}
		if status != "active" {
			return Category{}, ErrInvalidInput
		}
		var wouldCreateCycle bool
		if err := tx.QueryRow(ctx, `
			WITH RECURSIVE descendants(id) AS (
				SELECT id FROM gomarket.categories
				WHERE organization_id = $1 AND id = $2
				UNION
				SELECT child.id
				FROM gomarket.categories AS child
				JOIN descendants AS parent ON child.parent_category_id = parent.id
				WHERE child.organization_id = $1
			)
			SELECT EXISTS (SELECT 1 FROM descendants WHERE id = $3)`,
			principal.OrganizationID, categoryID, *parentID).Scan(&wouldCreateCycle); err != nil {
			return Category{}, fmt.Errorf("check category hierarchy: %w", err)
		}
		if wouldCreateCycle {
			return Category{}, ErrInvalidInput
		}
	}
	var item Category
	err = tx.QueryRow(ctx, `
		UPDATE gomarket.categories
		SET name = $3, description = NULLIF($4, ''), parent_category_id = $5
		WHERE organization_id = $1 AND id = $2 AND status = 'active'
		RETURNING id, parent_category_id, name, description, status, created_at, updated_at`,
		principal.OrganizationID, categoryID, name, dereference(description), parentID).
		Scan(&item.ID, &item.ParentCategoryID, &item.Name, &item.Description, &item.Status, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Category{}, ErrNotFound
	}
	if err != nil {
		if isUniqueViolation(err) {
			return Category{}, ErrConflict
		}
		return Category{}, fmt.Errorf("update category: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO gomarket.audit_events
			(organization_id, actor_user_id, action_key, entity_type, entity_id, details)
		VALUES ($1, $2, 'category.updated', 'category', $3,
			jsonb_build_object('name', $4::text))`, principal.OrganizationID, principal.UserID, item.ID, item.Name); err != nil {
		return Category{}, fmt.Errorf("record category audit event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Category{}, fmt.Errorf("commit category update: %w", err)
	}
	return item, nil
}

func (repo *repository) archiveCategory(ctx context.Context, principal Principal, categoryID int64) error {
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin category archive: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var name string
	err = tx.QueryRow(ctx, `
		SELECT name FROM gomarket.categories
		WHERE organization_id = $1 AND id = $2 AND status = 'active'
		FOR UPDATE`, principal.OrganizationID, categoryID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock category: %w", err)
	}
	var inUse bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM gomarket.products
			WHERE organization_id = $1 AND category_id = $2 AND status = 'active'
			UNION ALL
			SELECT 1 FROM gomarket.categories
			WHERE organization_id = $1 AND parent_category_id = $2 AND status = 'active'
		)`, principal.OrganizationID, categoryID).Scan(&inUse); err != nil {
		return fmt.Errorf("check category usage: %w", err)
	}
	if inUse {
		return ErrInUse
	}
	if _, err := tx.Exec(ctx, `
		UPDATE gomarket.categories SET status = 'archived'
		WHERE organization_id = $1 AND id = $2`, principal.OrganizationID, categoryID); err != nil {
		return fmt.Errorf("archive category: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO gomarket.audit_events
			(organization_id, actor_user_id, action_key, entity_type, entity_id, details)
		VALUES ($1, $2, 'category.archived', 'category', $3,
			jsonb_build_object('name', $4::text))`, principal.OrganizationID, principal.UserID, categoryID, name); err != nil {
		return fmt.Errorf("record category audit event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit category archive: %w", err)
	}
	return nil
}

func (repo *repository) listProducts(ctx context.Context, organizationID int64, filter ProductFilter) (ProductPage, error) {
	search := escapeLike(filter.Search)
	searchPattern := "%"
	if search != "" {
		searchPattern = search + "%"
	}
	sortColumn := allowedProductSorts[filter.Sort]
	direction := strings.ToUpper(filter.Direction)
	offset := int64(filter.Page-1) * int64(filter.PerPage)

	var total int64
	err := repo.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM gomarket.products AS p
		WHERE p.organization_id = $1
		  AND p.status = 'active'
		  AND ($2 = '' OR p.category_id = $3)
		  AND ($4 = '' OR lower(p.name) LIKE lower($5) OR lower(p.sku) LIKE lower($5))`,
		organizationID, optionalCategoryFilter(filter.CategoryID), categoryValue(filter.CategoryID), filter.Search, searchPattern).
		Scan(&total)
	if err != nil {
		return ProductPage{}, fmt.Errorf("count products: %w", err)
	}

	query := fmt.Sprintf(`
		SELECT p.id, p.category_id, p.sku, p.name, p.description, p.unit_code,
		       p.unit_price::text, o.currency_code, p.status, p.created_at, p.updated_at
		FROM gomarket.products AS p
		JOIN gomarket.organizations AS o ON o.id = p.organization_id
		WHERE p.organization_id = $1
		  AND p.status = 'active'
		  AND ($2 = '' OR p.category_id = $3)
		  AND ($4 = '' OR lower(p.name) LIKE lower($5) OR lower(p.sku) LIKE lower($5))
		ORDER BY %s %s, p.id %s
		LIMIT $6 OFFSET $7`, sortColumn, direction, direction)
	rows, err := repo.pool.Query(ctx, query,
		organizationID, optionalCategoryFilter(filter.CategoryID), categoryValue(filter.CategoryID),
		filter.Search, searchPattern, filter.PerPage, offset)
	if err != nil {
		return ProductPage{}, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	items := make([]Product, 0)
	for rows.Next() {
		var item Product
		if err := rows.Scan(&item.ID, &item.CategoryID, &item.SKU, &item.Name, &item.Description, &item.UnitCode,
			&item.UnitPrice, &item.CurrencyCode, &item.Status, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return ProductPage{}, fmt.Errorf("scan product: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ProductPage{}, fmt.Errorf("iterate products: %w", err)
	}
	totalPages := (total + int64(filter.PerPage) - 1) / int64(filter.PerPage)
	return ProductPage{Items: items, Page: filter.Page, PerPage: filter.PerPage, TotalItems: total, TotalPages: totalPages}, nil
}

func (repo *repository) getProduct(ctx context.Context, organizationID, productID int64) (Product, error) {
	var item Product
	err := repo.pool.QueryRow(ctx, `
		SELECT p.id, p.category_id, p.sku, p.name, p.description, p.unit_code,
		       p.unit_price::text, o.currency_code, p.status, p.created_at, p.updated_at
		FROM gomarket.products AS p
		JOIN gomarket.organizations AS o ON o.id = p.organization_id
		WHERE p.organization_id = $1 AND p.id = $2 AND p.status = 'active'`, organizationID, productID).
		Scan(&item.ID, &item.CategoryID, &item.SKU, &item.Name, &item.Description, &item.UnitCode,
			&item.UnitPrice, &item.CurrencyCode, &item.Status, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, ErrNotFound
	}
	if err != nil {
		return Product{}, fmt.Errorf("get product: %w", err)
	}
	return item, nil
}

func (repo *repository) createProduct(ctx context.Context, principal Principal, input ProductInput) (Product, error) {
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Product{}, fmt.Errorf("begin product creation: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockActiveCategory(ctx, tx, principal.OrganizationID, input.CategoryID); err != nil {
		return Product{}, err
	}
	var item Product
	err = tx.QueryRow(ctx, `
		INSERT INTO gomarket.products
			(organization_id, category_id, sku, name, description, unit_code, unit_price, created_by_user_id)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7::numeric, $8)
		RETURNING id, category_id, sku, name, description, unit_code, unit_price::text,
		          status, created_at, updated_at`,
		principal.OrganizationID, input.CategoryID, input.SKU, input.Name, dereference(input.Description), input.UnitCode, input.UnitPrice, principal.UserID).
		Scan(&item.ID, &item.CategoryID, &item.SKU, &item.Name, &item.Description, &item.UnitCode,
			&item.UnitPrice, &item.Status, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return Product{}, ErrConflict
		}
		return Product{}, fmt.Errorf("insert product: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT currency_code FROM gomarket.organizations WHERE id = $1`, principal.OrganizationID).Scan(&item.CurrencyCode); err != nil {
		return Product{}, fmt.Errorf("load product currency: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO gomarket.audit_events
			(organization_id, actor_user_id, action_key, entity_type, entity_id, details)
		VALUES ($1, $2, 'product.created', 'product', $3,
			jsonb_build_object('sku', $4::text, 'name', $5::text))`, principal.OrganizationID, principal.UserID, item.ID, item.SKU, item.Name); err != nil {
		return Product{}, fmt.Errorf("record product audit event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Product{}, fmt.Errorf("commit product creation: %w", err)
	}
	return item, nil
}

func (repo *repository) updateProduct(ctx context.Context, principal Principal, productID int64, input ProductInput) (Product, error) {
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Product{}, fmt.Errorf("begin product update: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockActiveCategory(ctx, tx, principal.OrganizationID, input.CategoryID); err != nil {
		return Product{}, err
	}
	var item Product
	err = tx.QueryRow(ctx, `
		UPDATE gomarket.products
		SET category_id = $3, sku = $4, name = $5, description = NULLIF($6, ''),
		    unit_code = $7, unit_price = $8::numeric
		WHERE organization_id = $1 AND id = $2 AND status = 'active'
		RETURNING id, category_id, sku, name, description, unit_code, unit_price::text,
		          status, created_at, updated_at`,
		principal.OrganizationID, productID, input.CategoryID, input.SKU, input.Name, dereference(input.Description), input.UnitCode, input.UnitPrice).
		Scan(&item.ID, &item.CategoryID, &item.SKU, &item.Name, &item.Description, &item.UnitCode,
			&item.UnitPrice, &item.Status, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, ErrNotFound
	}
	if err != nil {
		if isUniqueViolation(err) {
			return Product{}, ErrConflict
		}
		return Product{}, fmt.Errorf("update product: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT currency_code FROM gomarket.organizations WHERE id = $1`, principal.OrganizationID).Scan(&item.CurrencyCode); err != nil {
		return Product{}, fmt.Errorf("load product currency: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO gomarket.audit_events
			(organization_id, actor_user_id, action_key, entity_type, entity_id, details)
	VALUES ($1, $2, 'product.updated', 'product', $3,
			jsonb_build_object('sku', $4::text, 'name', $5::text))`, principal.OrganizationID, principal.UserID, item.ID, item.SKU, item.Name); err != nil {
		return Product{}, fmt.Errorf("record product audit event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Product{}, fmt.Errorf("commit product update: %w", err)
	}
	return item, nil
}

func (repo *repository) archiveProduct(ctx context.Context, principal Principal, productID int64) error {
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin product archive: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var sku string
	err = tx.QueryRow(ctx, `
		UPDATE gomarket.products SET status = 'archived'
		WHERE organization_id = $1 AND id = $2 AND status = 'active'
		RETURNING sku`, principal.OrganizationID, productID).Scan(&sku)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("archive product: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO gomarket.audit_events
			(organization_id, actor_user_id, action_key, entity_type, entity_id, details)
		VALUES ($1, $2, 'product.archived', 'product', $3,
			jsonb_build_object('sku', $4::text))`, principal.OrganizationID, principal.UserID, productID, sku); err != nil {
		return fmt.Errorf("record product audit event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit product archive: %w", err)
	}
	return nil
}

func lockActiveCategory(ctx context.Context, tx pgx.Tx, organizationID, categoryID int64) error {
	var status string
	err := tx.QueryRow(ctx, `
		SELECT status FROM gomarket.categories
		WHERE organization_id = $1 AND id = $2
		FOR SHARE`, organizationID, categoryID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("read product category: %w", err)
	}
	if status != "active" {
		return ErrInvalidInput
	}
	return nil
}

func lockCategoryTree(ctx context.Context, tx pgx.Tx, organizationID int64) error {
	// Serialize hierarchy edits within one organization to prevent two concurrent
	// re-parent operations from creating a cycle that each looked valid alone.
	if _, err := tx.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended('gomarket-category-tree:' || $1::bigint::text, 0))`, organizationID); err != nil {
		return fmt.Errorf("lock category tree: %w", err)
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var postgresError *pgconn.PgError
	return errors.As(err, &postgresError) && postgresError.Code == "23505"
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	value = strings.ReplaceAll(value, `_`, `\_`)
	return value
}

func optionalCategoryFilter(categoryID *int64) string {
	if categoryID == nil {
		return ""
	}
	return "set"
}

func categoryValue(categoryID *int64) int64 {
	if categoryID == nil {
		return 0
	}
	return *categoryID
}

func dereference(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
