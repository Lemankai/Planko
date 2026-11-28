package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
	"taskboard/internal/middleware"

	"github.com/jmoiron/sqlx"
)

// mockTaskRepository is a test double implementing ports.TaskRepository.
type mockTaskRepository struct {
	createFn             func(ctx context.Context, t *models.Task) error
	listFn               func(ctx context.Context, filter ports.TaskFilter) ([]models.Task, map[uuid.UUID]bool, int, error)
	getByIDFn            func(ctx context.Context, id uuid.UUID) (*models.Task, error)
	updateFn             func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest) error
	deleteFn             func(ctx context.Context, id uuid.UUID) error
	getChildrenFn        func(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error)
	getChildrenCountsFn  func(ctx context.Context, parentIDs []uuid.UUID) (map[uuid.UUID]int, error)
	getBreadcrumbsFn     func(ctx context.Context, taskID uuid.UUID) ([]ports.BreadcrumbItem, error)
	getHistoryFn         func(ctx context.Context, taskID uuid.UUID, limit int) ([]models.TaskHistory, error)
	createHistoryBatchFn func(ctx context.Context, tx *sqlx.Tx, history []models.TaskHistory) error
	updateWithHistoryFn  func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error)
}

func (m *mockTaskRepository) Create(ctx context.Context, t *models.Task) error {
	if m.createFn != nil {
		return m.createFn(ctx, t)
	}
	return nil
}
func (m *mockTaskRepository) List(ctx context.Context, filter ports.TaskFilter) ([]models.Task, map[uuid.UUID]bool, int, error) {
	if m.listFn != nil {
		return m.listFn(ctx, filter)
	}
	return nil, nil, 0, nil
}
func (m *mockTaskRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Task, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, domain.ErrNotFound
}
func (m *mockTaskRepository) Update(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest) error {
	if m.updateFn != nil {
		return m.updateFn(ctx, id, req)
	}
	return nil
}
func (m *mockTaskRepository) Delete(ctx context.Context, id uuid.UUID) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}
func (m *mockTaskRepository) GetChildren(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error) {
	if m.getChildrenFn != nil {
		return m.getChildrenFn(ctx, parentID)
	}
	return nil, 0, nil
}
func (m *mockTaskRepository) GetChildrenCounts(ctx context.Context, parentIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	if m.getChildrenCountsFn != nil {
		return m.getChildrenCountsFn(ctx, parentIDs)
	}
	return map[uuid.UUID]int{}, nil
}
func (m *mockTaskRepository) GetBreadcrumbs(ctx context.Context, taskID uuid.UUID) ([]ports.BreadcrumbItem, error) {
	if m.getBreadcrumbsFn != nil {
		return m.getBreadcrumbsFn(ctx, taskID)
	}
	return nil, nil
}
func (m *mockTaskRepository) GetHistory(ctx context.Context, taskID uuid.UUID, limit int) ([]models.TaskHistory, error) {
	if m.getHistoryFn != nil {
		return m.getHistoryFn(ctx, taskID, limit)
	}
	return nil, nil
}
func (m *mockTaskRepository) CreateHistoryBatch(ctx context.Context, tx *sqlx.Tx, history []models.TaskHistory) error {
	if m.createHistoryBatchFn != nil {
		return m.createHistoryBatchFn(ctx, tx, history)
	}
	return nil
}
func (m *mockTaskRepository) UpdateWithHistory(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
	if m.updateWithHistoryFn != nil {
		return m.updateWithHistoryFn(ctx, id, req, history)
	}
	return nil, nil
}
func (m *mockTaskRepository) GetByProjectAndNumber(ctx context.Context, projectID uuid.UUID, taskNumber int) (*models.Task, error) {
	return nil, domain.ErrNotFound
}
func (m *mockTaskRepository) GetLastStatusEntry(ctx context.Context, taskID uuid.UUID, status string) (*time.Time, error) {
	return nil, domain.ErrNotFound
}

