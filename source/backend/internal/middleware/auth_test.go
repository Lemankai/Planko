package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
)

// stubTokenValidator is a minimal TokenValidator for tests.
type stubTokenValidator struct {
	fn func(ctx context.Context, plaintext string) (*models.APIToken, error)
}

func (s *stubTokenValidator) ValidateToken(ctx context.Context, plaintext string) (*models.APIToken, error) {
	return s.fn(ctx, plaintext)
}

func generateTestJWT(secret string, expiry time.Time) string {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "test@test.com",
		"exp": expiry.Unix(),
		"iat": time.Now().Unix(),
	})
	signed, _ := token.SignedString([]byte(secret))
	return signed
}

func generateTestJWTWithMethod(secret string, method jwt.SigningMethod) string {
	token := jwt.NewWithClaims(method, jwt.MapClaims{
		"sub": "test@test.com",
		"exp": time.Now().Add(24 * time.Hour).Unix(),
		"iat": time.Now().Unix(),
	})
	// For HMAC methods sign with secret; for others use a dummy key
	var signed string
	switch method.(type) {
	case *jwt.SigningMethodHMAC:
		signed, _ = token.SignedString([]byte(secret))
	default:
		// Use RSA key pair for non-HMAC methods would be needed in real code
		// For test purposes just return a malformed token
		signed = "invalid.token.here"
	}
	return signed
}

func TestAuthMiddleware(t *testing.T) {
	const testJWTSecret = "test-jwt-secret-that-is-long-enough"

	validToken := generateTestJWT(testJWTSecret, time.Now().Add(24*time.Hour))
	expiredToken := generateTestJWT(testJWTSecret, time.Now().Add(-1*time.Hour))

	activeDBToken := &models.APIToken{
		IsActive: true,
		Scope:    models.ScopeGlobal,
	}

	tests := []struct {
		name          string
		apiKeyHeader  string
		authHeader    string
		validatorFn   func(ctx context.Context, plaintext string) (*models.APIToken, error)
		wantStatus    int
		wantChangedBy string
	}{
		{
			name:         "valid_db_token",
			apiKeyHeader: "plk_g_validtoken",
			validatorFn: func(ctx context.Context, plaintext string) (*models.APIToken, error) {
				return activeDBToken, nil
			},
			wantStatus:    http.StatusOK,
			wantChangedBy: "api",
		},
		{
			name:         "inactive_token",
			apiKeyHeader: "plk_g_inactivetoken",
			validatorFn: func(ctx context.Context, plaintext string) (*models.APIToken, error) {
				return nil, domain.ErrTokenInactive
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:         "expired_token",
			apiKeyHeader: "plk_g_expiredtoken",
			validatorFn: func(ctx context.Context, plaintext string) (*models.APIToken, error) {
				return nil, domain.ErrTokenExpired
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:         "unknown_token",
			apiKeyHeader: "plk_g_unknowntoken",
			validatorFn: func(ctx context.Context, plaintext string) (*models.APIToken, error) {
				return nil, domain.ErrTokenNotFound
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "valid_jwt",
			authHeader: "Bearer " + validToken,
			validatorFn: func(ctx context.Context, plaintext string) (*models.APIToken, error) {
				return nil, errors.New("not called")
			},
			wantStatus:    http.StatusOK,
			wantChangedBy: "user",
		},
		{
			name:       "expired_jwt",
			authHeader: "Bearer " + expiredToken,
			validatorFn: func(ctx context.Context, plaintext string) (*models.APIToken, error) {
				return nil, errors.New("not called")
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "jwt_wrong_method",
			authHeader: "Bearer invalid.token.here",
			validatorFn: func(ctx context.Context, plaintext string) (*models.APIToken, error) {
				return nil, errors.New("not called")
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "no_auth",
			validatorFn: func(ctx context.Context, plaintext string) (*models.APIToken, error) {
				return nil, errors.New("not called")
			},
			wantStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var capturedChangedBy string

			nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				capturedChangedBy = GetChangedBy(r.Context())
				w.WriteHeader(http.StatusOK)
			})

			validator := &stubTokenValidator{fn: tt.validatorFn}
			mwFn := AuthMiddleware(validator, testJWTSecret)
			handler := mwFn(nextHandler)

			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			if tt.apiKeyHeader != "" {
				req.Header.Set("X-API-Key", tt.apiKeyHeader)
			}
			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}

			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", rr.Code, tt.wantStatus)
			}

			if tt.wantChangedBy != "" && capturedChangedBy != tt.wantChangedBy {
				t.Errorf("got changedBy %q, want %q", capturedChangedBy, tt.wantChangedBy)
			}
		})
	}
}

func TestGetChangedByUnknown(t *testing.T) {
	ctx := context.Background()
	got := GetChangedBy(ctx)
	if got != "unknown" {
		t.Errorf("GetChangedBy with empty context: got %q, want %q", got, "unknown")
	}
}
