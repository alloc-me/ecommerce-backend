package converter

import (
	"context"
	"errors"

	"buf.build/go/protovalidate"
	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/entity"
	cartv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/cart/api/cart/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func Error(err error) error {
	switch {
	case errors.Is(err, entity.ErrUnauthenticated):
		return status.Error(codes.Unauthenticated, err.Error())
	case errors.Is(err, entity.ErrForbidden):
		return status.Error(codes.PermissionDenied, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, err.Error())
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, err.Error())
	case errors.Is(err, entity.ErrMissing):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, entity.ErrInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, entity.ErrConflict):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, entity.ErrState):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, entity.ErrStock):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, entity.ErrUnavailable):
		return status.Error(codes.Unavailable, err.Error())
	case errors.Is(err, entity.ErrDependency):
		return status.Error(codes.Internal, err.Error())
	}
	return status.Error(codes.Internal, "internal error")
}

func Validate(msg proto.Message) error {
	err := protovalidate.Validate(msg)
	if err == nil {
		return nil
	}

	if _, ok := errors.AsType[*protovalidate.ValidationError](err); ok {
		return status.Error(codes.InvalidArgument, err.Error())
	}

	return status.Error(codes.Internal, "internal error")
}

func Item(item entity.CartItem) *cartv1.Item {
	return &cartv1.Item{
		Sku:   item.Sku,
		Count: uint32(item.Count),
		Name:  item.Name,
		Price: uint32(item.Price),
	}
}