// mockProjectRepository is a test double implementing ports.ProjectRepository.
// By default GetByID returns an active project so archive checks pass.
type mockProjectRepository struct {
	getByIDFn func(ctx context.Context, id uuid.UUID) (*models.Project, error)
}

func (m *mockProjectRepository) Create(ctx context.Context, p *models.Project) error { return nil }
func (m *mockProjectRepository) List(ctx context.Context, statusFilter string) ([]ports.ProjectWithTaskCount, error) {
	return nil, nil
}
func (m *mockProjectRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Project, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return &models.Project{ID: id, Status: "active"}, nil
}
func (m *mockProjectRepository) Update(ctx context.Context, p *models.Project) error { return nil }
func (m *mockProjectRepository) Archive(ctx context.Context, id uuid.UUID) error     { return nil }
func (m *mockProjectRepository) GetBySlug(ctx context.Context, slug string) (*models.Project, error) {
	return nil, domain.ErrNotFound
}

// mockTaskDependencyRepository is a test double implementing ports.TaskDependencyRepository.
type mockTaskDependencyRepository struct {
	addFn             func(ctx context.Context, tx *sqlx.Tx, taskID, dependsOnID uuid.UUID) error
	removeFn          func(ctx context.Context, tx *sqlx.Tx, taskID, dependsOnID uuid.UUID) error
	getDependenciesFn func(ctx context.Context, taskID uuid.UUID) ([]models.DependencyDetail, error)
	getDependentsFn   func(ctx context.Context, taskID uuid.UUID) ([]models.DependencyDetail, error)
	getAllDependsOnFn func(ctx context.Context, startID uuid.UUID) ([]uuid.UUID, error)
}

func (m *mockTaskDependencyRepository) Add(ctx context.Context, tx *sqlx.Tx, taskID, dependsOnID uuid.UUID) error {
	if m.addFn != nil {
		return m.addFn(ctx, tx, taskID, dependsOnID)
	}
	return nil
}
func (m *mockTaskDependencyRepository) Remove(ctx context.Context, tx *sqlx.Tx, taskID, dependsOnID uuid.UUID) error {
	if m.removeFn != nil {
		return m.removeFn(ctx, tx, taskID, dependsOnID)
	}
	return nil
}
func (m *mockTaskDependencyRepository) GetDependencies(ctx context.Context, taskID uuid.UUID) ([]models.DependencyDetail, error) {
	if m.getDependenciesFn != nil {
		return m.getDependenciesFn(ctx, taskID)
	}
	return []models.DependencyDetail{}, nil
}
func (m *mockTaskDependencyRepository) GetDependents(ctx context.Context, taskID uuid.UUID) ([]models.DependencyDetail, error) {
	if m.getDependentsFn != nil {
		return m.getDependentsFn(ctx, taskID)
	}
	return []models.DependencyDetail{}, nil
}
func (m *mockTaskDependencyRepository) GetAllDependsOn(ctx context.Context, startID uuid.UUID) ([]uuid.UUID, error) {
	if m.getAllDependsOnFn != nil {
		return m.getAllDependsOnFn(ctx, startID)
	}
	return []uuid.UUID{}, nil
}

// helpers for test readability
func strp(s string) *string { return &s }
func intp(i int) *int       { return &i }

