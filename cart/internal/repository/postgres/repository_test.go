package postgres

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/config"
	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/entity"
	cartuc "github.com/igoroutine-courses/microservices.ecommerce.cart/internal/usecase/cart"
)

func openTestRepository(t *testing.T) *Repository {
	t.Helper()
	if os.Getenv("ECOMMERCE_TEST_POSTGRES") != "1" {
		t.Skip("set ECOMMERCE_TEST_POSTGRES=1 to use a test database")
	}
	cfg, err := config.New()
	if err != nil {
		t.Fatal(err)
	}
	r, err := Open(t.Context(), cfg.PG)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r
}

func TestCheckoutAndCartWritesRollBackTogether(t *testing.T) {
	r := openTestRepository(t)
	ctx := t.Context()

	const user = "01900000-0000-7000-8000-000000013701"
	const request = "01900000-0000-7000-8000-000000013702"
	const sku = "ROLLBACK-TEST"
	rejected := errors.New("reject transaction")
	err := r.WithTx(ctx, func(ctx context.Context) error {
		if err := r.LockCart(ctx, user); err != nil {
			return err
		}
		if err := r.AddItem(ctx, user, sku, 2, 10); err != nil {
			return err
		}
		return r.WithTx(ctx, func(ctx context.Context) error {
			items, err := r.ListItems(ctx, user)
			if err != nil {
				return err
			}
			if _, err = r.StartCheckout(ctx, entity.Checkout{UserID: user, RequestID: request, Items: items}); err != nil {
				return err
			}
			return rejected
		})
	})
	if !errors.Is(err, rejected) {
		t.Fatalf("transaction error = %v, want %v", err, rejected)
	}

	items, err := r.ListItems(ctx, user)
	if err != nil || len(items) != 0 {
		t.Fatalf("items after rollback = %v, %v", items, err)
	}
	if _, err = r.GetCheckout(ctx, request); !errors.Is(err, entity.ErrMissing) {
		t.Fatalf("checkout after rollback = %v", err)
	}
}

type createOrderFunc func(context.Context, string, string, []entity.Item) (string, error)

func (f createOrderFunc) CreateOrder(ctx context.Context, userID, requestID string, items []entity.Item) (string, error) {
	return f(ctx, userID, requestID, items)
}

func TestCheckoutUnlocksAfterTemporaryErrorAndDefinitiveRejection(t *testing.T) {
	r := openTestRepository(t)
	ctx := t.Context()
	const user = "01900000-0000-7000-8000-000000013703"
	const request = "01900000-0000-7000-8000-000000013704"
	items := []entity.Item{{Sku: "REJECTION-TEST", Count: 2}}

	if err := r.WithTx(ctx, func(ctx context.Context) error {
		if err := r.LockCart(ctx, user); err != nil {
			return err
		}
		return r.SetItem(ctx, user, items[0].Sku, items[0].Count, 10)
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup := context.Background()
		if _, err := r.Queries(cleanup).Exec(cleanup, "DELETE FROM cart.checkouts WHERE request_id = $1::text::uuid", request); err != nil {
			t.Error(err)
		}
		if _, err := r.Queries(cleanup).Exec(cleanup, "DELETE FROM cart.items WHERE user_id = $1::text::uuid", user); err != nil {
			t.Error(err)
		}
	})

	calls := 0
	s := cartuc.NewPersistent(r, nil, createOrderFunc(func(_ context.Context, gotUser, key string, got []entity.Item) (string, error) {
		if gotUser != user || key != request || !reflect.DeepEqual(got, items) {
			t.Fatalf("CreateOrder received %s, %s, %v", gotUser, key, got)
		}
		calls++
		if calls == 1 {
			return "", entity.ErrUnavailable
		}
		return "", entity.ErrState
	}))

	if _, err := s.CheckoutCart(ctx, user, request); !errors.Is(err, entity.ErrUnavailable) {
		t.Fatalf("first checkout: got %v, want unavailable", err)
	}
	if err := s.ClearCart(ctx, user); !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("clear during pending checkout: got %v, want conflict", err)
	}
	if _, err := s.CheckoutCart(ctx, user, request); !errors.Is(err, entity.ErrState) {
		t.Fatalf("retry: got %v, want definitive rejection", err)
	}
	if _, err := r.GetCheckout(ctx, request); !errors.Is(err, entity.ErrMissing) {
		t.Fatalf("checkout after rejection: got %v, want missing", err)
	}
	if got, err := r.ListItems(ctx, user); err != nil || !reflect.DeepEqual(got, items) {
		t.Fatalf("cart after rejection: got %v, %v, want original items", got, err)
	}
	if err := s.ClearCart(ctx, user); err != nil {
		t.Fatalf("clear after rejection: %v", err)
	}
	if calls != 2 {
		t.Fatalf("CreateOrder calls: got %d, want 2", calls)
	}
}
