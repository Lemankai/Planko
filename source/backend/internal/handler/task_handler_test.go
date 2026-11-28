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
	"taskboard/internal/domain/ports"
	"taskboard/internal/service"
)

// mockTaskService implements service.TaskServicer for handler tests.
type mockTaskService struct {
	createFn            func(ctx context.Context, req service.CreateTaskRequest) (*models.Task, error)
	listFn              func(ctx context.Context, filter ports.TaskFilter) ([]models.Task, map[uuid.UUID]bool, int, error)
	getChildrenCountsFn func(ctx context.Context, parentIDs []uuid.UUID) (map[uuid.UUID]int, error)
	getByIDFn           func(ctx context.Context, id uuid.UUID) (*service.TaskDetail, error)
	updateFn            func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest) (*models.Task, error)
	deleteFn            func(ctx context.Context, id uuid.UUID) error
	getHistoryFn        func(ctx context.Context, taskID uuid.UUID) ([]models.TaskHistory, error)
	bulkCreateFn        func(ctx context.Context, reqs []service.CreateTaskRequest) []service.BulkTaskResult
	bulkUpdateFn        func(ctx context.Context, items []service.BulkUpdateItem) []service.BulkTaskResult
	addDependencyFn     func(ctx context.Context, taskID, dependsOnID uuid.UUID) error
	removeDependencyFn  func(ctx context.Context, taskID, dependsOnID uuid.UUID) error
}

func (m *mockTaskService) Create(ctx context.Context, req service.CreateTaskRequest) (*models.Task, error) {
	return m.createFn(ctx, req)
}

func (m *mockTaskService) List(ctx context.Context, filter ports.TaskFilter) ([]models.Task, map[uuid.UUID]bool, int, error) {
	if m.listFn != nil {
		return m.listFn(ctx, filter)
	}
	return nil, nil, 0, nil
}

func (m *mockTaskService) GetChildrenCounts(ctx context.Context, parentIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	if m.getChildrenCountsFn != nil {
		return m.getChildrenCountsFn(ctx, parentIDs)
	}
	return map[uuid.UUID]int{}, nil
}

func (m *mockTaskService) GetByID(ctx context.Context, id uuid.UUID) (*service.TaskDetail, error) {
	return m.getByIDFn(ctx, id)
}

func (m *mockTaskService) Update(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest) (*models.Task, error) {
	return m.updateFn(ctx, id, req)
}

func (m *mockTaskService) Delete(ctx context.Context, id uuid.UUID) error {
	return m.deleteFn(ctx, id)
}

func (m *mockTaskService) GetHistory(ctx context.Context, taskID uuid.UUID) ([]models.TaskHistory, error) {
	return m.getHistoryFn(ctx, taskID)
}

func (m *mockTaskService) BulkCreate(ctx context.Context, reqs []service.CreateTaskRequest) []service.BulkTaskResult {
	return m.bulkCreateFn(ctx, reqs)
}

func (m *mockTaskService) BulkUpdate(ctx context.Context, items []service.BulkUpdateItem) []service.BulkTaskResult {
	return m.bulkUpdateFn(ctx, items)
}

func (m *mockTaskService) GetByProjectAndNumber(ctx context.Context, projectID uuid.UUID, taskNumber int) (*service.TaskDetail, error) {
	return nil, domain.ErrNotFound
}

func (m *mockTaskService) AddDependency(ctx context.Context, taskID, dependsOnID uuid.UUID) error {
	if m.addDependencyFn != nil {
		return m.addDependencyFn(ctx, taskID, dependsOnID)
	}
	return nil
}

func (m *mockTaskService) RemoveDependency(ctx context.Context, taskID, dependsOnID uuid.UUID) error {
	if m.removeDependencyFn != nil {
		return m.removeDependencyFn(ctx, taskID, dependsOnID)
	}
	return nil
}

func (m *mockTaskService) GetTimeMinutesByIDs(ctx context.Context, taskIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	return map[uuid.UUID]int{}, nil
}

