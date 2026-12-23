package grpc

import (
	"context"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	billingv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/billing/api/billing/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type client struct {
	billing billingv1.BillingClient
}

func New(billing billingv1.BillingClient) *client {
	return &client{billing: billing}
}

func (c *client) CreatePayment(ctx context.Context, externalID, userID string, amountMinor int64) (entity.Payment, error) {
	payment, err := c.billing.CreatePayment(ctx, &billingv1.CreatePaymentRequest{
		ExternalId:  externalID,
		UserId:      userID,
		AmountMinor: amountMinor,
		Currency:    entity.Currency,
	})
	if err != nil {
		return entity.Payment{}, mapError(err)
	}

	return toPayment(payment)
}

func toPayment(payment *billingv1.Payment) (entity.Payment, error) {
	var paymentStatus entity.PaymentStatus

	switch payment.GetStatus() {
	case billingv1.PaymentStatus_PAYMENT_STATUS_SUCCEEDED:
		paymentStatus = entity.PaymentStatusSucceeded
	case billingv1.PaymentStatus_PAYMENT_STATUS_DECLINED:
		paymentStatus = entity.PaymentStatusDeclined
	default:
		return entity.Payment{}, entity.ErrDependency
	}

	return entity.Payment{
		PaymentID:   payment.GetPaymentId(),
		ExternalID:  payment.GetExternalId(),
		AmountMinor: payment.GetAmountMinor(),
		Currency:    payment.GetCurrency(),
		Status:      paymentStatus,
		Antifraud: &entity.Antifraud{
			RiskScore:     payment.GetRiskScore(),
			ModelVersion:  payment.GetModelVersion(),
			DeclineReason: payment.GetDeclineReason(),
		},
	}, nil
}

func mapError(err error) error {
	st, ok := status.FromError(err)
	if !ok {
		return entity.ErrDependency
	}

	switch st.Code() {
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