func baseTask() *models.Task {
	return &models.Task{
		ID:          uuid.New(),
		ProjectID:   uuid.New(),
		Title:       "Original Title",
		Description: "Original desc",
		Status:      "todo",
		Priority:    "medium",
		SortOrder:   0,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
}

// TestDiffTask covers all 7 tracked fields plus edge cases.
func TestDiffTask(t *testing.T) {
	milestoneID := uuid.New()
	parentID := uuid.New()

	tests := []struct {
		name       string
		old        *models.Task
		req        ports.UpdateTaskRequest
		wantLen    int
		wantFields []string
		// for D-10 nil UUID assertions: index + expected old/new values
		wantEntries map[string][2]string // fieldName -> [oldValue, newValue]
	}{
		{
			name:       "TitleChange",
			old:        baseTask(),
			req:        ports.UpdateTaskRequest{Title: strp("New Title")},
			wantLen:    1,
			wantFields: []string{"title"},
			wantEntries: map[string][2]string{
				"title": {"Original Title", "New Title"},
			},
		},
		{
			name:    "NoChange_SameTitle",
			old:     baseTask(),
			req:     ports.UpdateTaskRequest{Title: strp("Original Title")},
			wantLen: 0,
		},
		{
			name:    "NoChange_NilFields",
			old:     baseTask(),
			req:     ports.UpdateTaskRequest{},
			wantLen: 0,
		},
		{
			name: "MultipleFields_TitleAndStatus",
			old:  baseTask(),
			req: ports.UpdateTaskRequest{
				Title:  strp("Updated Title"),
				Status: strp("in_progress"),
			},
			wantLen:    2,
			wantFields: []string{"title", "status"},
		},
		{
			name: "MilestoneNilToUUID",
			old:  func() *models.Task { t := baseTask(); t.MilestoneID = nil; return t }(),
			req: ports.UpdateTaskRequest{
				MilestoneID: &ports.OptionalUUID{Set: true, Value: &milestoneID},
			},
			wantLen:    1,
			wantFields: []string{"milestone_id"},
			wantEntries: map[string][2]string{
				"milestone_id": {"", milestoneID.String()}, // D-10: nil -> ""
			},
		},
		{
			name: "MilestoneUUIDToNil",
			old:  func() *models.Task { t := baseTask(); t.MilestoneID = &milestoneID; return t }(),
			req: ports.UpdateTaskRequest{
				MilestoneID: &ports.OptionalUUID{Set: true, Value: nil},
			},
			wantLen:    1,
			wantFields: []string{"milestone_id"},
			wantEntries: map[string][2]string{
				"milestone_id": {milestoneID.String(), ""}, // D-10: nil -> ""
			},
		},
		{
			name: "ParentNilToUUID",
			old:  func() *models.Task { t := baseTask(); t.ParentID = nil; return t }(),
			req: ports.UpdateTaskRequest{
				ParentID: &ports.OptionalUUID{Set: true, Value: &parentID},
			},
			wantLen:    1,
			wantFields: []string{"parent_id"},
			wantEntries: map[string][2]string{
				"parent_id": {"", parentID.String()},
			},
		},
		{
			name:       "SortOrderChange",
			old:        baseTask(), // sort_order = 0
			req:        ports.UpdateTaskRequest{SortOrder: intp(5)},
			wantLen:    1,
			wantFields: []string{"sort_order"},
			wantEntries: map[string][2]string{
				"sort_order": {"0", "5"},
			},
		},
		{
			name:       "FieldNotSent_TitleNil",
			old:        baseTask(),
			req:        ports.UpdateTaskRequest{Status: strp("done")}, // Title not sent
			wantLen:    1,
			wantFields: []string{"status"},
		},
		{
			name: "MilestoneNotSet_NoHistory",
			old:  func() *models.Task { t := baseTask(); t.MilestoneID = &milestoneID; return t }(),
			req: ports.UpdateTaskRequest{
				MilestoneID: &ports.OptionalUUID{Set: false}, // not sent
			},
			wantLen: 0,
		},
		{
			name: "AllStringFields",
			old:  baseTask(),
			req: ports.UpdateTaskRequest{
				Title:       strp("New Title"),
				Description: strp("New desc"),
				Status:      strp("done"),
				Priority:    strp("high"),
			},
			wantLen:    4,
			wantFields: []string{"title", "description", "status", "priority"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := diffTask(tt.old, tt.req)
			if len(got) != tt.wantLen {
				t.Errorf("diffTask() returned %d entries, want %d", len(got), tt.wantLen)
				return
			}

			// Verify field names match
			if len(tt.wantFields) > 0 {
				gotFields := make(map[string]bool, len(got))
				for _, h := range got {
					gotFields[h.FieldName] = true
				}
				for _, f := range tt.wantFields {
					if !gotFields[f] {
						t.Errorf("diffTask() missing field %q in result", f)
					}
				}
			}

			// Verify specific old/new values
			for _, h := range got {
				expected, ok := tt.wantEntries[h.FieldName]
				if !ok {
					continue
				}
				oldVal := ""
				if h.OldValue != nil {
					oldVal = *h.OldValue
				}
				newVal := ""
				if h.NewValue != nil {
					newVal = *h.NewValue
				}
				if oldVal != expected[0] {
					t.Errorf("field %q: OldValue = %q, want %q", h.FieldName, oldVal, expected[0])
				}
				if newVal != expected[1] {
					t.Errorf("field %q: NewValue = %q, want %q", h.FieldName, newVal, expected[1])
				}
			}
		})
	}
}

// TestUpdateTask_ChangedBy verifies that changed_by is extracted from context and set on history entries.
func TestUpdateTask_ChangedBy(t *testing.T) {
	taskID := uuid.New()
	old := baseTask()
	old.ID = taskID

	var capturedHistory []models.TaskHistory

	mock := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return old, nil
		},
		updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
			capturedHistory = history
			return old, nil
		},
	}

	svc := NewTaskService(mock, &mockProjectRepository{}, &mockCFRepo{}, &mockTaskDependencyRepository{}, nil, nil, nil)

	// Set changedBy="api" in context (simulating API key auth)
	ctx := middleware.SetChangedBy(context.Background(), "api")

	req := ports.UpdateTaskRequest{Title: strp("Updated By Agent")}
	_, err := svc.Update(ctx, taskID, req)
	if err != nil {
		t.Fatalf("Update() error: %v", err)
	}

	if len(capturedHistory) != 1 {
		t.Fatalf("expected 1 history entry, got %d", len(capturedHistory))
	}
	if capturedHistory[0].ChangedBy != "api" {
		t.Errorf("ChangedBy = %q, want %q", capturedHistory[0].ChangedBy, "api")
	}
	if capturedHistory[0].TaskID != taskID {
		t.Errorf("TaskID = %v, want %v", capturedHistory[0].TaskID, taskID)
	}
}

