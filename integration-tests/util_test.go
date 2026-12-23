package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const (
	approvedUser     = "01900000-0000-7000-8000-000000000001"
	declinedUser     = "01900000-0000-7000-8000-000000000002"
	lostResponseUser = "01900000-0000-7000-8000-000000000003"
	delayedUser      = "01900000-0000-7000-8000-000000000004"
	unavailableUser  = "01900000-0000-7000-8000-000000000005"
)

type config struct {
	GatewayURL string
	HTTP       *http.Client
}

func loadConfig() (*config, error) {
	readURL := func(key, fallback string) (string, error) {
		value := os.Getenv(key)

		if value == "" {
			value = fallback
		}

		parsed, err := url.Parse(value)

		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return "", fmt.Errorf("%s must be an HTTP URL", key)
		}

		return strings.TrimRight(value, "/"), nil
	}
	gateway, err := readURL("GATEWAY_URL", "http://localhost:8080")

	if err != nil {
		return nil, err
	}

	return &config{

		GatewayURL: gateway,
		HTTP: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func setup(t *testing.T) *config {
	t.Helper()

	cfg, err := loadConfig()

	require.NoError(t, err)
	t.Cleanup(cfg.HTTP.CloseIdleConnections)

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)

	defer cancel()

	require.NoError(t, waitForServices(ctx, cfg), "services are not ready")

	return cfg
}

type response struct {
	Status int
	Header http.Header
	Body   []byte
}

func (c *config) send(ctx context.Context, method, path string, body any) (response, error) {
	return c.sendTo(ctx, method, c.GatewayURL+path, body)
}

func (c *config) sendTo(ctx context.Context, method, address string, body any) (response, error) {
	var raw []byte

	var err error

	if body != nil {
		raw, err = json.Marshal(body)

		if err != nil {
			return response{}, err
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(raw))

	if err != nil {
		return response{}, err
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	res, err := c.HTTP.Do(req)

	if err != nil {
		return response{}, err
	}

	defer res.Body.Close()

	raw, err = io.ReadAll(res.Body)

	return response{
		Status: res.StatusCode,
		Header: res.Header.Clone(),
		Body:   raw,
	}, err
}

func (c *config) request(t *testing.T, method, path string, body any, want int) response {
	t.Helper()
	res, err := c.send(t.Context(), method, path, body)

	require.NoError(t, err, "%s %s", method, path)
	require.Equal(t, want, res.Status, "%s %s: %s", method, path, res.Body)

	if want == http.StatusNoContent {
		require.Empty(t, res.Body)
	}

	return res
}

func decode[T any](t *testing.T, res response) T {
	t.Helper()

	var value T

	require.NoError(t, json.Unmarshal(res.Body, &value), "%s", res.Body)

	return value
}

func requireError(t *testing.T, res response, status, code int) {
	t.Helper()
	require.Equal(t, status, res.Status, "%s", res.Body)
	err := decode[apiError](t, res)

	require.Equal(t, code, err.Code)
	require.NotEmpty(t, err.Message)
}

func uniqueID() string {
	return uuid.Must(uuid.NewV7()).String()
}

func uniqueSKU() string {
	return "TEST-" + strings.ToUpper(uniqueID())
}

func productPath(sku string) string {
	return "/v1/products/" + url.PathEscape(sku)
}

func cartPath(user string) string {
	return "/v1/users/" + url.PathEscape(user) + "/cart"
}

func orderPath(id string) string {
	return "/v1/orders/" + url.PathEscape(id)
}

func requireID(t *testing.T, value string) {
	t.Helper()
	id, err := uuid.Parse(value)

	require.NoError(t, err)
	require.Equal(t, uuid.Version(7), id.Version())
	require.Equal(t, uuid.RFC4122, id.Variant())
	require.Equal(t, id.String(), value)
}

func newProduct(t *testing.T, c *config, price, count uint64) string {
	t.Helper()
	sku := uniqueSKU()

	c.request(
		t,
		http.MethodPost,
		"/v1/products",
		map[string]any{
			"sku":   sku,
			"name":  "Test product",
			"price": price,
		},
		http.StatusCreated,
	)
	c.request(t, http.MethodPut, productPath(sku)+"/stock", map[string]any{"count": count}, http.StatusNoContent)

	return sku
}

func stockCount(t *testing.T, c *config, sku string) uint64 {
	t.Helper()

	return decode[stock](t, c.request(t, http.MethodGet, productPath(sku)+"/stock", nil, http.StatusOK)).Count
}

func newOrder(t *testing.T, c *config, user string, items ...orderItem) string {
	t.Helper()
	res := c.request(
		t,
		http.MethodPost,
		"/v1/orders",
		createOrder{
			UserID:    user,
			RequestID: uniqueID(),
			Items:     items,
		},
		http.StatusCreated,
	)
	id := decode[orderCreated](t, res).OrderID

	requireID(t, id)
	require.Equal(t, orderPath(id), res.Header.Get("Location"))

	return id
}

func getOrder(t *testing.T, c *config, id string) order {
	t.Helper()
	value := decode[orderResponse](
		t,
		c.request(
			t,
			http.MethodGet,
			orderPath(id),
			nil,
			http.StatusOK,
		),
	)

	require.NotNil(t, value.Order)

	return *value.Order
}

func getCart(t *testing.T, c *config, user string) basket {
	t.Helper()
	res := c.request(t, http.MethodGet, cartPath(user), nil, http.StatusOK)

	require.Contains(t, res.Header.Get("Content-Type"), "application/x-ndjson")
	decoder := json.NewDecoder(bytes.NewReader(res.Body))
	result := basket{Items: []item{}}
	frames := 0

	for {
		var frame struct {
			Result *basket `json:"result"`
		}

		err := decoder.Decode(&frame)

		if err == io.EOF {
			break
		}

		require.NoError(t, err)
		require.NotNil(t, frame.Result)
		require.NotNil(t, frame.Result.Items)

		if frames > 0 {
			require.Equal(t, result.TotalPrice, frame.Result.TotalPrice)
		}

		result.Items = append(result.Items, frame.Result.Items...)
		result.TotalPrice = frame.Result.TotalPrice

		frames++
	}

	require.Positive(t, frames, "empty cart must still return an envelope")

	return result
}

func addItem(t *testing.T, c *config, user, sku string, count int) {
	t.Helper()
	c.request(
		t,
		http.MethodPost,
		cartPath(user)+"/items",
		orderItem{
			SKU:   sku,
			Count: count,
		},
		http.StatusNoContent,
	)
}

func concurrent(t *testing.T, n int, call func(int) (response, error)) []response {
	t.Helper()
	responses, errors := make([]response, n), make([]error, n)

	var wg sync.WaitGroup

	start := make(chan struct{})

	for i := range n {
		wg.Go(func() {
			<-start
			responses[i], errors[i] = call(i)
		})
	}

	close(start)
	wg.Wait()

	for _, err := range errors {
		require.NoError(t, err)
	}

	return responses
}
