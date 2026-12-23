package postgres

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"time"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
	queries "github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/repository/postgres/sqlc"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/postgres"
	"github.com/jackc/pgx/v5"
)

const migrationLockID = 1_374_003

//go:embed migrations/*.sql
var migrations embed.FS

type Repository struct {
	*postgres.DB
}

type InboxEvent struct {
	Event   entity.OrderStatusChanged
	Attempt int64
}

func Open(ctx context.Context, cfg postgres.Config) (*Repository, error) {
	source, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return nil, err
	}
	db, err := postgres.Open(ctx, cfg, "notifier", migrationLockID, source)
	if err != nil {
		return nil, err
	}
	return &Repository{DB: db}, nil
}

func (r *Repository) Accept(ctx context.Context, event entity.OrderStatusChanged) error {
	q := queries.New(r.Queries(ctx))
	inserted, err := q.Accept(ctx, queries.AcceptParams{
		EventID: event.OperationID, OrderID: event.OrderID, UserID: event.UserID,
		Status: event.Status, Sequence: event.Sequence,
	})
	if err != nil || inserted != 0 {
		return err
	}

	previous, err := q.GetEvent(ctx, event.OperationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.ErrConflict
	}
	if err != nil {
		return err
	}
	if previous.OrderID != event.OrderID || previous.UserID != event.UserID || previous.Status != event.Status {
		return entity.ErrConflict
	}
	if previous.Sequence.Valid {
		if previous.Sequence.Int64 != event.Sequence {
			return entity.ErrConflict
		}
		return nil
	}

	updated, err := q.SetLegacySequence(ctx, queries.SetLegacySequenceParams{
		EventID: event.OperationID, Sequence: event.Sequence,
	})
	if postgres.IsUniqueViolation(err) || (err == nil && updated == 0) {
		return entity.ErrConflict
	}
	return err
}

func (r *Repository) Claim(ctx context.Context, ttl time.Duration) (InboxEvent, bool, error) {
	row, err := queries.New(r.Queries(ctx)).Claim(ctx, ttl.Seconds())
	if errors.Is(err, pgx.ErrNoRows) {
		return InboxEvent{}, false, nil
	}
	if err != nil {
		return InboxEvent{}, false, err
	}
	return InboxEvent{
		Event: entity.OrderStatusChanged{
			OperationID: row.EventID,
			OrderID:     row.OrderID,
			UserID:      row.UserID,
			Status:      row.Status,
			Sequence:    row.Sequence.Int64,
		},
		Attempt: row.Attempts,
	}, true, nil
}

func (r *Repository) Complete(ctx context.Context, event InboxEvent, retryAfter time.Duration, sendErr error) error {
	q := queries.New(r.Queries(ctx))
	if sendErr != nil {
		return q.Retry(ctx, queries.RetryParams{
			EventID: event.Event.OperationID, Attempts: event.Attempt, RetrySeconds: retryAfter.Seconds(),
		})
	}
	return q.MarkProcessed(ctx, queries.MarkProcessedParams{EventID: event.Event.OperationID, Attempts: event.Attempt})
}