// TestUpdateTask_ChangedBy_User verifies JWT user path sets changed_by="user".
func TestUpdateTask_ChangedBy_User(t *testing.T) {
	taskID := uuid.New()
	old := baseTask()
	old.ID = taskID

	var capturedHistory []models.TaskHistory

	mock := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return old, nil
		},
		updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
			capturedHistory = history
			return old, nil
		},
	}

	svc := NewTaskService(mock, &mockProjectRepository{}, &mockCFRepo{}, &mockTaskDependencyRepository{}, nil, nil, nil)

	ctx := middleware.SetChangedBy(context.Background(), "user")
	req := ports.UpdateTaskRequest{Status: strp("done")}
	_, err := svc.Update(ctx, taskID, req)
	if err != nil {
		t.Fatalf("Update() error: %v", err)
	}

	if len(capturedHistory) != 1 {
		t.Fatalf("expected 1 history entry, got %d", len(capturedHistory))
	}
	if capturedHistory[0].ChangedBy != "user" {
		t.Errorf("ChangedBy = %q, want %q", capturedHistory[0].ChangedBy, "user")
	}
}

// TestBulkCreate_Service verifies BulkCreate delegates to Create per task, with partial success support.
func TestBulkCreate_Service(t *testing.T) {
	projectID := uuid.New()

	tests := []struct {
		name        string
		reqs        []CreateTaskRequest
		createFn    func(ctx context.Context, t *models.Task) error
		wantLen     int
		wantErrIdxs []int
	}{
		{
			name: "all_success",
			reqs: []CreateTaskRequest{
				{ProjectID: projectID, Title: "Task 1"},
				{ProjectID: projectID, Title: "Task 2"},
				{ProjectID: projectID, Title: "Task 3"},
			},
			createFn: func(ctx context.Context, t *models.Task) error { return nil },
			wantLen:  3,
		},
		{
			name: "partial_failure",
			reqs: []CreateTaskRequest{
				{ProjectID: projectID, Title: "Task 1"},
				{ProjectID: projectID, Title: ""}, // will fail validation (empty title)
				{ProjectID: projectID, Title: "Task 3"},
			},
			wantLen:     3,
			wantErrIdxs: []int{1},
		},
		{
			name:    "empty_input",
			reqs:    []CreateTaskRequest{},
			wantLen: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockTaskRepository{
				createFn: tt.createFn,
			}
			svc := NewTaskService(mock, &mockProjectRepository{}, &mockCFRepo{}, &mockTaskDependencyRepository{}, nil, nil, nil)
			results := svc.BulkCreate(context.Background(), tt.reqs)

			if len(results) != tt.wantLen {
				t.Fatalf("BulkCreate() returned %d results, want %d", len(results), tt.wantLen)
			}

			// Check Index values match positions
			for i, r := range results {
				if r.Index != i {
					t.Errorf("results[%d].Index = %d, want %d", i, r.Index, i)
				}
			}

			// Check expected error indices
			errSet := make(map[int]bool)
			for _, idx := range tt.wantErrIdxs {
				errSet[idx] = true
			}
			for i, r := range results {
				if errSet[i] {
					if r.Err == nil {
						t.Errorf("results[%d].Err expected non-nil, got nil", i)
					}
					if r.Task != nil {
						t.Errorf("results[%d].Task expected nil on error, got non-nil", i)
					}
				} else {
					if r.Err != nil {
						t.Errorf("results[%d].Err expected nil, got %v", i, r.Err)
					}
				}
			}
		})
	}
}

