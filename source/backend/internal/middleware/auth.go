package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"taskboard/internal/domain/models"
)

// contextKey is an unexported type for context keys in this package.
// Using a named type avoids collisions with keys from other packages.
type contextKey string

const changedByKey contextKey = "changedBy"
const authTokenKey contextKey = "authToken"

// GetChangedBy extracts the changedBy value from context.
// Returns "unknown" if not set.
func GetChangedBy(ctx context.Context) string {
	val, ok := ctx.Value(changedByKey).(string)
	if !ok || val == "" {
		return "unknown"
	}
	return val
}

// SetChangedBy returns a context with the changedBy value set.
// Used in tests and by AuthMiddleware internally.
func SetChangedBy(ctx context.Context, changedBy string) context.Context {
	return context.WithValue(ctx, changedByKey, changedBy)
}

// GetAuthToken returns the authenticated API token from context, if any.
// Returns (nil, false) when authenticated via JWT or unauthenticated.
func GetAuthToken(ctx context.Context) (*models.APIToken, bool) {
	t, ok := ctx.Value(authTokenKey).(*models.APIToken)
	return t, ok && t != nil
}

// SetAuthToken returns a context with the API token set. Used in tests and by AuthMiddleware internally.
func SetAuthToken(ctx context.Context, token *models.APIToken) context.Context {
	return context.WithValue(ctx, authTokenKey, token)
}

// TokenIDFromContext returns the ID of the authenticated API token, if any.
// Returns nil when authenticated via JWT or unauthenticated.
func TokenIDFromContext(ctx context.Context) *uuid.UUID {
	if t, ok := GetAuthToken(ctx); ok && t != nil {
		id := t.ID
		return &id
	}
	return nil
}

// TokenValidator is a minimal interface for validating API tokens.
// Implemented by service.APITokenService; declared here to avoid import cycles.
type TokenValidator interface {
	ValidateToken(ctx context.Context, plaintext string) (*models.APIToken, error)
}

// AuthMiddleware returns chi-compatible middleware that authenticates via
// X-API-Key header (DB-backed, sets changed_by="api") or JWT Bearer token (sets changed_by="user").
func AuthMiddleware(validator TokenValidator, jwtSecret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Try X-API-Key first
			if key := r.Header.Get("X-API-Key"); key != "" {
				token, err := validator.ValidateToken(r.Context(), key)
				if err != nil {
					writeErrorJSON(w, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid API key")
					return
				}
				ctx := context.WithValue(r.Context(), changedByKey, "api")
				ctx = context.WithValue(ctx, authTokenKey, token)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			// Try JWT Bearer token
			authHeader := r.Header.Get("Authorization")
			if strings.HasPrefix(authHeader, "Bearer ") {
				tokenStr := authHeader[7:]
				token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
					// Pin to HMAC to prevent algorithm confusion attacks
					if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
						return nil, jwt.ErrSignatureInvalid
					}
					return []byte(jwtSecret), nil
				})
				if err == nil && token.Valid {
					ctx := context.WithValue(r.Context(), changedByKey, "user")
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
				writeErrorJSON(w, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid or expired token")
				return
			}

			writeErrorJSON(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		})
	}
}

// writeErrorJSON writes a structured JSON error response.
// Duplicated from handler package to avoid circular imports.
func writeErrorJSON(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	resp := struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}{}
	resp.Error.Code = code
	resp.Error.Message = message
	_ = json.NewEncoder(w).Encode(resp)
}
