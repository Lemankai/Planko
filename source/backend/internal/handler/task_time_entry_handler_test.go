package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
	"taskboard/internal/middleware"
	"taskboard/internal/service"
)

// buildMockTimeEntrySvc builds a TaskTimeEntryService using mocks — we need the real service type
// so the handler can use it. We use a helper that creates the service with mock repos.
// Since TaskTimeEntryService is a concrete struct (not interface), we use it directly.

// makeTimeEntryService creates a TaskTimeEntryService with injected mock repos.
func makeTimeEntryService(
	createFn func(ctx context.Context, entry *models.TaskTimeEntry) error,
	getByIDFn func(ctx context.Context, id uuid.UUID) (*models.TaskTimeEntry, error),
	listByTaskFn func(ctx context.Context, taskID uuid.UUID) ([]models.TaskTimeEntry, error),
	sumFn func(ctx context.Context, taskID uuid.UUID) (int, error),
	updateFn func(ctx context.Context, id uuid.UUID, durationMinutes int, note string) error,
	deleteFn func(ctx context.Context, id uuid.UUID) error,
	taskGetByIDFn func(ctx context.Context, id uuid.UUID) (*models.Task, error),
) *service.TaskTimeEntryService {
	repo := &mockTimeEntryRepoH{
		createFn:     createFn,
		getByIDFn:    getByIDFn,
		listByTaskFn: listByTaskFn,
		sumFn:        sumFn,
		updateFn:     updateFn,
		deleteFn:     deleteFn,
	}
	taskRepo := &mockTaskRepoH{getByIDFn: taskGetByIDFn}
	return service.NewTaskTimeEntryService(repo, taskRepo)
}

// mockTimeEntryRepoH implements ports.TaskTimeEntryRepository for handler tests.
type mockTimeEntryRepoH struct {
	createFn     func(ctx context.Context, entry *models.TaskTimeEntry) error
	getByIDFn    func(ctx context.Context, id uuid.UUID) (*models.TaskTimeEntry, error)
	listByTaskFn func(ctx context.Context, taskID uuid.UUID) ([]models.TaskTimeEntry, error)
	sumFn        func(ctx context.Context, taskID uuid.UUID) (int, error)
	updateFn     func(ctx context.Context, id uuid.UUID, durationMinutes int, note string) error
	deleteFn     func(ctx context.Context, id uuid.UUID) error
}

func (m *mockTimeEntryRepoH) Create(ctx context.Context, entry *models.TaskTimeEntry) error {
	if m.createFn != nil {
		return m.createFn(ctx, entry)
	}
	return nil
}
func (m *mockTimeEntryRepoH) GetByID(ctx context.Context, id uuid.UUID) (*models.TaskTimeEntry, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, domain.ErrNotFound
}
func (m *mockTimeEntryRepoH) ListByTask(ctx context.Context, taskID uuid.UUID) ([]models.TaskTimeEntry, error) {
	if m.listByTaskFn != nil {
		return m.listByTaskFn(ctx, taskID)
	}
	return []models.TaskTimeEntry{}, nil
}
func (m *mockTimeEntryRepoH) SumMinutesByTask(ctx context.Context, taskID uuid.UUID) (int, error) {
	if m.sumFn != nil {
		return m.sumFn(ctx, taskID)
	}
	return 0, nil
}
func (m *mockTimeEntryRepoH) SumMinutesByTaskIDs(ctx context.Context, taskIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	return map[uuid.UUID]int{}, nil
}
func (m *mockTimeEntryRepoH) Update(ctx context.Context, id uuid.UUID, durationMinutes int, note string) error {
	if m.updateFn != nil {
		return m.updateFn(ctx, id, durationMinutes, note)
	}
	return nil
}
func (m *mockTimeEntryRepoH) Delete(ctx context.Context, id uuid.UUID) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}
func (m *mockTimeEntryRepoH) CreateAutoEntryIfNotExists(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
	return true, nil
}

// mockTaskRepoH implements a minimal ports.TaskRepository for handler tests.
type mockTaskRepoH struct {
	getByIDFn func(ctx context.Context, id uuid.UUID) (*models.Task, error)
}

