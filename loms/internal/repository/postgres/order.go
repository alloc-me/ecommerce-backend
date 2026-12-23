package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	queries "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/repository/postgres/sqlc"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/postgres"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) LockOrderRequest(ctx context.Context, userID, requestID string) (string, error) {
	q := queries.New(r.Queries(ctx))
	if err := q.EnsureOrderRequest(ctx, queries.EnsureOrderRequestParams{UserID: userID, RequestID: requestID}); err != nil {
		return "", err
	}
	return q.LockOrderRequest(ctx, queries.LockOrderRequestParams{UserID: userID, RequestID: requestID})
}

func (r *Repository) RejectOrderRequest(ctx context.Context, userID, requestID, rejection string) error {
	return queries.New(r.Queries(ctx)).RejectOrderRequest(ctx, queries.RejectOrderRequestParams{
		UserID: userID, RequestID: requestID, Rejection: rejection,
	})
}

func (r *Repository) CreateOrder(ctx context.Context, order entity.Order) error {
	snapshot, err := json.Marshal(order)
	if err != nil {
		return err
	}
	err = queries.New(r.Queries(ctx)).CreateOrder(ctx, queries.CreateOrderParams{
		OrderID: order.ID, UserID: order.UserID, RequestID: order.RequestID, Snapshot: snapshot,
	})
	if postgres.IsUniqueViolation(err) {
		return entity.ErrConflict
	}
	return err
}

func (r *Repository) GetOrder(ctx context.Context, orderID string) (entity.Order, error) {
	row, err := queries.New(r.Queries(ctx)).GetOrder(ctx, orderID)
	return readOrder(row.Snapshot, row.Version, err)
}

func (r *Repository) LockOrder(ctx context.Context, orderID string) (entity.Order, error) {
	row, err := queries.New(r.Queries(ctx)).LockOrder(ctx, orderID)
	return readOrder(row.Snapshot, row.Version, err)
}

func (r *Repository) GetOrderByRequestID(ctx context.Context, userID, requestID string) (entity.Order, error) {
	row, err := queries.New(r.Queries(ctx)).GetOrderByRequest(ctx, queries.GetOrderByRequestParams{
		UserID: userID, RequestID: requestID,
	})
	return readOrder(row.Snapshot, row.Version, err)
}

func (r *Repository) ListUserOrders(ctx context.Context, userID, afterID string, limit int) ([]entity.Order, error) {
	rows, err := queries.New(r.Queries(ctx)).ListOrders(ctx, queries.ListOrdersParams{
		UserID: userID, AfterID: afterID, PageLimit: int32(limit),
	})
	if err != nil {
		return nil, err
	}
	orders := make([]entity.Order, 0, len(rows))
	for _, row := range rows {
		order, err := readOrder(row.Snapshot, row.Version, nil)
		if err != nil {
			return nil, err
		}
		orders = append(orders, order)
	}
	return orders, nil
}

func (r *Repository) UpdateOrder(ctx context.Context, order entity.Order) (entity.Order, error) {
	version := order.Version
	order.Version++
	snapshot, err := json.Marshal(order)
	if err != nil {
		return entity.Order{}, err
	}
	changed, err := queries.New(r.Queries(ctx)).UpdateOrder(ctx, queries.UpdateOrderParams{
		OrderID: order.ID, Version: int64(version), Snapshot: snapshot,
	})
	if err != nil {
		return entity.Order{}, err
	}
	if changed == 0 {
		return entity.Order{}, entity.ErrState
	}
	return order, nil
}

func readOrder(snapshot []byte, version int64, err error) (entity.Order, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Order{}, entity.ErrMissing
	}
	if err != nil {
		return entity.Order{}, err
	}
	var order entity.Order
	if err = json.Unmarshal(snapshot, &order); err != nil {
		return entity.Order{}, err
	}
	order.Version = int(version)
	return order, nil
}
