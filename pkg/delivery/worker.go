package delivery

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type Config struct {
	Workers     int           `env:"WORKERS" envDefault:"2"`
	BatchSize   int           `env:"BATCH_SIZE" envDefault:"5"`
	FetchPeriod time.Duration `env:"FETCH_PERIOD" envDefault:"200ms"`
	RetryPeriod time.Duration `env:"RETRY_PERIOD" envDefault:"500ms"`
	SendTimeout time.Duration `env:"SEND_TIMEOUT" envDefault:"5s"`
	LeaseTTL    time.Duration `env:"IN_PROGRESS_TTL" envDefault:"15s"`
}

type Queue[Event any] interface {
	Claim(ctx context.Context, ttl time.Duration) (Event, bool, error)
	Complete(ctx context.Context, event Event, retryAfter time.Duration, sendErr error) error
}

func Start[Event any](
	ctx context.Context,
	cfg Config,
	queue Queue[Event],
	send func(context.Context, Event) error,
	logError func(error),
) (stop func(), err error) {
	if cfg.Workers < 1 || cfg.BatchSize < 1 || cfg.FetchPeriod <= 0 || cfg.RetryPeriod <= 0 ||
		cfg.SendTimeout <= 0 || cfg.LeaseTTL <= cfg.SendTimeout {
		return nil, errors.New("delivery worker settings require positive values and a lease longer than the send timeout")
	}

	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	for range cfg.Workers {
		workers.Go(func() {
			run(ctx, cfg, queue, send, logError)
		})
	}

	return func() {
		cancel()
		workers.Wait()
	}, nil
}

func run[Event any](
	ctx context.Context,
	cfg Config,
	queue Queue[Event],
	send func(context.Context, Event) error,
	logError func(error),
) {
	ticker := time.NewTicker(cfg.FetchPeriod)
	defer ticker.Stop()
	for {
		for range cfg.BatchSize {
			if ctx.Err() != nil {
				return
			}
			event, found, err := queue.Claim(ctx, cfg.LeaseTTL)
			if err != nil {
				if ctx.Err() == nil {
					logError(fmt.Errorf("claim delivery: %w", err))
				}
				break
			}
			if !found {
				break
			}

			sendCtx, cancelSend := context.WithTimeout(ctx, cfg.SendTimeout)
			sendErr := send(sendCtx, event)
			cancelSend()

			completeCtx, cancelComplete := context.WithTimeout(context.WithoutCancel(ctx), cfg.SendTimeout)
			err = queue.Complete(completeCtx, event, cfg.RetryPeriod, sendErr)
			cancelComplete()
			if err != nil {
				logError(fmt.Errorf("record delivery result: %w", err))
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
