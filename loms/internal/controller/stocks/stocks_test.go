package stocks

import (
	"context"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	v1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/stocks/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type serviceStub struct {
	err            error
	calls          int
	sku, operation string
	count          int
}

func (s *serviceStub) GetStock(_ context.Context, sku string) (int, error) {
	s.calls++
	s.sku = sku
	return 42, s.err
}
func (s *serviceStub) SetStock(_ context.Context, sku string, n int) error {
	s.calls++
	s.sku = sku
	s.count = n
	return s.err
}
func (s *serviceStub) ReceiveStock(_ context.Context, sku string, n int, op string) error {
	s.calls++
	s.sku = sku
	s.count = n
	s.operation = op
	return s.err
}
func TestStocksController(t *testing.T) {
	const op = "01900000-0000-7000-8000-000000000001"
	for _, mode := range []string{"success", "failure", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			s := &serviceStub{}
			c := New(s)
			sku := "SKU"
			want := codes.OK
			if mode == "failure" {
				s.err = entity.ErrMissing
				want = codes.NotFound
			}
			if mode == "invalid" {
				sku = "!"
				want = codes.InvalidArgument
			}
			r, err := c.GetStock(t.Context(), &v1.GetStockRequest{Sku: sku})
			if status.Code(err) != want {
				t.Fatal(err)
			}
			if err == nil && r.Count != 42 {
				t.Fatalf("count = %d", r.Count)
			}
			_, err = c.SetStock(t.Context(), &v1.SetStockRequest{Sku: sku, Count: new(uint64(2))})
			if status.Code(err) != want {
				t.Fatal(err)
			}
			_, err = c.ReceiveStock(t.Context(), &v1.ReceiveStockRequest{Sku: sku, Count: 2, OperationId: op})
			if status.Code(err) != want {
				t.Fatal(err)
			}
			if mode == "invalid" {
				if s.calls != 0 {
					t.Fatal("invalid request reached service")
				}
			} else if s.calls != 3 || s.sku != "SKU" || s.count != 2 || s.operation != op {
				t.Fatalf("service = %+v", s)
			}
		})
	}
}

func TestSetStockRequiresCount(t *testing.T) {
	s := &serviceStub{count: 20}
	c := New(s)
	request := &v1.SetStockRequest{Sku: "SKU"}

	if _, err := c.SetStock(t.Context(), request); status.Code(err) != codes.InvalidArgument || s.calls != 0 {
		t.Fatalf("missing count: calls = %d, error = %v", s.calls, err)
	}
	request.Count = new(uint64)
	if _, err := c.SetStock(t.Context(), request); err != nil || s.calls != 1 || s.count != 0 {
		t.Fatalf("explicit zero: calls = %d, count = %d, error = %v", s.calls, s.count, err)
	}
}
