package httpapi

import (
	"net/http"
	"strings"
)

func cors(appOrigin string) func(http.Handler) http.Handler {
	allowedMethods := map[string]struct{}{
		http.MethodGet: {}, http.MethodPost: {}, http.MethodPut: {}, http.MethodPatch: {},
		http.MethodDelete: {}, http.MethodOptions: {},
	}
	allowedHeaders := map[string]struct{}{
		"authorization": {}, "content-type": {}, "x-csrf-token": {},
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" {
				w.Header().Add("Vary", "Origin")
			}
			if origin == appOrigin && appOrigin != "" {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				requestedMethod := r.Header.Get("Access-Control-Request-Method")
				if origin != appOrigin || appOrigin == "" {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				if _, allowed := allowedMethods[requestedMethod]; !allowed {
					w.WriteHeader(http.StatusMethodNotAllowed)
					return
				}
				requestedHeaders := strings.Split(r.Header.Get("Access-Control-Request-Headers"), ",")
				for _, header := range requestedHeaders {
					if _, allowed := allowedHeaders[strings.ToLower(strings.TrimSpace(header))]; !allowed {
						w.WriteHeader(http.StatusForbidden)
						return
					}
				}
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-CSRF-Token")
				w.Header().Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
