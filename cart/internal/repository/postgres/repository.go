package postgres

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"

	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/entity"
	queries "github.com/igoroutine-courses/microservices.ecommerce.cart/internal/repository/postgres/sqlc"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/postgres"
	"github.com/jackc/pgx/v5"
)

const migrationLockID = 1_374_001

//go:embed migrations/*.sql
var migrations embed.FS

type Repository struct {
	*postgres.DB
}

func Open(ctx context.Context, cfg postgres.Config) (*Repository, error) {
	source, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return nil, err
	}
	db, err := postgres.Open(ctx, cfg, "cart", migrationLockID, source)
	if err != nil {
		return nil, err
	}
	return &Repository{DB: db}, nil
}

func (r *Repository) LockCart(ctx context.Context, userID string) error {
	q := queries.New(r.Queries(ctx))
	if err := q.EnsureCart(ctx, userID); err != nil {
		return err
	}
	_, err := q.LockCart(ctx, userID)
	return err
}

func (r *Repository) ListItems(ctx context.Context, userID string) ([]entity.Item, error) {
	rows, err := queries.New(r.Queries(ctx)).ListItems(ctx, userID)
	if err != nil {
		return nil, err
	}
	items := make([]entity.Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, entity.Item{Sku: row.Sku, Count: int(row.Count)})
	}
	return items, nil
}

func (r *Repository) AddItem(ctx context.Context, userID, sku string, count, limit int) error {
	q := queries.New(r.Queries(ctx))
	added, err := q.AddItem(ctx, queries.AddItemParams{
		UserID: userID, Sku: sku, Count: int32(count), StockLimit: int32(limit),
	})
	if err != nil {
		return err
	}
	if added == 0 {
		return entity.ErrStock
	}
	return q.IncrementVersion(ctx, userID)
}

func (r *Repository) SetItem(ctx context.Context, userID, sku string, count, limit int) error {
	if count > limit {
		return entity.ErrStock
	}
	q := queries.New(r.Queries(ctx))
	err := q.SetItem(ctx, queries.SetItemParams{UserID: userID, Sku: sku, Count: int32(count)})
	if err != nil {
		return err
	}
	return q.IncrementVersion(ctx, userID)
}

func (r *Repository) DeleteItem(ctx context.Context, userID, sku string) error {
	q := queries.New(r.Queries(ctx))
	deleted, err := q.DeleteItem(ctx, queries.DeleteItemParams{UserID: userID, Sku: sku})
	if err != nil || deleted == 0 {
		return err
	}
	return q.IncrementVersion(ctx, userID)
}

func (r *Repository) ClearCart(ctx context.Context, userID string) error {
	q := queries.New(r.Queries(ctx))
	deleted, err := q.ClearCart(ctx, userID)
	if err != nil || deleted == 0 {
		return err
	}
	return q.IncrementVersion(ctx, userID)
}

func (r *Repository) GetCheckout(ctx context.Context, requestID string) (entity.Checkout, error) {
	row, err := queries.New(r.Queries(ctx)).GetCheckout(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Checkout{}, entity.ErrMissing
	}
	if err != nil {
		return entity.Checkout{}, err
	}
	checkout := entity.Checkout{RequestID: requestID, UserID: row.UserID, OrderID: row.OrderID}
	if err = json.Unmarshal(row.Items, &checkout.Items); err != nil {
		return entity.Checkout{}, err
	}
	return checkout, nil
}

func (r *Repository) StartCheckout(ctx context.Context, checkout entity.Checkout) (entity.Checkout, error) {
	items, err := json.Marshal(checkout.Items)
	if err != nil {
		return entity.Checkout{}, err
	}
	inserted, err := queries.New(r.Queries(ctx)).CreateCheckout(ctx, queries.CreateCheckoutParams{
		RequestID: checkout.RequestID, UserID: checkout.UserID, Items: items,
	})
	if err != nil {
		return entity.Checkout{}, err
	}
	if inserted == 0 {
		return entity.Checkout{}, entity.ErrConflict
	}
	return checkout, nil
}

func (r *Repository) FinishCheckout(ctx context.Context, requestID, orderID string) error {
	return queries.New(r.Queries(ctx)).FinishCheckout(ctx, queries.FinishCheckoutParams{
		RequestID: requestID, OrderID: orderID,
	})
}

func (r *Repository) HasPendingCheckout(ctx context.Context, userID string) (bool, error) {
	return queries.New(r.Queries(ctx)).HasPendingCheckout(ctx, userID)
}

func (r *Repository) AbortCheckout(ctx context.Context, requestID string) error {
	return queries.New(r.Queries(ctx)).AbortCheckout(ctx, requestID)
}
