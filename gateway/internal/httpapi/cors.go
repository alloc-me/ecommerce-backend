package httpapi

import "net/http"

func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}

		w.Header().Add("Vary", "Origin")
		if origin := r.Header.Get("Origin"); origin != "" && origin != scheme+"://"+r.Host {
			w.Header().Set("Content-Type", "application/json")
			writeError(w, &Error{Code: PermissionDenied, Message: "origin forbidden"})
			return
		}

		next.ServeHTTP(w, r)
	})
}
