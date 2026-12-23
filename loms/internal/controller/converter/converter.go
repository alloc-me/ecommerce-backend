package converter

import (
	"context"
	"errors"

	"buf.build/go/protovalidate"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	lomsv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/loms/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func Error(err error) error {
	switch {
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
	case errors.Is(err, entity.ErrDuplicateSKU):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, entity.ErrState):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, entity.ErrStock):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, entity.ErrDeclined):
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

func OrderStatus(orderStatus entity.OrderStatus) lomsv1.OrderStatus {
	switch orderStatus {
	case entity.OrderStatusAwaitingPayment:
		return lomsv1.OrderStatus_ORDER_STATUS_AWAITING_PAYMENT
	case entity.OrderStatusPaymentPending:
		return lomsv1.OrderStatus_ORDER_STATUS_PAYMENT_PENDING
	case entity.OrderStatusPaid:
		return lomsv1.OrderStatus_ORDER_STATUS_PAID
	case entity.OrderStatusCancelled:
		return lomsv1.OrderStatus_ORDER_STATUS_CANCELLED
	case entity.OrderStatusFailed:
		return lomsv1.OrderStatus_ORDER_STATUS_FAILED
	default:
		return lomsv1.OrderStatus_ORDER_STATUS_UNSPECIFIED
	}
}

func PaymentStatus(paymentStatus entity.PaymentStatus) lomsv1.PaymentStatus {
	switch paymentStatus {
	case entity.PaymentStatusPending:
		return lomsv1.PaymentStatus_PAYMENT_STATUS_PENDING
	case entity.PaymentStatusSucceeded:
		return lomsv1.PaymentStatus_PAYMENT_STATUS_SUCCEEDED
	case entity.PaymentStatusDeclined:
		return lomsv1.PaymentStatus_PAYMENT_STATUS_DECLINED
	default:
		return lomsv1.PaymentStatus_PAYMENT_STATUS_UNSPECIFIED
	}
}

func Order(order entity.Order) *lomsv1.Order {
	items := make([]*lomsv1.Item, 0, len(order.Items))
	for _, item := range order.Items {
		items = append(items, &lomsv1.Item{
			Sku:   item.Sku,
			Count: uint32(item.Count),
			Name:  item.Name,
			Price: uint32(item.Price),
		})
	}

	payments := make([]*lomsv1.Payment, 0, len(order.Payments))
	for _, payment := range order.Payments {
		payments = append(payments, Payment(payment))
	}

	var current *lomsv1.Payment
	if len(payments) > 0 {
		current = payments[len(payments)-1]
	}

	history := make([]*lomsv1.OrderTransition, 0, len(order.History))
	for _, transition := range order.History {
		history = append(history, &lomsv1.OrderTransition{
			Status:     OrderStatus(transition.Status),
			OccurredAt: timestamppb.New(transition.OccurredAt),
		})
	}

	return &lomsv1.Order{
		OrderId:          order.ID,
		UserId:           order.UserID,
		Status:           OrderStatus(order.Status),
		Items:            items,
		TotalAmountMinor: uint64(order.TotalAmountMinor),
		Currency:         order.Currency,
		Payment:          current,
		Payments:         payments,
		History:          history,
		CreatedAt:        timestamppb.New(order.CreatedAt),
		UpdatedAt:        timestamppb.New(order.UpdatedAt),
	}
}

func Payment(payment entity.Payment) *lomsv1.Payment {
	var antifraud *lomsv1.Antifraud
	if payment.Antifraud != nil {
		antifraud = &lomsv1.Antifraud{
			RiskScore:     payment.Antifraud.RiskScore,
			ModelVersion:  payment.Antifraud.ModelVersion,
			DeclineReason: payment.Antifraud.DeclineReason,
		}
	}

	return &lomsv1.Payment{
		PaymentId:   payment.PaymentID,
		ExternalId:  payment.ExternalID,
		AmountMinor: uint64(payment.AmountMinor),
		Currency:    payment.Currency,
		Status:      PaymentStatus(payment.Status),
		Antifraud:   antifraud,
	}
}
