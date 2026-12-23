package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/config"
	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
)

func TestInboxLeaseRecoveryFencesStaleWorker(t *testing.T) {
	if os.Getenv("ECOMMERCE_TEST_POSTGRES") != "1" {
		t.Skip("set ECOMMERCE_TEST_POSTGRES=1 to use a test database")
	}
	cfg, err := config.New()
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	first, err := Open(ctx, cfg.PG)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(first.Close)
	second, err := Open(ctx, cfg.PG)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(second.Close)

	event := entity.OrderStatusChanged{
		OperationID: "01900000-0000-7000-8000-000000023701",
		UserID:      "01900000-0000-7000-8000-000000023702",
		OrderID:     "01900000-0000-7000-8000-000000023703",
		Status:      "paid",
		Sequence:    1,
	}
	if err := first.Accept(ctx, event); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, err := first.Queries(cleanupCtx).Exec(cleanupCtx, `
			DELETE FROM notifier.inbox WHERE event_id = $1::text::uuid`, event.OperationID)
		if err != nil {
			t.Error(err)
		}
	})

	claimed, ok, err := first.Claim(ctx, time.Minute)
	if err != nil || !ok || claimed.Event != event {
		t.Fatalf("claim = %+v, %v, %v", claimed, ok, err)
	}
	if _, ok, err = second.Claim(ctx, time.Minute); err != nil || ok {
		t.Fatalf("second claim during lease = %v, %v", ok, err)
	}

	_, err = first.Queries(ctx).Exec(ctx, `
		UPDATE notifier.inbox SET lease_until = clock_timestamp() - interval '1 second'
		WHERE event_id = $1::text::uuid`, event.OperationID)
	if err != nil {
		t.Fatal(err)
	}
	reclaimed, ok, err := second.Claim(ctx, time.Minute)
	if err != nil || !ok || reclaimed.Event != event || reclaimed.Attempt <= claimed.Attempt {
		t.Fatalf("reclaim = %+v, %v, %v", reclaimed, ok, err)
	}
	if err = first.Complete(ctx, claimed, 0, nil); err != nil {
		t.Fatal(err)
	}
	if err = second.Complete(ctx, reclaimed, 0, errors.New("retry delivery")); err != nil {
		t.Fatal(err)
	}
	next, ok, err := first.Claim(ctx, time.Minute)
	if err != nil || !ok || next.Event != event || next.Attempt <= reclaimed.Attempt {
		t.Fatalf("retry after stale completion = %+v, %v, %v", next, ok, err)
	}
	if err = first.Complete(ctx, next, 0, nil); err != nil {
		t.Fatal(err)
	}

	if err = second.Accept(ctx, event); err != nil {
		t.Fatal(err)
	}
	event.Status = "cancelled"
	if err = second.Accept(ctx, event); !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("conflicting replay = %v", err)
	}
	if _, ok, err = first.Claim(ctx, time.Minute); err != nil || ok {
		t.Fatalf("claim after completion = %v, %v", ok, err)
	}
}

func TestReplayEnrichesLegacyInboxWithoutResending(t *testing.T) {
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

	first := entity.OrderStatusChanged{
		OperationID: "01900000-0000-7000-8000-000000033701",
		UserID:      "01900000-0000-7000-8000-000000033702",
		OrderID:     "01900000-0000-7000-8000-000000033703",
		Status:      "awaiting_payment",
		Sequence:    1,
	}
	second := first
	second.OperationID = "01900000-0000-7000-8000-000000033704"
	second.Status = "paid"
	second.Sequence = 2

	rollback := errors.New("roll back inbox fixture")
	err = r.WithTx(t.Context(), func(ctx context.Context) error {
		_, err := r.Queries(ctx).Exec(ctx, `
			INSERT INTO notifier.inbox (event_id, order_id, user_id, status, processed_at)
			VALUES ($1::text::uuid, $2::text::uuid, $3::text::uuid, $4, now())`,
			first.OperationID, first.OrderID, first.UserID, first.Status)
		if err != nil {
			return err
		}
		if err = r.Accept(ctx, second); err != nil {
			return err
		}

		if _, ok, claimErr := r.Claim(ctx, time.Minute); claimErr != nil || ok {
			t.Fatalf("claim before legacy replay = %v, %v", ok, claimErr)
		}
		if err = r.Accept(ctx, first); err != nil {
			return err
		}
		claimed, ok, err := r.Claim(ctx, time.Minute)
		if err != nil || !ok || claimed.Event != second {
			t.Fatalf("claim after legacy replay = %+v, %v, %v", claimed, ok, err)
		}
		if err = r.Complete(ctx, claimed, 0, nil); err != nil {
			return err
		}
		if _, ok, claimErr := r.Claim(ctx, time.Minute); claimErr != nil || ok {
			t.Fatalf("claim after completion = %v, %v", ok, claimErr)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
