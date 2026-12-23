package cart

import (
	"context"
	"math"

	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/controller/converter"
	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/entity"
	cartv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/cart/api/cart/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type cartService interface {
	AddItem(ctx context.Context, userID, sku string, count int) error

	SetItemQuantity(ctx context.Context, userID, sku string, count int) error

	DeleteItem(ctx context.Context, userID, sku string) error

	ClearCart(ctx context.Context, userID string) error

	ListCart(ctx context.Context, userID string) (entity.Cart, error)

	CheckoutCart(ctx context.Context, userID, requestID string) (string, error)
}

type controller struct {
	service cartService
}

var _ cartv1.CartServer = (*controller)(nil)

func New(service cartService) *controller {
	return &controller{service: service}
}

func (c *controller) AddItem(ctx context.Context, request *cartv1.AddItemRequest) (*emptypb.Empty, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	err := c.service.AddItem(ctx, request.GetUserId(), request.GetSku(), int(request.GetCount()))
	if err != nil {
		return nil, converter.Error(err)
	}

	return &emptypb.Empty{}, nil
}

func (c *controller) SetItemQuantity(ctx context.Context, request *cartv1.SetItemQuantityRequest) (*emptypb.Empty, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	err := c.service.SetItemQuantity(ctx, request.GetUserId(), request.GetSku(), int(request.GetCount()))
	if err != nil {
		return nil, converter.Error(err)
	}

	return &emptypb.Empty{}, nil
}

func (c *controller) DeleteItem(ctx context.Context, request *cartv1.DeleteItemRequest) (*emptypb.Empty, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	err := c.service.DeleteItem(ctx, request.GetUserId(), request.GetSku())
	if err != nil {
		return nil, converter.Error(err)
	}

	return &emptypb.Empty{}, nil
}

func (c *controller) ClearCart(ctx context.Context, request *cartv1.ClearCartRequest) (*emptypb.Empty, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	err := c.service.ClearCart(ctx, request.GetUserId())
	if err != nil {
		return nil, converter.Error(err)
	}

	return &emptypb.Empty{}, nil
}

func (c *controller) ListCart(request *cartv1.ListCartRequest, stream cartv1.Cart_ListCartServer) error {
	if err := converter.Validate(request); err != nil {
		return err
	}

	cart, err := c.service.ListCart(stream.Context(), request.GetUserId())
	if err != nil {
		return converter.Error(err)
	}

	if cart.TotalPrice < 0 || cart.TotalPrice > math.MaxUint32 {
		return status.Error(codes.FailedPrecondition, "cart total exceeds the supported range")
	}

	if len(cart.Items) == 0 {
		return stream.Send(&cartv1.ListCartResponse{
			Items:      []*cartv1.Item{},
			TotalPrice: uint32(cart.TotalPrice),
		})
	}

	for _, item := range cart.Items {
		err = stream.Send(&cartv1.ListCartResponse{
			Items:      []*cartv1.Item{converter.Item(item)},
			TotalPrice: uint32(cart.TotalPrice),
		})
		if err != nil {
			return err
		}
	}

	return nil
}

func (c *controller) CheckoutCart(ctx context.Context, request *cartv1.CheckoutCartRequest) (*cartv1.CheckoutCartResponse, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	orderID, err := c.service.CheckoutCart(ctx, request.GetUserId(), request.GetRequestId())
	if err != nil {
		return nil, converter.Error(err)
	}

	return &cartv1.CheckoutCartResponse{
		OrderId: orderID,
	}, nil
}
