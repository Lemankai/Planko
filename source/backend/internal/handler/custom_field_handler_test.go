package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	mw "taskboard/internal/middleware"
	"taskboard/internal/service"
)

// mockCustomFieldService implements service.CustomFieldServicer for handler tests.
type mockCustomFieldService struct {
	createDefinitionFn       func(ctx context.Context, projectID uuid.UUID, name, fieldType, entityType string, options []byte, sortOrder int, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error)
	listDefinitionsFn        func(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error)
	getDefinitionFn          func(ctx context.Context, id uuid.UUID) (*models.CustomFieldDefinition, error)
	updateDefinitionFn       func(ctx context.Context, id uuid.UUID, name *string, sortOrder *int, options []byte, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error)
	deleteDefinitionFn       func(ctx context.Context, id uuid.UUID) error
	setValuesFn              func(ctx context.Context, taskID uuid.UUID, items []service.SetValueItem) error
	getValuesByTaskIDFn      func(ctx context.Context, taskID uuid.UUID) ([]models.CustomFieldValue, error)
	setMilestoneValuesFn     func(ctx context.Context, milestoneID uuid.UUID, items []service.SetValueItem) error
	getValuesByMilestoneIDFn func(ctx context.Context, milestoneID uuid.UUID) ([]models.MilestoneCFValue, error)
	listDiffVersionsFn       func(ctx context.Context, taskID, fieldID uuid.UUID) ([]models.DiffVersion, error)
	getDiffVersionFn         func(ctx context.Context, taskID, fieldID, versionID uuid.UUID) (*models.DiffVersion, error)
	restoreDiffVersionFn     func(ctx context.Context, taskID, fieldID, versionID uuid.UUID) (*models.DiffVersion, error)
}

func (m *mockCustomFieldService) CreateDefinition(ctx context.Context, projectID uuid.UUID, name, fieldType, entityType string, options []byte, sortOrder int, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error) {
	if m.createDefinitionFn != nil {
		return m.createDefinitionFn(ctx, projectID, name, fieldType, entityType, options, sortOrder, copyCheckedByDefault)
	}
	return &models.CustomFieldDefinition{ID: uuid.New(), ProjectID: projectID, Name: name, FieldType: fieldType, EntityType: entityType}, nil
}
func (m *mockCustomFieldService) ListDefinitions(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
	if m.listDefinitionsFn != nil {
		return m.listDefinitionsFn(ctx, projectID, entityType)
	}
	return []models.CustomFieldDefinition{}, nil
}
func (m *mockCustomFieldService) GetDefinition(ctx context.Context, id uuid.UUID) (*models.CustomFieldDefinition, error) {
	if m.getDefinitionFn != nil {
		return m.getDefinitionFn(ctx, id)
	}
	return nil, domain.ErrNotFound
}
func (m *mockCustomFieldService) UpdateDefinition(ctx context.Context, id uuid.UUID, name *string, sortOrder *int, options []byte, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error) {
	if m.updateDefinitionFn != nil {
		return m.updateDefinitionFn(ctx, id, name, sortOrder, options, copyCheckedByDefault)
	}
	return nil, domain.ErrNotFound
}
func (m *mockCustomFieldService) DeleteDefinition(ctx context.Context, id uuid.UUID) error {
	if m.deleteDefinitionFn != nil {
		return m.deleteDefinitionFn(ctx, id)
	}
	return nil
}
func (m *mockCustomFieldService) SetValues(ctx context.Context, taskID uuid.UUID, items []service.SetValueItem) error {
	if m.setValuesFn != nil {
		return m.setValuesFn(ctx, taskID, items)
	}
	return nil
}
func (m *mockCustomFieldService) GetValuesByTaskID(ctx context.Context, taskID uuid.UUID) ([]models.CustomFieldValue, error) {
	if m.getValuesByTaskIDFn != nil {
		return m.getValuesByTaskIDFn(ctx, taskID)
	}
	return []models.CustomFieldValue{}, nil
}
func (m *mockCustomFieldService) SetMilestoneValues(ctx context.Context, milestoneID uuid.UUID, items []service.SetValueItem) error {
	if m.setMilestoneValuesFn != nil {
		return m.setMilestoneValuesFn(ctx, milestoneID, items)
	}
	return nil
}
func (m *mockCustomFieldService) GetValuesByMilestoneID(ctx context.Context, milestoneID uuid.UUID) ([]models.MilestoneCFValue, error) {
	if m.getValuesByMilestoneIDFn != nil {
		return m.getValuesByMilestoneIDFn(ctx, milestoneID)
	}
	return []models.MilestoneCFValue{}, nil
}
func (m *mockCustomFieldService) CopyDefinitionsFromProject(ctx context.Context, targetProjectID, sourceProjectID uuid.UUID) ([]models.CustomFieldDefinition, error) {
	return []models.CustomFieldDefinition{}, nil
}
func (m *mockCustomFieldService) ListDiffVersions(ctx context.Context, taskID, fieldID uuid.UUID) ([]models.DiffVersion, error) {
	if m.listDiffVersionsFn != nil {
		return m.listDiffVersionsFn(ctx, taskID, fieldID)
	}
	return []models.DiffVersion{}, nil
}
func (m *mockCustomFieldService) GetDiffVersion(ctx context.Context, taskID, fieldID, versionID uuid.UUID) (*models.DiffVersion, error) {
	if m.getDiffVersionFn != nil {
		return m.getDiffVersionFn(ctx, taskID, fieldID, versionID)
	}
	return nil, domain.ErrNotFound
}
func (m *mockCustomFieldService) RestoreDiffVersion(ctx context.Context, taskID, fieldID, versionID uuid.UUID) (*models.DiffVersion, error) {
	if m.restoreDiffVersionFn != nil {
		return m.restoreDiffVersionFn(ctx, taskID, fieldID, versionID)
	}
	return nil, domain.ErrNotFound
}

