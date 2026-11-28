package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
	"taskboard/internal/middleware"
)

// mockTimeEntryRepo is a test double implementing ports.TaskTimeEntryRepository.
type mockTimeEntryRepo struct {
	createFn                   func(ctx context.Context, entry *models.TaskTimeEntry) error
	getByIDFn                  func(ctx context.Context, id uuid.UUID) (*models.TaskTimeEntry, error)
	listByTaskFn               func(ctx context.Context, taskID uuid.UUID) ([]models.TaskTimeEntry, error)
	sumMinutesByTaskFn         func(ctx context.Context, taskID uuid.UUID) (int, error)
	sumMinutesByTaskIDsFn      func(ctx context.Context, taskIDs []uuid.UUID) (map[uuid.UUID]int, error)
	updateFn                   func(ctx context.Context, id uuid.UUID, durationMinutes int, note string) error
	deleteFn                   func(ctx context.Context, id uuid.UUID) error
	createAutoEntryIfNotExists func(ctx context.Context, entry *models.TaskTimeEntry) (bool, error)
}

func (m *mockTimeEntryRepo) Create(ctx context.Context, entry *models.TaskTimeEntry) error {
	if m.createFn != nil {
		return m.createFn(ctx, entry)
	}
	return nil
}
func (m *mockTimeEntryRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.TaskTimeEntry, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, domain.ErrNotFound
}
func (m *mockTimeEntryRepo) ListByTask(ctx context.Context, taskID uuid.UUID) ([]models.TaskTimeEntry, error) {
	if m.listByTaskFn != nil {
		return m.listByTaskFn(ctx, taskID)
	}
	return []models.TaskTimeEntry{}, nil
}
func (m *mockTimeEntryRepo) SumMinutesByTask(ctx context.Context, taskID uuid.UUID) (int, error) {
	if m.sumMinutesByTaskFn != nil {
		return m.sumMinutesByTaskFn(ctx, taskID)
	}
	return 0, nil
}
func (m *mockTimeEntryRepo) SumMinutesByTaskIDs(ctx context.Context, taskIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	if m.sumMinutesByTaskIDsFn != nil {
		return m.sumMinutesByTaskIDsFn(ctx, taskIDs)
	}
	return map[uuid.UUID]int{}, nil
}
func (m *mockTimeEntryRepo) Update(ctx context.Context, id uuid.UUID, durationMinutes int, note string) error {
	if m.updateFn != nil {
		return m.updateFn(ctx, id, durationMinutes, note)
	}
	return nil
}
func (m *mockTimeEntryRepo) Delete(ctx context.Context, id uuid.UUID) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}
func (m *mockTimeEntryRepo) CreateAutoEntryIfNotExists(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
	if m.createAutoEntryIfNotExists != nil {
		return m.createAutoEntryIfNotExists(ctx, entry)
	}
	return true, nil
}

// TaskTimeEntryService tests

// TestAddManualEntry_HappyPath verifies a valid manual entry is created.
func TestAddManualEntry_HappyPath(t *testing.T) {
	taskID := uuid.New()
	task := &models.Task{ID: taskID, ProjectID: uuid.New()}

	var createdEntry *models.TaskTimeEntry
	var historyBatch []models.TaskHistory

	repo := &mockTimeEntryRepo{
		createFn: func(ctx context.Context, entry *models.TaskTimeEntry) error {
			createdEntry = entry
			return nil
		},
	}
	taskRepo := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return task, nil
		},
		createHistoryBatchFn: func(ctx context.Context, tx *sqlx.Tx, history []models.TaskHistory) error {
			historyBatch = history
			return nil
		},
	}

	svc := NewTaskTimeEntryService(repo, taskRepo)
	ctx := middleware.SetChangedBy(context.Background(), "api")

	entry, err := svc.AddManualEntry(ctx, taskID, 42, "refactor")
	if err != nil {
		t.Fatalf("AddManualEntry() error: %v", err)
	}

	if entry == nil {
		t.Fatal("expected non-nil entry")
	}
	if createdEntry == nil {
		t.Fatal("expected repo.Create to be called")
	}
	if createdEntry.DurationMinutes != 42 {
		t.Errorf("DurationMinutes = %d, want 42", createdEntry.DurationMinutes)
	}
	if createdEntry.Note != "refactor" {
		t.Errorf("Note = %q, want 'refactor'", createdEntry.Note)
	}
	if createdEntry.Source != models.TimeEntrySourceManual {
		t.Errorf("Source = %q, want 'manual'", createdEntry.Source)
	}
	if createdEntry.CreatedBy != "api" {
		t.Errorf("CreatedBy = %q, want 'api'", createdEntry.CreatedBy)
	}

	// Verify history was logged
	if len(historyBatch) != 1 {
		t.Errorf("expected 1 history entry, got %d", len(historyBatch))
	} else if historyBatch[0].FieldName != "time_entry" {
		t.Errorf("FieldName = %q, want 'time_entry'", historyBatch[0].FieldName)
	}
}

