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
	"time"

	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
	"taskboard/internal/service"
)

// mockMilestoneService implements service.MilestoneServicer for handler tests.
type mockMilestoneService struct {
	createFn        func(ctx context.Context, projectID uuid.UUID, name, description string, dueDate *time.Time) (*models.MilestoneWithProgress, error)
	listByProjectFn func(ctx context.Context, projectID uuid.UUID) ([]models.MilestoneWithProgress, error)
	getByIDFn       func(ctx context.Context, id uuid.UUID) (*models.MilestoneWithProgress, error)
	getDetailFn     func(ctx context.Context, id uuid.UUID) (*models.MilestoneDetail, error)
	updateFn        func(ctx context.Context, id uuid.UUID, req ports.UpdateMilestoneRequest) (*models.MilestoneWithProgress, error)
	deleteFn        func(ctx context.Context, id uuid.UUID) error
}

func (m *mockMilestoneService) Create(ctx context.Context, projectID uuid.UUID, name, description string, dueDate *time.Time) (*models.MilestoneWithProgress, error) {
	if m.createFn != nil {
		return m.createFn(ctx, projectID, name, description, dueDate)
	}
	return nil, nil
}

func (m *mockMilestoneService) ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.MilestoneWithProgress, error) {
	if m.listByProjectFn != nil {
		return m.listByProjectFn(ctx, projectID)
	}
	return []models.MilestoneWithProgress{}, nil
}

func (m *mockMilestoneService) GetByID(ctx context.Context, id uuid.UUID) (*models.MilestoneWithProgress, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, nil
}

func (m *mockMilestoneService) GetDetail(ctx context.Context, id uuid.UUID) (*models.MilestoneDetail, error) {
	if m.getDetailFn != nil {
		return m.getDetailFn(ctx, id)
	}
	return nil, nil
}

func (m *mockMilestoneService) Update(ctx context.Context, id uuid.UUID, req ports.UpdateMilestoneRequest) (*models.MilestoneWithProgress, error) {
	if m.updateFn != nil {
		return m.updateFn(ctx, id, req)
	}
	return nil, nil
}

func (m *mockMilestoneService) Delete(ctx context.Context, id uuid.UUID) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}

// zeroCFSvc is a no-op custom field service for milestone handler tests that don't need CF behavior.
var zeroCFSvc = &mockCustomFieldService{}

func TestMilestoneCreate(t *testing.T) {
	projectID := uuid.New()
	milestoneID := uuid.New()

	tests := []struct {
		name       string
		projectID  string
		body       string
		svcCreate  func(ctx context.Context, pid uuid.UUID, name, description string, dueDate *time.Time) (*models.MilestoneWithProgress, error)
		wantStatus int
		wantCode   string
		checkID    bool
	}{
		{
			name:      "success",
			projectID: projectID.String(),
			body:      `{"name":"M1","description":"desc"}`,
			svcCreate: func(ctx context.Context, pid uuid.UUID, name, description string, dueDate *time.Time) (*models.MilestoneWithProgress, error) {
				return &models.MilestoneWithProgress{
					Milestone:          models.Milestone{ID: milestoneID, ProjectID: pid, Name: name, Description: description, Status: "planning"},
					TaskCount:          0,
					CompletedTaskCount: 0,
				}, nil
			},
			wantStatus: http.StatusCreated,
			checkID:    true,
		},
		{
			name:       "missing_name",
			projectID:  projectID.String(),
			body:       `{}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "invalid_project_uuid",
			projectID:  "bad-uuid",
			body:       `{"name":"M1"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:      "success_with_due_date",
			projectID: projectID.String(),
			body:      `{"name":"M1","description":"desc","due_date":"2026-06-15T00:00:00Z"}`,
			svcCreate: func(ctx context.Context, pid uuid.UUID, name, description string, dueDate *time.Time) (*models.MilestoneWithProgress, error) {
				if dueDate == nil {
					t.Errorf("expected dueDate to be parsed and forwarded to service, got nil")
				}
				return &models.MilestoneWithProgress{
					Milestone:          models.Milestone{ID: milestoneID, ProjectID: pid, Name: name, Description: description, Status: "planning"},
					TaskCount:          0,
					CompletedTaskCount: 0,
				}, nil
			},
			wantStatus: http.StatusCreated,
			checkID:    true,
		},
		{
			name:      "service_error_propagates",
			projectID: projectID.String(),
			body:      `{"name":"M1"}`,
			svcCreate: func(ctx context.Context, pid uuid.UUID, name, description string, dueDate *time.Time) (*models.MilestoneWithProgress, error) {
				return nil, domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockMilestoneService{createFn: tt.svcCreate}
			h := NewMilestoneHandler(svc, zeroCFSvc)

			req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/projects/%s/milestones", tt.projectID), strings.NewReader(tt.body))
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
				if resp["status"] != "planning" {
					t.Errorf("got status %q, want %q", resp["status"], "planning")
				}
				if resp["task_count"] == nil {
					t.Error("expected task_count in response but got none")
				}
			}
		})
	}
}

