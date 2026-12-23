package stocks

import (
	"errors"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	productrepo "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/repository/product"
	stockrepo "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/repository/stocks"
)

func TestStockOperations(t *testing.T) {
	ctx := t.Context()
	products := productrepo.NewInMemoryProductsRepository()
	s := New(stockrepo.NewInMemoryStocksRepository(), products)
	if _, err := products.CreateProduct(ctx, entity.Product{Sku: "SKU"}); err != nil {
		t.Fatal(err)
	}
	for _, count := range []int{-1, entity.MaxStockCount + 1} {
		if err := s.SetStock(ctx, "sku", count); !errors.Is(err, entity.ErrInvalid) {
			t.Fatal(err)
		}
	}
	for _, count := range []int{-1, 0, entity.MaxStockCount + 1} {
		if err := s.ReceiveStock(ctx, "sku", count, "op"); !errors.Is(err, entity.ErrInvalid) {
			t.Fatal(err)
		}
	}
	if err := s.SetStock(ctx, "missing", 1); !errors.Is(err, entity.ErrMissing) {
		t.Fatal(err)
	}
	if err := s.ReceiveStock(ctx, "missing", 1, "op"); !errors.Is(err, entity.ErrMissing) {
		t.Fatal(err)
	}
	if err := s.SetStock(ctx, "sku", 2); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"OP", "op"} {
		if err := s.ReceiveStock(ctx, "sku", 3, op); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ReceiveStock(ctx, "sku", 4, "op"); !errors.Is(err, entity.ErrConflict) {
		t.Fatal(err)
	}
	count, err := s.GetStock(ctx, "sku")
	if err != nil || count != 5 {
		t.Fatalf("stock = %d %v", count, err)
	}
	if err = s.ReceiveStock(ctx, "sku", entity.MaxStockCount, "overflow"); !errors.Is(err, entity.ErrState) {
		t.Fatal(err)
	}
}
