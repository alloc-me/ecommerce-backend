package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

const databaseAPIWait = 1500 * time.Millisecond

type databaseFixture struct {
	first, second *config
}

func setupDatabase(t *testing.T) *databaseFixture {
	t.Helper()
	first := setup(t)
	second := *first
	address := os.Getenv("GATEWAY2_URL")

	if address == "" {
		address = "http://localhost:8081"
	}

	parsed, err := url.Parse(address)

	require.NoError(t, err)
	require.Contains(t, []string{"http", "https"}, parsed.Scheme)
	require.NotEmpty(t, parsed.Host)
	second.GatewayURL = strings.TrimRight(address, "/")

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)

	defer cancel()

	require.NoError(t, waitForServices(ctx, &second), "second service chain is not ready")

	return &databaseFixture{
		first:  first,
		second: &second,
	}
}

func databaseReadOrder(ctx context.Context, c *config, id string) (*order, error) {
	ctx, cancel := context.WithTimeout(ctx, databaseAPIWait)

	defer cancel()

	res, err := c.send(ctx, http.MethodGet, orderPath(id), nil)

	if err != nil {
		return nil, err
	}

	if res.Status != http.StatusOK {
		return nil, fmt.Errorf("order: HTTP %d", res.Status)
	}

	var body orderResponse

	if err := json.Unmarshal(res.Body, &body); err != nil {
		return nil, err
	}

	if body.Order == nil {
		return nil, fmt.Errorf("order response has no order")
	}

	return body.Order, nil
}

func databaseFastRequest(t *testing.T, c *config, method, path string, body any, want int) response {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), databaseAPIWait)

	defer cancel()

	res, err := c.send(ctx, method, path, body)

	require.NoError(t, err, "business request exceeded deadline: %s %s", method, path)
	require.Equal(t, want, res.Status, "%s", res.Body)

	return res
}

func requireNever(t *testing.T, condition func() bool, waitFor, tick time.Duration) {
	t.Helper()
	timer := time.NewTimer(waitFor)

	defer timer.Stop()

	ticker := time.NewTicker(tick)

	defer ticker.Stop()

	for {
		select {
		case <-timer.C:
			return

		default:
		}

		require.False(t, condition(), "condition became true during the observation period")

		select {
		case <-timer.C:
			return

		case <-ticker.C:
		}
	}
}

func TestNeverWaitsForInFlightObservation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		completed := make(chan struct{})

		defer func() {
			<-completed
		}()

		requireNever(
			t,
			func() bool {
				time.Sleep(2 * time.Second)
				close(completed)

				return false
			},
			time.Second,
			100*time.Millisecond,
		)

		select {
		case <-completed:

		default:
			t.Fatal("observation must finish before the test continues")
		}
	})
}
