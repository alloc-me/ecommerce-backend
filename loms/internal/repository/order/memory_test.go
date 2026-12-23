package order

import (
	"errors"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

func TestOrderCopiesAndVersion(t *testing.T) {
	ctx := t.Context()
	r := NewInMemoryOrdersRepository()
	o := entity.Order{ID: "a", RequestID: "r", UserID: "u", Items: []entity.OrderItem{{Item: entity.Item{Sku: "A", Count: 1}}}, History: []entity.Transition{{Status: entity.OrderStatusPaid}}, Payments: []entity.Payment{{Antifraud: &entity.Antifraud{RiskScore: 0.5}}}}
	if err := r.CreateOrder(ctx, o); err != nil {
		t.Fatal(err)
	}
	o.Items[0].Count = 90
	o.History[0].Status = entity.OrderStatusFailed
	o.Payments[0].Antifraud.RiskScore = 1
	check := func(o entity.Order) {
		t.Helper()
		if o.Items[0].Count != 1 || o.History[0].Status != entity.OrderStatusPaid || o.Payments[0].Antifraud.RiskScore != 0.5 {
			t.Fatalf("stored order mutated: %+v", o)
		}
	}
	fetched, err := r.GetOrder(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	check(fetched)
	fetched.Items[0].Count = 80
	fetched.Payments[0].Antifraud.RiskScore = 2
	byRequest, err := r.GetOrderByRequestID(ctx, "u", "r")
	if err != nil {
		t.Fatal(err)
	}
	check(byRequest)
	if err = r.CreateOrder(ctx, o); !errors.Is(err, entity.ErrConflict) {
		t.Fatal(err)
	}
	updated, err := r.UpdateOrder(ctx, byRequest)
	if err != nil || updated.Version != 1 {
		t.Fatalf("update = %+v %v", updated, err)
	}
	if _, err = r.UpdateOrder(ctx, byRequest); !errors.Is(err, entity.ErrState) {
		t.Fatal(err)
	}
	updated.Items[0].Count = 70
	list, err := r.ListUserOrders(ctx, "u", "", 10)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v %v", list, err)
	}
	check(list[0])
	list[0].Items[0].Count = 60
	fetched, err = r.GetOrder(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	check(fetched)
	if _, err = r.GetOrder(ctx, "missing"); !errors.Is(err, entity.ErrMissing) {
		t.Fatal(err)
	}
	if _, err = r.GetOrderByRequestID(ctx, "u", "missing"); !errors.Is(err, entity.ErrMissing) {
		t.Fatal(err)
	}
	if _, err = r.UpdateOrder(ctx, entity.Order{ID: "missing"}); !errors.Is(err, entity.ErrMissing) {
		t.Fatal(err)
	}
	for _, limit := range []int{-1, 0} {
		items, err := r.ListUserOrders(ctx, "u", "", limit)
		if len(items) != 0 || (limit < 0 && !errors.Is(err, entity.ErrInvalid)) || (limit == 0 && err != nil) {
			t.Fatalf("limit %d: %v %v", limit, items, err)
		}
	}
}
