package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"example.com/gomarket/api/internal/auth"
	"github.com/go-chi/chi/v5/middleware"
)

const (
	refreshCookieName = "gomarket_refresh"
	csrfCookieName    = "gomarket_csrf"
	maxAuthBodyBytes  = 16 * 1024
)

type authHandler struct {
	service      *auth.Service
	logger       *slog.Logger
	appOrigin    string
	secureCookie bool
}

type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type accessTokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
	CSRFToken   string `json:"csrf_token"`
}

func newAuthHandler(service *auth.Service, logger *slog.Logger, appOrigin string, secureCookie bool) *authHandler {
	return &authHandler{
		service:      service,
		logger:       logger,
		appOrigin:    appOrigin,
		secureCookie: secureCookie,
	}
}

func (handler *authHandler) register(w http.ResponseWriter, r *http.Request) {
	if !handler.allowOrigin(w, r, false) {
		return
	}
	var request credentialsRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	if err := handler.service.Register(r.Context(), request.Email, request.Password); err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidEmail):
			writeError(w, http.StatusBadRequest, "invalid_email", "Enter a valid email address.", middleware.GetReqID(r.Context()))
		case errors.Is(err, auth.ErrPasswordPolicy):
			writeError(w, http.StatusUnprocessableEntity, "password_policy", "Password must contain between 12 and 128 bytes.", middleware.GetReqID(r.Context()))
		case errors.Is(err, auth.ErrEmailAlreadyRegistered):
			writeError(w, http.StatusConflict, "account_exists", "An account with that email already exists.", middleware.GetReqID(r.Context()))
		default:
			handler.internalFailure(w, r, "registration_failed", err)
		}
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]string{"status": "registered"})
}

func (handler *authHandler) login(w http.ResponseWriter, r *http.Request) {
	if !handler.allowOrigin(w, r, false) {
		return
	}
	var request credentialsRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	session, err := handler.service.Login(r.Context(), request.Email, request.Password)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			writeError(w, http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect.", middleware.GetReqID(r.Context()))
			return
		}
		handler.internalFailure(w, r, "login_failed", err)
		return
	}
	handler.setSessionCookies(w, session)
	handler.writeAccessToken(w, session)
}

func (handler *authHandler) refresh(w http.ResponseWriter, r *http.Request) {
	if !handler.allowOrigin(w, r, true) || !handler.checkCSRF(w, r) {
		return
	}
	refreshToken, err := handler.refreshCookie(r)
	if err != nil {
		handler.clearSessionCookies(w)
		writeError(w, http.StatusUnauthorized, "invalid_session", "Sign in again to continue.", middleware.GetReqID(r.Context()))
		return
	}
	session, err := handler.service.Refresh(r.Context(), refreshToken)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidRefreshToken) {
			handler.clearSessionCookies(w)
			writeError(w, http.StatusUnauthorized, "invalid_session", "Sign in again to continue.", middleware.GetReqID(r.Context()))
			return
		}
		handler.internalFailure(w, r, "refresh_failed", err)
		return
	}
	handler.setSessionCookies(w, session)
	handler.writeAccessToken(w, session)
}

func (handler *authHandler) logout(w http.ResponseWriter, r *http.Request) {
	if !handler.allowOrigin(w, r, true) || !handler.checkCSRF(w, r) {
		return
	}
	refreshToken, _ := handler.refreshCookie(r)
	if err := handler.service.Logout(r.Context(), refreshToken); err != nil {
		handler.internalFailure(w, r, "logout_failed", err)
		return
	}
	handler.clearSessionCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

func (handler *authHandler) profile(w http.ResponseWriter, r *http.Request) {
	principal, ok := principalFromContext(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.", middleware.GetReqID(r.Context()))
		return
	}
	profile, err := handler.service.Profile(r.Context(), principal)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidAccessToken) {
			writeError(w, http.StatusUnauthorized, "invalid_session", "Sign in again to continue.", middleware.GetReqID(r.Context()))
			return
		}
		handler.internalFailure(w, r, "profile_load_failed", err)
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func (handler *authHandler) allowOrigin(w http.ResponseWriter, r *http.Request, required bool) bool {
	origin := r.Header.Get("Origin")
	if origin == "" && !required {
		return true
	}
	if origin != handler.appOrigin {
		writeError(w, http.StatusForbidden, "origin_denied", "Request origin is not allowed.", middleware.GetReqID(r.Context()))
		return false
	}
	return true
}

func (handler *authHandler) checkCSRF(w http.ResponseWriter, r *http.Request) bool {
	cookie, err := r.Cookie(csrfCookieName)
	provided := r.Header.Get("X-CSRF-Token")
	if err != nil || len(cookie.Value) == 0 || len(cookie.Value) != len(provided) ||
		subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(provided)) != 1 {
		writeError(w, http.StatusForbidden, "csrf_validation_failed", "Request verification failed.", middleware.GetReqID(r.Context()))
		return false
	}
	return true
}

