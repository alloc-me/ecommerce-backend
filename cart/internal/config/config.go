package config

import (
	"github.com/caarlos0/env/v10"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/postgres"
)

type (
	Config struct {
		Clients struct {
			LOMSGrpcAddr string `env:"LOMS_GRPC_ADDR" envDefault:"localhost:50052"`
		}

		GRPC struct {
			Port string `env:"GRPC_PORT" envDefault:"50051"`
		}

		PG postgres.Config
	}
)

func New() (*Config, error) {
	var cfg Config
	err := env.Parse(&cfg)
	return &cfg, err
}
