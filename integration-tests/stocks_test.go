package tests

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStockReplacementAndReceiptIdempotency(t *testing.T) {
	cfg := setup(t)
	sku := newProduct(t, cfg, 100, 10)

	for range 2 {
		cfg.request(
			t,
			http.MethodPut,
			productPath(sku)+"/stock",
			map[string]any{"count": "5"},
			http.StatusNoContent,
		)
	}

	require.EqualValues(t, 5, stockCount(t, cfg, sku))
	key := uniqueID()

	for _, article := range []string{sku, strings.ToLower(sku)} {
		cfg.request(
			t,
			http.MethodPost,
			"/v1/stock-receipts",
			map[string]any{
				"sku":          article,
				"count":        7,
				"operation_id": key,
			},
			http.StatusNoContent,
		)
	}

	require.EqualValues(t, 12, stockCount(t, cfg, sku))
	res := cfg.request(
		t,
		http.MethodPost,
		"/v1/stock-receipts",
		map[string]any{
			"sku":          sku,
			"count":        8,
			"operation_id": key,
		},
		http.StatusConflict,
	)

	requireError(t, res, http.StatusConflict, 6)
	require.EqualValues(t, 12, stockCount(t, cfg, sku))
	cfg.request(t, http.MethodPut, productPath(sku)+"/stock", map[string]int{"count": 0}, http.StatusNoContent)
	require.Zero(t, stockCount(t, cfg, sku))
}

func TestConcurrentReceiptIsAppliedOnce(t *testing.T) {
	cfg := setup(t)
	sku, key := newProduct(t, cfg, 100, 0), uniqueID()
	results := concurrent(
		t,
		12,
		func(int) (response, error) {
			return cfg.send(
				t.Context(),
				http.MethodPost,
				"/v1/stock-receipts",
				map[string]any{
					"sku":          sku,
					"count":        7,
					"operation_id": key,
				},
			)
		},
	)

	for _, res := range results {
		require.Equal(t, http.StatusNoContent, res.Status, string(res.Body))
	}

	require.EqualValues(t, 7, stockCount(t, cfg, sku))
}

func TestStockOverflowDoesNotChangeBalance(t *testing.T) {
	cfg := setup(t)
	sku := newProduct(t, cfg, 100, 1000000000)

	cfg.request(
		t,
		http.MethodPost,
		"/v1/stock-receipts",
		map[string]any{
			"sku":          sku,
			"count":        1,
			"operation_id": uniqueID(),
		},
		http.StatusConflict,
	)
	require.EqualValues(t, 1000000000, stockCount(t, cfg, sku))
}
