package tests

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func orderedEvents() []notificationEvent {
	first := newNotification()
	events := make([]notificationEvent, 3)
	for i, state := range []string{"awaiting_payment", "paid", "cancelled"} {
		events[i] = first
		events[i].EventID = uniqueID()
		events[i].Sequence = int64(i + 1)
		events[i].Status = state
	}
	return events
}

func TestKafkaReordersPaidBeforeCreated(t *testing.T) {
	d, inbox := setupDatabase(t), observeInbox(t)
	events := orderedEvents()

	publishKafka(t, events[1])
	requireQueued(t, inbox, events[1])
	require.Empty(t, processedEvents(t, inbox, events[1].OrderID))

	publishKafka(t, events[0])
	requireProcessed(t, inbox, events[0].OrderID, events[:2]...)

	publishKafka(t, events[1], events[0], events[1], events[2])
	requireNotificationAccepted(t, d.second, events[0])
	requireProcessed(t, inbox, events[0].OrderID, events...)
}

func TestKafkaGapWaitsForMissingSequence(t *testing.T) {
	setupDatabase(t)
	inbox := observeInbox(t)
	events := orderedEvents()

	publishKafka(t, events[0], events[2])
	requireProcessed(t, inbox, events[0].OrderID, events[0])
	requireQueued(t, inbox, events[2])

	publishKafka(t, events[1])
	requireProcessed(t, inbox, events[0].OrderID, events...)
}

func TestKafkaGapDoesNotBlockAnotherOrderAndRejectsSlotConflict(t *testing.T) {
	d, inbox := setupDatabase(t), observeInbox(t)
	events := orderedEvents()
	other := newNotification()

	publishKafka(t, events[1], other)
	requireProcessed(t, inbox, other.OrderID, other)
	requireQueued(t, inbox, events[1])

	conflict := events[1]
	conflict.EventID = uniqueID()
	d.first.request(t, http.MethodPost, "/v1/notifications", conflict, http.StatusConflict)

	conflict = events[1]
	conflict.Sequence = 3
	d.second.request(t, http.MethodPost, "/v1/notifications", conflict, http.StatusConflict)

	publishKafka(t, events[0])
	requireProcessed(t, inbox, events[0].OrderID, events[:2]...)
}

func TestKafkaSequenceMustBePositiveInteger(t *testing.T) {
	d := setupDatabase(t)
	event := newNotification()

	for _, sequence := range []any{0, -1, 1.5, "1", nil} {
		d.first.request(t, http.MethodPost, "/v1/notifications", map[string]any{
			"event_id": event.EventID, "order_id": event.OrderID, "user_id": event.UserID,
			"status": event.Status, "sequence": sequence,
		}, http.StatusBadRequest)
	}
}