func (m *mockTaskRepoH) Create(ctx context.Context, t *models.Task) error { return nil }
func (m *mockTaskRepoH) List(ctx context.Context, filter ports.TaskFilter) ([]models.Task, map[uuid.UUID]bool, int, error) {
	return nil, nil, 0, nil
}
func (m *mockTaskRepoH) GetByID(ctx context.Context, id uuid.UUID) (*models.Task, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return &models.Task{ID: id}, nil
}
func (m *mockTaskRepoH) GetByProjectAndNumber(ctx context.Context, projectID uuid.UUID, taskNumber int) (*models.Task, error) {
	return nil, domain.ErrNotFound
}
func (m *mockTaskRepoH) Update(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest) error {
	return nil
}
func (m *mockTaskRepoH) Delete(ctx context.Context, id uuid.UUID) error { return nil }
func (m *mockTaskRepoH) GetChildren(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error) {
	return nil, 0, nil
}
func (m *mockTaskRepoH) GetChildrenCounts(ctx context.Context, parentIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	return map[uuid.UUID]int{}, nil
}
func (m *mockTaskRepoH) GetBreadcrumbs(ctx context.Context, taskID uuid.UUID) ([]ports.BreadcrumbItem, error) {
	return nil, nil
}
func (m *mockTaskRepoH) GetHistory(ctx context.Context, taskID uuid.UUID, limit int) ([]models.TaskHistory, error) {
	return nil, nil
}
func (m *mockTaskRepoH) CreateHistoryBatch(ctx context.Context, tx *sqlx.Tx, history []models.TaskHistory) error {
	return nil
}
func (m *mockTaskRepoH) UpdateWithHistory(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
	return nil, nil
}
func (m *mockTaskRepoH) GetLastStatusEntry(ctx context.Context, taskID uuid.UUID, status string) (*time.Time, error) {
	return nil, domain.ErrNotFound
}

// withChiParam creates a request with a chi URL param set.
func withTimeEntryChiParam(r *http.Request, key, val string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, val)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

// authContext returns context with changed_by=api (simulates authenticated request).
func timeEntryAuthContext(r *http.Request) *http.Request {
	ctx := middleware.SetChangedBy(r.Context(), "api")
	return r.WithContext(ctx)
}

// TestTimeEntryHandler_Add_HappyPath verifies POST /tasks/{id}/time-entries returns 201.
func TestTimeEntryHandler_Add_HappyPath(t *testing.T) {
	taskID := uuid.New()
	entryID := uuid.New()

	svc := makeTimeEntryService(
		func(ctx context.Context, entry *models.TaskTimeEntry) error {
			entry.ID = entryID
			return nil
		},
		nil, nil, nil, nil, nil,
		func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return &models.Task{ID: id}, nil
		},
	)

	h := NewTaskTimeEntryHandler(svc)

	body := `{"duration_minutes":60,"note":"test note"}`
	r := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/"+taskID.String()+"/time-entries", bytes.NewBufferString(body))
	r.Header.Set("Content-Type", "application/json")
	r = withTimeEntryChiParam(r, "id", taskID.String())
	r = timeEntryAuthContext(r)

	w := httptest.NewRecorder()
	h.Add(w, r)

	if w.Code != http.StatusCreated {
		t.Errorf("status = %d, want 201; body: %s", w.Code, w.Body.String())
	}
}

// TestTimeEntryHandler_Add_InvalidDuration verifies POST with duration_minutes=0 returns 400.
func TestTimeEntryHandler_Add_InvalidDuration(t *testing.T) {
	taskID := uuid.New()

	svc := makeTimeEntryService(nil, nil, nil, nil, nil, nil,
		func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return &models.Task{ID: id}, nil
		},
	)

	h := NewTaskTimeEntryHandler(svc)

	body := `{"duration_minutes":0}`
	r := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(body))
	r.Header.Set("Content-Type", "application/json")
	r = withTimeEntryChiParam(r, "id", taskID.String())
	r = timeEntryAuthContext(r)

	w := httptest.NewRecorder()
	h.Add(w, r)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body: %s", w.Code, w.Body.String())
	}
}

