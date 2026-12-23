package tests

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDatabaseCatalogStockAndCartAreShared(t *testing.T) {
	d := setupDatabase(t)
	sku := newProduct(t, d.first, 100, 50)

	p := decode[product](
		t,
		d.second.request(t, http.MethodGet, productPath(strings.ToLower(sku)), nil, http.StatusOK),
	)

	require.Equal(t, sku, p.SKU)

	d.second.request(
		t,
		http.MethodPut,
		productPath(sku),
		map[string]any{
			"name":   "Updated from replica 2",
			"price":  250,
			"active": true,
		},
		http.StatusNoContent,
	)
	p = decode[product](t, d.first.request(t, http.MethodGet, productPath(sku), nil, http.StatusOK))

	require.Equal(t, "Updated from replica 2", p.Name)

	key := uniqueID()

	for _, c := range []*config{d.first, d.second} {
		c.request(
			t,
			http.MethodPost,
			"/v1/stock-receipts",
			map[string]any{
				"sku":          sku,
				"count":        7,
				"operation_id": key,
			},
			http.StatusNoContent,
		)
	}

	require.EqualValues(t, 57, stockCount(t, d.second, sku))

	user := uniqueID()

	addItem(t, d.first, user, sku, 2)
	basket := getCart(t, d.second, user)

	require.Len(t, basket.Items, 1)
	require.Equal(t, 2, basket.Items[0].Count)
	require.EqualValues(t, 500, basket.TotalPrice)

	d.second.request(
		t,
		http.MethodPut,
		cartPath(user)+"/items/"+sku,
		map[string]int{"count": 3},
		http.StatusNoContent,
	)
	require.Equal(t, 3, getCart(t, d.first, user).Items[0].Count)

	d.first.request(t, http.MethodDelete, cartPath(user), nil, http.StatusNoContent)
	require.Empty(t, getCart(t, d.second, user).Items)
}

