package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
)

// mockProjectService implements service.ProjectServicer for handler tests.
type mockProjectService struct {
	createFn  func(ctx context.Context, name, prefix, description string) (*models.Project, error)
	listFn    func(ctx context.Context, statusFilter string) ([]ports.ProjectWithTaskCount, error)
	getByIDFn func(ctx context.Context, id uuid.UUID) (*models.Project, error)
	updateFn  func(ctx context.Context, id uuid.UUID, name, description, status string, crRoundLimit *int) (*models.Project, error)
	archiveFn func(ctx context.Context, id uuid.UUID) error
}

func (m *mockProjectService) Create(ctx context.Context, name, prefix, description string) (*models.Project, error) {
	return m.createFn(ctx, name, prefix, description)
}

func (m *mockProjectService) List(ctx context.Context, statusFilter string) ([]ports.ProjectWithTaskCount, error) {
	return m.listFn(ctx, statusFilter)
}

func (m *mockProjectService) GetByID(ctx context.Context, id uuid.UUID) (*models.Project, error) {
	return m.getByIDFn(ctx, id)
}

func (m *mockProjectService) Update(ctx context.Context, id uuid.UUID, name, description, status string, crRoundLimit *int) (*models.Project, error) {
	return m.updateFn(ctx, id, name, description, status, crRoundLimit)
}

func (m *mockProjectService) Archive(ctx context.Context, id uuid.UUID) error {
	return m.archiveFn(ctx, id)
}

func (m *mockProjectService) GetBySlug(ctx context.Context, slug string) (*models.Project, error) {
	return nil, domain.ErrNotFound
}

