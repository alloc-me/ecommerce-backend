package order

import (
	"context"
	"sync"
)

type orderRequestKey struct {
	userID    string
	requestID string
}

type creations struct {
	mu      sync.Mutex
	running map[orderRequestKey]chan struct{}
}

func (c *creations) acquire(ctx context.Context, userID, requestID string) (func(), error) {
	key := orderRequestKey{userID: userID, requestID: requestID}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		c.mu.Lock()
		done, running := c.running[key]
		if !running {
			if c.running == nil {
				c.running = make(map[orderRequestKey]chan struct{})
			}
			done = make(chan struct{})
			c.running[key] = done
			c.mu.Unlock()
			return func() {
				c.mu.Lock()
				delete(c.running, key)
				close(done)
				c.mu.Unlock()
			}, nil
		}
		c.mu.Unlock()

		select {
		case <-done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
