package tests

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOrderResourceAndPagination(t *testing.T) {
	cfg := setup(t)
	user, sku := uniqueID(), newProduct(t, cfg, 100, 10)
	first := newOrder(
		t,
		cfg,
		user,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)
	second := newOrder(
		t,
		cfg,
		user,
		orderItem{
			SKU:   sku,
			Count: 2,
		},
	)
	order := getOrder(t, cfg, first)

	require.Equal(t, user, order.UserID)
	require.Equal(t, awaitingPayment, order.Status)
	require.Nil(t, order.Payment)
	require.NotNil(t, order.Payments)
	require.Empty(t, order.Payments)
	require.Len(t, order.History, 1)
	require.Equal(t, awaitingPayment, order.History[0].Status)
	require.False(t, order.CreatedAt.IsZero())
	require.False(t, order.UpdatedAt.Before(order.CreatedAt))

	for _, suffix := range []string{"", "&after_order_id="} {
		page := decode[orderPage](
			t,
			cfg.request(
				t,
				http.MethodGet,
				"/v1/orders?user_id="+user+"&limit=1"+suffix,
				nil,
				http.StatusOK,
			),
		)

		require.Len(t, page.Orders, 1)
		require.Equal(t, order, page.Orders[0])
		require.Equal(t, first, page.NextAfterOrderID)
	}

	page := decode[orderPage](
		t,
		cfg.request(
			t,
			http.MethodGet,
			"/v1/orders?user_id="+user+"&limit=1&after_order_id="+strings.ToUpper(first),
			nil,
			http.StatusOK,
		),
	)

	require.Len(t, page.Orders, 1)
	require.Equal(t, second, page.Orders[0].OrderID)
	require.Empty(t, page.NextAfterOrderID)
	otherUser := uniqueID()
	other := decode[orderPage](
		t,
		cfg.request(
			t,
			http.MethodGet,
			"/v1/orders?user_id="+otherUser,
			nil,
			http.StatusOK,
		),
	)

	require.NotNil(t, other.Orders)
	require.Empty(t, other.Orders)
}

func TestOrderCreationIsIdempotent(t *testing.T) {
	cfg := setup(t)
	user, key, sku := uniqueID(), uniqueID(), newProduct(t, cfg, 100, 10)
	body := createOrder{
		UserID:    user,
		RequestID: key,
		Items: []orderItem{
			{
				SKU:   sku,
				Count: 2,
			},
		},
	}
	first := cfg.request(t, http.MethodPost, "/v1/orders", body, http.StatusCreated)
	body.UserID = strings.ToUpper(user)
	body.RequestID = strings.ToUpper(key)
	body.Items[0].SKU = strings.ToLower(sku)
	second := cfg.request(t, http.MethodPost, "/v1/orders", body, http.StatusCreated)

	require.JSONEq(t, string(first.Body), string(second.Body))
	require.Equal(t, first.Header.Get("Location"), second.Header.Get("Location"))
	body.Items[0].Count = 3

	requireError(
		t,
		cfg.request(t, http.MethodPost, "/v1/orders", body, http.StatusConflict),
		http.StatusConflict,
		6,
	)
	require.EqualValues(t, 8, stockCount(t, cfg, sku))
}

func TestOrderReservationIsAtomic(t *testing.T) {
	cfg := setup(t)
	a, b := newProduct(t, cfg, 100, 5), newProduct(t, cfg, 100, 0)
	user := uniqueID()

	cfg.request(
		t,
		http.MethodPost,
		"/v1/orders",
		createOrder{
			UserID:    user,
			RequestID: uniqueID(),
			Items: []orderItem{
				{
					SKU:   a,
					Count: 2,
				},
				{
					SKU:   b,
					Count: 1,
				},
			},
		},
		http.StatusConflict,
	)
	require.EqualValues(t, 5, stockCount(t, cfg, a))
	page := decode[orderPage](
		t,
		cfg.request(
			t,
			http.MethodGet,
			"/v1/orders?user_id="+user,
			nil,
			http.StatusOK,
		),
	)

	require.Empty(t, page.Orders)
}

func TestOrderOverflowPreservesStock(t *testing.T) {
	cfg := setup(t)
	items := make([]orderItem, 5)

	for i := range items {
		items[i] = orderItem{
			SKU:   newProduct(t, cfg, 1000000, 1000),
			Count: 1000,
		}
	}

	cfg.request(
		t,
		http.MethodPost,
		"/v1/orders",
		createOrder{
			UserID:    uniqueID(),
			RequestID: uniqueID(),
			Items:     items,
		},
		http.StatusConflict,
	)

	for _, item := range items {
		require.EqualValues(t, 1000, stockCount(t, cfg, item.SKU))
	}
}

func TestCancelOrderReleasesStockOnce(t *testing.T) {
	cfg := setup(t)
	sku := newProduct(t, cfg, 100, 10)
	id := newOrder(
		t,
		cfg,
		uniqueID(),
		orderItem{
			SKU:   sku,
			Count: 3,
		},
	)

	require.EqualValues(t, 7, stockCount(t, cfg, sku))
	cfg.request(t, http.MethodPost, orderPath(id)+"/cancellations", nil, http.StatusNoContent)
	require.Equal(t, cancelled, getOrder(t, cfg, id).Status)
	cfg.request(t, http.MethodPost, orderPath(id)+"/cancellations", nil, http.StatusConflict)
	cfg.request(t, http.MethodPost, orderPath(id)+"/payments", nil, http.StatusConflict)
	require.EqualValues(t, 10, stockCount(t, cfg, sku))
}

func TestConcurrentLastStockHasOneBuyer(t *testing.T) {
	cfg := setup(t)
	sku := newProduct(t, cfg, 100, 1)
	results := concurrent(
		t,
		12,
		func(int) (response, error) {
			return cfg.send(
				t.Context(),
				http.MethodPost,
				"/v1/orders",
				createOrder{
					UserID:    uniqueID(),
					RequestID: uniqueID(),
					Items: []orderItem{
						{
							SKU:   sku,
							Count: 1,
						},
					},
				},
			)
		},
	)
	winners := 0

	for _, res := range results {
		if res.Status == http.StatusCreated {
			winners++
		} else {
			requireError(t, res, http.StatusConflict, 9)
		}
	}

	require.Equal(t, 1, winners)
	require.Zero(t, stockCount(t, cfg, sku))
}

func TestUnknownOrder(t *testing.T) {
	cfg := setup(t)
	id := uniqueID()

	cfg.request(t, http.MethodGet, orderPath(id), nil, http.StatusNotFound)
	cfg.request(t, http.MethodPost, orderPath(id)+"/payments", nil, http.StatusNotFound)
	cfg.request(t, http.MethodPost, orderPath(id)+"/cancellations", nil, http.StatusNotFound)
}
