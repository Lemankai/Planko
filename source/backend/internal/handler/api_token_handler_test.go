package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/middleware"
	"taskboard/internal/service"
)

// mockAPITokenService implements service.APITokenServicer for handler tests.
type mockAPITokenService struct {
	createFn           func(ctx context.Context, req service.CreateTokenRequest) (*service.CreateTokenResult, error)
	listFn             func(ctx context.Context) ([]models.APIToken, error)
	getByIDFn          func(ctx context.Context, id uuid.UUID) (*models.APIToken, error)
	listByProjectFn    func(ctx context.Context, projectID uuid.UUID) ([]models.APIToken, error)
	deleteFn           func(ctx context.Context, id uuid.UUID) error
	regenerateFn       func(ctx context.Context, id uuid.UUID) (*service.CreateTokenResult, error)
	validateTokenFn    func(ctx context.Context, plaintext string) (*models.APIToken, error)
	authorizeProjectFn func(token *models.APIToken, projectID uuid.UUID) error
}

func (m *mockAPITokenService) Create(ctx context.Context, req service.CreateTokenRequest) (*service.CreateTokenResult, error) {
	if m.createFn != nil {
		return m.createFn(ctx, req)
	}
	return nil, nil
}
func (m *mockAPITokenService) List(ctx context.Context) ([]models.APIToken, error) {
	if m.listFn != nil {
		return m.listFn(ctx)
	}
	return []models.APIToken{}, nil
}
func (m *mockAPITokenService) GetByID(ctx context.Context, id uuid.UUID) (*models.APIToken, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, domain.ErrTokenNotFound
}
func (m *mockAPITokenService) ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.APIToken, error) {
	if m.listByProjectFn != nil {
		return m.listByProjectFn(ctx, projectID)
	}
	return []models.APIToken{}, nil
}
func (m *mockAPITokenService) Delete(ctx context.Context, id uuid.UUID) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}
func (m *mockAPITokenService) Regenerate(ctx context.Context, id uuid.UUID) (*service.CreateTokenResult, error) {
	if m.regenerateFn != nil {
		return m.regenerateFn(ctx, id)
	}
	return nil, domain.ErrTokenNotFound
}
func (m *mockAPITokenService) ValidateToken(ctx context.Context, plaintext string) (*models.APIToken, error) {
	if m.validateTokenFn != nil {
		return m.validateTokenFn(ctx, plaintext)
	}
	return nil, domain.ErrTokenNotFound
}
func (m *mockAPITokenService) AuthorizeProject(token *models.APIToken, projectID uuid.UUID) error {
	if m.authorizeProjectFn != nil {
		return m.authorizeProjectFn(token, projectID)
	}
	return nil
}

// withAPIContext injects changedBy = "user" (JWT caller) into the request context.
func withAPIContext(req *http.Request, changedBy string) *http.Request {
	ctx := middleware.SetChangedBy(req.Context(), changedBy)
	return req.WithContext(ctx)
}

func TestAPITokenCreate(t *testing.T) {
	tokenID := uuid.New()

	tests := []struct {
		name       string
		body       string
		changedBy  string
		svcCreate  func(ctx context.Context, req service.CreateTokenRequest) (*service.CreateTokenResult, error)
		wantStatus int
		wantCode   string
		checkToken bool // check response includes token plaintext
	}{
		{
			name:      "success_global",
			body:      `{"name":"My Token","scope":"global"}`,
			changedBy: "user",
			svcCreate: func(ctx context.Context, req service.CreateTokenRequest) (*service.CreateTokenResult, error) {
				t := &models.APIToken{
					ID:          tokenID,
					Name:        req.Name,
					TokenPrefix: "plk_g_ab",
					Scope:       req.Scope,
					IsActive:    true,
					CreatedAt:   time.Now(),
					CreatedBy:   "user",
				}
				return &service.CreateTokenResult{Token: t, Plaintext: "plk_g_abcdefghij"}, nil
			},
			wantStatus: http.StatusCreated,
			checkToken: true,
		},
		{
			name:       "missing_name",
			body:       `{"scope":"global"}`,
			changedBy:  "user",
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "missing_scope",
			body:       `{"name":"My Token"}`,
			changedBy:  "user",
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "api_caller_gets_403",
			body:       `{"name":"My Token","scope":"global"}`,
			changedBy:  "api",
			wantStatus: http.StatusForbidden,
			wantCode:   "TOKEN_MANAGEMENT_FORBIDDEN",
		},
		{
			name:       "invalid_body",
			body:       `{invalid}`,
			changedBy:  "user",
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockAPITokenService{createFn: tt.svcCreate}
			h := NewAPITokenHandler(svc)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/api-tokens", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withAPIContext(req, tt.changedBy)
			rr := httptest.NewRecorder()

			h.Create(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}

			var resp map[string]interface{}
			_ = json.NewDecoder(rr.Body).Decode(&resp)

			if tt.wantCode != "" {
				errObj, ok := resp["error"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected error object, got: %v", resp)
				}
				if errObj["code"] != tt.wantCode {
					t.Errorf("got code %q, want %q", errObj["code"], tt.wantCode)
				}
			}

			if tt.checkToken {
				if resp["token"] == nil || resp["token"] == "" {
					t.Error("expected one-time token plaintext in response")
				}
			}
		})
	}
}

