package postgres

import (
	"context"
	"errors"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	queries "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/repository/postgres/sqlc"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/postgres"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) CreateProduct(ctx context.Context, product entity.Product) (entity.Product, error) {
	row, err := queries.New(r.Queries(ctx)).CreateProduct(ctx, queries.CreateProductParams{
		Sku: product.Sku, Name: product.Name, Price: int32(product.Price), Active: product.Active,
	})
	if postgres.IsUniqueViolation(err) {
		return entity.Product{}, entity.ErrDuplicateSKU
	}
	return readProduct(row, err)
}

func (r *Repository) GetProduct(ctx context.Context, sku string) (entity.Product, error) {
	row, err := queries.New(r.Queries(ctx)).GetProduct(ctx, sku)
	return readProduct(row, err)
}

func (r *Repository) UpdateProduct(ctx context.Context, product entity.Product) (entity.Product, error) {
	row, err := queries.New(r.Queries(ctx)).UpdateProduct(ctx, queries.UpdateProductParams{
		Sku: product.Sku, Name: product.Name, Price: int32(product.Price), Active: product.Active,
	})
	return readProduct(row, err)
}

func (r *Repository) ListProducts(ctx context.Context, afterSKU string, limit int) ([]entity.Product, error) {
	rows, err := queries.New(r.Queries(ctx)).ListProducts(ctx, queries.ListProductsParams{
		AfterSku: afterSKU, PageLimit: int32(limit),
	})
	if err != nil {
		return nil, err
	}
	products := make([]entity.Product, 0, len(rows))
	for _, row := range rows {
		products = append(products, productFromRow(row))
	}
	return products, nil
}

func readProduct(row queries.LomsProduct, err error) (entity.Product, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Product{}, entity.ErrMissing
	}
	if err != nil {
		return entity.Product{}, err
	}
	return productFromRow(row), nil
}

func productFromRow(row queries.LomsProduct) entity.Product {
	return entity.Product{Sku: row.Sku, Name: row.Name, Price: int(row.Price), Active: row.Active}
}
