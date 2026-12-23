package main

import (
	"log"

	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/app"
	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/config"
	"go.uber.org/zap"
)

func main() {
	logger, err := zap.NewProduction()

	if err != nil {
		log.Fatalf("can not initialize logger: %s", err)
	}

	cfg, err := config.New()

	if err != nil {
		log.Fatalf("can not initialize config: %s", err)
	}

	if err := app.Run(logger, cfg); err != nil {
		log.Fatalf("app stopped with error: %s", err)
	}
}
