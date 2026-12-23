package converter

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestErrorCodes(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code codes.Code
	}{{entity.ErrInvalid, codes.InvalidArgument}, {entity.ErrUnavailable, codes.Unavailable}, {entity.ErrDependency, codes.Internal}, {errors.New("unknown"), codes.Internal}, {context.Canceled, codes.Canceled}, {context.DeadlineExceeded, codes.DeadlineExceeded}, {entity.ErrMissing, codes.NotFound}, {entity.ErrConflict, codes.AlreadyExists}, {entity.ErrState, codes.FailedPrecondition}, {entity.ErrStock, codes.FailedPrecondition}, {entity.ErrDuplicateSKU, codes.AlreadyExists}, {entity.ErrDeclined, codes.FailedPrecondition}} {
		t.Run(tc.code.String()+tc.err.Error(), func(t *testing.T) {
			if got := status.Code(Error(fmt.Errorf("wrapped: %w", tc.err))); got != tc.code {
				t.Fatalf("code = %v, want %v", got, tc.code)
			}
		})
	}
}

func TestStatusMappings(t *testing.T) {
	for _, tc := range []struct {
		input entity.OrderStatus
		want  int32
	}{
		{entity.OrderStatusAwaitingPayment, 2}, {entity.OrderStatusPaymentPending, 6}, {entity.OrderStatusPaid, 4}, {entity.OrderStatusCancelled, 5}, {entity.OrderStatusFailed, 3}, {"unknown", 0},
	} {
		if got := int32(OrderStatus(tc.input)); got != tc.want {
			t.Errorf("OrderStatus(%q) = %d, want %d", tc.input, got, tc.want)
		}
	}
	for _, tc := range []struct {
		input entity.PaymentStatus
		want  int32
	}{
		{entity.PaymentStatusPending, 1}, {entity.PaymentStatusSucceeded, 2}, {entity.PaymentStatusDeclined, 3}, {"unknown", 0},
	} {
		if got := int32(PaymentStatus(tc.input)); got != tc.want {
			t.Errorf("PaymentStatus(%q) = %d, want %d", tc.input, got, tc.want)
		}
	}
}

func TestPaymentAndOrderConversion(t *testing.T) {
	p := entity.Payment{PaymentID: "p", ExternalID: "e", AmountMinor: 100, Currency: "RUB", Status: entity.PaymentStatusDeclined, Antifraud: &entity.Antifraud{RiskScore: 0.8, ModelVersion: "v1", DeclineReason: "risk"}}
	converted := Payment(p)
	if converted.PaymentId != "p" || converted.ExternalId != "e" || converted.AmountMinor != 100 || converted.Currency != "RUB" || converted.Antifraud == nil || converted.Antifraud.RiskScore != 0.8 || converted.Antifraud.ModelVersion != "v1" || converted.Antifraud.DeclineReason != "risk" {
		t.Fatalf("payment = %v", converted)
	}
	o := Order(entity.Order{ID: "o", UserID: "u", Payments: []entity.Payment{p}, History: []entity.Transition{{Status: entity.OrderStatusPaid}}})
	if o.OrderId != "o" || o.UserId != "u" || len(o.Payments) != 1 || o.Payment != o.Payments[0] || len(o.History) != 1 || int32(o.History[0].Status) != 4 {
		t.Fatalf("order = %v", o)
	}
	if empty := Order(entity.Order{}); empty.Payment != nil || len(empty.Payments) != 0 {
		t.Fatalf("empty order = %v", empty)
	}
}
