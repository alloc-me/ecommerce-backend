package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestReadinessChecksEveryService(t *testing.T) {
	cases := []struct {
		name            string
		unavailable     string
		loseAddResponse bool
	}{
		{
			name: "ready_without_cart_upsert",
		},
		{
			name:            "retry_after_committed_cart_add",
			loseAddResponse: true,
		},
		{
			name:        "unavailable_LOMS",
			unavailable: "LOMS",
		},
		{
			name:        "unavailable_Cart",
			unavailable: "Cart",
		},
		{
			name:        "unavailable_Cart_LOMS",
			unavailable: "Cart/LOMS",
		},
		{
			name:        "unavailable_Notifier",
			unavailable: "Notifier",
		},
		{
			name:        "unavailable_Billing",
			unavailable: "Billing",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var cartAdds []string

			carts := make(map[string]int)

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				path := r.URL.Path
				cartAdd := strings.HasSuffix(path, "/cart/items")
				cartSet := strings.Contains(path, "/cart/items/")
				blocked := tc.unavailable == "LOMS" && path == "/v1/products" ||
					tc.unavailable == "Cart" && strings.HasSuffix(path, "/cart") ||
					tc.unavailable == "Cart/LOMS" && (cartAdd || cartSet) ||
					tc.unavailable == "Notifier" && path == "/v1/notifications" ||
					tc.unavailable == "Billing" && strings.HasSuffix(path, "/payments")

				if blocked {
					http.Error(w, "dependency unavailable", http.StatusServiceUnavailable)

					return
				}

				var body any

				switch {
				case path == "/v1/products" && r.Method == http.MethodGet:
					body = productPage{Products: []product{}}

				case path == "/v1/products":
					w.WriteHeader(http.StatusCreated)
					return

				case strings.HasSuffix(path, "/cart"):
					body = map[string]any{"result": basket{Items: []item{}}}

				case cartAdd && r.Method == http.MethodPost:
					var item orderItem

					if err := json.NewDecoder(r.Body).Decode(&item); err != nil || item.SKU == "" || item.Count != 1 {
						http.Error(w, "invalid probe item", http.StatusBadRequest)

						return
					}

					cartURL := strings.TrimSuffix(path, "/items")

					mu.Lock()
					cartAdds = append(cartAdds, cartURL)
					count := carts[cartURL] + item.Count

					if count <= 1 {
						carts[cartURL] = count
					}

					loseResponse := tc.loseAddResponse && len(cartAdds) == 1

					mu.Unlock()

					if count > 1 {
						http.Error(w, "insufficient stock after repeated add", http.StatusConflict)

						return
					}

					if loseResponse {
						http.Error(w, "response lost after cart update", http.StatusServiceUnavailable)

						return
					}

					w.WriteHeader(http.StatusNoContent)

					return

				case cartSet && r.Method == http.MethodPut:
					cartURL, _, _ := strings.Cut(path, "/items/")

					mu.Lock()
					_, exists := carts[cartURL]
					mu.Unlock()

					if !exists {
						http.Error(w, "cart not found", http.StatusNotFound)

						return
					}

					w.WriteHeader(http.StatusNoContent)

					return

				case path == "/v1/notifications",
					strings.HasSuffix(path, "/stock"),
					strings.HasSuffix(path, "/payments"):
					w.WriteHeader(http.StatusNoContent)
					return

				case strings.HasPrefix(path, "/v1/products/"):
					body = product{
						SKU:   strings.TrimPrefix(path, "/v1/products/"),
						Price: 1,
					}

				case path == "/v1/orders":
					w.WriteHeader(http.StatusCreated)
					body = orderCreated{OrderID: approvedUser}

				default:
					body = orderResponse{Order: &order{
						Status:  paid,
						Payment: &payment{PaymentID: approvedUser},
					}}
				}

				_ = json.NewEncoder(w).Encode(body)
			}))

			defer server.Close()

			waitFor := 500 * time.Millisecond

			if tc.unavailable == "" {
				waitFor = 5 * time.Second
			}

			ctx, cancel := context.WithTimeout(t.Context(), waitFor)

			defer cancel()

			err := waitForServices(
				ctx,
				&config{
					GatewayURL: server.URL,
					HTTP:       server.Client(),
				},
			)

			if tc.unavailable == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.unavailable)
			}

			if tc.loseAddResponse {
				mu.Lock()
				observed := append([]string(nil), cartAdds...)
				mu.Unlock()

				require.Len(t, observed, 2)
				require.NotEqual(t, observed[0], observed[1], "retry must not add twice to the same cart")
			}
		})
	}
}

func TestReadinessDoesNotAcceptValidationOrRoutingErrors(t *testing.T) {
	for _, code := range []int{http.StatusBadRequest, http.StatusNotFound} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
		}))
		ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
		err := waitForServices(
			ctx,
			&config{
				GatewayURL: server.URL,
				HTTP:       server.Client(),
			},
		)

		cancel()
		server.Close()
		require.ErrorContains(t, err, "LOMS/catalog")
	}
}
