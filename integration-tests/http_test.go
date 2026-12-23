package tests

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHTTPMethodsAndResourcePaths(t *testing.T) {
	cfg := setup(t)
	sku := newProduct(t, cfg, 100, 10)
	res := cfg.request(t, http.MethodPost, productPath(sku), map[string]any{}, http.StatusMethodNotAllowed)

	require.Contains(t, res.Header.Get("Allow"), http.MethodGet)
	require.Contains(t, res.Header.Get("Allow"), http.MethodPut)

	for _, path := range []string{
		"/v1/product/create",
		"/v1/order/pay",
		"/v1/cart/item/add",
		"/v1/does-not-exist",
	} {
		cfg.request(t, http.MethodPost, path, map[string]any{}, http.StatusNotFound)
	}

	for _, path := range []string{"/v1//products/" + sku, "/v1/products/../products/" + sku} {
		cfg.request(
			t,
			http.MethodPut,
			path,
			map[string]any{
				"name":   "Changed",
				"price":  1,
				"active": false,
			},
			http.StatusNotFound,
		)
	}

	p := decode[product](t, cfg.request(t, http.MethodGet, productPath(sku), nil, http.StatusOK))

	require.EqualValues(t, 100, p.Price)
	require.True(t, p.Active)
}

func TestHTTPRejectsAmbiguousInputs(t *testing.T) {
	cfg := setup(t)
	sku, user := newProduct(t, cfg, 100, 10), uniqueID()
	id := newOrder(
		t,
		cfg,
		user,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)
	cases := []requestCase{
		{
			http.MethodGet,
			"/v1/products?unknown=1",
			nil,
		},
		{
			http.MethodGet,
			"/v1/products?limit=1&limit=2",
			nil,
		},
		{
			http.MethodGet,
			"/v1/products",
			map[string]int{"limit": 1},
		},
		{
			http.MethodDelete,
			cartPath(user),
			map[string]string{"user_id": user},
		},
		{
			http.MethodPut,
			productPath(sku),
			map[string]any{
				"sku":    sku,
				"name":   "X",
				"price":  1,
				"active": true,
			},
		},
		{
			http.MethodPost,
			cartPath(user) + "/items",
			map[string]any{
				"user_id": user,
				"sku":     sku,
				"count":   1,
			},
		},
		{
			http.MethodPost,
			orderPath(id) + "/payments",
			map[string]string{"external_id": uniqueID()},
		},
		{
			http.MethodPost,
			orderPath(id) + "/payments",
			map[string]string{"request_id": uniqueID()},
		},
		{
			http.MethodPost,
			orderPath(id) + "/payments",
			map[string]string{"order_id": id},
		},
	}

	for _, r := range cases {
		cfg.request(t, r.method, r.path, r.body, http.StatusBadRequest)
	}

	require.Equal(t, awaitingPayment, getOrder(t, cfg, id).Status)
}

func TestHTTPPutRequiresCompleteState(t *testing.T) {
	cfg := setup(t)
	sku, user := newProduct(t, cfg, 100, 10), uniqueID()

	for _, field := range []string{"name", "price", "active"} {
		for _, null := range []bool{false, true} {
			body := map[string]any{
				"name":   "Changed",
				"price":  200,
				"active": false,
			}

			if null {
				body[field] = nil
			} else {
				delete(body, field)
			}

			cfg.request(t, http.MethodPut, productPath(sku), body, http.StatusBadRequest)
		}
	}

	for _, r := range []requestCase{
		{
			http.MethodPut,
			productPath(sku) + "/stock",
			map[string]any{},
		},
		{
			http.MethodPut,
			productPath(sku) + "/stock",
			map[string]any{"count": nil},
		},
		{
			http.MethodPut,
			cartPath(user) + "/items/" + sku,
			map[string]any{},
		},
	} {
		cfg.request(t, r.method, r.path, r.body, http.StatusBadRequest)
	}

	p := decode[product](t, cfg.request(t, http.MethodGet, productPath(sku), nil, http.StatusOK))

	require.EqualValues(t, 100, p.Price)
	require.True(t, p.Active)
	require.EqualValues(t, 10, stockCount(t, cfg, sku))
}

func TestPublicJSONFieldNames(t *testing.T) {
	cfg := setup(t)
	sku := newProduct(t, cfg, 100, 10)
	id := newOrder(
		t,
		cfg,
		approvedUser,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)
	before := decode[map[string]any](
		t,
		cfg.request(
			t,
			http.MethodGet,
			orderPath(id),
			nil,
			http.StatusOK,
		),
	)
	resource, ok := before["order"].(map[string]any)

	require.True(t, ok)
	require.Nil(t, resource["payment"])
	require.Equal(t, []any{}, resource["payments"])
	cfg.request(t, http.MethodPost, orderPath(id)+"/payments", nil, http.StatusNoContent)
	after := decode[map[string]any](
		t,
		cfg.request(
			t,
			http.MethodGet,
			orderPath(id),
			nil,
			http.StatusOK,
		),
	)
	resource = after["order"].(map[string]any)

	for _, key := range []string{
		"order_id",
		"user_id",
		"total_amount_minor",
		"created_at",
		"updated_at",
		"history",
		"payments",
	} {
		require.Contains(t, resource, key)
	}

	require.IsType(t, "", resource["total_amount_minor"])
	p := resource["payment"].(map[string]any)

	for _, key := range []string{
		"payment_id",
		"external_id",
		"amount_minor",
		"currency",
		"status",
		"antifraud",
	} {
		require.Contains(t, p, key)
	}

	for _, key := range []string{"paymentId", "request_id", "payment_attempt_id"} {
		require.NotContains(t, p, key)
	}

	require.IsType(t, "", p["amount_minor"])
}

func TestGatewayCompletePurchase(t *testing.T) {
	cfg := setup(t)

	cfg.request(t, http.MethodDelete, cartPath(approvedUser), nil, http.StatusNoContent)
	sku := newProduct(t, cfg, 700, 10)

	addItem(t, cfg, approvedUser, sku, 2)
	created := decode[orderCreated](
		t,
		cfg.request(
			t,
			http.MethodPost,
			"/v1/users/"+approvedUser+"/checkouts",
			map[string]string{"request_id": uniqueID()},
			http.StatusCreated,
		),
	)

	cfg.request(
		t,
		http.MethodPost,
		orderPath(created.OrderID)+"/payments",
		nil,
		http.StatusNoContent,
	)
	current := getOrder(t, cfg, created.OrderID)

	require.Equal(t, paid, current.Status)
	require.EqualValues(t, 1400, current.TotalAmountMinor)
	require.Empty(t, getCart(t, cfg, approvedUser).Items)
	require.EqualValues(t, 8, stockCount(t, cfg, sku))
}