func TestMilestoneListForProject(t *testing.T) {
	projectID := uuid.New()
	svc := &mockMilestoneService{
		listByProjectFn: func(ctx context.Context, pid uuid.UUID) ([]models.MilestoneWithProgress, error) {
			return []models.MilestoneWithProgress{
				{
					Milestone:          models.Milestone{ID: uuid.New(), ProjectID: pid, Name: "M1", Status: "active"},
					TaskCount:          3,
					CompletedTaskCount: 1,
				},
			}, nil
		},
	}
	h := NewMilestoneHandler(svc, zeroCFSvc)

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/projects/%s/milestones", projectID), nil)
	req = withChiID(req, "id", projectID.String())
	rr := httptest.NewRecorder()

	h.ListForProject(rr, req)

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

func TestMilestoneGetByIDDetail(t *testing.T) {
	milestoneID := uuid.New()

	tests := []struct {
		name        string
		idParam     string
		svcGet      func(ctx context.Context, id uuid.UUID) (*models.MilestoneDetail, error)
		wantStatus  int
		wantCode    string
		checkFields bool
	}{
		{
			name:    "success_with_detail_fields",
			idParam: milestoneID.String(),
			svcGet: func(ctx context.Context, id uuid.UUID) (*models.MilestoneDetail, error) {
				return &models.MilestoneDetail{
					MilestoneWithProgress: models.MilestoneWithProgress{
						Milestone:          models.Milestone{ID: id, Name: "M1", Status: "active"},
						TaskCount:          5,
						CompletedTaskCount: 2,
					},
					CustomFields: []models.MilestoneCFValue{},
				}, nil
			},
			wantStatus:  http.StatusOK,
			checkFields: true,
		},
		{
			name:    "not_found",
			idParam: uuid.New().String(),
			svcGet: func(ctx context.Context, id uuid.UUID) (*models.MilestoneDetail, error) {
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
			svc := &mockMilestoneService{getDetailFn: tt.svcGet}
			h := NewMilestoneHandler(svc, zeroCFSvc)

			req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/milestones/%s", tt.idParam), nil)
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

			if tt.checkFields {
				var resp map[string]interface{}
				if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
					t.Fatalf("failed to decode response: %v", err)
				}
				if resp["task_count"] == nil {
					t.Error("expected task_count in response")
				}
				if resp["completed_task_count"] == nil {
					t.Error("expected completed_task_count in response")
				}
				if resp["custom_fields"] == nil {
					t.Error("expected custom_fields in response")
				}
			}
		})
	}
}

