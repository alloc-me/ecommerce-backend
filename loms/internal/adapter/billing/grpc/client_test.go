package grpc

import (
	"context"
	"errors"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	v1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/billing/api/billing/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type billingStub struct {
	v1.BillingClient
	request  *v1.CreatePaymentRequest
	response *v1.Payment
	err      error
}

func (s *billingStub) CreatePayment(_ context.Context, r *v1.CreatePaymentRequest, _ ...grpc.CallOption) (*v1.Payment, error) {
	s.request = r
	return s.response, s.err
}
func TestCreatePayment(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status v1.PaymentStatus
		want   entity.PaymentStatus
		err    error
	}{
		{"success", v1.PaymentStatus_PAYMENT_STATUS_SUCCEEDED, entity.PaymentStatusSucceeded, nil},
		{"decline", v1.PaymentStatus_PAYMENT_STATUS_DECLINED, entity.PaymentStatusDeclined, nil},
		{"unknown", v1.PaymentStatus_PAYMENT_STATUS_UNSPECIFIED, "", entity.ErrDependency},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := &billingStub{response: &v1.Payment{PaymentId: "payment", ExternalId: "external", AmountMinor: 250, Currency: "RUB", Status: tc.status, RiskScore: 0.5, ModelVersion: "v1", DeclineReason: "risk"}}
			p, err := New(b).CreatePayment(t.Context(), "external", "user", 250)
			if !errors.Is(err, tc.err) {
				t.Fatal(err)
			}
			if b.request.ExternalId != "external" || b.request.UserId != "user" || b.request.AmountMinor != 250 || b.request.Currency != "RUB" {
				t.Fatalf("request = %v", b.request)
			}
			if err == nil && (p.PaymentID != "payment" || p.ExternalID != "external" || p.Status != tc.want || p.AmountMinor != 250 || p.Currency != "RUB" || p.Antifraud == nil || *p.Antifraud != (entity.Antifraud{RiskScore: 0.5, ModelVersion: "v1", DeclineReason: "risk"})) {
				t.Fatalf("payment = %+v", p)
			}
		})
	}
	b := &billingStub{err: status.Error(codes.Unavailable, "offline")}
	if _, err := New(b).CreatePayment(t.Context(), "e", "u", 1); !errors.Is(err, entity.ErrUnavailable) {
		t.Fatal(err)
	}
}
func TestMapError(t *testing.T) {
	for _, tc := range []struct {
		code codes.Code
		want error
	}{{codes.Unavailable, entity.ErrUnavailable}, {codes.DeadlineExceeded, context.DeadlineExceeded}, {codes.Canceled, context.Canceled}, {codes.Internal, entity.ErrDependency}} {
		t.Run(tc.code.String(), func(t *testing.T) {
			if err := mapError(status.Error(tc.code, "failure")); !errors.Is(err, tc.want) {
				t.Fatal(err)
			}
		})
	}
	if err := mapError(errors.New("transport")); !errors.Is(err, entity.ErrDependency) {
		t.Fatal(err)
	}
}
