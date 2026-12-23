package product

import (
	"context"
	"strings"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

const (
	DefaultListLimit = 20
	MaxListLimit     = 100
)

type (
	productRepository interface {
		CreateProduct(ctx context.Context, product entity.Product) (entity.Product, error)
		GetProduct(ctx context.Context, sku string) (entity.Product, error)
		UpdateProduct(ctx context.Context, product entity.Product) (entity.Product, error)
		ListProducts(ctx context.Context, afterSku string, limit int) ([]entity.Product, error)
	}
)

type service struct {
	products productRepository
}

func New(products productRepository) *service {
	return &service{
		products: products,
	}
}

func (s *service) CreateProduct(ctx context.Context, command entity.CreateProductCommand) (entity.Product, error) {
	product := entity.Product{
		Sku:    strings.ToUpper(command.Sku),
		Name:   command.Name,
		Price:  command.Price,
		Active: true,
	}

	return s.products.CreateProduct(ctx, product)
}

func (s *service) GetProduct(ctx context.Context, sku string) (entity.Product, error) {
	sku = strings.ToUpper(sku)
	return s.products.GetProduct(ctx, sku)
}

func (s *service) UpdateProduct(ctx context.Context, command entity.UpdateProductCommand) (entity.Product, error) {
	product := entity.Product{
		Sku:    strings.ToUpper(command.Sku),
		Name:   command.Name,
		Price:  command.Price,
		Active: command.Active,
	}

	return s.products.UpdateProduct(ctx, product)
}

func (s *service) ListProducts(ctx context.Context, afterSku string, limit int) (entity.ListProductsResult, error) {
	if limit < 0 || limit > MaxListLimit {
		return entity.ListProductsResult{}, entity.ErrInvalid
	}

	if limit == 0 {
		limit = DefaultListLimit
	}

	afterSku = strings.ToUpper(afterSku)

	products, err := s.products.ListProducts(ctx, afterSku, limit+1)
	if err != nil {
		return entity.ListProductsResult{}, err
	}

	if len(products) == 0 || len(products) != limit+1 {
		return entity.ListProductsResult{Products: products, NextAfterSku: ""}, nil
	}

	return entity.ListProductsResult{
		Products:     products[:limit],
		NextAfterSku: products[limit-1].Sku,
	}, nil
}
