package tests

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type requestCase struct {
	method string
	path   string
	body   any
}

func TestUUIDVersionAndVariant(t *testing.T) {
	cfg := setup(t)

	for _, version := range "0123456789abcdef" {
		for _, variant := range "0123456789abcdef" {
			id := fmt.Sprintf("01900000-0000-%c000-%c000-000000000001", version, variant)
			want := http.StatusBadRequest

			if version == '7' && strings.ContainsRune("89ab", variant) {
				want = http.StatusNoContent
			}

			for _, value := range []string{id, strings.ToUpper(id)} {
				cfg.request(t, http.MethodDelete, cartPath(value), nil, want)
			}
		}
	}
}

func TestUUIDValidationAcrossFields(t *testing.T) {
	cfg := setup(t)
	sku, user := newProduct(t, cfg, 100, 1000), uniqueID()
	fields := []struct {
		name     string
		pathID   bool
		optional bool
		build    func(string) requestCase
	}{
		{
			"cart.add.user",
			true,
			false,
			func(id string) requestCase {
				return requestCase{
					http.MethodPost,
					cartPath(id) + "/items",
					orderItem{
						SKU:   sku,
						Count: 1,
					},
				}
			},
		},
		{
			"cart.set.user",
			true,
			false,
			func(id string) requestCase {
				return requestCase{
					http.MethodPut,
					cartPath(id) + "/items/" + sku,
					map[string]int{"count": 1},
				}
			},
		},
		{
			"cart.delete.user",
			true,
			false,
			func(id string) requestCase {
				return requestCase{
					http.MethodDelete,
					cartPath(id) + "/items/" + sku,
					nil,
				}
			},
		},
		{
			"cart.get.user",
			true,
			false,
			func(id string) requestCase {
				return requestCase{
					http.MethodGet,
					cartPath(id),
					nil,
				}
			},
		},
		{
			"cart.clear.user",
			true,
			false,
			func(id string) requestCase {
				return requestCase{
					http.MethodDelete,
					cartPath(id),
					nil,
				}
			},
		},
		{
			"checkout.user",
			true,
			false,
			func(id string) requestCase {
				return requestCase{
					http.MethodPost,
					"/v1/users/" + url.PathEscape(id) + "/checkouts",
					map[string]string{"request_id": uniqueID()},
				}
			},
		},
		{
			"checkout.request",
			false,
			false,
			func(id string) requestCase {
				return requestCase{
					http.MethodPost,
					"/v1/users/" + user + "/checkouts",
					map[string]string{"request_id": id},
				}
			},
		},
		{
			"order.user",
			false,
			false,
			func(id string) requestCase {
				return requestCase{
					http.MethodPost,
					"/v1/orders",
					createOrder{
						UserID:    id,
						RequestID: uniqueID(),
						Items: []orderItem{
							{
								SKU:   sku,
								Count: 1,
							},
						},
					},
				}
			},
		},
		{
			"order.request",
			false,
			false,
			func(id string) requestCase {
				return requestCase{
					http.MethodPost,
					"/v1/orders",
					createOrder{
						UserID:    user,
						RequestID: id,
						Items: []orderItem{
							{
								SKU:   sku,
								Count: 1,
							},
						},
					},
				}
			},
		},
		{
			"order.get",
			true,
			false,
			func(id string) requestCase {
				return requestCase{
					http.MethodGet,
					orderPath(id),
					nil,
				}
			},
		},
		{
			"order.pay",
			true,
			false,
			func(id string) requestCase {
				return requestCase{
					http.MethodPost,
					orderPath(id) + "/payments",
					nil,
				}
			},
		},
		{
			"order.cancel",
			true,
			false,
			func(id string) requestCase {
				return requestCase{
					http.MethodPost,
					orderPath(id) + "/cancellations",
					nil,
				}
			},
		},
		{
			"orders.user",
			false,
			false,
			func(id string) requestCase {
				return requestCase{
					http.MethodGet,
					"/v1/orders?user_id=" + url.QueryEscape(id),
					nil,
				}
			},
		},
		{
			"orders.cursor",
			false,
			true,
			func(id string) requestCase {
				return requestCase{
					http.MethodGet,
					"/v1/orders?user_id=" + user + "&after_order_id=" + url.QueryEscape(id),
					nil,
				}
			},
		},
		{
			"receipt.operation",
			false,
			false,
			func(id string) requestCase {
				return requestCase{
					http.MethodPost,
					"/v1/stock-receipts",
					map[string]any{
						"sku":          sku,
						"count":        1,
						"operation_id": id,
					},
				}
			},
		},
	}
	invalid := []string{
		"not-a-uuid",
		"00000000-0000-0000-0000-000000000000",
		"01900000-0000-7000-8000-00000000000g",
		"01900000_0000_7000_8000_000000000001",
		"01900000-0000-7000-8000-000000000001trailing",
		"prefix01900000-0000-7000-8000-000000000001",
	}

	for _, v := range "012345689abcdef" {
		invalid = append(invalid, fmt.Sprintf("01900000-0000-%c000-8000-000000000001", v))
	}

	for _, v := range "01234567cdef" {
		invalid = append(invalid, fmt.Sprintf("01900000-0000-7000-%c000-000000000001", v))
	}

	for _, field := range fields {
		t.Run(field.name, func(t *testing.T) {
			for _, id := range invalid {
				for _, value := range []string{id, strings.ToUpper(id)} {
					r := field.build(value)

					cfg.request(t, r.method, r.path, r.body, http.StatusBadRequest)
				}
			}

			r := field.build("")
			want := http.StatusBadRequest

			if field.pathID {
				want = http.StatusNotFound
			}

			if field.optional {
				want = http.StatusOK

				cfg.request(t, r.method, r.path, r.body, want)

				return
			}

			cfg.request(t, r.method, r.path, r.body, want)
		})
	}
}

