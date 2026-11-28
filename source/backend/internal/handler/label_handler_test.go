package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
)

// mockLabelService implements service.LabelServicer for handler tests.
type mockLabelService struct {
	createFn             func(ctx context.Context, projectID uuid.UUID, name, color string) (*models.Label, error)
	listByProjectFn      func(ctx context.Context, projectID uuid.UUID) ([]models.Label, error)
	getByIDFn            func(ctx context.Context, id uuid.UUID) (*models.Label, error)
	updateFn             func(ctx context.Context, id uuid.UUID, name, color *string) (*models.Label, error)
	deleteFn             func(ctx context.Context, id uuid.UUID) error
	setTaskLabelsFn      func(ctx context.Context, taskID uuid.UUID, labelIDs []uuid.UUID) error
	getLabelsByTaskIDsFn func(ctx context.Context, taskIDs []uuid.UUID) (map[uuid.UUID][]models.Label, error)
	getLabelsByTaskIDFn  func(ctx context.Context, taskID uuid.UUID) ([]models.Label, error)
}

func (m *mockLabelService) Create(ctx context.Context, projectID uuid.UUID, name, color string) (*models.Label, error) {
	return m.createFn(ctx, projectID, name, color)
}

func (m *mockLabelService) ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.Label, error) {
	return m.listByProjectFn(ctx, projectID)
}

func (m *mockLabelService) GetByID(ctx context.Context, id uuid.UUID) (*models.Label, error) {
	return m.getByIDFn(ctx, id)
}

func (m *mockLabelService) Update(ctx context.Context, id uuid.UUID, name, color *string) (*models.Label, error) {
	return m.updateFn(ctx, id, name, color)
}

func (m *mockLabelService) Delete(ctx context.Context, id uuid.UUID) error {
	return m.deleteFn(ctx, id)
}

func (m *mockLabelService) SetTaskLabels(ctx context.Context, taskID uuid.UUID, labelIDs []uuid.UUID) error {
	if m.setTaskLabelsFn != nil {
		return m.setTaskLabelsFn(ctx, taskID, labelIDs)
	}
	return nil
}

func (m *mockLabelService) GetLabelsByTaskIDs(ctx context.Context, taskIDs []uuid.UUID) (map[uuid.UUID][]models.Label, error) {
	if m.getLabelsByTaskIDsFn != nil {
		return m.getLabelsByTaskIDsFn(ctx, taskIDs)
	}
	return map[uuid.UUID][]models.Label{}, nil
}

func (m *mockLabelService) GetLabelsByTaskID(ctx context.Context, taskID uuid.UUID) ([]models.Label, error) {
	if m.getLabelsByTaskIDFn != nil {
		return m.getLabelsByTaskIDFn(ctx, taskID)
	}
	return []models.Label{}, nil
}