func TestAPITokenList(t *testing.T) {
	tests := []struct {
		name       string
		changedBy  string
		wantStatus int
		wantCode   string
	}{
		{
			name:       "success_jwt",
			changedBy:  "user",
			wantStatus: http.StatusOK,
		},
		{
			name:       "api_caller_gets_403",
			changedBy:  "api",
			wantStatus: http.StatusForbidden,
			wantCode:   "TOKEN_MANAGEMENT_FORBIDDEN",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockAPITokenService{}
			h := NewAPITokenHandler(svc)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/api-tokens", nil)
			req = withAPIContext(req, tt.changedBy)
			rr := httptest.NewRecorder()

			h.List(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}

			if tt.wantCode != "" {
				var resp map[string]interface{}
				_ = json.NewDecoder(rr.Body).Decode(&resp)
				errObj, ok := resp["error"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected error object")
				}
				if errObj["code"] != tt.wantCode {
					t.Errorf("got code %q, want %q", errObj["code"], tt.wantCode)
				}
			}
		})
	}
}

func TestAPITokenGetByID(t *testing.T) {
	tokenID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		changedBy  string
		svcGetByID func(ctx context.Context, id uuid.UUID) (*models.APIToken, error)
		wantStatus int
		wantCode   string
	}{
		{
			name:      "success",
			idParam:   tokenID.String(),
			changedBy: "user",
			svcGetByID: func(ctx context.Context, id uuid.UUID) (*models.APIToken, error) {
				return &models.APIToken{ID: id, Name: "Test", IsActive: true}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:      "not_found",
			idParam:   uuid.New().String(),
			changedBy: "user",
			svcGetByID: func(ctx context.Context, id uuid.UUID) (*models.APIToken, error) {
				return nil, domain.ErrTokenNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:       "invalid_uuid",
			idParam:    "not-a-uuid",
			changedBy:  "user",
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "api_caller_gets_403",
			idParam:    tokenID.String(),
			changedBy:  "api",
			wantStatus: http.StatusForbidden,
			wantCode:   "TOKEN_MANAGEMENT_FORBIDDEN",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockAPITokenService{getByIDFn: tt.svcGetByID}
			h := NewAPITokenHandler(svc)

			req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/api-tokens/%s", tt.idParam), nil)
			req = withAPIContext(req, tt.changedBy)
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.GetByID(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}

			if tt.wantCode != "" {
				var resp map[string]interface{}
				_ = json.NewDecoder(rr.Body).Decode(&resp)
				errObj, ok := resp["error"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected error object")
				}
				if errObj["code"] != tt.wantCode {
					t.Errorf("got code %q, want %q", errObj["code"], tt.wantCode)
				}
			}
		})
	}
}

func TestAPITokenDelete(t *testing.T) {
	tokenID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		changedBy  string
		svcDelete  func(ctx context.Context, id uuid.UUID) error
		wantStatus int
		wantCode   string
	}{
		{
			name:      "success",
			idParam:   tokenID.String(),
			changedBy: "user",
			svcDelete: func(ctx context.Context, id uuid.UUID) error {
				return nil
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name:      "not_found",
			idParam:   uuid.New().String(),
			changedBy: "user",
			svcDelete: func(ctx context.Context, id uuid.UUID) error {
				return domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:       "api_caller_gets_403",
			idParam:    tokenID.String(),
			changedBy:  "api",
			wantStatus: http.StatusForbidden,
			wantCode:   "TOKEN_MANAGEMENT_FORBIDDEN",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockAPITokenService{deleteFn: tt.svcDelete}
			h := NewAPITokenHandler(svc)

			req := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/api-tokens/%s", tt.idParam), nil)
			req = withAPIContext(req, tt.changedBy)
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.Delete(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}

			if tt.wantCode != "" {
				var resp map[string]interface{}
				_ = json.NewDecoder(rr.Body).Decode(&resp)
				errObj, ok := resp["error"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected error object")
				}
				if errObj["code"] != tt.wantCode {
					t.Errorf("got code %q, want %q", errObj["code"], tt.wantCode)
				}
			}
		})
	}
}

func TestAPITokenRegenerate(t *testing.T) {
	tokenID := uuid.New()

	tests := []struct {
		name          string
		idParam       string
		changedBy     string
		svcRegenerate func(ctx context.Context, id uuid.UUID) (*service.CreateTokenResult, error)
		wantStatus    int
		wantCode      string
		checkToken    bool
	}{
		{
			name:      "success",
			idParam:   tokenID.String(),
			changedBy: "user",
			svcRegenerate: func(ctx context.Context, id uuid.UUID) (*service.CreateTokenResult, error) {
				newID := uuid.New()
				t := &models.APIToken{ID: newID, Name: "My Token", IsActive: true, CreatedAt: time.Now(), CreatedBy: "user"}
				return &service.CreateTokenResult{Token: t, Plaintext: "plk_g_newtoken123"}, nil
			},
			wantStatus: http.StatusOK,
			checkToken: true,
		},
		{
			name:      "not_found",
			idParam:   uuid.New().String(),
			changedBy: "user",
			svcRegenerate: func(ctx context.Context, id uuid.UUID) (*service.CreateTokenResult, error) {
				return nil, domain.ErrTokenNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:       "api_caller_gets_403",
			idParam:    tokenID.String(),
			changedBy:  "api",
			wantStatus: http.StatusForbidden,
			wantCode:   "TOKEN_MANAGEMENT_FORBIDDEN",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockAPITokenService{regenerateFn: tt.svcRegenerate}
			h := NewAPITokenHandler(svc)

			req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/api-tokens/%s/regenerate", tt.idParam), nil)
			req = withAPIContext(req, tt.changedBy)
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.Regenerate(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}

			var resp map[string]interface{}
			_ = json.NewDecoder(rr.Body).Decode(&resp)

			if tt.wantCode != "" {
				errObj, ok := resp["error"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected error object")
				}
				if errObj["code"] != tt.wantCode {
					t.Errorf("got code %q, want %q", errObj["code"], tt.wantCode)
				}
			}

			if tt.checkToken {
				if resp["token"] == nil || resp["token"] == "" {
					t.Error("expected one-time token plaintext in response")
				}
			}
		})
	}
}
