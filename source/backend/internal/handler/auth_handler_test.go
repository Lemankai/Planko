package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"taskboard/internal/config"
)

func TestLogin(t *testing.T) {
	cfg := &config.Config{
		AdminEmail: "admin@test.com",
		AdminPass:  "testpass",
		JWTSecret:  "test-secret-min-32-chars-long-ok!",
	}
	handler := NewAuthHandler(cfg)

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantCode   string
		wantToken  bool
	}{
		{
			name:       "valid_login",
			body:       `{"email":"admin@test.com","password":"testpass"}`,
			wantStatus: http.StatusOK,
			wantToken:  true,
		},
		{
			name:       "wrong_password",
			body:       `{"email":"admin@test.com","password":"wrong"}`,
			wantStatus: http.StatusUnauthorized,
			wantCode:   "UNAUTHORIZED",
		},
		{
			name:       "wrong_email",
			body:       `{"email":"wrong@test.com","password":"testpass"}`,
			wantStatus: http.StatusUnauthorized,
			wantCode:   "UNAUTHORIZED",
		},
		{
			name:       "malformed_json",
			body:       `{invalid`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "unknown_fields",
			body:       `{"email":"admin@test.com","password":"testpass","extra":"field"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()

			handler.Login(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}

			var resp map[string]interface{}
			if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
				t.Fatalf("failed to decode response: %v", err)
			}

			if tt.wantToken {
				token, ok := resp["token"].(string)
				if !ok || token == "" {
					t.Error("expected token in response but got none")
					return
				}
				// Verify the token is valid
				parsed, err := jwt.Parse(token, func(t *jwt.Token) (interface{}, error) {
					return []byte(cfg.JWTSecret), nil
				})
				if err != nil || !parsed.Valid {
					t.Errorf("returned token is invalid: %v", err)
				}
			}

			if tt.wantCode != "" {
				errObj, ok := resp["error"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected error object in response, got: %v", resp)
				}
				if errObj["code"] != tt.wantCode {
					t.Errorf("got error code %q, want %q", errObj["code"], tt.wantCode)
				}
			}
		})
	}
}