// TestAddManualEntry_DurationTooLarge verifies duration > 10080 returns ErrConflict.
func TestAddManualEntry_DurationTooLarge(t *testing.T) {
	svc := NewTaskTimeEntryService(&mockTimeEntryRepo{}, &mockTaskRepository{})
	_, err := svc.AddManualEntry(context.Background(), uuid.New(), 10081, "too long")
	if !errors.Is(err, domain.ErrConflict) {
		t.Errorf("expected ErrConflict for duration > 10080, got %v", err)
	}
}

// TestUpdateManualEntry_DurationTooLarge verifies updating with duration > 10080 returns ErrConflict.
func TestUpdateManualEntry_DurationTooLarge(t *testing.T) {
	entryID := uuid.New()
	taskID := uuid.New()
	existing := &models.TaskTimeEntry{
		ID:              entryID,
		TaskID:          taskID,
		DurationMinutes: 60,
		Source:          models.TimeEntrySourceManual,
	}
	repo := &mockTimeEntryRepo{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.TaskTimeEntry, error) {
			return existing, nil
		},
	}
	taskRepo := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return &models.Task{ID: taskID, ProjectID: uuid.New()}, nil
		},
	}
	svc := NewTaskTimeEntryService(repo, taskRepo)
	_, err := svc.UpdateManualEntry(context.Background(), entryID, intPtr(10081), nil)
	if !errors.Is(err, domain.ErrConflict) {
		t.Errorf("expected ErrConflict for duration > 10080, got %v", err)
	}
}

// TestAddManualEntry_InvalidDuration verifies duration <= 0 returns ErrConflict.
func TestAddManualEntry_InvalidDuration(t *testing.T) {
	svc := NewTaskTimeEntryService(&mockTimeEntryRepo{}, &mockTaskRepository{})

	for _, dur := range []int{0, -1, -100} {
		entry, err := svc.AddManualEntry(context.Background(), uuid.New(), dur, "")
		if err == nil {
			t.Errorf("duration %d: expected error, got nil", dur)
		}
		if entry != nil {
			t.Errorf("duration %d: expected nil entry, got non-nil", dur)
		}
	}
}

// TestAddManualEntry_TaskNotFound verifies ErrNotFound is returned for missing task.
func TestAddManualEntry_TaskNotFound(t *testing.T) {
	svc := NewTaskTimeEntryService(&mockTimeEntryRepo{}, &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return nil, domain.ErrNotFound
		},
	})

	_, err := svc.AddManualEntry(context.Background(), uuid.New(), 30, "")
	if err != domain.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

