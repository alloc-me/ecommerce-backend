package main

import (
	"log"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/app"
	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/config"
	"go.uber.org/zap"
)

func main() {
	logConfig := zap.NewProductionConfig()
	logConfig.Sampling = nil
	logger, err := logConfig.Build()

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