func (handler *authHandler) refreshCookie(r *http.Request) (string, error) {
	cookie, err := r.Cookie(refreshCookieName)
	if err != nil || cookie.Value == "" {
		return "", http.ErrNoCookie
	}
	return cookie.Value, nil
}

func (handler *authHandler) setSessionCookies(w http.ResponseWriter, session auth.Session) {
	expires := time.Now().Add(30 * 24 * time.Hour)
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    session.RefreshToken,
		Path:     "/api/v1/auth",
		Expires:  expires,
		MaxAge:   int((30 * 24 * time.Hour).Seconds()),
		HttpOnly: true,
		Secure:   handler.secureCookie,
		SameSite: http.SameSiteStrictMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    session.CSRFToken,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int((30 * 24 * time.Hour).Seconds()),
		HttpOnly: false,
		Secure:   handler.secureCookie,
		SameSite: http.SameSiteStrictMode,
	})
}

func (handler *authHandler) clearSessionCookies(w http.ResponseWriter) {
	for _, cookie := range []*http.Cookie{
		{Name: refreshCookieName, Path: "/api/v1/auth"},
		{Name: csrfCookieName, Path: "/"},
	} {
		cookie.Value = ""
		cookie.MaxAge = -1
		cookie.Expires = time.Unix(1, 0)
		cookie.HttpOnly = cookie.Name == refreshCookieName
		cookie.Secure = handler.secureCookie
		cookie.SameSite = http.SameSiteStrictMode
		http.SetCookie(w, cookie)
	}
}

func (handler *authHandler) writeAccessToken(w http.ResponseWriter, session auth.Session) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	writeJSON(w, http.StatusOK, accessTokenResponse{
		AccessToken: session.AccessToken,
		TokenType:   "Bearer",
		ExpiresIn:   int64(time.Until(session.AccessExpiry).Seconds()),
		CSRFToken:   session.CSRFToken,
	})
}

func (handler *authHandler) internalFailure(w http.ResponseWriter, r *http.Request, operation string, err error) {
	handler.logger.ErrorContext(r.Context(), operation,
		"request_id", middleware.GetReqID(r.Context()),
		"error", err,
	)
	writeError(w, http.StatusServiceUnavailable, "service_unavailable", "The service is temporarily unavailable.", middleware.GetReqID(r.Context()))
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
	if contentType != "application/json" {
		return errors.New("content type must be application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAuthBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("request body must contain a single JSON value")
		}
		return err
	}
	return nil
}

func writeDecodeError(w http.ResponseWriter, r *http.Request, err error) {
	var maxBytesError *http.MaxBytesError
	if errors.As(err, &maxBytesError) {
		writeError(w, http.StatusRequestEntityTooLarge, "request_too_large", "Request body exceeds the allowed size.", middleware.GetReqID(r.Context()))
		return
	}
	writeError(w, http.StatusBadRequest, "invalid_request", "Request body must be valid JSON with the expected content type and fields.", middleware.GetReqID(r.Context()))
}

func writeError(w http.ResponseWriter, status int, code, message, requestID string) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, map[string]any{
		"error": map[string]string{
			"code":       code,
			"message":    message,
			"request_id": requestID,
		},
	})
}

func bearerToken(r *http.Request) (string, bool) {
	header := r.Header.Get("Authorization")
	if len(header) < 8 || !strings.EqualFold(header[:7], "Bearer ") {
		return "", false
	}
	token := strings.TrimSpace(header[7:])
	return token, token != "" && len(token) <= 4096
}