// TestGetSummary verifies aggregate summary with entries.
func TestGetSummary(t *testing.T) {
	taskID := uuid.New()
	entries := []models.TaskTimeEntry{
		{ID: uuid.New(), TaskID: taskID, DurationMinutes: 30, Source: models.TimeEntrySourceManual},
		{ID: uuid.New(), TaskID: taskID, DurationMinutes: 15, Source: models.TimeEntrySourceAutoDev},
	}

	repo := &mockTimeEntryRepo{
		listByTaskFn: func(ctx context.Context, tid uuid.UUID) ([]models.TaskTimeEntry, error) {
			return entries, nil
		},
		sumMinutesByTaskFn: func(ctx context.Context, tid uuid.UUID) (int, error) {
			return 45, nil
		},
	}
	taskRepo := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return &models.Task{ID: id}, nil
		},
	}
	svc := NewTaskTimeEntryService(repo, taskRepo)

	summary, err := svc.GetSummary(context.Background(), taskID)
	if err != nil {
		t.Fatalf("GetSummary() error: %v", err)
	}
	if summary.TotalMinutes != 45 {
		t.Errorf("TotalMinutes = %d, want 45", summary.TotalMinutes)
	}
	if len(summary.Entries) != 2 {
		t.Errorf("Entries count = %d, want 2", len(summary.Entries))
	}
}

// TestGetSummary_TaskNotFound verifies that GetSummary returns ErrNotFound when the task does not exist.
func TestGetSummary_TaskNotFound(t *testing.T) {
	svc := NewTaskTimeEntryService(&mockTimeEntryRepo{}, &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return nil, domain.ErrNotFound
		},
	})
	_, err := svc.GetSummary(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

// TestUpdateManualEntry_ErrInvalidOperation verifies auto entries cannot be updated.
func TestUpdateManualEntry_ErrInvalidOperation(t *testing.T) {
	entryID := uuid.New()
	taskID := uuid.New()
	projectID := uuid.New()
	autoEntry := &models.TaskTimeEntry{
		ID:              entryID,
		TaskID:          taskID,
		DurationMinutes: 60,
		Source:          models.TimeEntrySourceAutoDev,
	}

	repo := &mockTimeEntryRepo{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.TaskTimeEntry, error) {
			return autoEntry, nil
		},
		updateFn: func(ctx context.Context, id uuid.UUID, durationMinutes int, note string) error {
			return domain.ErrInvalidOperation
		},
	}
	taskRepo := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return &models.Task{ID: taskID, ProjectID: projectID}, nil
		},
	}
	svc := NewTaskTimeEntryService(repo, taskRepo)

	_, err := svc.UpdateManualEntry(context.Background(), entryID, intPtr(90), strPtr(""))
	if err != domain.ErrInvalidOperation {
		t.Errorf("expected ErrInvalidOperation, got %v", err)
	}
}

func intPtr(i int) *int { return &i }

// TestDeleteManualEntry_ErrInvalidOperation verifies auto entries cannot be deleted.
func TestDeleteManualEntry_ErrInvalidOperation(t *testing.T) {
	entryID := uuid.New()
	taskID := uuid.New()
	projectID := uuid.New()
	autoEntry := &models.TaskTimeEntry{
		ID:              entryID,
		TaskID:          taskID,
		DurationMinutes: 60,
		Source:          models.TimeEntrySourceAutoDev,
	}

	repo := &mockTimeEntryRepo{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.TaskTimeEntry, error) {
			return autoEntry, nil
		},
		deleteFn: func(ctx context.Context, id uuid.UUID) error {
			return domain.ErrInvalidOperation
		},
	}
	taskRepo := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return &models.Task{ID: taskID, ProjectID: projectID}, nil
		},
	}
	svc := NewTaskTimeEntryService(repo, taskRepo)

	err := svc.DeleteManualEntry(context.Background(), entryID)
	if err != domain.ErrInvalidOperation {
		t.Errorf("expected ErrInvalidOperation, got %v", err)
	}
}

