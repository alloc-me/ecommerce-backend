package kafkapublisher

import (
	"context"
	"encoding/json"
	"time"

	"github.com/igoroutine-courses/microservices.ecommerce.pkg/orderevent"
	"github.com/segmentio/kafka-go"
)

const batchTimeout = 10 * time.Millisecond

type Publisher struct {
	writer *kafka.Writer
}

func New(cfg orderevent.Config, timeout time.Duration) *Publisher {
	return &Publisher{writer: &kafka.Writer{
		Addr:         kafka.TCP(cfg.Brokers...),
		Topic:        cfg.Topic,
		Balancer:     &kafka.Hash{},
		RequiredAcks: kafka.RequireAll,
		BatchTimeout: batchTimeout,
		WriteTimeout: timeout,
		MaxAttempts:  1,
	}}
}

func (p *Publisher) Close() error {
	return p.writer.Close()
}

func (p *Publisher) Publish(ctx context.Context, event orderevent.Event) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return p.writer.WriteMessages(ctx, kafka.Message{
		Key:   []byte(event.OrderID),
		Value: payload,
	})
}
