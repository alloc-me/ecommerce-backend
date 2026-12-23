package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/require"
)

func kafkaAddress(t *testing.T) ([]string, string) {
	t.Helper()

	brokers, topic := os.Getenv("KAFKA_BROKERS"), os.Getenv("KAFKA_NOTIFICATIONS_TOPIC")

	require.NotEmpty(t, brokers, "Kafka acceptance requires KAFKA_BROKERS")
	require.NotEmpty(t, topic, "Kafka acceptance requires KAFKA_NOTIFICATIONS_TOPIC")

	return strings.Split(brokers, ","), topic
}

func publishKafka(t *testing.T, events ...notificationEvent) {
	t.Helper()

	brokers, topic := kafkaAddress(t)
	w := &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Topic:        topic,
		Balancer:     &kafka.Hash{},
		RequiredAcks: kafka.RequireAll,
		BatchTimeout: 10 * time.Millisecond,
	}

	defer func() {
		require.NoError(t, w.Close())
	}()

	messages := make([]kafka.Message, 0, len(events))

	for _, event := range events {
		data, err := json.Marshal(event)

		require.NoError(t, err)

		messages = append(
			messages,
			kafka.Message{
				Key:   []byte(event.OrderID),
				Value: data,
			},
		)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)

	defer cancel()

	require.NoError(t, w.WriteMessages(ctx, messages...))
}

func observeKafka(t *testing.T, wanted map[string]string) map[string]notificationEvent {
	t.Helper()

	brokers, topic := kafkaAddress(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	conn, err := kafka.DialContext(ctx, "tcp", brokers[0])

	require.NoError(t, err)
	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

	partitions, err := conn.ReadPartitions(topic)

	require.NoError(t, conn.Close())
	require.NoError(t, err)

	type observation struct {
		message kafka.Message
		err     error
	}

	results := make(chan observation, 32)

	var wg sync.WaitGroup

	defer func() {
		cancel()
		wg.Wait()
	}()

	for _, partition := range partitions {
		wg.Go(func() {
			reader := kafka.NewReader(kafka.ReaderConfig{
				Brokers:   brokers,
				Topic:     topic,
				Partition: partition.ID,
				MinBytes:  1,
				MaxBytes:  1 << 20,
				MaxWait:   100 * time.Millisecond,
			})

			defer reader.Close()

			for ctx.Err() == nil {
				message, err := reader.ReadMessage(ctx)

				select {
				case results <- observation{
					message,
					err,
				}:

				case <-ctx.Done():
					return
				}

				if err != nil {
					return
				}
			}
		})
	}

	seen := make(map[string]notificationEvent)

	for len(seen) < len(wanted) {
		select {
		case result := <-results:
			require.NoError(t, result.err)

			var event notificationEvent
			require.NoError(t, json.Unmarshal(result.message.Value, &event))

			key := event.OrderID + "/" + event.Status
			user, exists := wanted[key]
			if !exists {
				continue
			}

			require.Equal(t, event.OrderID, string(result.message.Key))
			require.Equal(t, user, event.UserID)
			requireID(t, event.EventID)
			requireID(t, event.OrderID)
			requireID(t, event.UserID)

			if event.Status == "awaiting_payment" {
				require.EqualValues(t, 1, event.Sequence)
			} else {
				require.EqualValues(
					t,
					2,
					event.Sequence,
					"pending and declined attempts must not leave notification gaps",
				)
			}

			if previous, exists := seen[key]; exists {
				require.Equal(t, previous.EventID, event.EventID, "retry must preserve event identity")
			}

			seen[key] = event

		case <-ctx.Done():
			t.Fatalf("Kafka events missing: wanted=%v observed=%v", wanted, seen)
		}
	}

	return seen
}

func TestKafkaPublishesAllOrderTransitions(t *testing.T) {
	c := setup(t)
	sku := newProduct(t, c, 100, 10)

	paidID := newOrder(
		t,
		c,
		approvedUser,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)

	c.request(t, http.MethodPost, orderPath(paidID)+"/payments", nil, http.StatusNoContent)

	cancelledID := newOrder(
		t,
		c,
		uniqueID(),
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)
	cancelledOrder := getOrder(t, c, cancelledID)

	c.request(
		t,
		http.MethodPost,
		orderPath(cancelledID)+"/cancellations",
		nil,
		http.StatusNoContent,
	)

	failedID := newOrder(
		t,
		c,
		declinedUser,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)

	for range 3 {
		c.request(t, http.MethodPost, orderPath(failedID)+"/payments", nil, http.StatusConflict)
	}

	seen := observeKafka(
		t,
		map[string]string{
			paidID + "/awaiting_payment":      approvedUser,
			paidID + "/paid":                  approvedUser,
			cancelledID + "/awaiting_payment": cancelledOrder.UserID,
			cancelledID + "/cancelled":        cancelledOrder.UserID,
			failedID + "/awaiting_payment":    declinedUser,
			failedID + "/failed":              declinedUser,
		},
	)

	inbox := observeInbox(t)
	ids := make(map[string]bool)

	for _, event := range seen {
		require.False(t, ids[event.EventID], "distinct transitions require distinct event IDs")
		ids[event.EventID] = true
	}

	for _, orderID := range []string{paidID, cancelledID, failedID} {
		first := seen[orderID+"/awaiting_payment"]
		for _, terminal := range []string{"paid", "cancelled", "failed"} {
			if last, ok := seen[orderID+"/"+terminal]; ok {
				requireProcessed(t, inbox, orderID, first, last)
			}
		}
	}

	t.Logf("kafka_log_order_id=%s", paidID)
}

func TestKafkaDuplicatesShareInboxWithHTTP(t *testing.T) {
	d := setupDatabase(t)
	inbox := observeInbox(t)
	event := newNotification()

	events := make([]notificationEvent, 12)

	for i := range events {
		events[i] = event
	}

	publishKafka(t, events...)
	requireProcessed(t, inbox, event.OrderID, event)

	for range 5 {
		requireNotificationAccepted(t, d.second, event)
	}

	publishKafka(t, event)
	requireProcessed(t, inbox, event.OrderID, event)
}
