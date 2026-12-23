package config

import (
	"github.com/caarlos0/env/v10"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/delivery"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/orderevent"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/postgres"
)

type Config struct {
	PG         postgres.Config
	Inbox      delivery.Config   `envPrefix:"INBOX_"`
	Kafka      orderevent.Config `envPrefix:"KAFKA_"`
	KafkaGroup string            `env:"KAFKA_CONSUMER_GROUP" envDefault:"notifications"`

	GRPC struct {
		Port string `env:"GRPC_PORT" envDefault:"50053"`
	}
}

func New() (*Config, error) {
	var cfg Config
	err := env.Parse(&cfg)
	return &cfg, err
}
