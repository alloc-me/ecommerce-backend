package order

import (
	"context"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	v1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/loms/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const id = "01900000-0000-7000-8000-000000000001"

type serviceStub struct {
	err     error
	calls   int
	command entity.CreateOrderCommand
}

func (s *serviceStub) CreateOrder(_ context.Context, c entity.CreateOrderCommand) (string, error) {
	s.calls++
	s.command = c
	return id, s.err
}
func (s *serviceStub) GetOrder(context.Context, string) (entity.Order, error) {
	s.calls++
	return entity.Order{ID: id, Status: entity.OrderStatusPaid, Items: []entity.OrderItem{{Item: entity.Item{Sku: "SKU", Count: 2}, Name: "Book", Price: 5}}, TotalAmountMinor: 10, Currency: "RUB"}, s.err
}
func (s *serviceStub) ListOrders(context.Context, string, string, int) (entity.ListOrdersResult, error) {
	s.calls++
	return entity.ListOrdersResult{Orders: []entity.Order{{ID: id}}, NextAfterOrderID: id}, s.err
}
func (s *serviceStub) PayOrder(context.Context, string) error    { s.calls++; return s.err }
func (s *serviceStub) CancelOrder(context.Context, string) error { s.calls++; return s.err }
func TestOrderController(t *testing.T) {
	for _, mode := range []string{"success", "failure", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			s := &serviceStub{}
			c := New(s)
			u := id
			want := codes.OK
			if mode == "failure" {
				s.err = entity.ErrUnavailable
				want = codes.Unavailable
			}
			if mode == "invalid" {
				u = "bad"
				want = codes.InvalidArgument
			}
			calls := []func() error{
				func() error {
					r, e := c.CreateOrder(t.Context(), &v1.CreateOrderRequest{UserId: u, RequestId: id, Items: []*v1.CreateOrderItem{{Sku: "SKU", Count: 2}}})
					if e == nil && (r.OrderId != id || s.command.UserID != u || s.command.RequestID != id || s.command.Items[0] != (entity.Item{Sku: "SKU", Count: 2})) {
						t.Errorf("create: %v %+v", r, s.command)
					}
					return e
				},
				func() error {
					r, e := c.GetOrder(t.Context(), &v1.GetOrderRequest{OrderId: u})
					if e == nil && (r.Order.OrderId != id || r.Order.Items[0].Name != "Book" || r.Order.TotalAmountMinor != 10) {
						t.Errorf("get = %v", r)
					}
					return e
				},
				func() error {
					r, e := c.ListOrders(t.Context(), &v1.ListOrdersRequest{UserId: u, Limit: 2})
					if e == nil && (len(r.Orders) != 1 || r.NextAfterOrderId != id) {
						t.Errorf("list = %v", r)
					}
					return e
				},
				func() error { _, e := c.PayOrder(t.Context(), &v1.PayOrderRequest{OrderId: u}); return e },
				func() error { _, e := c.CancelOrder(t.Context(), &v1.CancelOrderRequest{OrderId: u}); return e },
			}
			for i, call := range calls {
				if e := call(); status.Code(e) != want {
					t.Errorf("method %d: %v want %v", i, e, want)
				}
			}
			expected := 5
			if mode == "invalid" {
				expected = 0
			}
			if s.calls != expected {
				t.Fatalf("service calls = %d", s.calls)
			}
		})
	}
}
