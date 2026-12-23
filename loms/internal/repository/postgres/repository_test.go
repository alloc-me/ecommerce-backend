package postgres

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/config"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

func TestFailedReservationRollsBackAllItems(t *testing.T) {
	if os.Getenv("ECOMMERCE_TEST_POSTGRES") != "1" {
		t.Skip("set ECOMMERCE_TEST_POSTGRES=1 to use a test database")
	}
	cfg, err := config.New()
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	r, err := Open(ctx, cfg.PG)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)

	err = r.WithTx(ctx, func(ctx context.Context) error {
		for _, sku := range []string{"PG-TEST-A", "PG-TEST-B"} {
			_, err := r.CreateProduct(ctx, entity.Product{Sku: sku, Name: sku, Price: 10, Active: true})
			if err != nil {
				return err
			}
		}
		return r.SetStock(ctx, "PG-TEST-A", 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := r.Queries(context.Background()).Exec(context.Background(), `
			DELETE FROM loms.stocks WHERE sku = 'PG-TEST-A';
			DELETE FROM loms.products WHERE sku IN ('PG-TEST-A', 'PG-TEST-B');`)
		if err != nil {
			t.Error(err)
		}
	})

	err = r.ReserveStocks(ctx, []entity.Item{{Sku: "PG-TEST-B", Count: 1}, {Sku: "PG-TEST-A", Count: 1}})
	if !errors.Is(err, entity.ErrStock) {
		t.Fatalf("reserve = %v", err)
	}
	assertStock(t, r, "PG-TEST-A", 1)

	if err := r.ReserveStocks(ctx, []entity.Item{{Sku: "PG-TEST-A", Count: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := r.SetStock(ctx, "PG-TEST-A", entity.MaxStockCount); !errors.Is(err, entity.ErrState) {
		t.Fatalf("setting available stock with a reservation = %v", err)
	}
	operationID := uuid.Must(uuid.NewV7()).String()
	if err := r.ReceiveStock(ctx, "PG-TEST-A", entity.MaxStockCount, operationID, entity.MaxStockCount); !errors.Is(err, entity.ErrState) {
		t.Fatalf("receiving stock with a reservation = %v", err)
	}
	if found, err := r.CheckReceipt(ctx, "PG-TEST-A", entity.MaxStockCount, operationID); err != nil || found {
		t.Fatalf("receipt after rollback = %v, %v", found, err)
	}

	if err := r.ReleaseStocks(ctx, []entity.Item{{Sku: "PG-TEST-A", Count: 1}}); err != nil {
		t.Fatal(err)
	}
	assertStock(t, r, "PG-TEST-A", 1)
}

func assertStock(t *testing.T, r *Repository, sku string, want int) {
	t.Helper()
	got, err := r.GetStock(t.Context(), sku)
	if err != nil || got != want {
		t.Fatalf("stock for %s = %d, %v, want %d", sku, got, err, want)
	}
}
