package tests

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCreateAndUpdateProduct(t *testing.T) {
	cfg := setup(t)
	sku := strings.ToLower(uniqueSKU())
	body := map[string]any{
		"sku":   sku,
		"name":  "Coffee mug",
		"price": 15000,
	}
	created := cfg.request(t, http.MethodPost, "/v1/products", body, http.StatusCreated)
	canonical := strings.ToUpper(sku)

	require.Equal(t, canonical, decode[product](t, created).SKU)
	require.Equal(t, productPath(canonical), created.Header.Get("Location"))
	p := decode[product](t, cfg.request(t, http.MethodGet, productPath(sku), nil, http.StatusOK))

	require.Equal(
		t,
		product{
			SKU:    canonical,
			Name:   "Coffee mug",
			Price:  15000,
			Active: true,
		},
		p,
	)
	require.Zero(t, stockCount(t, cfg, sku))

	cfg.request(
		t,
		http.MethodPut,
		productPath(sku),
		map[string]any{
			"name":   "New mug",
			"price":  17000,
			"active": false,
		},
		http.StatusNoContent,
	)
	p = decode[product](t, cfg.request(t, http.MethodGet, productPath(canonical), nil, http.StatusOK))

	require.Equal(
		t,
		product{
			SKU:    canonical,
			Name:   "New mug",
			Price:  17000,
			Active: false,
		},
		p,
	)
	duplicate := cfg.request(t, http.MethodPost, "/v1/products", body, http.StatusConflict)

	requireError(t, duplicate, http.StatusConflict, 6)
	require.Equal(t, p, decode[product](t, cfg.request(t, http.MethodGet, productPath(sku), nil, http.StatusOK)))
}

func TestCatalogPagination(t *testing.T) {
	cfg := setup(t)
	prefix := "Z-" + strings.ToUpper(uniqueID()) + "-"

	for _, suffix := range []string{"C", "A", "B"} {
		cfg.request(
			t,
			http.MethodPost,
			"/v1/products",
			map[string]any{
				"sku":   prefix + suffix,
				"name":  suffix,
				"price": 100,
			},
			http.StatusCreated,
		)
	}

	cursor := strings.ToLower(prefix)

	for _, suffix := range []string{"A", "B", "C"} {
		page := decode[productPage](
			t,
			cfg.request(
				t,
				http.MethodGet,
				"/v1/products?after_sku="+url.QueryEscape(cursor)+"&limit=1",
				nil,
				http.StatusOK,
			),
		)

		require.Len(t, page.Products, 1)
		require.Equal(t, prefix+suffix, page.Products[0].SKU)

		if suffix != "C" {
			require.Equal(t, prefix+suffix, page.NextAfterSKU)
		}

		cursor = strings.ToLower(prefix + suffix)
	}
}

func TestInactiveProductCannotBePurchased(t *testing.T) {
	cfg := setup(t)
	sku := newProduct(t, cfg, 100, 10)

	cfg.request(
		t,
		http.MethodPut,
		productPath(sku),
		map[string]any{
			"name":   "Retired",
			"price":  100,
			"active": false,
		},
		http.StatusNoContent,
	)
	user := uniqueID()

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
		http.StatusConflict,
	)
	require.EqualValues(t, 10, stockCount(t, cfg, sku))
}

func TestConcurrentProductCreation(t *testing.T) {
	cfg := setup(t)
	sku := uniqueSKU()
	responses := concurrent(
		t,
		12,
		func(i int) (response, error) {
			value := sku

			if i%2 == 0 {
				value = strings.ToLower(value)
			}

			return cfg.send(
				t.Context(),
				http.MethodPost,
				"/v1/products",
				map[string]any{
					"sku":   value,
					"name":  "Concurrent",
					"price": 100 + i,
				},
			)
		},
	)
	winners, price := 0, 0

	for i, res := range responses {
		if res.Status == http.StatusCreated {
			winners++

			price = 100 + i
		} else {
			requireError(t, res, http.StatusConflict, 6)
		}
	}

	require.Equal(t, 1, winners)
	p := decode[product](t, cfg.request(t, http.MethodGet, productPath(sku), nil, http.StatusOK))

	require.EqualValues(t, price, p.Price)
}

func TestProductNotFound(t *testing.T) {
	cfg := setup(t)
	sku := uniqueSKU()

	requireError(
		t,
		cfg.request(t, http.MethodGet, productPath(sku), nil, http.StatusNotFound),
		http.StatusNotFound,
		5,
	)
	cfg.request(
		t,
		http.MethodPut,
		productPath(sku),
		map[string]any{
			"name":   "Unknown",
			"price":  100,
			"active": true,
		},
		http.StatusNotFound,
	)
	require.Zero(t, stockCount(t, cfg, sku))
}
