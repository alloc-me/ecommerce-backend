package config

import (
	"github.com/caarlos0/env/v10"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/delivery"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/orderevent"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/postgres"
)

type (
	Config struct {
		Clients struct {
			BillingGRPCAddr string `env:"BILLING_GRPC_ADDR" envDefault:"localhost:50054"`
		}

		PG     postgres.Config
		Kafka  orderevent.Config `envPrefix:"KAFKA_"`
		Outbox delivery.Config   `envPrefix:"OUTBOX_"`

		GRPC struct {
			Port string `env:"GRPC_PORT" envDefault:"50052"`
		}
	}
)

func New() (*Config, error) {
	var cfg Config
	err := env.Parse(&cfg)
	return &cfg, err
}