// TestBulkUpdate_History verifies HIST-04: BulkUpdate calls Update per task,
// which runs diffTask + UpdateWithHistory with correct changed_by and task IDs.
func TestBulkUpdate_History(t *testing.T) {
	type capturedCall struct {
		taskID  uuid.UUID
		history []models.TaskHistory
	}

	task1 := baseTask()
	task1.Title = "Title One"
	task2 := baseTask()
	task2.Title = "Title Two"

	tasks := map[uuid.UUID]*models.Task{
		task1.ID: task1,
		task2.ID: task2,
	}

	var captured []capturedCall

	mock := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			if t, ok := tasks[id]; ok {
				return t, nil
			}
			return nil, domain.ErrNotFound
		},
		updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
			captured = append(captured, capturedCall{taskID: id, history: history})
			return tasks[id], nil
		},
	}

	svc := NewTaskService(mock, &mockProjectRepository{}, &mockCFRepo{}, &mockTaskDependencyRepository{}, nil, nil, nil)
	ctx := middleware.SetChangedBy(context.Background(), "api")

	items := []BulkUpdateItem{
		{ID: task1.ID, Req: ports.UpdateTaskRequest{Title: strp("Updated One")}},
		{ID: task2.ID, Req: ports.UpdateTaskRequest{Title: strp("Updated Two")}},
	}

	results := svc.BulkUpdate(ctx, items)

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	for i, r := range results {
		if r.Err != nil {
			t.Errorf("results[%d].Err unexpected: %v", i, r.Err)
		}
	}

	if len(captured) != 2 {
		t.Fatalf("expected updateWithHistory called 2 times, got %d", len(captured))
	}

	// Verify each call has correct task ID and changed_by
	for i, call := range captured {
		expectedID := items[i].ID
		if call.taskID != expectedID {
			t.Errorf("call[%d] taskID = %v, want %v", i, call.taskID, expectedID)
		}
		for _, h := range call.history {
			if h.ChangedBy != "api" {
				t.Errorf("call[%d] history.ChangedBy = %q, want %q", i, h.ChangedBy, "api")
			}
			if h.TaskID != expectedID {
				t.Errorf("call[%d] history.TaskID = %v, want %v", i, h.TaskID, expectedID)
			}
		}
	}
}