// withChiID injects a chi URL param into a request context.
func withChiID(req *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func TestProjectCreate(t *testing.T) {
	testID := uuid.New()

	tests := []struct {
		name       string
		body       string
		svcCreate  func(ctx context.Context, name, prefix, description string) (*models.Project, error)
		wantStatus int
		wantCode   string
		checkID    bool
	}{
		{
			name: "success",
			body: `{"name":"Test Project","prefix":"TP","description":"desc"}`,
			svcCreate: func(ctx context.Context, name, prefix, description string) (*models.Project, error) {
				return &models.Project{ID: testID, Name: name, Prefix: prefix, Description: description, Status: "active"}, nil
			},
			wantStatus: http.StatusCreated,
			checkID:    true,
		},
		{
			name:       "missing_name",
			body:       `{"prefix":"TP","description":"desc"}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "short_name",
			body:       `{"name":"Ab","prefix":"AB","description":"desc"}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "missing_prefix",
			body:       `{"name":"Test Project","description":"desc"}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "invalid_json",
			body:       `{invalid`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockProjectService{createFn: tt.svcCreate}
			h := NewProjectHandler(svc)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/projects", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()

			h.Create(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}

			var resp map[string]interface{}
			if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
				t.Fatalf("failed to decode response: %v", err)
			}

			if tt.wantCode != "" {
				errObj, ok := resp["error"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected error object, got: %v", resp)
				}
				if errObj["code"] != tt.wantCode {
					t.Errorf("got error code %q, want %q", errObj["code"], tt.wantCode)
				}
			}

			if tt.checkID {
				if resp["id"] == nil {
					t.Error("expected id in response but got none")
				}
				if resp["status"] != "active" {
					t.Errorf("got status %q, want %q", resp["status"], "active")
				}
			}
		})
	}
}

func TestProjectList(t *testing.T) {
	svc := &mockProjectService{
		listFn: func(ctx context.Context, statusFilter string) ([]ports.ProjectWithTaskCount, error) {
			return []ports.ProjectWithTaskCount{
				{Project: models.Project{ID: uuid.New(), Name: "P1", Status: "active"}, TaskCount: 3},
			}, nil
		},
	}
	h := NewProjectHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	rr := httptest.NewRecorder()

	h.List(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("got status %d, want 200; body: %s", rr.Code, rr.Body.String())
	}

	var resp map[string]interface{}
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if _, ok := resp["data"]; !ok {
		t.Error("expected 'data' key in response")
	}
	if _, ok := resp["pagination"]; !ok {
		t.Error("expected 'pagination' key in response")
	}
}

func TestProjectGetByID(t *testing.T) {
	existingID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		svcGet     func(ctx context.Context, id uuid.UUID) (*models.Project, error)
		wantStatus int
		wantCode   string
	}{
		{
			name:    "success",
			idParam: existingID.String(),
			svcGet: func(ctx context.Context, id uuid.UUID) (*models.Project, error) {
				return &models.Project{ID: id, Name: "Test", Status: "active"}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:    "not_found",
			idParam: uuid.New().String(),
			svcGet: func(ctx context.Context, id uuid.UUID) (*models.Project, error) {
				return nil, domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:       "invalid_uuid_slug_not_found",
			idParam:    "not-a-uuid",
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockProjectService{getByIDFn: tt.svcGet}
			h := NewProjectHandler(svc)

			req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/projects/%s", tt.idParam), nil)
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.GetByID(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}

			if tt.wantCode != "" {
				var resp map[string]interface{}
				if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
					t.Fatalf("failed to decode response: %v", err)
				}
				errObj, ok := resp["error"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected error object, got: %v", resp)
				}
				if errObj["code"] != tt.wantCode {
					t.Errorf("got error code %q, want %q", errObj["code"], tt.wantCode)
				}
			}
		})
	}
}

func TestProjectUpdate(t *testing.T) {
	projectID := uuid.New()

	tests := []struct {
		name       string
		body       string
		svcUpdate  func(ctx context.Context, id uuid.UUID, name, description, status string, crRoundLimit *int) (*models.Project, error)
		wantStatus int
		wantCode   string
	}{
		{
			name: "success",
			body: `{"name":"Updated"}`,
			svcUpdate: func(ctx context.Context, id uuid.UUID, name, description, status string, crRoundLimit *int) (*models.Project, error) {
				return &models.Project{ID: id, Name: "Updated", Status: "active"}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "invalid_json",
			body:       `{invalid`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "invalid_status",
			body:       `{"status":"unknown"}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name: "not_found",
			body: `{"name":"X"}`,
			svcUpdate: func(ctx context.Context, id uuid.UUID, name, description, status string, crRoundLimit *int) (*models.Project, error) {
				return nil, domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockProjectService{updateFn: tt.svcUpdate}
			h := NewProjectHandler(svc)

			req := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/projects/%s", projectID), strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withChiID(req, "id", projectID.String())
			rr := httptest.NewRecorder()

			h.Update(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}

			if tt.wantCode != "" {
				var resp map[string]interface{}
				if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
					t.Fatalf("failed to decode response: %v", err)
				}
				errObj, ok := resp["error"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected error object, got: %v", resp)
				}
				if errObj["code"] != tt.wantCode {
					t.Errorf("got error code %q, want %q", errObj["code"], tt.wantCode)
				}
			}
		})
	}
}

func TestProjectArchive(t *testing.T) {
	projectID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		svcArchive func(ctx context.Context, id uuid.UUID) error
		wantStatus int
		wantCode   string
	}{
		{
			name:    "success",
			idParam: projectID.String(),
			svcArchive: func(ctx context.Context, id uuid.UUID) error {
				return nil
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name:    "not_found",
			idParam: uuid.New().String(),
			svcArchive: func(ctx context.Context, id uuid.UUID) error {
				return domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:       "invalid_uuid_slug_not_found",
			idParam:    "not-a-uuid",
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockProjectService{archiveFn: tt.svcArchive}
			h := NewProjectHandler(svc)

			req := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/projects/%s", tt.idParam), nil)
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.Archive(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}

			if tt.wantCode != "" {
				var resp map[string]interface{}
				if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
					t.Fatalf("failed to decode response: %v", err)
				}
				errObj, ok := resp["error"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected error object, got: %v", resp)
				}
				if errObj["code"] != tt.wantCode {
					t.Errorf("got error code %q, want %q", errObj["code"], tt.wantCode)
				}
			}
		})
	}
}

// Compile-time check that mockProjectService is used (suppress unused import warning).
var _ = errors.New