// TestRecordAutoWindow_HappyPath verifies window creation when task left in_progress > 60s ago.
func TestRecordAutoWindow_HappyPath(t *testing.T) {
	taskID := uuid.New()
	startedAt := time.Now().UTC().Add(-5 * time.Minute)

	var createdEntry *models.TaskTimeEntry

	repo := &mockTimeEntryRepo{
		createAutoEntryIfNotExists: func(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
			createdEntry = entry
			return true, nil
		},
	}
	taskRepo := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return &models.Task{ID: id}, nil
		},
	}
	// Override GetLastStatusEntry to return a fixed time
	taskRepoWithHistory := &mockTaskRepositoryWithHistory{
		mockTaskRepository: taskRepo,
		lastStatusEntry:    &startedAt,
	}

	svc := NewTaskTimeEntryService(repo, taskRepoWithHistory)
	err := svc.RecordAutoWindow(context.Background(), taskID, "in_progress")
	if err != nil {
		t.Fatalf("RecordAutoWindow() error: %v", err)
	}

	if createdEntry == nil {
		t.Fatal("expected CreateAutoEntryIfNotExists to be called")
	}
	if createdEntry.DurationMinutes < 5 {
		t.Errorf("DurationMinutes = %d, expected >= 5", createdEntry.DurationMinutes)
	}
	if createdEntry.Source != models.TimeEntrySourceAutoDev {
		t.Errorf("Source = %q, want 'auto_dev'", createdEntry.Source)
	}
}

// TestRecordAutoWindow_ErrNotFound verifies that missing history returns nil (skip silently).
func TestRecordAutoWindow_ErrNotFound(t *testing.T) {
	svc := NewTaskTimeEntryService(&mockTimeEntryRepo{}, &mockTaskRepository{})
	// mockTaskRepository.GetLastStatusEntry returns ErrNotFound by default
	err := svc.RecordAutoWindow(context.Background(), uuid.New(), "in_progress")
	if err != nil {
		t.Errorf("expected nil for ErrNotFound, got: %v", err)
	}
}

// TestRecordAutoWindow_SubMinute verifies sub-minute windows are dropped.
func TestRecordAutoWindow_SubMinute(t *testing.T) {
	taskID := uuid.New()
	startedAt := time.Now().UTC().Add(-30 * time.Second) // 30 seconds ago

	createCalled := false
	repo := &mockTimeEntryRepo{
		createAutoEntryIfNotExists: func(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
			createCalled = true
			return true, nil
		},
	}
	taskRepoWithHistory := &mockTaskRepositoryWithHistory{
		mockTaskRepository: &mockTaskRepository{},
		lastStatusEntry:    &startedAt,
	}

	svc := NewTaskTimeEntryService(repo, taskRepoWithHistory)
	err := svc.RecordAutoWindow(context.Background(), taskID, "in_progress")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if createCalled {
		t.Error("CreateAutoEntryIfNotExists should NOT be called for sub-minute windows")
	}
}

// mockTaskRepositoryWithHistory extends mockTaskRepository with configurable GetLastStatusEntry.
type mockTaskRepositoryWithHistory struct {
	*mockTaskRepository
	lastStatusEntry *time.Time
}

func (m *mockTaskRepositoryWithHistory) GetLastStatusEntry(ctx context.Context, taskID uuid.UUID, status string) (*time.Time, error) {
	if m.lastStatusEntry == nil {
		return nil, domain.ErrNotFound
	}
	return m.lastStatusEntry, nil
}

// TestUpdateTask_AutoWindow verifies that Update from in_progress → todo triggers CreateAutoEntryIfNotExists.
func TestUpdateTask_AutoWindow(t *testing.T) {
	taskID := uuid.New()
	startedAt := time.Now().UTC().Add(-10 * time.Minute)
	autoCreateCalled := false

	old := baseTask()
	old.ID = taskID
	old.Status = "in_progress"

	taskRepo := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			if id == taskID {
				return old, nil
			}
			return nil, domain.ErrNotFound
		},
		updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
			result := *old
			if req.Status != nil {
				result.Status = *req.Status
			}
			return &result, nil
		},
	}

	taskRepoWithHistory := &mockTaskRepositoryWithHistory{
		mockTaskRepository: taskRepo,
		lastStatusEntry:    &startedAt,
	}

	timeEntryRepo := &mockTimeEntryRepo{
		createAutoEntryIfNotExists: func(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
			autoCreateCalled = true
			return true, nil
		},
	}

	svc := NewTaskService(taskRepoWithHistory, &mockProjectRepository{}, &mockCFRepo{}, &mockTaskDependencyRepository{}, nil, nil, timeEntryRepo)
	ctx := middleware.SetChangedBy(context.Background(), "api")

	newStatus := "todo"
	_, err := svc.Update(ctx, taskID, ports.UpdateTaskRequest{Status: &newStatus})
	if err != nil {
		t.Fatalf("Update() error: %v", err)
	}
	if !autoCreateCalled {
		t.Error("expected CreateAutoEntryIfNotExists to be called when leaving in_progress")
	}
}

