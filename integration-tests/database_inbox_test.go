package tests

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

type notificationEvent struct {
	Sequence int64  `json:"sequence"`
	EventID  string `json:"event_id"`
	UserID   string `json:"user_id"`
	OrderID  string `json:"order_id"`
	Status   string `json:"status"`
}

func newNotification() notificationEvent {
	return notificationEvent{
		Sequence: 1,
		EventID:  uniqueID(),
		UserID:   uniqueID(),
		OrderID:  uniqueID(),
		Status:   "paid",
	}
}

func observeInbox(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	require.NotEmpty(t, dsn, "set TEST_DATABASE_URL to observe the test inbox")
	pool, err := pgxpool.New(t.Context(), dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

type inboxEntry struct {
	notificationEvent
	Attempts int64
}

func processedEvents(t *testing.T, inbox *pgxpool.Pool, orderID string) []inboxEntry {
	t.Helper()
	rows, err := inbox.Query(t.Context(), `
		SELECT sequence, event_id::text, user_id::text, order_id::text, status, attempts
		FROM notifier.inbox WHERE order_id = $1::text::uuid AND processed_at IS NOT NULL
		ORDER BY processed_at, sequence`, orderID)
	require.NoError(t, err)
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (inboxEntry, error) {
		var e inboxEntry
		err := row.Scan(&e.Sequence, &e.EventID, &e.UserID, &e.OrderID, &e.Status, &e.Attempts)
		return e, err
	})
	require.NoError(t, err)
	return events
}

func requireProcessed(t *testing.T, inbox *pgxpool.Pool, orderID string, want ...notificationEvent) {
	t.Helper()
	require.Eventually(t, func() bool {
		return len(processedEvents(t, inbox, orderID)) >= len(want)
	}, 5*time.Second, 30*time.Millisecond)
	got := processedEvents(t, inbox, orderID)
	require.Len(t, got, len(want))
	for i, entry := range got {
		event := want[i]
		if event.EventID == "" {
			requireID(t, entry.EventID)
			event.EventID = entry.EventID
		}
		require.Equal(t, event, entry.notificationEvent)
		require.EqualValues(t, 1, entry.Attempts, "an event must be processed once")
	}
}

func requireQueued(t *testing.T, inbox *pgxpool.Pool, event notificationEvent) {
	t.Helper()
	require.Eventually(t, func() bool {
		var queued bool
		err := inbox.QueryRow(t.Context(), `
			SELECT processed_at IS NULL AND attempts = 0 FROM notifier.inbox WHERE event_id = $1::text::uuid
		`, event.EventID).Scan(&queued)
		return err == nil && queued
	}, 5*time.Second, 30*time.Millisecond)
}

func requireNotificationAccepted(t *testing.T, c *config, event notificationEvent) {
	t.Helper()
	c.request(t, http.MethodPost, "/v1/notifications", event, http.StatusNoContent)
}

func TestDatabaseInboxReplayAcrossGateways(t *testing.T) {
	d, inbox := setupDatabase(t), observeInbox(t)
	event := newNotification()
	requireNotificationAccepted(t, d.first, event)
	requireProcessed(t, inbox, event.OrderID, event)

	replay := event
	replay.EventID = strings.ToUpper(replay.EventID)
	replay.UserID = strings.ToUpper(replay.UserID)
	replay.OrderID = strings.ToUpper(replay.OrderID)
	for range 3 {
		requireNotificationAccepted(t, d.second, replay)
	}

	next := event
	next.EventID = uniqueID()
	next.Sequence++
	next.Status = "cancelled"
	requireNotificationAccepted(t, d.second, next)
	requireProcessed(t, inbox, event.OrderID, event, next)
}

func TestDatabaseInboxRejectsChangedPayload(t *testing.T) {
	d, inbox := setupDatabase(t), observeInbox(t)
	event := newNotification()
	requireNotificationAccepted(t, d.first, event)
	changed := event
	changed.OrderID = uniqueID()
	d.second.request(t, http.MethodPost, "/v1/notifications", changed, http.StatusConflict)
	requireNotificationAccepted(t, d.second, event)
	requireProcessed(t, inbox, event.OrderID, event)
}

func TestDatabaseInboxConcurrentDeliveryAcrossGateways(t *testing.T) {
	d, inbox := setupDatabase(t), observeInbox(t)
	event := newNotification()
	for _, res := range concurrent(t, 8, func(i int) (response, error) {
		c := d.first
		if i%2 != 0 {
			c = d.second
		}
		return c.send(t.Context(), http.MethodPost, "/v1/notifications", event)
	}) {
		require.Equal(t, http.StatusNoContent, res.Status)
	}
	requireProcessed(t, inbox, event.OrderID, event)
}

func TestDatabaseNotificationInputValidation(t *testing.T) {
	d, inbox := setupDatabase(t), observeInbox(t)
	event := newNotification()
	for _, field := range []string{"event_id", "user_id", "order_id", "status", "sequence"} {
		body := map[string]any{
			"sequence": event.Sequence, "event_id": event.EventID, "user_id": event.UserID,
			"order_id": event.OrderID, "status": event.Status,
		}
		delete(body, field)
		d.first.request(t, http.MethodPost, "/v1/notifications", body, http.StatusBadRequest)
		body[field] = "invalid"
		d.first.request(t, http.MethodPost, "/v1/notifications", body, http.StatusBadRequest)
	}
	d.first.request(t, http.MethodGet, "/v1/notifications", nil, http.StatusMethodNotAllowed)
	var exists bool
	require.NoError(t, inbox.QueryRow(t.Context(),
		"SELECT EXISTS (SELECT 1 FROM notifier.inbox WHERE event_id = $1::text::uuid)", event.EventID,
	).Scan(&exists))
	require.False(t, exists)
}
