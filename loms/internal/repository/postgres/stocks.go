package postgres

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	queries "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/repository/postgres/sqlc"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) GetStock(ctx context.Context, sku string) (int, error) {
	count, err := queries.New(r.Queries(ctx)).GetStock(ctx, sku)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return int(count), err
}

func (r *Repository) SetStock(ctx context.Context, sku string, count int) error {
	changed, err := queries.New(r.Queries(ctx)).SetStock(ctx, queries.SetStockParams{
		Sku: sku, Available: int32(count),
	})
	return requireStockChange(changed, err, entity.ErrState)
}

func (r *Repository) CheckReceipt(ctx context.Context, sku string, count int, operationID string) (bool, error) {
	row, err := queries.New(r.Queries(ctx)).GetReceipt(ctx, operationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if row.Sku != sku || int(row.Count) != count {
		return true, entity.ErrConflict
	}
	return true, nil
}

func (r *Repository) ReceiveStock(ctx context.Context, sku string, count int, operationID string, limit int) error {
	return r.WithTx(ctx, func(ctx context.Context) error {
		q := queries.New(r.Queries(ctx))
		inserted, err := q.CreateReceipt(ctx, queries.CreateReceiptParams{
			OperationID: operationID, Sku: sku, Count: int32(count),
		})
		if err != nil {
			return err
		}
		if inserted == 0 {
			_, err = r.CheckReceipt(ctx, sku, count, operationID)
			return err
		}

		changed, err := q.IncrementStock(ctx, queries.IncrementStockParams{
			Sku: sku, Count: int32(count), StockLimit: int32(limit),
		})
		return requireStockChange(changed, err, entity.ErrState)
	})
}

func (r *Repository) ReserveStocks(ctx context.Context, items []entity.Item) error {
	return r.changeStocks(ctx, items, func(ctx context.Context, q *queries.Queries, item entity.Item) error {
		changed, err := q.ReserveStock(ctx, queries.ReserveStockParams{Sku: item.Sku, Count: int32(item.Count)})
		return requireStockChange(changed, err, entity.ErrStock)
	})
}

func (r *Repository) ReleaseStocks(ctx context.Context, items []entity.Item) error {
	return r.changeStocks(ctx, items, func(ctx context.Context, q *queries.Queries, item entity.Item) error {
		changed, err := q.ReleaseStock(ctx, queries.ReleaseStockParams{Sku: item.Sku, Count: int32(item.Count)})
		return requireStockChange(changed, err, entity.ErrState)
	})
}

func (r *Repository) ConsumeStocks(ctx context.Context, items []entity.Item) error {
	return r.changeStocks(ctx, items, func(ctx context.Context, q *queries.Queries, item entity.Item) error {
		changed, err := q.ConsumeStock(ctx, queries.ConsumeStockParams{Sku: item.Sku, Count: int32(item.Count)})
		return requireStockChange(changed, err, entity.ErrState)
	})
}

func (r *Repository) changeStocks(
	ctx context.Context, items []entity.Item, change func(context.Context, *queries.Queries, entity.Item) error,
) error {
	items = slices.Clone(items)
	slices.SortFunc(items, func(a, b entity.Item) int { return cmp.Compare(a.Sku, b.Sku) })

	return r.WithTx(ctx, func(ctx context.Context) error {
		q := queries.New(r.Queries(ctx))
		for _, item := range items {
			if err := change(ctx, q, item); err != nil {
				return err
			}
		}
		return nil
	})
}

func requireStockChange(changed int64, err, rejected error) error {
	if err == nil && changed == 0 {
		return rejected
	}
	return err
}
