package tests

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCartAddSetAndDelete(t *testing.T) {
	cfg := setup(t)
	user, sku := uniqueID(), newProduct(t, cfg, 100, 20)

	require.Empty(t, getCart(t, cfg, user).Items)
	addItem(t, cfg, user, strings.ToLower(sku), 1)
	addItem(t, cfg, user, sku, 2)

	for range 2 {
		cfg.request(
			t,
			http.MethodPut,
			cartPath(user)+"/items/"+sku,
			map[string]int{"count": 4},
			http.StatusNoContent,
		)
	}

	basket := getCart(t, cfg, user)

	require.Len(t, basket.Items, 1)
	require.Equal(t, sku, basket.Items[0].SKU)
	require.Equal(t, 4, basket.Items[0].Count)
	require.EqualValues(t, 400, basket.TotalPrice)
	require.EqualValues(t, 20, stockCount(t, cfg, sku))

	for range 2 {
		cfg.request(t, http.MethodDelete, cartPath(user)+"/items/"+sku, nil, http.StatusNoContent)
	}

	require.Empty(t, getCart(t, cfg, user).Items)
	addItem(t, cfg, user, sku, 1)

	for range 2 {
		cfg.request(t, http.MethodDelete, cartPath(user), nil, http.StatusNoContent)
	}

	require.Empty(t, getCart(t, cfg, user).Items)
	require.Zero(t, getCart(t, cfg, user).TotalPrice)
}

func TestCartIsolationAndCurrentPrices(t *testing.T) {
	cfg := setup(t)
	user, other, sku := uniqueID(), uniqueID(), newProduct(t, cfg, 100, 10)

	addItem(t, cfg, user, sku, 2)
	require.Empty(t, getCart(t, cfg, other).Items)
	cfg.request(
		t,
		http.MethodPut,
		productPath(sku),
		map[string]any{
			"name":   "Updated",
			"price":  250,
			"active": true,
		},
		http.StatusNoContent,
	)
	basket := getCart(t, cfg, user)

	require.Equal(t, "Updated", basket.Items[0].Name)
	require.EqualValues(t, 250, basket.Items[0].Price)
	require.EqualValues(t, 500, basket.TotalPrice)
	cfg.request(
		t,
		http.MethodDelete,
		cartPath(user)+"/items/"+uniqueSKU(),
		nil,
		http.StatusNoContent,
	)
	require.Equal(t, basket, getCart(t, cfg, user))
}

func TestCartRejectsUnknownAndInsufficientStock(t *testing.T) {
	cfg := setup(t)
	user, sku := uniqueID(), newProduct(t, cfg, 100, 2)

	cfg.request(
		t,
		http.MethodPost,
		cartPath(user)+"/items",
		orderItem{
			SKU:   uniqueSKU(),
			Count: 1,
		},
		http.StatusNotFound,
	)
	addItem(t, cfg, user, sku, 2)
	before := getCart(t, cfg, user)

	cfg.request(
		t,
		http.MethodPost,
		cartPath(user)+"/items",
		orderItem{
			SKU:   sku,
			Count: 1,
		},
		http.StatusConflict,
	)
	cfg.request(
		t,
		http.MethodPut,
		cartPath(user)+"/items/"+sku,
		map[string]int{"count": 3},
		http.StatusConflict,
	)
	require.Equal(t, before, getCart(t, cfg, user))
}

func TestConcurrentCartAdds(t *testing.T) {
	cfg := setup(t)
	user, sku := uniqueID(), newProduct(t, cfg, 100, 1000)
	results := concurrent(
		t,
		40,
		func(int) (response, error) {
			return cfg.send(
				t.Context(),
				http.MethodPost,
				cartPath(user)+"/items",
				orderItem{
					SKU:   sku,
					Count: 1,
				},
			)
		},
	)

	for _, res := range results {
		require.Equal(t, http.StatusNoContent, res.Status, string(res.Body))
	}

	basket := getCart(t, cfg, user)

	require.Len(t, basket.Items, 1)
	require.Equal(t, 40, basket.Items[0].Count)
	require.EqualValues(t, 4000, basket.TotalPrice)
	require.EqualValues(t, 1000, stockCount(t, cfg, sku))
}
