package order

import (
	"context"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/converter"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	lomsv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/loms/v1"
	"google.golang.org/protobuf/types/known/emptypb"
)

type orderService interface {
	CreateOrder(ctx context.Context, command entity.CreateOrderCommand) (string, error)

	GetOrder(ctx context.Context, orderID string) (entity.Order, error)

	ListOrders(ctx context.Context, userID, afterOrderID string, limit int) (entity.ListOrdersResult, error)

	PayOrder(ctx context.Context, orderID string) error

	CancelOrder(ctx context.Context, orderID string) error
}

type controller struct {
	service orderService
}

var _ lomsv1.LomsServer = (*controller)(nil)

func New(service orderService) *controller {
	return &controller{
		service: service,
	}
}

func (c *controller) CreateOrder(ctx context.Context, request *lomsv1.CreateOrderRequest) (*lomsv1.CreateOrderResponse, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	items := make([]entity.Item, 0, len(request.GetItems()))
	for _, item := range request.GetItems() {
		items = append(items, entity.Item{
			Sku:   item.GetSku(),
			Count: int(item.GetCount()),
		})
	}

	orderID, err := c.service.CreateOrder(ctx, entity.CreateOrderCommand{
		UserID:    request.GetUserId(),
		RequestID: request.GetRequestId(),
		Items:     items,
	})
	if err != nil {
		return nil, converter.Error(err)
	}

	return &lomsv1.CreateOrderResponse{
		OrderId: orderID,
	}, nil
}

func (c *controller) GetOrder(ctx context.Context, request *lomsv1.GetOrderRequest) (*lomsv1.GetOrderResponse, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	order, err := c.service.GetOrder(ctx, request.GetOrderId())
	if err != nil {
		return nil, converter.Error(err)
	}

	return &lomsv1.GetOrderResponse{
		Order: converter.Order(order),
	}, nil
}

func (c *controller) ListOrders(ctx context.Context, request *lomsv1.ListOrdersRequest) (*lomsv1.ListOrdersResponse, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	result, err := c.service.ListOrders(ctx, request.GetUserId(), request.GetAfterOrderId(), int(request.GetLimit()))
	if err != nil {
		return nil, converter.Error(err)
	}

	orders := make([]*lomsv1.Order, 0, len(result.Orders))
	for _, order := range result.Orders {
		orders = append(orders, converter.Order(order))
	}

	return &lomsv1.ListOrdersResponse{
		Orders:           orders,
		NextAfterOrderId: result.NextAfterOrderID,
	}, nil
}

func (c *controller) PayOrder(ctx context.Context, request *lomsv1.PayOrderRequest) (*emptypb.Empty, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	err := c.service.PayOrder(ctx, request.GetOrderId())
	if err != nil {
		return nil, converter.Error(err)
	}

	return &emptypb.Empty{}, nil
}

func (c *controller) CancelOrder(ctx context.Context, request *lomsv1.CancelOrderRequest) (*emptypb.Empty, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	err := c.service.CancelOrder(ctx, request.GetOrderId())
	if err != nil {
		return nil, converter.Error(err)
	}

	return &emptypb.Empty{}, nil
}
