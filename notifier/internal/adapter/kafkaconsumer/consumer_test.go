package kafkaconsumer

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/orderevent"
	"github.com/segmentio/kafka-go"
	"go.uber.org/zap"
)

type readerStub struct {
	fetch  func(context.Context) (kafka.Message, error)
	commit func(context.Context, ...kafka.Message) error
}

func (r readerStub) FetchMessage(ctx context.Context) (kafka.Message, error) {
	return r.fetch(ctx)
}

func (r readerStub) CommitMessages(ctx context.Context, messages ...kafka.Message) error {
	return r.commit(ctx, messages...)
}

func (readerStub) Close() error { return nil }

type inboxFunc func(context.Context, entity.OrderStatusChanged) error

func (f inboxFunc) SendOrderStatusChanged(ctx context.Context, event entity.OrderStatusChanged) error {
	return f(ctx, event)
}

func TestConsumerCommitsAfterAdmissionAndSkipsInvalidRecords(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		event := orderevent.Event{
			EventID: "01900000-0000-7000-8000-000000000001", UserID: "01900000-0000-7000-8000-000000000002",
			OrderID: "01900000-0000-7000-8000-000000000003", Sequence: 2, Status: "paid",
		}
		payload, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		messages := []kafka.Message{{Offset: 10, Value: payload}, {Offset: 11, Value: []byte(`{}`)}}
		var calls []string
		var admitted, committed int
		consumer := Consumer{
			logger: zap.NewNop(),
			inbox: inboxFunc(func(_ context.Context, got entity.OrderStatusChanged) error {
				calls = append(calls, "inbox")
				if got.OperationID != event.EventID || got.Sequence != event.Sequence || got.Status != event.Status {
					t.Fatalf("inbox event = %+v", got)
				}
				admitted++
				if admitted == 1 {
					return errors.New("temporary database failure")
				}
				return nil
			}),
			reader: readerStub{
				fetch: func(context.Context) (kafka.Message, error) {
					calls = append(calls, "fetch")
					message := messages[0]
					messages = messages[1:]
					return message, nil
				},
				commit: func(_ context.Context, messages ...kafka.Message) error {
					calls = append(calls, "commit")
					committed++
					switch committed {
					case 1:
						return errors.New("temporary Kafka failure")
					case 2:
						if messages[0].Offset != 10 {
							t.Fatalf("retried offset %d, want 10", messages[0].Offset)
						}
					case 3:
						if messages[0].Offset != 11 {
							t.Fatalf("invalid event offset = %d, want 11", messages[0].Offset)
						}
						cancel()
					}
					return nil
				},
			},
		}
		consumer.Run(ctx)

		want := []string{"fetch", "inbox", "inbox", "commit", "commit", "fetch", "commit"}
		if !slices.Equal(calls, want) {
			t.Fatalf("calls = %v, want %v", calls, want)
		}
	})
}

func TestConsumerRequiresAGroupAndAValidReaderConfig(t *testing.T) {
	cfg := orderevent.Config{Brokers: []string{"localhost:9092"}, Topic: "order_status_notifications"}
	logger := zap.NewNop()
	if _, err := New(cfg, "", nil, logger); err == nil {
		t.Fatal("accepted an empty consumer group")
	}
	invalid := cfg
	invalid.Brokers = nil
	if _, err := New(invalid, "notifications", nil, logger); err == nil {
		t.Fatal("accepted an empty broker list")
	}

	consumer, err := New(cfg, "notifications", nil, logger)
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeEventRejectsInvalidKafkaPayloads(t *testing.T) {
	valid := orderevent.Event{
		EventID: "01900000-0000-7000-8000-000000000001", UserID: "01900000-0000-7000-8000-000000000002",
		OrderID: "01900000-0000-7000-8000-000000000003", Sequence: 1, Status: "awaiting_payment",
	}
	for _, tc := range []struct {
		name   string
		change func(*orderevent.Event)
	}{
		{"zero sequence", func(event *orderevent.Event) { event.Sequence = 0 }},
		{"wrong UUID version", func(event *orderevent.Event) { event.EventID = "01900000-0000-4000-8000-000000000001" }},
		{"non-notifiable status", func(event *orderevent.Event) { event.Status = "payment_pending" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			event := valid
			tc.change(&event)
			data, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := decodeEvent(data); !errors.Is(err, entity.ErrInvalid) {
				t.Fatalf("decode invalid Kafka event = %v", err)
			}
		})
	}
}
