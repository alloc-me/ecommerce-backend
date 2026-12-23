package notification

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
)

type inboxFunc func(context.Context, entity.OrderStatusChanged) error

func (f inboxFunc) Accept(ctx context.Context, event entity.OrderStatusChanged) error {
	return f(ctx, event)
}

func TestSendOrderStatusChangedNormalizesIdentifiers(t *testing.T) {
	id := "01900000-0000-7000-8000-0000000000ab"
	want := entity.OrderStatusChanged{
		OrderID: id, UserID: id, OperationID: id, Status: "paid", Sequence: 2,
	}
	s := New(inboxFunc(func(_ context.Context, event entity.OrderStatusChanged) error {
		if event != want {
			t.Errorf("inbox got %+v, want %+v", event, want)
		}
		return entity.ErrConflict
	}))
	upper := strings.ToUpper(id)
	err := s.SendOrderStatusChanged(t.Context(), entity.OrderStatusChanged{
		OrderID: upper, UserID: upper, OperationID: upper, Status: "paid", Sequence: 2,
	})
	if !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("got %v, want inbox error", err)
	}
}