// TestAddManualEntry_HistoryUsesNilTx verifies that AddManualEntry calls CreateHistoryBatch with tx == nil
// (best-effort path — no active transaction) and passes a non-empty history slice.
func TestAddManualEntry_HistoryUsesNilTx(t *testing.T) {
	taskID := uuid.New()
	task := &models.Task{ID: taskID, ProjectID: uuid.New()}

	var capturedTx *sqlx.Tx
	var capturedHistory []models.TaskHistory

	repo := &mockTimeEntryRepo{}
	taskRepo := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return task, nil
		},
		createHistoryBatchFn: func(ctx context.Context, tx *sqlx.Tx, history []models.TaskHistory) error {
			capturedTx = tx
			capturedHistory = history
			return nil
		},
	}

	svc := NewTaskTimeEntryService(repo, taskRepo)
	ctx := middleware.SetChangedBy(context.Background(), "api")

	_, err := svc.AddManualEntry(ctx, taskID, 30, "test")
	if err != nil {
		t.Fatalf("AddManualEntry() error: %v", err)
	}

	// Contract: best-effort log path must use nil tx
	if capturedTx != nil {
		t.Error("expected CreateHistoryBatch to be called with tx == nil (best-effort path)")
	}
	if len(capturedHistory) == 0 {
		t.Error("expected non-empty history slice")
	}
}

// TestAddManualEntry_ProjectScopeDenied verifies a project-scoped token cannot add entries on another project's task.
func TestAddManualEntry_ProjectScopeDenied(t *testing.T) {
	tokenProjectID := uuid.New()
	taskProjectID := uuid.New()
	taskID := uuid.New()

	tok := &models.APIToken{Scope: models.ScopeProject, ProjectID: &tokenProjectID}
	ctx := middleware.SetAuthToken(context.Background(), tok)

	createCalled := false
	repo := &mockTimeEntryRepo{
		createFn: func(ctx context.Context, entry *models.TaskTimeEntry) error {
			createCalled = true
			return nil
		},
	}
	taskRepo := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return &models.Task{ID: taskID, ProjectID: taskProjectID}, nil
		},
	}

	svc := NewTaskTimeEntryService(repo, taskRepo)
	_, err := svc.AddManualEntry(ctx, taskID, 30, "test")
	if !errors.Is(err, domain.ErrProjectAccessDenied) {
		t.Errorf("expected ErrProjectAccessDenied, got %v", err)
	}
	if createCalled {
		t.Error("repo.Create should not be called on access denial")
	}
}

// TestGetSummary_ProjectScopeDenied verifies a project-scoped token cannot read entries on another project's task.
func TestGetSummary_ProjectScopeDenied(t *testing.T) {
	tokenProjectID := uuid.New()
	taskProjectID := uuid.New()
	taskID := uuid.New()

	tok := &models.APIToken{Scope: models.ScopeProject, ProjectID: &tokenProjectID}
	ctx := middleware.SetAuthToken(context.Background(), tok)

	listCalled := false
	repo := &mockTimeEntryRepo{
		listByTaskFn: func(ctx context.Context, tid uuid.UUID) ([]models.TaskTimeEntry, error) {
			listCalled = true
			return nil, nil
		},
	}
	taskRepo := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return &models.Task{ID: taskID, ProjectID: taskProjectID}, nil
		},
	}

	svc := NewTaskTimeEntryService(repo, taskRepo)
	_, err := svc.GetSummary(ctx, taskID)
	if !errors.Is(err, domain.ErrProjectAccessDenied) {
		t.Errorf("expected ErrProjectAccessDenied, got %v", err)
	}
	if listCalled {
		t.Error("repo.ListByTask should not be called on access denial")
	}
}

