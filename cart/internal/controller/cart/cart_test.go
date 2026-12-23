package cart

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/entity"
	v1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/cart/api/cart/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const userID = "01900000-0000-7000-8000-000000000001"

type serviceStub struct {
	err   error
	calls int
	cart  entity.Cart
}

func (s *serviceStub) AddItem(_ context.Context, u, sku string, n int) error {
	s.calls++
	if u != userID || sku != "SKU" || n != 2 {
		return errors.New("wrong arguments")
	}
	return s.err
}
func (s *serviceStub) SetItemQuantity(ctx context.Context, u, sku string, n int) error {
	return s.AddItem(ctx, u, sku, n)
}
func (s *serviceStub) DeleteItem(_ context.Context, u, sku string) error { s.calls++; return s.err }
func (s *serviceStub) ClearCart(_ context.Context, u string) error       { s.calls++; return s.err }
func (s *serviceStub) ListCart(_ context.Context, u string) (entity.Cart, error) {
	s.calls++
	return s.cart, s.err
}
func (s *serviceStub) CheckoutCart(_ context.Context, u, r string) (string, error) {
	s.calls++
	return "order", s.err
}

type streamStub struct {
	grpc.ServerStream
	messages []*v1.ListCartResponse
	err      error
}

func (s *streamStub) Context() context.Context { return context.Background() }
func (s *streamStub) Send(m *v1.ListCartResponse) error {
	s.messages = append(s.messages, m)
	return s.err
}

func TestUnaryMethods(t *testing.T) {
	for _, mode := range []string{"success", "dependency error", "invalid request"} {
		t.Run(mode, func(t *testing.T) {
			s := &serviceStub{}
			u := userID
			want := codes.OK
			if mode == "dependency error" {
				s.err = entity.ErrUnavailable
				want = codes.Unavailable
			}
			if mode == "invalid request" {
				u = "bad"
				want = codes.InvalidArgument
			}
			c := New(s)
			calls := []func() error{
				func() error {
					_, err := c.AddItem(t.Context(), &v1.AddItemRequest{UserId: u, Sku: "SKU", Count: 2})
					return err
				},
				func() error {
					_, err := c.SetItemQuantity(t.Context(), &v1.SetItemQuantityRequest{UserId: u, Sku: "SKU", Count: 2})
					return err
				},
				func() error {
					_, err := c.DeleteItem(t.Context(), &v1.DeleteItemRequest{UserId: u, Sku: "SKU"})
					return err
				},
				func() error { _, err := c.ClearCart(t.Context(), &v1.ClearCartRequest{UserId: u}); return err },
				func() error {
					got, err := c.CheckoutCart(t.Context(), &v1.CheckoutCartRequest{UserId: u, RequestId: userID})
					if err == nil && got.OrderId != "order" {
						t.Errorf("order = %v", got)
					}
					return err
				},
			}
			for i, call := range calls {
				if err := call(); status.Code(err) != want {
					t.Errorf("method %d: %v, want %v", i, err, want)
				}
			}
			expected := len(calls)
			if mode == "invalid request" {
				expected = 0
			}
			if s.calls != expected {
				t.Fatalf("service calls = %d, want %d", s.calls, expected)
			}
		})
	}
}
func TestListCartStream(t *testing.T) {
	s := &serviceStub{cart: entity.Cart{TotalPrice: 12, Items: []entity.CartItem{{Item: entity.Item{Sku: "SKU", Count: 2}, Name: "Name", Price: 6}}}}
	c := New(s)
	stream := &streamStub{}
	if err := c.ListCart(&v1.ListCartRequest{UserId: userID}, stream); err != nil {
		t.Fatal(err)
	}
	if len(stream.messages) != 1 || stream.messages[0].TotalPrice != 12 || stream.messages[0].Items[0].Name != "Name" || stream.messages[0].Items[0].Count != 2 {
		t.Fatalf("messages = %v", stream.messages)
	}
	stream.err = errors.New("broken stream")
	if err := c.ListCart(&v1.ListCartRequest{UserId: userID}, stream); !errors.Is(err, stream.err) {
		t.Fatal(err)
	}
	s.cart = entity.Cart{}
	stream = &streamStub{}
	if err := c.ListCart(&v1.ListCartRequest{UserId: userID}, stream); err != nil || len(stream.messages) != 1 || len(stream.messages[0].Items) != 0 {
		t.Fatalf("empty = %v %v", stream.messages, err)
	}
	s.err = entity.ErrUnavailable
	if err := c.ListCart(&v1.ListCartRequest{UserId: userID}, stream); status.Code(err) != codes.Unavailable {
		t.Fatal(err)
	}
	s.calls = 0
	if err := c.ListCart(&v1.ListCartRequest{}, stream); status.Code(err) != codes.InvalidArgument || s.calls != 0 {
		t.Fatal(err)
	}
}

func TestListCartRejectsTotalOverflowBeforeStreaming(t *testing.T) {
	s := &serviceStub{cart: entity.Cart{
		TotalPrice: 5_000_000_000,
		Items:      []entity.CartItem{{Item: entity.Item{Sku: "SKU", Count: 1000}, Price: 1_000_000}},
	}}
	stream := &streamStub{}
	err := New(s).ListCart(&v1.ListCartRequest{UserId: userID}, stream)
	if status.Code(err) != codes.FailedPrecondition || len(stream.messages) != 0 {
		t.Fatalf("overflow = %v, frames = %v", err, stream.messages)
	}
}

func TestInvalidQuantityDoesNotCallService(t *testing.T) {
	for _, count := range []uint32{0, 1001} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			s := &serviceStub{}
			c := New(s)
			_, err := c.AddItem(t.Context(), &v1.AddItemRequest{UserId: userID, Sku: "SKU", Count: count})
			if status.Code(err) != codes.InvalidArgument {
				t.Fatal(err)
			}
			_, err = c.SetItemQuantity(t.Context(), &v1.SetItemQuantityRequest{UserId: userID, Sku: "SKU", Count: count})
			if status.Code(err) != codes.InvalidArgument || s.calls != 0 {
				t.Fatalf("error=%v service calls=%d", err, s.calls)
			}
		})
	}
}
