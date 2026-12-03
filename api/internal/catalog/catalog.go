package catalog

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidInput = errors.New("catalog input is invalid")
	ErrNotFound     = errors.New("catalog resource not found")
	ErrInUse        = errors.New("catalog resource is in use")
	ErrConflict     = errors.New("catalog resource already exists")
	skuPattern      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$`)
	pricePattern    = regexp.MustCompile(`^[0-9]{1,10}(\.[0-9]{1,2})?$`)
)

type Principal struct {
	UserID         int64
	OrganizationID int64
}

type Category struct {
	ID               int64     `json:"id"`
	ParentCategoryID *int64    `json:"parent_category_id"`
	Name             string    `json:"name"`
	Description      *string   `json:"description"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type Product struct {
	ID           int64     `json:"id"`
	CategoryID   int64     `json:"category_id"`
	SKU          string    `json:"sku"`
	Name         string    `json:"name"`
	Description  *string   `json:"description"`
	UnitCode     string    `json:"unit_code"`
	UnitPrice    string    `json:"unit_price"`
	CurrencyCode string    `json:"currency_code"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type ProductPage struct {
	Items      []Product `json:"items"`
	Page       int       `json:"page"`
	PerPage    int       `json:"per_page"`
	TotalItems int64     `json:"total_items"`
	TotalPages int64     `json:"total_pages"`
}

type ProductFilter struct {
	Search     string
	CategoryID *int64
	Page       int
	PerPage    int
	Sort       string
	Direction  string
}

type Service struct {
	repository *repository
}

func NewService(pool *pgxpool.Pool) (*Service, error) {
	if pool == nil {
		return nil, fmt.Errorf("database pool is required")
	}
	return &Service{repository: newRepository(pool)}, nil
}

func (service *Service) ListCategories(ctx context.Context, principal Principal) ([]Category, error) {
	return service.repository.listCategories(ctx, principal.OrganizationID)
}

func (service *Service) CreateCategory(ctx context.Context, principal Principal, name string, description *string, parentID *int64) (Category, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return Category{}, ErrInvalidInput
	}
	if description != nil && len(*description) > 2000 {
		return Category{}, ErrInvalidInput
	}
	if parentID != nil && *parentID <= 0 {
		return Category{}, ErrInvalidInput
	}
	return service.repository.createCategory(ctx, principal, name, description, parentID)
}

func (service *Service) UpdateCategory(ctx context.Context, principal Principal, categoryID int64, name string, description *string, parentID *int64) (Category, error) {
	name = strings.TrimSpace(name)
	if categoryID <= 0 || name == "" || len(name) > 120 {
		return Category{}, ErrInvalidInput
	}
	if description != nil && len(*description) > 2000 {
		return Category{}, ErrInvalidInput
	}
	if parentID != nil && (*parentID <= 0 || *parentID == categoryID) {
		return Category{}, ErrInvalidInput
	}
	return service.repository.updateCategory(ctx, principal, categoryID, name, description, parentID)
}

func (service *Service) ArchiveCategory(ctx context.Context, principal Principal, categoryID int64) error {
	if categoryID <= 0 {
		return ErrInvalidInput
	}
	return service.repository.archiveCategory(ctx, principal, categoryID)
}

func (service *Service) ListProducts(ctx context.Context, principal Principal, filter ProductFilter) (ProductPage, error) {
	if filter.Page < 1 || filter.Page > 1_000_000 || filter.PerPage < 1 || filter.PerPage > 100 || len(filter.Search) > 100 {
		return ProductPage{}, ErrInvalidInput
	}
	filter.Search = strings.TrimSpace(filter.Search)
	if filter.Sort == "" {
		filter.Sort = "name"
	}
	if filter.Direction == "" {
		filter.Direction = "asc"
	}
	if _, ok := allowedProductSorts[filter.Sort]; !ok {
		return ProductPage{}, ErrInvalidInput
	}
	if filter.Direction != "asc" && filter.Direction != "desc" {
		return ProductPage{}, ErrInvalidInput
	}
	if filter.CategoryID != nil && *filter.CategoryID <= 0 {
		return ProductPage{}, ErrInvalidInput
	}
	return service.repository.listProducts(ctx, principal.OrganizationID, filter)
}

func (service *Service) GetProduct(ctx context.Context, principal Principal, productID int64) (Product, error) {
	if productID <= 0 {
		return Product{}, ErrInvalidInput
	}
	return service.repository.getProduct(ctx, principal.OrganizationID, productID)
}

func (service *Service) CreateProduct(ctx context.Context, principal Principal, input ProductInput) (Product, error) {
	cleaned, err := validateProductInput(input)
	if err != nil {
		return Product{}, err
	}
	return service.repository.createProduct(ctx, principal, cleaned)
}

func (service *Service) UpdateProduct(ctx context.Context, principal Principal, productID int64, input ProductInput) (Product, error) {
	if productID <= 0 {
		return Product{}, ErrInvalidInput
	}
	cleaned, err := validateProductInput(input)
	if err != nil {
		return Product{}, err
	}
	return service.repository.updateProduct(ctx, principal, productID, cleaned)
}

func (service *Service) ArchiveProduct(ctx context.Context, principal Principal, productID int64) error {
	if productID <= 0 {
		return ErrInvalidInput
	}
	return service.repository.archiveProduct(ctx, principal, productID)
}

type ProductInput struct {
	CategoryID  int64
	SKU         string
	Name        string
	Description *string
	UnitCode    string
	UnitPrice   string
}

var allowedProductSorts = map[string]string{
	"name":       "p.name",
	"sku":        "p.sku",
	"price":      "p.unit_price",
	"created_at": "p.created_at",
	"updated_at": "p.updated_at",
}

func validateProductInput(input ProductInput) (ProductInput, error) {
	input.SKU = strings.TrimSpace(input.SKU)
	input.Name = strings.TrimSpace(input.Name)
	input.UnitCode = strings.TrimSpace(input.UnitCode)
	input.UnitPrice = strings.TrimSpace(input.UnitPrice)
	if input.CategoryID <= 0 || !skuPattern.MatchString(input.SKU) || input.Name == "" || len(input.Name) > 200 {
		return ProductInput{}, ErrInvalidInput
	}
	if input.Description != nil && len(*input.Description) > 10_000 {
		return ProductInput{}, ErrInvalidInput
	}
	if input.UnitCode == "" {
		input.UnitCode = "each"
	}
	switch input.UnitCode {
	case "each", "kg", "g", "l", "ml", "m", "cm", "box":
	default:
		return ProductInput{}, ErrInvalidInput
	}
	if !pricePattern.MatchString(input.UnitPrice) || strings.Trim(input.UnitPrice, "0.") == "" {
		return ProductInput{}, ErrInvalidInput
	}
	return input, nil
}