// TestUpdateManualEntry_ProjectScopeDenied verifies a project-scoped token cannot update entries on another project's task.
func TestUpdateManualEntry_ProjectScopeDenied(t *testing.T) {
	tokenProjectID := uuid.New()
	taskProjectID := uuid.New()
	taskID := uuid.New()
	entryID := uuid.New()

	tok := &models.APIToken{Scope: models.ScopeProject, ProjectID: &tokenProjectID}
	ctx := middleware.SetAuthToken(context.Background(), tok)

	entry := &models.TaskTimeEntry{ID: entryID, TaskID: taskID, DurationMinutes: 30, Source: models.TimeEntrySourceManual}

	updateCalled := false
	repo := &mockTimeEntryRepo{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.TaskTimeEntry, error) {
			return entry, nil
		},
		updateFn: func(ctx context.Context, id uuid.UUID, durationMinutes int, note string) error {
			updateCalled = true
			return nil
		},
	}
	taskRepo := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return &models.Task{ID: taskID, ProjectID: taskProjectID}, nil
		},
	}

	svc := NewTaskTimeEntryService(repo, taskRepo)
	_, err := svc.UpdateManualEntry(ctx, entryID, intPtr(60), nil)
	if !errors.Is(err, domain.ErrProjectAccessDenied) {
		t.Errorf("expected ErrProjectAccessDenied, got %v", err)
	}
	if updateCalled {
		t.Error("repo.Update should not be called on access denial")
	}
}

// TestDeleteManualEntry_ProjectScopeDenied verifies a project-scoped token cannot delete entries on another project's task.
func TestDeleteManualEntry_ProjectScopeDenied(t *testing.T) {
	tokenProjectID := uuid.New()
	taskProjectID := uuid.New()
	taskID := uuid.New()
	entryID := uuid.New()

	tok := &models.APIToken{Scope: models.ScopeProject, ProjectID: &tokenProjectID}
	ctx := middleware.SetAuthToken(context.Background(), tok)

	entry := &models.TaskTimeEntry{ID: entryID, TaskID: taskID, DurationMinutes: 30, Source: models.TimeEntrySourceManual}

	deleteCalled := false
	repo := &mockTimeEntryRepo{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.TaskTimeEntry, error) {
			return entry, nil
		},
		deleteFn: func(ctx context.Context, id uuid.UUID) error {
			deleteCalled = true
			return nil
		},
	}
	taskRepo := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return &models.Task{ID: taskID, ProjectID: taskProjectID}, nil
		},
	}

	svc := NewTaskTimeEntryService(repo, taskRepo)
	err := svc.DeleteManualEntry(ctx, entryID)
	if !errors.Is(err, domain.ErrProjectAccessDenied) {
		t.Errorf("expected ErrProjectAccessDenied, got %v", err)
	}
	if deleteCalled {
		t.Error("repo.Delete should not be called on access denial")
	}
}