// TestTimeEntryHandler_List_HappyPath verifies GET /tasks/{id}/time-entries returns 200.
func TestTimeEntryHandler_List_HappyPath(t *testing.T) {
	taskID := uuid.New()

	svc := makeTimeEntryService(nil, nil,
		func(ctx context.Context, tid uuid.UUID) ([]models.TaskTimeEntry, error) {
			return []models.TaskTimeEntry{{ID: uuid.New(), TaskID: taskID, DurationMinutes: 30}}, nil
		},
		func(ctx context.Context, tid uuid.UUID) (int, error) {
			return 30, nil
		},
		nil, nil, nil,
	)

	h := NewTaskTimeEntryHandler(svc)

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r = withTimeEntryChiParam(r, "id", taskID.String())
	r = timeEntryAuthContext(r)

	w := httptest.NewRecorder()
	h.List(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200; body: %s", w.Code, w.Body.String())
	}

	var summary models.TaskTimeSummary
	if err := json.Unmarshal(w.Body.Bytes(), &summary); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if summary.TotalMinutes != 30 {
		t.Errorf("TotalMinutes = %d, want 30", summary.TotalMinutes)
	}
}

// TestTimeEntryHandler_Update_AutoEntry verifies PATCH on auto entry returns 422.
func TestTimeEntryHandler_Update_AutoEntry(t *testing.T) {
	entryID := uuid.New()
	taskID := uuid.New()

	autoEntry := &models.TaskTimeEntry{
		ID:              entryID,
		TaskID:          taskID,
		DurationMinutes: 60,
		Source:          models.TimeEntrySourceAutoDev,
	}

	svc := makeTimeEntryService(nil,
		func(ctx context.Context, id uuid.UUID) (*models.TaskTimeEntry, error) {
			return autoEntry, nil
		},
		nil, nil,
		func(ctx context.Context, id uuid.UUID, durationMinutes int, note string) error {
			return domain.ErrInvalidOperation
		},
		nil, nil,
	)

	h := NewTaskTimeEntryHandler(svc)

	body := `{"duration_minutes":90}`
	r := httptest.NewRequest(http.MethodPatch, "/", bytes.NewBufferString(body))
	r.Header.Set("Content-Type", "application/json")
	r = withTimeEntryChiParam(r, "id", entryID.String())
	r = timeEntryAuthContext(r)

	w := httptest.NewRecorder()
	h.Update(w, r)

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422; body: %s", w.Code, w.Body.String())
	}
}

// TestTimeEntryHandler_Delete_AutoEntry verifies DELETE on auto entry returns 422.
func TestTimeEntryHandler_Delete_AutoEntry(t *testing.T) {
	entryID := uuid.New()
	taskID := uuid.New()

	autoEntry := &models.TaskTimeEntry{
		ID:              entryID,
		TaskID:          taskID,
		DurationMinutes: 60,
		Source:          models.TimeEntrySourceAutoDev,
	}

	svc := makeTimeEntryService(nil,
		func(ctx context.Context, id uuid.UUID) (*models.TaskTimeEntry, error) {
			return autoEntry, nil
		},
		nil, nil, nil,
		func(ctx context.Context, id uuid.UUID) error {
			return domain.ErrInvalidOperation
		},
		nil,
	)

	h := NewTaskTimeEntryHandler(svc)

	r := httptest.NewRequest(http.MethodDelete, "/", nil)
	r = withTimeEntryChiParam(r, "id", entryID.String())
	r = timeEntryAuthContext(r)

	w := httptest.NewRecorder()
	h.Delete(w, r)

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422; body: %s", w.Code, w.Body.String())
	}
}

// TestTimeEntryHandler_Delete_Manual verifies DELETE on manual entry returns 204.
func TestTimeEntryHandler_Delete_Manual(t *testing.T) {
	entryID := uuid.New()
	taskID := uuid.New()

	manualEntry := &models.TaskTimeEntry{
		ID:              entryID,
		TaskID:          taskID,
		DurationMinutes: 60,
		Source:          models.TimeEntrySourceManual,
	}

	svc := makeTimeEntryService(nil,
		func(ctx context.Context, id uuid.UUID) (*models.TaskTimeEntry, error) {
			return manualEntry, nil
		},
		nil, nil, nil,
		func(ctx context.Context, id uuid.UUID) error {
			return nil
		},
		nil,
	)

	h := NewTaskTimeEntryHandler(svc)

	r := httptest.NewRequest(http.MethodDelete, "/", nil)
	r = withTimeEntryChiParam(r, "id", entryID.String())
	r = timeEntryAuthContext(r)

	w := httptest.NewRecorder()
	h.Delete(w, r)

	if w.Code != http.StatusNoContent {
		t.Errorf("status = %d, want 204; body: %s", w.Code, w.Body.String())
	}
}
