package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSameOrigin(t *testing.T) {
	handler := sameOrigin(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	for _, tc := range []struct {
		origin string
		want   int
	}{
		{"", http.StatusNoContent},
		{"http://127.0.0.1:8080", http.StatusNoContent},
		{"http://127.0.0.1:5173", http.StatusForbidden},
		{"https://example.test", http.StatusForbidden},
		{"null", http.StatusForbidden},
	} {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/v1/products", nil)
		req.Header.Set("Origin", tc.origin)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != tc.want {
			t.Errorf("origin %q: status %d, want %d", tc.origin, res.Code, tc.want)
		}
	}
}
