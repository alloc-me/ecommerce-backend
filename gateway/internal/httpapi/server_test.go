package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

type backendFunc func(context.Context, string, json.RawMessage) (json.RawMessage, error)

func (f backendFunc) Call(ctx context.Context, path string, raw json.RawMessage) (json.RawMessage, error) {
	return f(ctx, path, raw)
}

func TestForwardsOriginalRequestAndContext(t *testing.T) {
	body := `{"request_id":"keep-this-key"}`
	called := false
	h := routingHandler(backendFunc(func(ctx context.Context, path string, raw json.RawMessage) (json.RawMessage, error) {
		called = true

		var dto map[string]string

		if json.Unmarshal(raw, &dto) != nil || dto["user_id"] != "user" || dto["request_id"] != "keep-this-key" || path != "/v1/cart/checkout" {
			t.Fatalf("altered request: %s %s", path, raw)
		}

		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("missing downstream deadline")
		}

		return json.RawMessage(`{"order_id":"result"}`), nil
	}))
	w := httptest.NewRecorder()

	h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/users/user/checkouts", strings.NewReader(body)))

	if !called || w.Code != 201 || w.Header().Get("Location") != "/v1/orders/result" || w.Body.String() != `{"order_id":"result"}` {
		t.Fatalf("unexpected response: %d %s", w.Code, w.Body)
	}
}

func TestPublicAndPrivateErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
		text string
	}{
		{
			&Error{
				Code:    9,
				Message: "declined",
			},
			409,
			"declined",
		},
		{
			context.DeadlineExceeded,
			504,
			"deadline exceeded",
		},
	} {
		h := routingHandler(backendFunc(func(context.Context, string, json.RawMessage) (json.RawMessage, error) {
			return nil, tc.err
		}))
		w := httptest.NewRecorder()

		h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/orders/order/payments", strings.NewReader(`{}`)))

		if w.Code != tc.code || !strings.Contains(w.Body.String(), tc.text) {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
}

func TestRESTBoundaryRejectsAmbiguousInputWithoutCallingBackend(t *testing.T) {
	for _, tc := range []struct {
		method, path, body string
		code               int
	}{
		{
			"GET",
			"/v1/orders/order",
			"{}",
			400,
		},
		{
			"GET",
			"/v1/products?limit=1&limit=2",
			"",
			400,
		},
		{
			"GET",
			"/v1/products?limit=-1",
			"",
			400,
		},
		{
			"GET",
			"/v1/products?unknown=x",
			"",
			400,
		},
		{
			"POST",
			"/v1/users/user/checkouts",
			`{"user_id":"other","request_id":"key"}`,
			400,
		},
		{
			"DELETE",
			"/v1/users/user/cart",
			"{}",
			400,
		},
		{
			"POST",
			"/v1/orders",
			`null`,
			400,
		},
		{
			"POST",
			"/v1/orders",
			`[]`,
			400,
		},
		{
			"PATCH",
			"/v1/products/sku",
			`{}`,
			405,
		},
		{
			"POST",
			"/v1/order/info",
			`{}`,
			404,
		},
		{
			"PUT",
			"/v1/products//stock",
			`{"count":1}`,
			404,
		},
		{
			"PUT",
			"/v1/products/../stock",
			`{"count":1}`,
			404,
		},
		{
			"PUT",
			"/v1/products/sku",
			`{"name":"Name","price":100}`,
			400,
		},
		{
			"PUT",
			"/v1/products/sku/stock",
			`{}`,
			400,
		},
		{
			"PUT",
			"/v1/products/sku/stock",
			`{"count":null}`,
			400,
		},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			h := routingHandler(backendFunc(func(context.Context, string, json.RawMessage) (json.RawMessage, error) {
				t.Fatal("backend must not be called")

				return nil, nil
			}))
			w := httptest.NewRecorder()

			h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))

			if w.Code != tc.code {
				t.Fatalf("got %d: %s", w.Code, w.Body)
			}

			if tc.code == 405 && w.Header().Get("Allow") == "" {
				t.Fatal("missing Allow header")
			}
		})
	}
}

func TestRESTQueryPathAndNoContent(t *testing.T) {
	h := routingHandler(backendFunc(func(_ context.Context, operation string, raw json.RawMessage) (json.RawMessage, error) {
		var fields map[string]any

		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}

		if operation == "/v1/product/list" {
			if fields["after_sku"] != "SKU-A" || fields["limit"] != float64(2) {
				t.Fatal(fields)
			}

			return json.RawMessage(`{"products":[],"next_after_sku":""}`), nil
		}

		if fields["user_id"] != "USER" || operation != "/v1/cart/clear" {
			t.Fatal(operation, fields)
		}

		return json.RawMessage(`{}`), nil
	}))
	get := httptest.NewRecorder()

	h.ServeHTTP(get, httptest.NewRequest("GET", "/v1/products?after_sku=SKU-A&limit=2", nil))

	if get.Code != 200 {
		t.Fatal(get.Code)
	}

	deleted := httptest.NewRecorder()

	h.ServeHTTP(deleted, httptest.NewRequest("DELETE", "/v1/users/USER/cart", nil))

	if deleted.Code != 204 || deleted.Body.Len() != 0 {
		t.Fatal(deleted.Code, deleted.Body)
	}
}
