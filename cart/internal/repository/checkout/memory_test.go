package checkout

import (
	"errors"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/entity"
)

func TestCheckoutSnapshots(t *testing.T) {
	r := NewInMemoryCheckoutsRepository()
	ctx := t.Context()
	if _, err := r.GetCheckout(ctx, "r"); !errors.Is(err, entity.ErrMissing) {
		t.Fatal(err)
	}
	if err := r.FinishCheckout(ctx, "r", "o"); !errors.Is(err, entity.ErrMissing) {
		t.Fatal(err)
	}
	input := entity.Checkout{RequestID: "r", UserID: "u", Items: []entity.Item{{Sku: "SKU", Count: 1}}}
	first, err := r.StartCheckout(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	input.Items[0].Count = 20
	first.Items[0].Count = 30
	second, err := r.StartCheckout(ctx, entity.Checkout{RequestID: "r", UserID: "other"})
	if err != nil || second.UserID != "u" || second.Items[0].Count != 1 {
		t.Fatalf("checkout = %+v %v", second, err)
	}
	second.Items[0].Count = 40
	if err = r.FinishCheckout(ctx, "r", "o"); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetCheckout(ctx, "r")
	if err != nil || got.OrderID != "o" || got.Items[0].Count != 1 {
		t.Fatalf("checkout = %+v %v", got, err)
	}
	got.Items[0].Count = 50
	again, err := r.GetCheckout(ctx, "r")
	if err != nil || again.Items[0].Count != 1 {
		t.Fatalf("checkout = %+v %v", again, err)
	}
}
