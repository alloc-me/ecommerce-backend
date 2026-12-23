package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	queries "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/repository/postgres/sqlc"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/orderevent"
	"github.com/jackc/pgx/v5"
)

type OutboxEvent struct {
	Event   orderevent.Event
	Attempt int64
}

func (r *Repository) EnqueueNotification(ctx context.Context, order entity.Order, transition entity.Transition) error {
	return queries.New(r.Queries(ctx)).Enqueue(ctx, queries.EnqueueParams{
		EventID: transition.OperationID, OrderID: order.ID, UserID: order.UserID, Status: string(transition.Status),
	})
}

func (r *Repository) Claim(ctx context.Context, ttl time.Duration) (OutboxEvent, bool, error) {
	row, err := queries.New(r.Queries(ctx)).Claim(ctx, ttl.Seconds())
	if errors.Is(err, pgx.ErrNoRows) {
		return OutboxEvent{}, false, nil
	}
	if err != nil {
		return OutboxEvent{}, false, err
	}
	return OutboxEvent{
		Event: orderevent.Event{
			EventID: row.EventID, UserID: row.UserID, OrderID: row.OrderID,
			Sequence: row.Sequence, Status: row.Status,
		},
		Attempt: row.Attempts,
	}, true, nil
}

func (r *Repository) Complete(ctx context.Context, event OutboxEvent, retryAfter time.Duration, sendErr error) error {
	q := queries.New(r.Queries(ctx))
	if sendErr != nil {
		return q.Retry(ctx, queries.RetryParams{
			EventID: event.Event.EventID, Attempts: event.Attempt, RetrySeconds: retryAfter.Seconds(),
		})
	}
	return q.MarkSent(ctx, queries.MarkSentParams{EventID: event.Event.EventID, Attempts: event.Attempt})
}