// makeTask returns a minimal valid task for use in tests.
func makeTask(projectID uuid.UUID) *models.Task {
	return &models.Task{
		ID:        uuid.New(),
		ProjectID: projectID,
		Title:     "Test Task",
		Status:    "todo",
		Priority:  "medium",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

func TestTaskCreate(t *testing.T) {
	projectID := uuid.New()

	tests := []struct {
		name       string
		body       string
		svcCreate  func(ctx context.Context, req service.CreateTaskRequest) (*models.Task, error)
		wantStatus int
		wantCode   string
	}{
		{
			name: "success",
			body: fmt.Sprintf(`{"title":"My Task","project_id":%q}`, projectID.String()),
			svcCreate: func(ctx context.Context, req service.CreateTaskRequest) (*models.Task, error) {
				return makeTask(projectID), nil
			},
			wantStatus: http.StatusCreated,
		},
		{
			name:       "missing_title",
			body:       fmt.Sprintf(`{"project_id":%q}`, projectID.String()),
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "missing_project_id",
			body:       `{"title":"My Task"}`,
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
			svc := &mockTaskService{createFn: tt.svcCreate}
			h := NewTaskHandler(svc, &mockLabelService{}, &mockProjectService{})

			req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()

			h.Create(rr, req)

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

func TestTaskList(t *testing.T) {
	projectID := uuid.New()

	t.Run("success", func(t *testing.T) {
		svc := &mockTaskService{
			listFn: func(ctx context.Context, filter ports.TaskFilter) ([]models.Task, map[uuid.UUID]bool, int, error) {
				return []models.Task{*makeTask(projectID)}, nil, 1, nil
			},
		}
		h := NewTaskHandler(svc, &mockLabelService{}, &mockProjectService{})

		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/tasks?project_id=%s", projectID), nil)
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
	})

	t.Run("missing_project_id", func(t *testing.T) {
		svc := &mockTaskService{}
		h := NewTaskHandler(svc, &mockLabelService{}, &mockProjectService{})

		req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks", nil)
		rr := httptest.NewRecorder()

		h.List(rr, req)

		if rr.Code != http.StatusBadRequest {
			t.Errorf("got status %d, want 400; body: %s", rr.Code, rr.Body.String())
		}

		var resp map[string]interface{}
		if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		errObj, ok := resp["error"].(map[string]interface{})
		if !ok {
			t.Fatalf("expected error object")
		}
		if errObj["code"] != "BAD_REQUEST" {
			t.Errorf("got code %q, want BAD_REQUEST", errObj["code"])
		}
	})

	t.Run("with_filters", func(t *testing.T) {
		var capturedFilter ports.TaskFilter
		svc := &mockTaskService{
			listFn: func(ctx context.Context, filter ports.TaskFilter) ([]models.Task, map[uuid.UUID]bool, int, error) {
				capturedFilter = filter
				return []models.Task{}, nil, 0, nil
			},
		}
		h := NewTaskHandler(svc, &mockLabelService{}, &mockProjectService{})

		req := httptest.NewRequest(http.MethodGet,
			fmt.Sprintf("/api/v1/tasks?project_id=%s&status=todo&priority=high", projectID), nil)
		rr := httptest.NewRecorder()

		h.List(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("got status %d, want 200; body: %s", rr.Code, rr.Body.String())
		}
		if capturedFilter.Status != "todo" {
			t.Errorf("expected status filter 'todo', got %q", capturedFilter.Status)
		}
		if capturedFilter.Priority != "high" {
			t.Errorf("expected priority filter 'high', got %q", capturedFilter.Priority)
		}
	})
}

func TestTaskGetByID(t *testing.T) {
	taskID := uuid.New()
	projectID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		svcGet     func(ctx context.Context, id uuid.UUID) (*service.TaskDetail, error)
		wantStatus int
		wantCode   string
		checkKeys  []string
	}{
		{
			name:    "success",
			idParam: taskID.String(),
			svcGet: func(ctx context.Context, id uuid.UUID) (*service.TaskDetail, error) {
				return &service.TaskDetail{
					Task:          *makeTask(projectID),
					Children:      []models.Task{},
					ChildrenCount: 0,
					Breadcrumbs:   []ports.BreadcrumbItem{},
					History:       []models.TaskHistory{},
				}, nil
			},
			wantStatus: http.StatusOK,
			checkKeys:  []string{"id", "children", "breadcrumbs", "history"},
		},
		{
			name:    "not_found",
			idParam: uuid.New().String(),
			svcGet: func(ctx context.Context, id uuid.UUID) (*service.TaskDetail, error) {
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
			svc := &mockTaskService{getByIDFn: tt.svcGet}
			h := NewTaskHandler(svc, &mockLabelService{}, &mockProjectService{})

			req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/tasks/%s", tt.idParam), nil)
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.GetByID(rr, req)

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

			for _, key := range tt.checkKeys {
				if _, ok := resp[key]; !ok {
					t.Errorf("expected key %q in response", key)
				}
			}
		})
	}
}

func TestTaskUpdate(t *testing.T) {
	taskID := uuid.New()
	projectID := uuid.New()

	tests := []struct {
		name       string
		body       string
		svcUpdate  func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest) (*models.Task, error)
		wantStatus int
		wantCode   string
	}{
		{
			name: "success",
			body: `{"title":"Updated Title"}`,
			svcUpdate: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest) (*models.Task, error) {
				t := makeTask(projectID)
				t.Title = "Updated Title"
				return t, nil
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
			body: `{"title":"X"}`,
			svcUpdate: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest) (*models.Task, error) {
				return nil, domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockTaskService{updateFn: tt.svcUpdate}
			h := NewTaskHandler(svc, &mockLabelService{}, &mockProjectService{})

			req := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/tasks/%s", taskID), strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withChiID(req, "id", taskID.String())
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

func TestTaskDelete(t *testing.T) {
	taskID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		svcDelete  func(ctx context.Context, id uuid.UUID) error
		wantStatus int
		wantCode   string
	}{
		{
			name:    "success",
			idParam: taskID.String(),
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
			svc := &mockTaskService{deleteFn: tt.svcDelete}
			h := NewTaskHandler(svc, &mockLabelService{}, &mockProjectService{})

			req := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/tasks/%s", tt.idParam), nil)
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

func TestTaskGetHistory(t *testing.T) {
	taskID := uuid.New()

	t.Run("success", func(t *testing.T) {
		svc := &mockTaskService{
			getHistoryFn: func(ctx context.Context, id uuid.UUID) ([]models.TaskHistory, error) {
				old := "todo"
				newVal := "in_progress"
				return []models.TaskHistory{
					{
						ID:        uuid.New(),
						TaskID:    taskID,
						FieldName: "status",
						OldValue:  &old,
						NewValue:  &newVal,
						ChangedBy: "user",
						CreatedAt: time.Now(),
					},
				}, nil
			},
		}
		h := NewTaskHandler(svc, &mockLabelService{}, &mockProjectService{})

		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/tasks/%s/history", taskID), nil)
		req = withChiID(req, "id", taskID.String())
		rr := httptest.NewRecorder()

		h.GetHistory(rr, req)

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
		data, ok := resp["data"].([]interface{})
		if !ok {
			t.Fatalf("expected data to be array, got %T", resp["data"])
		}
		if len(data) != 1 {
			t.Errorf("expected 1 history entry, got %d", len(data))
		}
	})

	t.Run("invalid_uuid", func(t *testing.T) {
		svc := &mockTaskService{}
		h := NewTaskHandler(svc, &mockLabelService{}, &mockProjectService{})

		req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/not-a-uuid/history", nil)
		req = withChiID(req, "id", "not-a-uuid")
		rr := httptest.NewRecorder()

		h.GetHistory(rr, req)

		if rr.Code != http.StatusBadRequest {
			t.Errorf("got status %d, want 400", rr.Code)
		}
	})
}