func TestMilestoneUpdate(t *testing.T) {
	milestoneID := uuid.New()

	tests := []struct {
		name       string
		body       string
		svcUpdate  func(ctx context.Context, id uuid.UUID, req ports.UpdateMilestoneRequest) (*models.MilestoneWithProgress, error)
		wantStatus int
		wantCode   string
	}{
		{
			name: "success",
			body: `{"name":"Updated"}`,
			svcUpdate: func(ctx context.Context, id uuid.UUID, req ports.UpdateMilestoneRequest) (*models.MilestoneWithProgress, error) {
				return &models.MilestoneWithProgress{
					Milestone: models.Milestone{ID: id, Name: "Updated", Status: "active"},
				}, nil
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
			name: "not_found",
			body: `{"name":"X"}`,
			svcUpdate: func(ctx context.Context, id uuid.UUID, req ports.UpdateMilestoneRequest) (*models.MilestoneWithProgress, error) {
				return nil, domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockMilestoneService{updateFn: tt.svcUpdate}
			h := NewMilestoneHandler(svc, zeroCFSvc)

			req := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/milestones/%s", milestoneID), strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withChiID(req, "id", milestoneID.String())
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

func TestMilestoneUpdateNewStatuses(t *testing.T) {
	milestoneID := uuid.New()

	tests := []struct {
		name       string
		status     string
		svcErr     error
		wantStatus int
		wantCode   string
	}{
		{name: "planning", status: "planning", wantStatus: http.StatusOK},
		{name: "active", status: "active", wantStatus: http.StatusOK},
		{name: "on_hold", status: "on_hold", wantStatus: http.StatusOK},
		{name: "closed", status: "closed", wantStatus: http.StatusOK},
		{name: "cancelled", status: "cancelled", wantStatus: http.StatusOK},
		{
			name:       "invalid",
			status:     "invalid",
			svcErr:     fmt.Errorf("%w: invalid status %q", domain.ErrConflict, "invalid"),
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svcErr := tt.svcErr
			svc := &mockMilestoneService{
				updateFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateMilestoneRequest) (*models.MilestoneWithProgress, error) {
					if svcErr != nil {
						return nil, svcErr
					}
					return &models.MilestoneWithProgress{
						Milestone: models.Milestone{ID: id, Status: *req.Status},
					}, nil
				},
			}
			h := NewMilestoneHandler(svc, zeroCFSvc)

			body := fmt.Sprintf(`{"status":%q}`, tt.status)
			req := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/milestones/%s", milestoneID), strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req = withChiID(req, "id", milestoneID.String())
			rr := httptest.NewRecorder()

			h.Update(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("status=%s: got %d, want %d; body: %s", tt.status, rr.Code, tt.wantStatus, rr.Body.String())
			}

			if tt.wantCode != "" {
				var resp map[string]interface{}
				if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
					t.Fatalf("decode: %v", err)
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

func TestMilestoneUpdateCriteria(t *testing.T) {
	milestoneID := uuid.New()

	var capturedReq ports.UpdateMilestoneRequest
	svc := &mockMilestoneService{
		updateFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateMilestoneRequest) (*models.MilestoneWithProgress, error) {
			capturedReq = req
			return &models.MilestoneWithProgress{
				Milestone: models.Milestone{ID: id, Status: "active"},
			}, nil
		},
	}
	h := NewMilestoneHandler(svc, zeroCFSvc)

	body := `{"criteria":[{"id":"abc","text":"do","checked":false}]}`
	req := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/milestones/%s", milestoneID), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = withChiID(req, "id", milestoneID.String())
	rr := httptest.NewRecorder()

	h.Update(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("got status %d, want 200; body: %s", rr.Code, rr.Body.String())
	}

	if len(capturedReq.Criteria) == 0 {
		t.Error("expected non-empty Criteria bytes in UpdateMilestoneRequest")
	}
}

func TestMilestoneSetCustomFields(t *testing.T) {
	milestoneID := uuid.New()
	fieldID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		body       string
		cfSvcFn    func(ctx context.Context, mID uuid.UUID, items []service.SetValueItem) error
		wantStatus int
		wantCode   string
	}{
		{
			name:    "success",
			idParam: milestoneID.String(),
			body:    fmt.Sprintf(`[{"field_id":%q,"value":"hello"}]`, fieldID.String()),
			cfSvcFn: func(ctx context.Context, mID uuid.UUID, items []service.SetValueItem) error {
				return nil
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name:    "validation_error",
			idParam: milestoneID.String(),
			body:    fmt.Sprintf(`[{"field_id":%q,"value":"bad"}]`, fieldID.String()),
			cfSvcFn: func(ctx context.Context, mID uuid.UUID, items []service.SetValueItem) error {
				return &service.ValidationErrors{
					Errors: []service.FieldValidationError{
						{FieldID: "x", Message: "bad"},
					},
				}
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:    "not_found",
			idParam: milestoneID.String(),
			body:    fmt.Sprintf(`[{"field_id":%q,"value":"x"}]`, fieldID.String()),
			cfSvcFn: func(ctx context.Context, mID uuid.UUID, items []service.SetValueItem) error {
				return domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:       "bad_uuid",
			idParam:    "bad-uuid",
			body:       `[]`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "bad_body",
			idParam:    milestoneID.String(),
			body:       `{not json}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfSvc := &mockCustomFieldService{setMilestoneValuesFn: tt.cfSvcFn}
			svc := &mockMilestoneService{}
			h := NewMilestoneHandler(svc, cfSvc)

			req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/v1/milestones/%s/custom-fields", tt.idParam), strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.SetCustomFields(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}

			if tt.wantCode != "" {
				var resp map[string]interface{}
				if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
					t.Fatalf("decode: %v", err)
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

func TestMilestoneDelete(t *testing.T) {
	milestoneID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		svcDelete  func(ctx context.Context, id uuid.UUID) error
		wantStatus int
		wantCode   string
	}{
		{
			name:    "success",
			idParam: milestoneID.String(),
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
			svc := &mockMilestoneService{deleteFn: tt.svcDelete}
			h := NewMilestoneHandler(svc, zeroCFSvc)

			req := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/milestones/%s", tt.idParam), nil)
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

// Compile-time check that mockMilestoneService satisfies the interface.
var _ service.MilestoneServicer = (*mockMilestoneService)(nil)
var _ = errors.New