func TestUUIDNormalizationAndValidVariants(t *testing.T) {
	cfg := setup(t)
	sku := newProduct(t, cfg, 100, 100)

	for _, variant := range "89ab" {
		id := []byte(uniqueID())
		id[19] = byte(variant)
		user := string(id)

		addItem(t, cfg, strings.ToUpper(user), sku, 1)
		require.Len(t, getCart(t, cfg, user).Items, 1)
		key := uniqueID()
		first := cfg.request(
			t,
			http.MethodPost,
			"/v1/users/"+user+"/checkouts",
			map[string]string{"request_id": strings.ToUpper(key)},
			http.StatusCreated,
		)
		repeated := cfg.request(
			t,
			http.MethodPost,
			"/v1/users/"+strings.ToUpper(user)+"/checkouts",
			map[string]string{"request_id": key},
			http.StatusCreated,
		)

		require.JSONEq(t, string(first.Body), string(repeated.Body))
		order := getOrder(t, cfg, decode[orderCreated](t, first).OrderID)

		require.Equal(t, user, order.UserID)
		requireID(t, order.OrderID)

		for _, value := range []string{user, strings.ToUpper(user)} {
			cfg.request(t, http.MethodGet, orderPath(value), nil, http.StatusNotFound)
			cfg.request(
				t,
				http.MethodGet,
				"/v1/orders?user_id="+user+"&after_order_id="+value,
				nil,
				http.StatusOK,
			)
			cfg.request(
				t,
				http.MethodPost,
				"/v1/stock-receipts",
				map[string]any{
					"sku":          sku,
					"count":        1,
					"operation_id": value,
				},
				http.StatusNoContent,
			)
		}
	}
}

func TestSKUValidationAcrossFields(t *testing.T) {
	cfg := setup(t)
	user, valid := uniqueID(), newProduct(t, cfg, 100, 10)
	fields := []struct {
		name     string
		pathID   bool
		optional bool
		build    func(string) requestCase
	}{
		{
			"product.create",
			false,
			false,
			func(v string) requestCase {
				return requestCase{
					http.MethodPost,
					"/v1/products",
					map[string]any{
						"sku":   v,
						"name":  "Valid",
						"price": 100,
					},
				}
			},
		},
		{
			"product.get",
			true,
			false,
			func(v string) requestCase {
				return requestCase{
					http.MethodGet,
					productPath(v),
					nil,
				}
			},
		},
		{
			"product.update",
			true,
			false,
			func(v string) requestCase {
				return requestCase{
					http.MethodPut,
					productPath(v),
					map[string]any{
						"name":   "Valid",
						"price":  100,
						"active": true,
					},
				}
			},
		},
		{
			"product.cursor",
			false,
			true,
			func(v string) requestCase {
				return requestCase{
					http.MethodGet,
					"/v1/products?after_sku=" + url.QueryEscape(v),
					nil,
				}
			},
		},
		{
			"stock.get",
			true,
			false,
			func(v string) requestCase {
				return requestCase{
					http.MethodGet,
					productPath(v) + "/stock",
					nil,
				}
			},
		},
		{
			"stock.set",
			true,
			false,
			func(v string) requestCase {
				return requestCase{
					http.MethodPut,
					productPath(v) + "/stock",
					map[string]int{"count": 1},
				}
			},
		},
		{
			"stock.receipt",
			false,
			false,
			func(v string) requestCase {
				return requestCase{
					http.MethodPost,
					"/v1/stock-receipts",
					map[string]any{
						"sku":          v,
						"count":        1,
						"operation_id": uniqueID(),
					},
				}
			},
		},
		{
			"cart.add",
			false,
			false,
			func(v string) requestCase {
				return requestCase{
					http.MethodPost,
					cartPath(user) + "/items",
					orderItem{
						SKU:   v,
						Count: 1,
					},
				}
			},
		},
		{
			"cart.set",
			true,
			false,
			func(v string) requestCase {
				return requestCase{
					http.MethodPut,
					cartPath(user) + "/items/" + url.PathEscape(v),
					map[string]int{"count": 1},
				}
			},
		},
		{
			"cart.delete",
			true,
			false,
			func(v string) requestCase {
				return requestCase{
					http.MethodDelete,
					cartPath(user) + "/items/" + url.PathEscape(v),
					nil,
				}
			},
		},
		{
			"order.items",
			false,
			false,
			func(v string) requestCase {
				return requestCase{
					http.MethodPost,
					"/v1/orders",
					createOrder{
						UserID:    user,
						RequestID: uniqueID(),
						Items: []orderItem{
							{
								SKU:   valid,
								Count: 1,
							},
							{
								SKU:   v,
								Count: 1,
							},
						},
					},
				}
			},
		},
	}

	for _, field := range fields {
		t.Run(field.name, func(t *testing.T) {
			for _, value := range []string{
				"",
				" ",
				" A",
				"A ",
				"A B",
				"-FIRST",
				"_FIRST",
				"A/B",
				"A.B",
				"ТОВАР",
				"A\n",
				strings.Repeat(
					"A",
					65,
				),
			} {
				want := http.StatusBadRequest

				if value == "" && field.pathID {
					want = http.StatusNotFound
				}

				if value == "" && field.optional {
					want = http.StatusOK
				}

				r := field.build(value)

				cfg.request(t, r.method, r.path, r.body, want)
			}
		})
	}
}

