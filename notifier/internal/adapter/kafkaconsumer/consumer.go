package kafkaconsumer

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/orderevent"
	"github.com/segmentio/kafka-go"
	"go.uber.org/zap"
)

const (
	fetchWait     = 200 * time.Millisecond
	maxFetchBytes = 1 << 20
	retryDelay    = 250 * time.Millisecond
	uuidLength    = 36
	uuidVersion   = 7
)

type reader interface {
	FetchMessage(context.Context) (kafka.Message, error)
	CommitMessages(context.Context, ...kafka.Message) error
	Close() error
}

type inbox interface {
	SendOrderStatusChanged(context.Context, entity.OrderStatusChanged) error
}

type Consumer struct {
	reader reader
	inbox  inbox
	logger *zap.Logger
}

func New(cfg orderevent.Config, group string, inbox inbox, logger *zap.Logger) (*Consumer, error) {
	if group == "" {
		return nil, errors.New("kafka consumer group is required")
	}
	readerConfig := kafka.ReaderConfig{
		Brokers:        cfg.Brokers,
		Topic:          cfg.Topic,
		GroupID:        group,
		CommitInterval: 0,
		StartOffset:    kafka.FirstOffset,
		MinBytes:       1,
		MaxBytes:       maxFetchBytes,
		MaxWait:        fetchWait,
	}
	if err := readerConfig.Validate(); err != nil {
		return nil, err
	}
	return &Consumer{reader: kafka.NewReader(readerConfig), inbox: inbox, logger: logger}, nil
}

func (c *Consumer) Run(ctx context.Context) {
	for ctx.Err() == nil {
		var message kafka.Message
		if !c.retry(ctx, "fetch", func() error {
			var err error
			message, err = c.reader.FetchMessage(ctx)
			return err
		}) {
			return
		}
		if !c.retry(ctx, "admit", func() error {
			return c.admit(ctx, message)
		}) {
			return
		}
		if !c.retry(ctx, "commit", func() error {
			return c.reader.CommitMessages(ctx, message)
		}) {
			return
		}
	}
}

func (c *Consumer) Close() error {
	return c.reader.Close()
}

func (c *Consumer) admit(ctx context.Context, message kafka.Message) error {
	event, err := decodeEvent(message.Value)
	if err == nil {
		err = c.inbox.SendOrderStatusChanged(ctx, event)
	}
	if errors.Is(err, entity.ErrInvalid) || errors.Is(err, entity.ErrConflict) {
		c.logger.Warn("rejected Kafka order event", zap.Int("partition", message.Partition),
			zap.Int64("offset", message.Offset), zap.Error(err))
		return nil
	}
	return err
}

func (c *Consumer) retry(ctx context.Context, operation string, fn func() error) bool {
	for ctx.Err() == nil {
		err := fn()
		if err == nil {
			return true
		}
		if ctx.Err() != nil {
			return false
		}
		c.logger.Warn("Kafka consumer retry", zap.String("operation", operation), zap.Error(err))

		select {
		case <-ctx.Done():
			return false
		case <-time.After(retryDelay):
		}
	}
	return false
}

func decodeEvent(data []byte) (entity.OrderStatusChanged, error) {
	var event orderevent.Event
	if err := json.Unmarshal(data, &event); err != nil {
		return entity.OrderStatusChanged{}, entity.ErrInvalid
	}
	if event.Sequence <= 0 || !isUUIDv7(event.EventID) || !isUUIDv7(event.UserID) || !isUUIDv7(event.OrderID) {
		return entity.OrderStatusChanged{}, entity.ErrInvalid
	}
	switch event.Status {
	case "awaiting_payment", "paid", "cancelled", "failed":
	default:
		return entity.OrderStatusChanged{}, entity.ErrInvalid
	}
	return entity.OrderStatusChanged{
		OperationID: event.EventID, UserID: event.UserID, OrderID: event.OrderID,
		Sequence: event.Sequence, Status: event.Status,
	}, nil
}

func isUUIDv7(value string) bool {
	id, err := uuid.Parse(value)
	return len(value) == uuidLength && err == nil && id.Version() == uuidVersion && id.Variant() == uuid.RFC4122
}
