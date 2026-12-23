package grpc

import (
	"context"
	"errors"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/entity"
	orders "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/loms/v1"
	products "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/product/v1"
	stocks "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/stocks/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type productStub struct {
	products.ProductServiceClient
	err     error
	request *products.GetProductRequest
}

func (s *productStub) GetProduct(_ context.Context, r *products.GetProductRequest, _ ...grpc.CallOption) (*products.GetProductResponse, error) {
	s.request = r
	return &products.GetProductResponse{Sku: r.Sku, Name: "Book", Price: 42, Active: true}, s.err
}

type stockStub struct {
	stocks.StocksClient
	err     error
	request *stocks.GetStockRequest
}

func (s *stockStub) GetStock(_ context.Context, r *stocks.GetStockRequest, _ ...grpc.CallOption) (*stocks.GetStockResponse, error) {
	s.request = r
	return &stocks.GetStockResponse{Count: 10}, s.err
}

type orderStub struct {
	orders.LomsClient
	err     error
	request *orders.CreateOrderRequest
}

func (s *orderStub) CreateOrder(_ context.Context, r *orders.CreateOrderRequest, _ ...grpc.CallOption) (*orders.CreateOrderResponse, error) {
	s.request = r
	return &orders.CreateOrderResponse{OrderId: "order"}, s.err
}
func TestClientRequestsAndResponses(t *testing.T) {
	p, s, o := &productStub{}, &stockStub{}, &orderStub{}
	c := New(p, s, o)
	product, err := c.GetProduct(t.Context(), "SKU")
	if err != nil || product != (entity.Product{Sku: "SKU", Name: "Book", Price: 42, Active: true}) || p.request.Sku != "SKU" {
		t.Fatalf("product = %+v %v", product, err)
	}
	count, err := c.GetStock(t.Context(), "SKU")
	if err != nil || count != 10 || s.request.Sku != "SKU" {
		t.Fatalf("stock = %d %v", count, err)
	}
	id, err := c.CreateOrder(t.Context(), "user", "request", []entity.Item{{Sku: "SKU", Count: 2}})
	if err != nil || id != "order" || o.request.UserId != "user" || o.request.RequestId != "request" || len(o.request.Items) != 1 || o.request.Items[0].Sku != "SKU" || o.request.Items[0].Count != 2 {
		t.Fatalf("order = %s %v request = %v", id, err, o.request)
	}
	p.err = status.Error(codes.Unavailable, "offline")
	s.err = p.err
	o.err = p.err
	if _, err = c.GetProduct(t.Context(), "SKU"); !errors.Is(err, entity.ErrUnavailable) {
		t.Fatal(err)
	}
	if _, err = c.GetStock(t.Context(), "SKU"); !errors.Is(err, entity.ErrUnavailable) {
		t.Fatal(err)
	}
	if _, err = c.CreateOrder(t.Context(), "u", "r", nil); !errors.Is(err, entity.ErrUnavailable) {
		t.Fatal(err)
	}
}
func TestMapError(t *testing.T) {
	for _, tc := range []struct {
		code codes.Code
		want error
	}{{codes.NotFound, entity.ErrMissing}, {codes.InvalidArgument, entity.ErrInvalid}, {codes.AlreadyExists, entity.ErrConflict}, {codes.FailedPrecondition, entity.ErrState}, {codes.Unavailable, entity.ErrUnavailable}, {codes.DeadlineExceeded, context.DeadlineExceeded}, {codes.Canceled, context.Canceled}, {codes.Internal, entity.ErrDependency}} {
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
