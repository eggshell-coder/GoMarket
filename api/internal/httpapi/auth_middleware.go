package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"example.com/gomarket/api/internal/auth"
	"github.com/go-chi/chi/v5/middleware"
)

type principalContextKey struct{}

func authentication(service *auth.Service, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rawToken, ok := bearerToken(r)
			if !ok {
				w.Header().Set("WWW-Authenticate", "Bearer")
				writeError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.", middleware.GetReqID(r.Context()))
				return
			}
			principal, err := service.AuthenticateAccess(r.Context(), rawToken)
			if errors.Is(err, auth.ErrInvalidAccessToken) {
				w.Header().Set("WWW-Authenticate", "Bearer error=\"invalid_token\"")
				writeError(w, http.StatusUnauthorized, "invalid_session", "Sign in again to continue.", middleware.GetReqID(r.Context()))
				return
			}
			if err != nil {
				logger.ErrorContext(r.Context(), "access_token_validation_failed",
					"request_id", middleware.GetReqID(r.Context()),
					"error", err,
				)
				writeError(w, http.StatusServiceUnavailable, "service_unavailable", "The service is temporarily unavailable.", middleware.GetReqID(r.Context()))
				return
			}
			ctx := context.WithValue(r.Context(), principalContextKey{}, principal)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func requirePermission(service *auth.Service, permissionKey string, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, ok := principalFromContext(r)
			if !ok {
				writeError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.", middleware.GetReqID(r.Context()))
				return
			}
			allowed, err := service.HasPermission(r.Context(), principal, permissionKey)
			if err != nil {
				logger.ErrorContext(r.Context(), "permission_check_failed",
					"request_id", middleware.GetReqID(r.Context()),
					"permission", permissionKey,
					"error", err,
				)
				writeError(w, http.StatusServiceUnavailable, "service_unavailable", "The service is temporarily unavailable.", middleware.GetReqID(r.Context()))
				return
			}
			if !allowed {
				writeError(w, http.StatusForbidden, "permission_denied", "You do not have permission to perform this operation.", middleware.GetReqID(r.Context()))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func principalFromContext(r *http.Request) (auth.Principal, bool) {
	principal, ok := r.Context().Value(principalContextKey{}).(auth.Principal)
	return principal, ok
}