// TestBulkUpdate_PartialFailure verifies partial success: an error on one item
// does not affect the results of other items.
func TestBulkUpdate_PartialFailure(t *testing.T) {
	task1 := baseTask()
	task3 := baseTask()
	missingID := uuid.New()

	tasks := map[uuid.UUID]*models.Task{
		task1.ID: task1,
		task3.ID: task3,
	}

	mock := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			if t, ok := tasks[id]; ok {
				return t, nil
			}
			return nil, domain.ErrNotFound
		},
		updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
			return tasks[id], nil
		},
	}

	svc := NewTaskService(mock, &mockProjectRepository{}, &mockCFRepo{}, &mockTaskDependencyRepository{}, nil, nil, nil)

	items := []BulkUpdateItem{
		{ID: task1.ID, Req: ports.UpdateTaskRequest{Title: strp("New Title 1")}},
		{ID: missingID, Req: ports.UpdateTaskRequest{Title: strp("New Title 2")}},
		{ID: task3.ID, Req: ports.UpdateTaskRequest{Title: strp("New Title 3")}},
	}

	results := svc.BulkUpdate(context.Background(), items)

	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}
	if results[0].Err != nil {
		t.Errorf("results[0] should succeed, got err: %v", results[0].Err)
	}
	if results[1].Err == nil {
		t.Error("results[1] should fail (task not found)")
	}
	if results[2].Err != nil {
		t.Errorf("results[2] should succeed, got err: %v", results[2].Err)
	}
}

// TestAddDependency_SelfLink verifies that self-dependency returns ErrSelfDependency before any repo call.
func TestAddDependency_SelfLink(t *testing.T) {
	taskID := uuid.New()
	svc := NewTaskService(&mockTaskRepository{}, &mockProjectRepository{}, &mockCFRepo{}, &mockTaskDependencyRepository{}, nil, nil, nil)

	err := svc.AddDependency(context.Background(), taskID, taskID)
	if err == nil {
		t.Fatal("expected ErrSelfDependency, got nil")
	}
	if !errors.Is(err, domain.ErrSelfDependency) {
		t.Errorf("expected ErrSelfDependency, got %v", err)
	}
}

// TestAddDependency_TaskNotFound verifies that ErrNotFound is returned when taskID doesn't exist.
func TestAddDependency_TaskNotFound(t *testing.T) {
	taskID := uuid.New()
	dependsOnID := uuid.New()

	svc := NewTaskService(
		&mockTaskRepository{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
				return nil, domain.ErrNotFound
			},
		},
		&mockProjectRepository{},
		&mockCFRepo{},
		&mockTaskDependencyRepository{},
		nil,
		nil,
		nil,
	)

	err := svc.AddDependency(context.Background(), taskID, dependsOnID)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

// TestAddDependency_CycleDetected verifies that ErrCircularDependency is returned when a cycle would be created.
func TestAddDependency_CycleDetected(t *testing.T) {
	taskID := uuid.New()
	dependsOnID := uuid.New()

	svc := NewTaskService(
		&mockTaskRepository{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
				return &models.Task{ID: id, Title: "Task " + id.String()}, nil
			},
		},
		&mockProjectRepository{},
		&mockCFRepo{},
		&mockTaskDependencyRepository{
			getAllDependsOnFn: func(ctx context.Context, startID uuid.UUID) ([]uuid.UUID, error) {
				// Blocker's transitive set already contains taskID — cycle detected.
				return []uuid.UUID{taskID}, nil
			},
		},
		nil,
		nil,
		nil,
	)

	err := svc.AddDependency(context.Background(), taskID, dependsOnID)
	if !errors.Is(err, domain.ErrCircularDependency) {
		t.Errorf("expected ErrCircularDependency, got %v", err)
	}
}