func TestValidSKUFormats(t *testing.T) {
	cfg := setup(t)
	long := uniqueSKU()
	long += strings.Repeat("X", 64-len(long))

	for _, value := range []string{"7", long, "book-go-" + uniqueID(), "550e8400-e29b-41d4-a716-446655440000"} {
		res, err := cfg.send(
			t.Context(),
			http.MethodPost,
			"/v1/products",
			map[string]any{
				"sku":   value,
				"name":  "Valid",
				"price": 100,
			},
		)

		require.NoError(t, err)

		require.Contains(t, []int{http.StatusCreated, http.StatusConflict}, res.Status, string(res.Body))
		p := decode[product](t, cfg.request(t, http.MethodGet, productPath(value), nil, http.StatusOK))

		require.Equal(t, strings.ToUpper(value), p.SKU)
	}
}

func TestInvalidBusinessValues(t *testing.T) {
	cfg := setup(t)
	sku, user := newProduct(t, cfg, 100, 10), uniqueID()
	cases := []requestCase{
		{
			http.MethodPost,
			"/v1/products",
			map[string]any{
				"sku":   uniqueSKU(),
				"name":  "",
				"price": 100,
			},
		},
		{
			http.MethodPost,
			"/v1/products",
			map[string]any{
				"sku":   uniqueSKU(),
				"name":  "Valid",
				"price": 0,
			},
		},
		{
			http.MethodPost,
			"/v1/products",
			map[string]any{
				"sku":   uniqueSKU(),
				"name":  "Valid",
				"price": 1000001,
			},
		},
		{
			http.MethodGet,
			"/v1/products?limit=101",
			nil,
		},
		{
			http.MethodPost,
			cartPath(user) + "/items",
			orderItem{
				SKU:   sku,
				Count: 0,
			},
		},
		{
			http.MethodPut,
			cartPath(user) + "/items/" + sku,
			map[string]int{"count": 0},
		},
		{
			http.MethodPost,
			"/v1/orders",
			createOrder{
				UserID:    user,
				RequestID: uniqueID(),
				Items:     []orderItem{},
			},
		},
		{
			http.MethodPost,
			"/v1/orders",
			createOrder{
				UserID:    user,
				RequestID: uniqueID(),
				Items: []orderItem{
					{
						SKU:   sku,
						Count: 0,
					},
				},
			},
		},
		{
			http.MethodPost,
			"/v1/orders",
			createOrder{
				UserID:    user,
				RequestID: uniqueID(),
				Items: []orderItem{
					{
						SKU:   sku,
						Count: 1,
					},
					{
						SKU:   strings.ToLower(sku),
						Count: 1,
					},
				},
			},
		},
		{
			http.MethodPost,
			"/v1/stock-receipts",
			map[string]any{
				"sku":   sku,
				"count": 1,
			},
		},
		{
			http.MethodPost,
			"/v1/stock-receipts",
			map[string]any{
				"sku":          sku,
				"count":        0,
				"operation_id": uniqueID(),
			},
		},
	}

	for _, r := range cases {
		cfg.request(t, r.method, r.path, r.body, http.StatusBadRequest)
	}

	require.EqualValues(t, 10, stockCount(t, cfg, sku))
}