func TestLabelCreate(t *testing.T) {
	projectID := uuid.New()
	labelID := uuid.New()

	tests := []struct {
		name       string
		projectID  string
		body       string
		svcCreate  func(ctx context.Context, pid uuid.UUID, name, color string) (*models.Label, error)
		wantStatus int
		wantCode   string
		checkID    bool
	}{
		{
			name:      "success",
			projectID: projectID.String(),
			body:      `{"name":"Bug","color":"#ff0000"}`,
			svcCreate: func(ctx context.Context, pid uuid.UUID, name, color string) (*models.Label, error) {
				return &models.Label{ID: labelID, ProjectID: pid, Name: name, Color: color}, nil
			},
			wantStatus: http.StatusCreated,
			checkID:    true,
		},
		{
			name:       "missing_name",
			projectID:  projectID.String(),
			body:       `{"color":"#ff0000"}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "missing_color",
			projectID:  projectID.String(),
			body:       `{"name":"Bug"}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "invalid_project_uuid",
			projectID:  "bad-uuid",
			body:       `{"name":"Bug","color":"#ff0000"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockLabelService{createFn: tt.svcCreate}
			h := NewLabelHandler(svc)

			req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/projects/%s/labels", tt.projectID), strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withChiID(req, "id", tt.projectID)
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
			}
		})
	}
}

func TestLabelListForProject(t *testing.T) {
	projectID := uuid.New()

	tests := []struct {
		name       string
		projectID  string
		svcList    func(ctx context.Context, pid uuid.UUID) ([]models.Label, error)
		wantStatus int
		wantCode   string
	}{
		{
			name:      "success",
			projectID: projectID.String(),
			svcList: func(ctx context.Context, pid uuid.UUID) ([]models.Label, error) {
				return []models.Label{
					{ID: uuid.New(), ProjectID: pid, Name: "Bug", Color: "#ff0000"},
				}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "invalid_project_uuid",
			projectID:  "bad-uuid",
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockLabelService{listByProjectFn: tt.svcList}
			h := NewLabelHandler(svc)

			req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/projects/%s/labels", tt.projectID), nil)
			req = withChiID(req, "id", tt.projectID)
			rr := httptest.NewRecorder()

			h.ListForProject(rr, req)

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

			if tt.wantStatus == http.StatusOK {
				var resp map[string]interface{}
				if err := json.NewDecoder(strings.NewReader(rr.Body.String())).Decode(&resp); err != nil {
					t.Fatalf("failed to decode response: %v", err)
				}
				if _, ok := resp["data"]; !ok {
					t.Error("expected 'data' key in response")
				}
				if _, ok := resp["pagination"]; !ok {
					t.Error("expected 'pagination' key in response")
				}
			}
		})
	}
}

func TestLabelGetByID(t *testing.T) {
	labelID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		svcGet     func(ctx context.Context, id uuid.UUID) (*models.Label, error)
		wantStatus int
		wantCode   string
	}{
		{
			name:    "success",
			idParam: labelID.String(),
			svcGet: func(ctx context.Context, id uuid.UUID) (*models.Label, error) {
				return &models.Label{ID: id, Name: "Bug", Color: "#ff0000"}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:    "not_found",
			idParam: uuid.New().String(),
			svcGet: func(ctx context.Context, id uuid.UUID) (*models.Label, error) {
				return nil, domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:       "invalid_uuid",
			idParam:    "not-a-uuid",
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockLabelService{getByIDFn: tt.svcGet}
			h := NewLabelHandler(svc)

			req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/labels/%s", tt.idParam), nil)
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

func TestLabelUpdate(t *testing.T) {
	labelID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		body       string
		svcUpdate  func(ctx context.Context, id uuid.UUID, name, color *string) (*models.Label, error)
		wantStatus int
		wantCode   string
	}{
		{
			name:    "success",
			idParam: labelID.String(),
			body:    `{"name":"Feature"}`,
			svcUpdate: func(ctx context.Context, id uuid.UUID, name, color *string) (*models.Label, error) {
				return &models.Label{ID: id, Name: "Feature", Color: "#0000ff"}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:    "not_found",
			idParam: uuid.New().String(),
			body:    `{"name":"X"}`,
			svcUpdate: func(ctx context.Context, id uuid.UUID, name, color *string) (*models.Label, error) {
				return nil, domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:       "invalid_uuid",
			idParam:    "not-a-uuid",
			body:       `{"name":"X"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockLabelService{updateFn: tt.svcUpdate}
			h := NewLabelHandler(svc)

			req := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/labels/%s", tt.idParam), strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withChiID(req, "id", tt.idParam)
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

func TestSetTaskLabels(t *testing.T) {
	taskID := uuid.New()
	labelID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		body       string
		svcFn      func(ctx context.Context, tID uuid.UUID, ids []uuid.UUID) error
		wantStatus int
		wantCode   string
	}{
		{
			name:    "success",
			idParam: taskID.String(),
			body:    fmt.Sprintf(`{"label_ids":[%q]}`, labelID.String()),
			svcFn: func(ctx context.Context, tID uuid.UUID, ids []uuid.UUID) error {
				return nil
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name:       "invalid_task_uuid",
			idParam:    "not-a-uuid",
			body:       `{"label_ids":[]}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "invalid_body",
			idParam:    taskID.String(),
			body:       `{invalid`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockLabelService{setTaskLabelsFn: tt.svcFn}
			h := NewLabelHandler(svc)

			req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/v1/tasks/%s/labels", tt.idParam), strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.SetTaskLabels(rr, req)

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

func TestLabelDelete(t *testing.T) {
	labelID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		svcDelete  func(ctx context.Context, id uuid.UUID) error
		wantStatus int
		wantCode   string
	}{
		{
			name:    "success",
			idParam: labelID.String(),
			svcDelete: func(ctx context.Context, id uuid.UUID) error {
				return nil
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name:    "not_found",
			idParam: uuid.New().String(),
			svcDelete: func(ctx context.Context, id uuid.UUID) error {
				return domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:       "invalid_uuid",
			idParam:    "not-a-uuid",
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockLabelService{deleteFn: tt.svcDelete}
			h := NewLabelHandler(svc)

			req := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/labels/%s", tt.idParam), nil)
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.Delete(rr, req)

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
