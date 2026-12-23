package product

import (
	"errors"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	repo "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/repository/product"
)

func TestCatalogAndPagination(t *testing.T) {
	s := New(repo.NewInMemoryProductsRepository())
	ctx := t.Context()
	for _, sku := range []string{"c", "a", "b"} {
		p, err := s.CreateProduct(ctx, entity.CreateProductCommand{Sku: sku, Name: sku, Price: 100})
		if err != nil || p.Sku != string(sku[0]-32) || !p.Active {
			t.Fatalf("create = %+v %v", p, err)
		}
	}
	if _, err := s.CreateProduct(ctx, entity.CreateProductCommand{Sku: "A", Name: "overwrite"}); !errors.Is(err, entity.ErrDuplicateSKU) {
		t.Fatal(err)
	}
	p, err := s.GetProduct(ctx, "a")
	if err != nil || p.Name != "a" {
		t.Fatalf("get = %+v %v", p, err)
	}
	p, err = s.UpdateProduct(ctx, entity.UpdateProductCommand{Sku: "a", Name: "new", Price: 200, Active: false})
	if err != nil || p.Sku != "A" || p.Active || p.Price != 200 {
		t.Fatalf("update = %+v %v", p, err)
	}
	if _, err = s.GetProduct(ctx, "missing"); !errors.Is(err, entity.ErrMissing) {
		t.Fatal(err)
	}
	if _, err = s.UpdateProduct(ctx, entity.UpdateProductCommand{Sku: "missing"}); !errors.Is(err, entity.ErrMissing) {
		t.Fatal(err)
	}
	first, err := s.ListProducts(ctx, "", 2)
	if err != nil || len(first.Products) != 2 || first.Products[0].Sku != "A" || first.Products[1].Sku != "B" || first.NextAfterSku != "B" {
		t.Fatalf("first = %+v %v", first, err)
	}
	last, err := s.ListProducts(ctx, "b", 2)
	if err != nil || len(last.Products) != 1 || last.Products[0].Sku != "C" || last.NextAfterSku != "" {
		t.Fatalf("last = %+v %v", last, err)
	}
	empty, err := s.ListProducts(ctx, "Z", 2)
	if err != nil || len(empty.Products) != 0 {
		t.Fatalf("empty = %+v %v", empty, err)
	}
	all, err := s.ListProducts(ctx, "", 0)
	if err != nil || len(all.Products) != 3 {
		t.Fatalf("default = %+v %v", all, err)
	}
	for _, limit := range []int{-1, 101} {
		if _, err = s.ListProducts(ctx, "", limit); !errors.Is(err, entity.ErrInvalid) {
			t.Fatal(err)
		}
	}
}
