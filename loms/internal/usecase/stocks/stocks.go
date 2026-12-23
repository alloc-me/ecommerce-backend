package stocks

import (
	"context"
	"strings"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

type (
	stocksRepository interface {
		GetStock(ctx context.Context, sku string) (int, error)
		SetStock(ctx context.Context, sku string, count int) error
		CheckReceipt(ctx context.Context, sku string, count int, operationID string) (bool, error)
		ReceiveStock(ctx context.Context, sku string, count int, operationID string, limit int) error
	}

	productsRepository interface {
		GetProduct(ctx context.Context, sku string) (entity.Product, error)
	}
)

type service struct {
	stocks   stocksRepository
	products productsRepository
}

func New(stocks stocksRepository, products productsRepository) *service {
	return &service{
		stocks:   stocks,
		products: products,
	}
}

func (s *service) GetStock(ctx context.Context, sku string) (int, error) {
	sku = strings.ToUpper(sku)
	return s.stocks.GetStock(ctx, sku)
}

func (s *service) SetStock(ctx context.Context, sku string, count int) error {
	if count < 0 || count > entity.MaxStockCount {
		return entity.ErrInvalid
	}

	sku = strings.ToUpper(sku)

	if _, err := s.products.GetProduct(ctx, sku); err != nil {
		return err
	}

	return s.stocks.SetStock(ctx, sku, count)
}

func (s *service) ReceiveStock(ctx context.Context, sku string, count int, operationID string) error {
	if count <= 0 || count > entity.MaxStockCount {
		return entity.ErrInvalid
	}

	sku = strings.ToUpper(sku)
	operationID = strings.ToLower(operationID)

	if exists, err := s.stocks.CheckReceipt(ctx, sku, count, operationID); exists || err != nil {
		return err
	}

	if _, err := s.products.GetProduct(ctx, sku); err != nil {
		return err
	}

	return s.stocks.ReceiveStock(ctx, sku, count, operationID, entity.MaxStockCount)
}