// TestAddDependency_HappyPath verifies that AddDependency logs 2 history entries when all succeeds.
func TestAddDependency_HappyPath(t *testing.T) {
	taskID := uuid.New()
	dependsOnID := uuid.New()

	var capturedHistory []models.TaskHistory

	svc := NewTaskService(
		&mockTaskRepository{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
				return &models.Task{ID: id, Title: "Task " + id.String()}, nil
			},
			createHistoryBatchFn: func(ctx context.Context, tx *sqlx.Tx, history []models.TaskHistory) error {
				capturedHistory = history
				return nil
			},
		},
		&mockProjectRepository{},
		&mockCFRepo{},
		&mockTaskDependencyRepository{
			getAllDependsOnFn: func(ctx context.Context, startID uuid.UUID) ([]uuid.UUID, error) {
				return []uuid.UUID{}, nil // no cycle
			},
			addFn: func(ctx context.Context, tx *sqlx.Tx, tid, did uuid.UUID) error {
				return nil
			},
		},
		nil,
		nil,
		nil,
	)
	// Override beginTxFn to return nil tx (mocks ignore nil tx)
	svc.beginTxFn = func(ctx context.Context) (*sqlx.Tx, error) {
		return nil, nil
	}

	ctx := middleware.SetChangedBy(context.Background(), "api")
	err := svc.AddDependency(ctx, taskID, dependsOnID)
	if err != nil {
		t.Fatalf("AddDependency() error: %v", err)
	}

	if len(capturedHistory) != 2 {
		t.Errorf("expected 2 history entries, got %d", len(capturedHistory))
	}

	// First entry: taskID depends on dependsOnID
	if capturedHistory[0].TaskID != taskID {
		t.Errorf("history[0].TaskID = %v, want %v", capturedHistory[0].TaskID, taskID)
	}
	if capturedHistory[0].FieldName != "dependency" {
		t.Errorf("history[0].FieldName = %q, want %q", capturedHistory[0].FieldName, "dependency")
	}
	if capturedHistory[0].ChangedBy != "api" {
		t.Errorf("history[0].ChangedBy = %q, want %q", capturedHistory[0].ChangedBy, "api")
	}

	// Second entry: dependsOnID now blocks taskID
	if capturedHistory[1].TaskID != dependsOnID {
		t.Errorf("history[1].TaskID = %v, want %v", capturedHistory[1].TaskID, dependsOnID)
	}
}

// TestRemoveDependency_HappyPath verifies that RemoveDependency logs 2 history entries.
func TestRemoveDependency_HappyPath(t *testing.T) {
	taskID := uuid.New()
	dependsOnID := uuid.New()

	var capturedHistory []models.TaskHistory

	svc := NewTaskService(
		&mockTaskRepository{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
				return &models.Task{ID: id, Title: "Task " + id.String()}, nil
			},
			createHistoryBatchFn: func(ctx context.Context, tx *sqlx.Tx, history []models.TaskHistory) error {
				capturedHistory = history
				return nil
			},
		},
		&mockProjectRepository{},
		&mockCFRepo{},
		&mockTaskDependencyRepository{
			removeFn: func(ctx context.Context, tx *sqlx.Tx, tid, did uuid.UUID) error {
				return nil
			},
		},
		nil,
		nil,
		nil,
	)
	svc.beginTxFn = func(ctx context.Context) (*sqlx.Tx, error) {
		return nil, nil
	}

	ctx := middleware.SetChangedBy(context.Background(), "user")
	err := svc.RemoveDependency(ctx, taskID, dependsOnID)
	if err != nil {
		t.Fatalf("RemoveDependency() error: %v", err)
	}

	if len(capturedHistory) != 2 {
		t.Errorf("expected 2 history entries, got %d", len(capturedHistory))
	}
	for _, h := range capturedHistory {
		if h.ChangedBy != "user" {
			t.Errorf("ChangedBy = %q, want %q", h.ChangedBy, "user")
		}
	}
}

// TestRemoveDependency_NotFound verifies that ErrNotFound from depRepo is propagated.
func TestRemoveDependency_NotFound(t *testing.T) {
	taskID := uuid.New()
	dependsOnID := uuid.New()

	svc := NewTaskService(
		&mockTaskRepository{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
				return &models.Task{ID: id, Title: "Task " + id.String()}, nil
			},
		},
		&mockProjectRepository{},
		&mockCFRepo{},
		&mockTaskDependencyRepository{
			removeFn: func(ctx context.Context, tx *sqlx.Tx, tid, did uuid.UUID) error {
				return domain.ErrNotFound
			},
		},
		nil,
		nil,
		nil,
	)
	svc.beginTxFn = func(ctx context.Context) (*sqlx.Tx, error) {
		return nil, nil
	}

	err := svc.RemoveDependency(context.Background(), taskID, dependsOnID)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