// TestSourceForStatus verifies the sourceForStatus helper maps statuses to the correct source values.
func TestSourceForStatus(t *testing.T) {
	tests := []struct {
		in   string
		want models.TimeEntrySource
	}{
		{"in_progress", models.TimeEntrySourceAutoDev},
		{"in_review", models.TimeEntrySourceAutoCR},
		{"approved", models.TimeEntrySourceAutoMerge},
		{"todo", ""},
		{"done", ""},
		{"changes_requested", ""},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got := sourceForStatus(tt.in)
			if got != tt.want {
				t.Errorf("sourceForStatus(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestRecordAutoWindow_UnknownStatus_NoOp verifies that passing a non-tracked status results in no DB write.
func TestRecordAutoWindow_UnknownStatus_NoOp(t *testing.T) {
	createCalled := false
	repo := &mockTimeEntryRepo{
		createAutoEntryIfNotExists: func(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
			createCalled = true
			return true, nil
		},
	}
	svc := NewTaskTimeEntryService(repo, &mockTaskRepository{})
	err := svc.RecordAutoWindow(context.Background(), uuid.New(), "todo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if createCalled {
		t.Error("CreateAutoEntryIfNotExists should NOT be called for unknown status")
	}
}

// TestRecordAutoWindow_InReview_RecordsAutoCR verifies that in_review status produces an auto_cr entry.
func TestRecordAutoWindow_InReview_RecordsAutoCR(t *testing.T) {
	taskID := uuid.New()
	startedAt := time.Now().UTC().Add(-2 * time.Minute)

	var createdEntry *models.TaskTimeEntry
	repo := &mockTimeEntryRepo{
		createAutoEntryIfNotExists: func(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
			createdEntry = entry
			return true, nil
		},
	}
	taskRepoWithHistory := &mockTaskRepositoryWithHistory{
		mockTaskRepository: &mockTaskRepository{},
		lastStatusEntry:    &startedAt,
	}

	svc := NewTaskTimeEntryService(repo, taskRepoWithHistory)
	err := svc.RecordAutoWindow(context.Background(), taskID, "in_review")
	if err != nil {
		t.Fatalf("RecordAutoWindow() error: %v", err)
	}
	if createdEntry == nil {
		t.Fatal("expected CreateAutoEntryIfNotExists to be called")
	}
	if createdEntry.Source != models.TimeEntrySourceAutoCR {
		t.Errorf("Source = %q, want 'auto_cr'", createdEntry.Source)
	}
}

// TestRecordAutoWindow_Approved_RecordsAutoMerge verifies that approved status produces an auto_merge entry.
func TestRecordAutoWindow_Approved_RecordsAutoMerge(t *testing.T) {
	taskID := uuid.New()
	startedAt := time.Now().UTC().Add(-3 * time.Minute)

	var createdEntry *models.TaskTimeEntry
	repo := &mockTimeEntryRepo{
		createAutoEntryIfNotExists: func(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
			createdEntry = entry
			return true, nil
		},
	}
	taskRepoWithHistory := &mockTaskRepositoryWithHistory{
		mockTaskRepository: &mockTaskRepository{},
		lastStatusEntry:    &startedAt,
	}

	svc := NewTaskTimeEntryService(repo, taskRepoWithHistory)
	err := svc.RecordAutoWindow(context.Background(), taskID, "approved")
	if err != nil {
		t.Fatalf("RecordAutoWindow() error: %v", err)
	}
	if createdEntry == nil {
		t.Fatal("expected CreateAutoEntryIfNotExists to be called")
	}
	if createdEntry.Source != models.TimeEntrySourceAutoMerge {
		t.Errorf("Source = %q, want 'auto_merge'", createdEntry.Source)
	}
}

// TestUpdateTask_NoAutoWindow_SameStatus verifies no auto entry when status doesn't change from in_progress.
func TestUpdateTask_NoAutoWindow_SameStatus(t *testing.T) {
	taskID := uuid.New()
	autoCreateCalled := false

	old := baseTask()
	old.ID = taskID
	old.Status = "todo"

	timeEntryRepo := &mockTimeEntryRepo{
		createAutoEntryIfNotExists: func(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
			autoCreateCalled = true
			return true, nil
		},
	}

	svc := NewTaskService(
		&mockTaskRepository{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
				return old, nil
			},
			updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
				return old, nil
			},
		},
		&mockProjectRepository{}, &mockCFRepo{}, &mockTaskDependencyRepository{}, nil, nil, timeEntryRepo)

	newStatus := "in_progress"
	_, err := svc.Update(context.Background(), taskID, ports.UpdateTaskRequest{Status: &newStatus})
	if err != nil {
		t.Fatalf("Update() error: %v", err)
	}
	if autoCreateCalled {
		t.Error("CreateAutoEntryIfNotExists should NOT be called when transitioning TO in_progress")
	}
}
