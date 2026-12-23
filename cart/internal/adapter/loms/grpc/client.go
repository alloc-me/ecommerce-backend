package grpc

import (
	"context"

	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/entity"
	lomsv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/loms/v1"
	productv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/product/v1"
	stocksv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/stocks/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type client struct {
	products productv1.ProductServiceClient
	stocks   stocksv1.StocksClient
	orders   lomsv1.LomsClient
}

func New(products productv1.ProductServiceClient, stocks stocksv1.StocksClient, orders lomsv1.LomsClient) *client {
	return &client{
		products: products,
		stocks:   stocks,
		orders:   orders,
	}
}

func (c *client) GetProduct(ctx context.Context, sku string) (entity.Product, error) {
	product, err := c.products.GetProduct(ctx, &productv1.GetProductRequest{Sku: sku})
	if err != nil {
		return entity.Product{}, mapError(err)
	}

	return entity.Product{
		Sku:    product.GetSku(),
		Name:   product.GetName(),
		Price:  int(product.GetPrice()),
		Active: product.GetActive(),
	}, nil
}

func (c *client) GetStock(ctx context.Context, sku string) (int, error) {
	stock, err := c.stocks.GetStock(ctx, &stocksv1.GetStockRequest{Sku: sku})
	if err != nil {
		return 0, mapError(err)
	}

	return int(stock.GetCount()), nil
}

func (c *client) CreateOrder(ctx context.Context, userID, requestID string, items []entity.Item) (string, error) {
	orderItems := make([]*lomsv1.CreateOrderItem, 0, len(items))
	for _, item := range items {
		orderItems = append(orderItems, &lomsv1.CreateOrderItem{
			Sku:   item.Sku,
			Count: uint32(item.Count),
		})
	}

	order, err := c.orders.CreateOrder(ctx, &lomsv1.CreateOrderRequest{
		UserId:    userID,
		RequestId: requestID,
		Items:     orderItems,
	})
	if err != nil {
		return "", mapError(err)
	}

	return order.GetOrderId(), nil
}

func mapError(err error) error {
	st, ok := status.FromError(err)
	if !ok {
		return entity.ErrDependency
	}

	switch st.Code() {
	case codes.Unauthenticated:
		return entity.ErrUnauthenticated
	case codes.PermissionDenied:
		return entity.ErrForbidden
	case codes.NotFound:
		return entity.ErrMissing
	case codes.InvalidArgument:
		return entity.ErrInvalid
	case codes.AlreadyExists:
		return entity.ErrConflict
	case codes.FailedPrecondition:
		return entity.ErrState
	case codes.Unavailable:
		return entity.ErrUnavailable
	case codes.DeadlineExceeded:
		return context.DeadlineExceeded
	case codes.Canceled:
		return context.Canceled
	default:
		return entity.ErrDependency
	}
}