// TestUpdateTask_NoChange verifies that when no fields differ, repo.UpdateWithHistory is NOT called.
func TestUpdateTask_NoChange(t *testing.T) {
	taskID := uuid.New()
	old := baseTask()
	old.ID = taskID

	updateWithHistoryCalled := false

	mock := &mockTaskRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return old, nil
		},
		updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
			updateWithHistoryCalled = true
			return old, nil
		},
	}

	svc := NewTaskService(mock, &mockProjectRepository{}, &mockCFRepo{}, &mockTaskDependencyRepository{}, nil, nil, nil)
	// req has same values as old task — should produce no changes
	req := ports.UpdateTaskRequest{
		Title:  strp("Original Title"),
		Status: strp("todo"),
	}
	result, err := svc.Update(context.Background(), taskID, req)
	if err != nil {
		t.Fatalf("Update() error: %v", err)
	}
	if updateWithHistoryCalled {
		t.Error("UpdateWithHistory should not be called when no fields changed (D-11)")
	}
	if result == nil {
		t.Error("expected old task returned, got nil")
	}
}

// TestUpdateTask_AutoWindowTrigger verifies that Update fires auto-window recording
// for all tracked source statuses (in_progress, in_review, approved) and not for untracked ones.
func TestUpdateTask_AutoWindowTrigger(t *testing.T) {
	startedAt := time.Now().UTC().Add(-10 * time.Minute)

	tests := []struct {
		name       string
		oldStatus  string
		newStatus  string
		wantSource models.TimeEntrySource // "" means no write expected
	}{
		{"in_progress -> done", "in_progress", "done", models.TimeEntrySourceAutoDev},
		{"in_progress -> in_review", "in_progress", "in_review", models.TimeEntrySourceAutoDev},
		{"in_review -> approved", "in_review", "approved", models.TimeEntrySourceAutoCR},
		{"in_review -> changes_requested", "in_review", "changes_requested", models.TimeEntrySourceAutoCR},
		{"approved -> done", "approved", "done", models.TimeEntrySourceAutoMerge},
		{"approved -> in_review", "approved", "in_review", models.TimeEntrySourceAutoMerge},
		{"todo -> in_progress", "todo", "in_progress", ""},
		{"done -> in_progress", "done", "in_progress", ""},
		{"changes_requested -> in_progress", "changes_requested", "in_progress", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			taskID := uuid.New()

			old := baseTask()
			old.ID = taskID
			old.Status = tt.oldStatus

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

			var capturedSource models.TimeEntrySource
			writeCount := 0
			timeEntryRepo := &mockTimeEntryRepo{
				createAutoEntryIfNotExists: func(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
					writeCount++
					capturedSource = entry.Source
					return true, nil
				},
			}

			svc := NewTaskService(taskRepoWithHistory, &mockProjectRepository{}, &mockCFRepo{}, &mockTaskDependencyRepository{}, nil, nil, timeEntryRepo)
			ctx := middleware.SetChangedBy(context.Background(), "api")

			_, err := svc.Update(ctx, taskID, ports.UpdateTaskRequest{Status: &tt.newStatus})
			if err != nil {
				t.Fatalf("Update() error: %v", err)
			}

			if tt.wantSource == "" {
				if writeCount != 0 {
					t.Errorf("expected NO auto-window write, got %d write(s) with source=%q", writeCount, capturedSource)
				}
			} else {
				if writeCount != 1 {
					t.Errorf("expected 1 auto-window write, got %d", writeCount)
				} else if capturedSource != tt.wantSource {
					t.Errorf("expected source %q, got %q", tt.wantSource, capturedSource)
				}
			}
		})
	}
}
