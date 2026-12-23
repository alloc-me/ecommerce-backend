package product

import (
	"context"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	v1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/product/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type serviceStub struct {
	err     error
	calls   int
	created entity.CreateProductCommand
	updated entity.UpdateProductCommand
}

func (s *serviceStub) CreateProduct(_ context.Context, c entity.CreateProductCommand) (entity.Product, error) {
	s.calls++
	s.created = c
	return entity.Product{Sku: "SKU"}, s.err
}
func (s *serviceStub) UpdateProduct(_ context.Context, c entity.UpdateProductCommand) (entity.Product, error) {
	s.calls++
	s.updated = c
	return entity.Product{}, s.err
}
func (s *serviceStub) GetProduct(context.Context, string) (entity.Product, error) {
	s.calls++
	return entity.Product{Sku: "SKU", Name: "Book", Price: 10, Active: true}, s.err
}
func (s *serviceStub) ListProducts(context.Context, string, int) (entity.ListProductsResult, error) {
	s.calls++
	return entity.ListProductsResult{Products: []entity.Product{{Sku: "SKU", Name: "Book", Price: 10, Active: true}}, NextAfterSku: "SKU"}, s.err
}
func TestProductController(t *testing.T) {
	for _, mode := range []string{"success", "failure", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			s := &serviceStub{}
			c := New(s)
			sku := "SKU"
			want := codes.OK
			limit := uint32(2)
			if mode == "failure" {
				s.err = entity.ErrMissing
				want = codes.NotFound
			}
			if mode == "invalid" {
				sku = "!"
				limit = 101
				want = codes.InvalidArgument
			}
			calls := []func() error{
				func() error {
					r, e := c.CreateProduct(t.Context(), &v1.CreateProductRequest{Sku: sku, Name: "Book", Price: 10})
					if e == nil && (r.Sku != "SKU" || s.created != (entity.CreateProductCommand{Sku: sku, Name: "Book", Price: 10})) {
						t.Errorf("create = %v %+v", r, s.created)
					}
					return e
				},
				func() error {
					r, e := c.GetProduct(t.Context(), &v1.GetProductRequest{Sku: sku})
					if e == nil && (r.Sku != "SKU" || r.Name != "Book" || r.Price != 10 || !r.Active) {
						t.Errorf("get = %v", r)
					}
					return e
				},
				func() error {
					_, e := c.UpdateProduct(t.Context(), &v1.UpdateProductRequest{Sku: sku, Name: "New", Price: 20, Active: new(true)})
					if e == nil && s.updated != (entity.UpdateProductCommand{Sku: sku, Name: "New", Price: 20, Active: true}) {
						t.Errorf("update = %+v", s.updated)
					}
					return e
				},
				func() error {
					r, e := c.ListProducts(t.Context(), &v1.ListProductsRequest{Limit: limit})
					if e == nil && (len(r.Products) != 1 || r.Products[0].Name != "Book" || r.NextAfterSku != "SKU") {
						t.Errorf("list = %v", r)
					}
					return e
				},
			}
			for i, call := range calls {
				if e := call(); status.Code(e) != want {
					t.Errorf("method %d: %v want %v", i, e, want)
				}
			}
			expected := 4
			if mode == "invalid" {
				expected = 0
			}
			if s.calls != expected {
				t.Fatalf("service calls = %d", s.calls)
			}
		})
	}
}

func TestUpdateProductRequiresActive(t *testing.T) {
	s := &serviceStub{}
	c := New(s)
	request := &v1.UpdateProductRequest{Sku: "SKU", Name: "Book", Price: 20}

	if _, err := c.UpdateProduct(t.Context(), request); status.Code(err) != codes.InvalidArgument || s.calls != 0 {
		t.Fatalf("missing active: calls = %d, error = %v", s.calls, err)
	}
	request.Active = new(false)
	if _, err := c.UpdateProduct(t.Context(), request); err != nil || s.calls != 1 || s.updated.Active {
		t.Fatalf("explicit false: calls = %d, update = %+v, error = %v", s.calls, s.updated, err)
	}
}