func TestDatabaseConcurrentCartUpdatesAcrossInstances(t *testing.T) {
	d := setupDatabase(t)
	sku := newProduct(t, d.first, 100, 100)
	user := uniqueID()

	results := concurrent(
		t,
		32,
		func(i int) (response, error) {
			c := d.first

			if i%2 == 1 {
				c = d.second
			}

			return c.send(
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

	for _, c := range []*config{d.first, d.second} {
		basket := getCart(t, c, user)

		require.Len(t, basket.Items, 1)
		require.Equal(t, 32, basket.Items[0].Count)
	}
}

func TestDatabaseConcurrentProductCreationAcrossInstances(t *testing.T) {
	d := setupDatabase(t)
	sku := uniqueSKU()

	results := concurrent(
		t,
		12,
		func(i int) (response, error) {
			c := d.first

			if i%2 == 1 {
				c = d.second
			}

			return c.send(
				t.Context(),
				http.MethodPost,
				"/v1/products",
				map[string]any{
					"sku":   strings.ToLower(sku),
					"name":  "Concurrent",
					"price": 100 + i,
				},
			)
		},
	)
	winners, price := 0, 0

	for i, res := range results {
		if res.Status == http.StatusCreated {
			winners++

			price = 100 + i
		} else {
			requireError(t, res, http.StatusConflict, 6)
		}
	}

	require.Equal(t, 1, winners)

	p := decode[product](t, d.second.request(t, http.MethodGet, productPath(sku), nil, http.StatusOK))

	require.EqualValues(t, price, p.Price)
}

func TestDatabaseCheckoutAndReplayAcrossInstances(t *testing.T) {
	d := setupDatabase(t)
	sku := newProduct(t, d.first, 250, 10)
	user, key := uniqueID(), uniqueID()

	addItem(t, d.first, user, sku, 2)

	path := "/v1/users/" + user + "/checkouts"
	body := map[string]string{"request_id": key}
	first := d.second.request(t, http.MethodPost, path, body, http.StatusCreated)
	second := d.first.request(t, http.MethodPost, path, body, http.StatusCreated)

	require.JSONEq(t, string(first.Body), string(second.Body))

	id := decode[orderCreated](t, first).OrderID
	order := getOrder(t, d.first, id)

	require.EqualValues(t, 500, order.TotalAmountMinor)
	require.Equal(t, order, getOrder(t, d.second, id))
	require.Empty(t, getCart(t, d.first, user).Items)
	require.EqualValues(t, 8, stockCount(t, d.second, sku))
}

func TestDatabaseConcurrentCheckoutUsesOneRequest(t *testing.T) {
	d := setupDatabase(t)
	sku := newProduct(t, d.first, 100, 10)
	user, key := uniqueID(), uniqueID()

	addItem(t, d.first, user, sku, 1)

	results := concurrent(
		t,
		12,
		func(i int) (response, error) {
			c := d.first

			if i%2 == 1 {
				c = d.second
			}

			return c.send(
				t.Context(),
				http.MethodPost,
				"/v1/users/"+user+"/checkouts",
				map[string]string{"request_id": key},
			)
		},
	)

	var id string

	for _, res := range results {
		require.Equal(t, http.StatusCreated, res.Status, string(res.Body))
		current := decode[orderCreated](t, res).OrderID

		if id == "" {
			id = current
		}

		require.Equal(t, id, current)
	}

	require.EqualValues(t, 9, stockCount(t, d.second, sku))
	page := decode[orderPage](
		t,
		d.first.request(t, http.MethodGet, "/v1/orders?user_id="+user, nil, http.StatusOK),
	)

	require.Len(t, page.Orders, 1)
}

func TestDatabaseLastStockHasOneWinnerAcrossInstances(t *testing.T) {
	d := setupDatabase(t)
	sku := newProduct(t, d.first, 100, 1)
	results := concurrent(
		t,
		12,
		func(i int) (response, error) {
			c := d.first

			if i%2 == 1 {
				c = d.second
			}

			return c.send(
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

			getOrder(t, d.second, decode[orderCreated](t, res).OrderID)
		} else {
			requireError(t, res, http.StatusConflict, 9)
		}
	}

	require.Equal(t, 1, winners)
	require.Zero(t, stockCount(t, d.first, sku))
	require.Zero(t, stockCount(t, d.second, sku))
}

func TestDatabaseConcurrentReceiptIsAppliedOnce(t *testing.T) {
	d := setupDatabase(t)
	sku, key := newProduct(t, d.first, 100, 0), uniqueID()

	results := concurrent(
		t,
		12,
		func(i int) (response, error) {
			c := d.first

			if i%2 == 1 {
				c = d.second
			}

			return c.send(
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

	require.EqualValues(t, 7, stockCount(t, d.second, sku))
}

func TestDatabaseConcurrentCancellationReleasesOnce(t *testing.T) {
	d := setupDatabase(t)
	sku := newProduct(t, d.first, 100, 10)
	id := newOrder(
		t,
		d.first,
		uniqueID(),
		orderItem{
			SKU:   sku,
			Count: 3,
		},
	)
	results := concurrent(
		t,
		12,
		func(i int) (response, error) {
			c := d.first

			if i%2 == 1 {
				c = d.second
			}

			return c.send(t.Context(), http.MethodPost, orderPath(id)+"/cancellations", nil)
		},
	)
	winners := 0

	for _, res := range results {
		if res.Status == http.StatusNoContent {
			winners++
		} else {
			requireError(t, res, http.StatusConflict, 9)
		}
	}

	require.Equal(t, 1, winners)
	require.Equal(t, cancelled, getOrder(t, d.second, id).Status)
	require.EqualValues(t, 10, stockCount(t, d.first, sku))
}

func TestDatabaseConcurrentPaymentAndCancellation(t *testing.T) {
	d := setupDatabase(t)

	for range 5 {
		sku := newProduct(t, d.first, 100, 10)
		id := newOrder(
			t,
			d.first,
			approvedUser,
			orderItem{
				SKU:   sku,
				Count: 2,
			},
		)
		results := concurrent(
			t,
			2,
			func(i int) (response, error) {
				if i == 0 {
					return d.first.send(t.Context(), http.MethodPost, orderPath(id)+"/payments", nil)
				}

				return d.second.send(t.Context(), http.MethodPost, orderPath(id)+"/cancellations", nil)
			},
		)
		winners := 0

		for _, res := range results {
			if res.Status == http.StatusNoContent {
				winners++
			} else {
				requireError(t, res, http.StatusConflict, 9)
			}
		}

		require.Equal(t, 1, winners)
		order := getOrder(t, d.second, id)

		if order.Status == paid {
			require.EqualValues(t, 8, stockCount(t, d.first, sku))
		} else {
			require.Equal(t, cancelled, order.Status)
			require.EqualValues(t, 10, stockCount(t, d.first, sku))
		}
	}
}

func TestDatabaseOrderReplayAcrossInstances(t *testing.T) {
	d := setupDatabase(t)
	sku := newProduct(t, d.first, 100, 10)
	user, key := uniqueID(), uniqueID()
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
	first := decode[orderCreated](
		t,
		d.first.request(t, http.MethodPost, "/v1/orders", body, http.StatusCreated),
	)
	body.UserID = strings.ToUpper(user)
	body.RequestID = strings.ToUpper(key)
	body.Items[0].SKU = strings.ToLower(sku)
	second := decode[orderCreated](
		t,
		d.second.request(t, http.MethodPost, "/v1/orders", body, http.StatusCreated),
	)

	require.Equal(t, first, second)
	require.EqualValues(t, 8, stockCount(t, d.second, sku))

	body.Items[0].Count = 3

	requireError(
		t,
		d.second.request(t, http.MethodPost, "/v1/orders", body, http.StatusConflict),
		http.StatusConflict,
		6,
	)
}

func TestDatabaseConcurrentPaymentsAcrossInstances(t *testing.T) {
	d := setupDatabase(t)
	sku := newProduct(t, d.first, 100, 10)
	id := newOrder(
		t,
		d.first,
		approvedUser,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)
	results := concurrent(
		t,
		24,
		func(i int) (response, error) {
			c := d.first

			if i%2 == 1 {
				c = d.second
			}

			return c.send(t.Context(), http.MethodPost, orderPath(id)+"/payments", nil)
		},
	)
	successes := 0

	for _, res := range results {
		if res.Status == http.StatusNoContent {
			successes++
		} else {
			requireError(t, res, http.StatusConflict, 9)
		}
	}

	require.Positive(t, successes)
	current := getOrder(t, d.second, id)

	require.Equal(t, paid, current.Status)
	require.Len(t, current.Payments, 1)
	require.Len(t, current.History, 3)
	require.EqualValues(t, 9, stockCount(t, d.first, sku))
}