// alwaysRejectValidator always returns an error — test routes bypass auth by injecting context.
type alwaysRejectValidator struct{}

func (alwaysRejectValidator) ValidateToken(_ context.Context, _ string) (*models.APIToken, error) {
	return nil, domain.ErrTokenNotFound
}

// buildAuthedRouter wraps a handler func inside a chi router with auth middleware.
// Uses a stub validator that rejects all X-API-Key values (tests inject context directly).
func buildAuthedRouter(pattern, method string, hfn http.HandlerFunc) http.Handler {
	r := chi.NewRouter()
	r.Use(mw.AuthMiddleware(alwaysRejectValidator{}, "test-jwt-secret"))
	r.Method(method, pattern, hfn)
	return r
}

func TestCustomFieldCreate(t *testing.T) {
	projectID := uuid.New()

	tests := []struct {
		name       string
		projectID  string
		body       string
		svcFn      func(ctx context.Context, pid uuid.UUID, name, fieldType, entityType string, options []byte, sortOrder int, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error)
		wantStatus int
		wantCode   string
	}{
		{
			name:      "success",
			projectID: projectID.String(),
			body:      `{"name":"Priority","field_type":"select","options":["low","high"]}`,
			svcFn: func(ctx context.Context, pid uuid.UUID, name, fieldType, entityType string, options []byte, sortOrder int, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error) {
				return &models.CustomFieldDefinition{ID: uuid.New(), ProjectID: pid, Name: name, FieldType: fieldType}, nil
			},
			wantStatus: http.StatusCreated,
		},
		{
			name:       "missing_name",
			projectID:  projectID.String(),
			body:       `{"field_type":"text"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing_field_type",
			projectID:  projectID.String(),
			body:       `{"name":"Priority"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:      "invalid_field_type",
			projectID: projectID.String(),
			body:      `{"name":"Priority","field_type":"bad_type"}`,
			svcFn: func(ctx context.Context, pid uuid.UUID, name, fieldType, entityType string, options []byte, sortOrder int, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error) {
				return nil, fmt.Errorf("%w: invalid field_type %q", domain.ErrConflict, fieldType)
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "invalid_project_uuid",
			projectID:  "not-a-uuid",
			body:       `{"name":"P","field_type":"text"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockCustomFieldService{createDefinitionFn: tt.svcFn}
			h := NewCustomFieldHandler(svc)

			req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/projects/%s/custom-fields", tt.projectID), strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withChiID(req, "id", tt.projectID)
			rr := httptest.NewRecorder()

			h.Create(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}
			if tt.wantCode != "" {
				var resp map[string]interface{}
				if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
					t.Fatalf("decode error: %v", err)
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

func TestCustomFieldCreate_Unauthorized(t *testing.T) {
	projectID := uuid.New()
	svc := &mockCustomFieldService{}
	h := NewCustomFieldHandler(svc)

	router := buildAuthedRouter(
		fmt.Sprintf("/api/v1/projects/%s/custom-fields", projectID),
		http.MethodPost,
		h.Create,
	)

	// Request with no auth header — should return 401.
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/projects/%s/custom-fields", projectID),
		strings.NewReader(`{"name":"P","field_type":"text"}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("got status %d, want 401; body: %s", rr.Code, rr.Body.String())
	}
}

func TestCustomFieldList(t *testing.T) {
	projectID := uuid.New()

	tests := []struct {
		name       string
		projectID  string
		svcFn      func(ctx context.Context, pid uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error)
		wantStatus int
	}{
		{
			name:      "success_with_results",
			projectID: projectID.String(),
			svcFn: func(ctx context.Context, pid uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
				return []models.CustomFieldDefinition{
					{ID: uuid.New(), ProjectID: pid, Name: "Priority", FieldType: "text"},
				}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:      "empty_returns_array",
			projectID: projectID.String(),
			svcFn: func(ctx context.Context, pid uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
				return nil, nil // nil returned by repo — handler should return []
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "invalid_project_uuid",
			projectID:  "not-a-uuid",
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockCustomFieldService{listDefinitionsFn: tt.svcFn}
			h := NewCustomFieldHandler(svc)

			req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/projects/%s/custom-fields", tt.projectID), nil)
			req = withChiID(req, "id", tt.projectID)
			rr := httptest.NewRecorder()

			h.ListForProject(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}
		})
	}
}

func TestCustomFieldListForProjectEntityType(t *testing.T) {
	projectID := uuid.New()

	tests := []struct {
		name           string
		queryParam     string
		wantEntityType string
	}{
		{
			name:           "no_query_param",
			queryParam:     "",
			wantEntityType: "",
		},
		{
			name:           "entity_type_milestone",
			queryParam:     "?entity_type=milestone",
			wantEntityType: "milestone",
		},
		{
			name:           "entity_type_task",
			queryParam:     "?entity_type=task",
			wantEntityType: "task",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var capturedEntityType string
			svc := &mockCustomFieldService{
				listDefinitionsFn: func(ctx context.Context, pid uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
					capturedEntityType = entityType
					return []models.CustomFieldDefinition{}, nil
				},
			}
			h := NewCustomFieldHandler(svc)

			url := fmt.Sprintf("/api/v1/projects/%s/custom-fields%s", projectID, tt.queryParam)
			req := httptest.NewRequest(http.MethodGet, url, nil)
			req = withChiID(req, "id", projectID.String())
			rr := httptest.NewRecorder()

			h.ListForProject(rr, req)

			if rr.Code != http.StatusOK {
				t.Errorf("got status %d, want 200; body: %s", rr.Code, rr.Body.String())
			}
			if capturedEntityType != tt.wantEntityType {
				t.Errorf("got entityType %q, want %q", capturedEntityType, tt.wantEntityType)
			}
		})
	}
}

func TestCustomFieldCreateEntityType(t *testing.T) {
	projectID := uuid.New()

	tests := []struct {
		name           string
		body           string
		wantEntityType string
	}{
		{
			name:           "no_entity_type",
			body:           `{"name":"Owner","field_type":"text"}`,
			wantEntityType: "",
		},
		{
			name:           "entity_type_milestone",
			body:           `{"name":"Owner","field_type":"text","entity_type":"milestone"}`,
			wantEntityType: "milestone",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var capturedEntityType string
			svc := &mockCustomFieldService{
				createDefinitionFn: func(ctx context.Context, pid uuid.UUID, name, fieldType, entityType string, options []byte, sortOrder int, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error) {
					capturedEntityType = entityType
					return &models.CustomFieldDefinition{ID: uuid.New(), ProjectID: pid, Name: name, FieldType: fieldType, EntityType: entityType}, nil
				},
			}
			h := NewCustomFieldHandler(svc)

			req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/projects/%s/custom-fields", projectID), strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withChiID(req, "id", projectID.String())
			rr := httptest.NewRecorder()

			h.Create(rr, req)

			if rr.Code != http.StatusCreated {
				t.Errorf("got status %d, want 201; body: %s", rr.Code, rr.Body.String())
			}
			if capturedEntityType != tt.wantEntityType {
				t.Errorf("got entityType %q, want %q", capturedEntityType, tt.wantEntityType)
			}
		})
	}
}

func TestCustomFieldUpdate(t *testing.T) {
	fieldID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		body       string
		svcFn      func(ctx context.Context, id uuid.UUID, name *string, sortOrder *int, options []byte, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error)
		wantStatus int
		wantCode   string
	}{
		{
			name:    "success",
			idParam: fieldID.String(),
			body:    `{"name":"Updated"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, name *string, sortOrder *int, options []byte, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error) {
				return &models.CustomFieldDefinition{ID: id, Name: "Updated", FieldType: "text"}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:    "not_found",
			idParam: uuid.New().String(),
			body:    `{"name":"X"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, name *string, sortOrder *int, options []byte, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error) {
				return nil, domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:    "field_type_immutable",
			idParam: fieldID.String(),
			body:    `{"field_type":"number"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, name *string, sortOrder *int, options []byte, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error) {
				return nil, domain.ErrFieldTypeImmutable
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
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
			svc := &mockCustomFieldService{updateDefinitionFn: tt.svcFn}
			h := NewCustomFieldHandler(svc)

			req := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/custom-fields/%s", tt.idParam), strings.NewReader(tt.body))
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
					t.Fatalf("decode error: %v", err)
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

func TestCustomFieldDelete(t *testing.T) {
	fieldID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		svcFn      func(ctx context.Context, id uuid.UUID) error
		wantStatus int
		wantCode   string
	}{
		{
			name:    "success",
			idParam: fieldID.String(),
			svcFn: func(ctx context.Context, id uuid.UUID) error {
				return nil
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name:    "not_found",
			idParam: uuid.New().String(),
			svcFn: func(ctx context.Context, id uuid.UUID) error {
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
			svc := &mockCustomFieldService{deleteDefinitionFn: tt.svcFn}
			h := NewCustomFieldHandler(svc)

			req := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/custom-fields/%s", tt.idParam), nil)
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.Delete(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}
			if tt.wantCode != "" {
				var resp map[string]interface{}
				if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
					t.Fatalf("decode error: %v", err)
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

func TestSetCustomFieldValues(t *testing.T) {
	taskID := uuid.New()
	fieldID := uuid.New()

	tests := []struct {
		name         string
		idParam      string
		body         string
		svcFn        func(ctx context.Context, tID uuid.UUID, items []service.SetValueItem) error
		wantStatus   int
		wantCode     string
		checkDetails bool
	}{
		{
			name:    "success",
			idParam: taskID.String(),
			body:    fmt.Sprintf(`[{"field_id":%q,"value":"high"}]`, fieldID.String()),
			svcFn: func(ctx context.Context, tID uuid.UUID, items []service.SetValueItem) error {
				return nil
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name:    "validation_error_422_with_details",
			idParam: taskID.String(),
			body:    fmt.Sprintf(`[{"field_id":%q,"value":"bad"}]`, fieldID.String()),
			svcFn: func(ctx context.Context, tID uuid.UUID, items []service.SetValueItem) error {
				return &service.ValidationErrors{
					Errors: []service.FieldValidationError{
						{FieldID: fieldID.String(), Message: "value is not valid"},
					},
				}
			},
			wantStatus:   http.StatusUnprocessableEntity,
			wantCode:     "VALIDATION_ERROR",
			checkDetails: true,
		},
		{
			name:    "not_found",
			idParam: taskID.String(),
			body:    fmt.Sprintf(`[{"field_id":%q,"value":"x"}]`, fieldID.String()),
			svcFn: func(ctx context.Context, tID uuid.UUID, items []service.SetValueItem) error {
				return domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:       "invalid_task_uuid",
			idParam:    "not-a-uuid",
			body:       `[]`,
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
			svc := &mockCustomFieldService{setValuesFn: tt.svcFn}
			h := NewCustomFieldHandler(svc)

			req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/v1/tasks/%s/custom-fields", tt.idParam), strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.SetValues(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}
			if tt.wantCode != "" {
				var resp map[string]interface{}
				if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
					t.Fatalf("decode error: %v", err)
				}
				errObj, ok := resp["error"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected error object, got: %v", resp)
				}
				if errObj["code"] != tt.wantCode {
					t.Errorf("got error code %q, want %q", errObj["code"], tt.wantCode)
				}
				if tt.checkDetails {
					details, ok := errObj["details"].([]interface{})
					if !ok || len(details) == 0 {
						t.Error("expected non-empty details array in validation error response")
					}
				}
			}
		})
	}
}

func TestSetCustomFieldValues_Unauthorized(t *testing.T) {
	taskID := uuid.New()
	svc := &mockCustomFieldService{}
	h := NewCustomFieldHandler(svc)

	router := buildAuthedRouter(
		fmt.Sprintf("/api/v1/tasks/%s/custom-fields", taskID),
		http.MethodPut,
		h.SetValues,
	)

	// Request with no auth — should return 401.
	req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/v1/tasks/%s/custom-fields", taskID),
		strings.NewReader(`[]`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("got status %d, want 401; body: %s", rr.Code, rr.Body.String())
	}
}

// withChiParams injects multiple chi URL params into a request context.
func withChiParams(req *http.Request, params map[string]string) *http.Request {
	rctx := chi.NewRouteContext()
	for k, v := range params {
		rctx.URLParams.Add(k, v)
	}
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func TestListDiffVersions(t *testing.T) {
	taskID := uuid.New()
	fieldID := uuid.New()
	versionID := uuid.New()

	tests := []struct {
		name       string
		taskParam  string
		fieldParam string
		svcFn      func(ctx context.Context, tID, fID uuid.UUID) ([]models.DiffVersion, error)
		wantStatus int
	}{
		{
			name:       "success",
			taskParam:  taskID.String(),
			fieldParam: fieldID.String(),
			svcFn: func(ctx context.Context, tID, fID uuid.UUID) ([]models.DiffVersion, error) {
				return []models.DiffVersion{{ID: versionID, VersionNumber: 1, CreatedBy: "api"}}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "not_found",
			taskParam:  taskID.String(),
			fieldParam: fieldID.String(),
			svcFn: func(ctx context.Context, tID, fID uuid.UUID) ([]models.DiffVersion, error) {
				return nil, domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "invalid_task_uuid",
			taskParam:  "not-a-uuid",
			fieldParam: fieldID.String(),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid_field_uuid",
			taskParam:  taskID.String(),
			fieldParam: "not-a-uuid",
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockCustomFieldService{listDiffVersionsFn: tt.svcFn}
			h := NewCustomFieldHandler(svc)

			req := httptest.NewRequest(http.MethodGet,
				fmt.Sprintf("/api/v1/tasks/%s/custom-fields/%s/diff-versions", tt.taskParam, tt.fieldParam), nil)
			req = withChiParams(req, map[string]string{"id": tt.taskParam, "fieldId": tt.fieldParam})
			rr := httptest.NewRecorder()

			h.ListDiffVersions(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}
		})
	}
}

func TestGetDiffVersion(t *testing.T) {
	taskID := uuid.New()
	fieldID := uuid.New()
	versionID := uuid.New()

	tests := []struct {
		name         string
		versionParam string
		svcFn        func(ctx context.Context, tID, fID, vID uuid.UUID) (*models.DiffVersion, error)
		wantStatus   int
	}{
		{
			name:         "success",
			versionParam: versionID.String(),
			svcFn: func(ctx context.Context, tID, fID, vID uuid.UUID) (*models.DiffVersion, error) {
				return &models.DiffVersion{ID: vID, VersionNumber: 1, Content: "diff content", CreatedBy: "api"}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:         "not_found",
			versionParam: versionID.String(),
			svcFn: func(ctx context.Context, tID, fID, vID uuid.UUID) (*models.DiffVersion, error) {
				return nil, domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name:         "invalid_version_uuid",
			versionParam: "not-a-uuid",
			wantStatus:   http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockCustomFieldService{getDiffVersionFn: tt.svcFn}
			h := NewCustomFieldHandler(svc)

			req := httptest.NewRequest(http.MethodGet,
				fmt.Sprintf("/api/v1/tasks/%s/custom-fields/%s/diff-versions/%s", taskID, fieldID, tt.versionParam), nil)
			req = withChiParams(req, map[string]string{
				"id":        taskID.String(),
				"fieldId":   fieldID.String(),
				"versionId": tt.versionParam,
			})
			rr := httptest.NewRecorder()

			h.GetDiffVersion(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}
		})
	}
}

func TestRestoreDiffVersion(t *testing.T) {
	taskID := uuid.New()
	fieldID := uuid.New()
	versionID := uuid.New()
	newVersionID := uuid.New()

	tests := []struct {
		name       string
		body       string
		svcFn      func(ctx context.Context, tID, fID, vID uuid.UUID) (*models.DiffVersion, error)
		wantStatus int
	}{
		{
			name: "success",
			body: fmt.Sprintf(`{"version_id":%q}`, versionID.String()),
			svcFn: func(ctx context.Context, tID, fID, vID uuid.UUID) (*models.DiffVersion, error) {
				return &models.DiffVersion{ID: newVersionID, VersionNumber: 3, Content: "restored", CreatedBy: "api"}, nil
			},
			wantStatus: http.StatusCreated,
		},
		{
			name: "not_found",
			body: fmt.Sprintf(`{"version_id":%q}`, versionID.String()),
			svcFn: func(ctx context.Context, tID, fID, vID uuid.UUID) (*models.DiffVersion, error) {
				return nil, domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "missing_version_id",
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid_version_id_uuid",
			body:       `{"version_id":"not-a-uuid"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid_body",
			body:       `{invalid`,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockCustomFieldService{restoreDiffVersionFn: tt.svcFn}
			h := NewCustomFieldHandler(svc)

			req := httptest.NewRequest(http.MethodPost,
				fmt.Sprintf("/api/v1/tasks/%s/custom-fields/%s/diff-versions/restore", taskID, fieldID),
				strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withChiParams(req, map[string]string{"id": taskID.String(), "fieldId": fieldID.String()})
			rr := httptest.NewRecorder()

			h.RestoreDiffVersion(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}
		})
	}
}

// Compile-time check that mockCustomFieldService satisfies the interface.
var _ service.CustomFieldServicer = (*mockCustomFieldService)(nil)
