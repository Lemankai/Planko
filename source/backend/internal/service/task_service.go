package service

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
	"taskboard/internal/middleware"
)

// TaskServicer defines the business logic interface for tasks.
type TaskServicer interface {
	Create(ctx context.Context, req CreateTaskRequest) (*models.Task, error)
	List(ctx context.Context, filter ports.TaskFilter) ([]models.Task, map[uuid.UUID]bool, int, error)
	GetChildrenCounts(ctx context.Context, parentIDs []uuid.UUID) (map[uuid.UUID]int, error)
	GetByID(ctx context.Context, id uuid.UUID) (*TaskDetail, error)
	GetByProjectAndNumber(ctx context.Context, projectID uuid.UUID, taskNumber int) (*TaskDetail, error)
	Update(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest) (*models.Task, error)
	Delete(ctx context.Context, id uuid.UUID) error
	GetHistory(ctx context.Context, taskID uuid.UUID) ([]models.TaskHistory, error)
	BulkCreate(ctx context.Context, reqs []CreateTaskRequest) []BulkTaskResult
	BulkUpdate(ctx context.Context, items []BulkUpdateItem) []BulkTaskResult
	AddDependency(ctx context.Context, taskID, dependsOnID uuid.UUID) error
	RemoveDependency(ctx context.Context, taskID, dependsOnID uuid.UUID) error
	GetTimeMinutesByIDs(ctx context.Context, taskIDs []uuid.UUID) (map[uuid.UUID]int, error)
}

// CreateTaskRequest holds the fields for creating a new task.
type CreateTaskRequest struct {
	ProjectID   uuid.UUID  `json:"project_id"`
	ParentID    *uuid.UUID `json:"parent_id"`
	MilestoneID *uuid.UUID `json:"milestone_id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	Priority    string     `json:"priority"`
}

// BulkUpdateItem pairs a task ID with its update request.
type BulkUpdateItem struct {
	ID  uuid.UUID
	Req ports.UpdateTaskRequest
}

// BulkTaskResult is the per-task outcome in a bulk operation.
// Exactly one of Task or Err will be non-nil.
type BulkTaskResult struct {
	Index int
	Task  *models.Task
	Err   error
}

// TaskWithLabels wraps a task with its associated labels for list responses.
type TaskWithLabels struct {
	models.Task
	Labels        []models.Label `json:"labels"`
	ChildrenCount int            `json:"children_count"`
	IsBlocked     bool           `json:"is_blocked"`
	TotalMinutes  int            `json:"total_minutes"`
}

// TaskDetail is the composite response for a single task, including labels, children, breadcrumbs, and history.
type TaskDetail struct {
	models.Task
	Labels        []models.Label            `json:"labels"`
	Children      []models.Task             `json:"children"`
	ChildrenCount int                       `json:"children_count"`
	Breadcrumbs   []ports.BreadcrumbItem    `json:"breadcrumbs"`
	History       []models.TaskHistory      `json:"history"`
	CustomFields  []models.CustomFieldValue `json:"custom_fields"`
	Dependencies  []models.DependencyDetail `json:"dependencies"`
	Dependents    []models.DependencyDetail `json:"dependents"`
	TimeSummary   *models.TaskTimeSummary   `json:"time_summary,omitempty"`
}

// TaskService implements TaskServicer.
type TaskService struct {
	repo          ports.TaskRepository
	projectRepo   ports.ProjectRepository
	cfRepo        ports.CustomFieldRepository
	depRepo       ports.TaskDependencyRepository
	labelRepo     ports.LabelRepository
	timeEntryRepo ports.TaskTimeEntryRepository
	db            *sqlx.DB
	// beginTxFn allows overriding transaction creation in tests.
	// Defaults to s.db.BeginTxx when nil.
	beginTxFn func(ctx context.Context) (*sqlx.Tx, error)
}

// NewTaskService creates a new TaskService backed by the given repositories.
// timeEntryRepo may be nil; auto time tracking will be skipped if nil.
func NewTaskService(repo ports.TaskRepository, projectRepo ports.ProjectRepository, cfRepo ports.CustomFieldRepository, depRepo ports.TaskDependencyRepository, labelRepo ports.LabelRepository, db *sqlx.DB, timeEntryRepo ports.TaskTimeEntryRepository) *TaskService {
	return &TaskService{repo: repo, projectRepo: projectRepo, cfRepo: cfRepo, depRepo: depRepo, labelRepo: labelRepo, timeEntryRepo: timeEntryRepo, db: db}
}

// checkProjectNotArchived returns ErrProjectArchived if the project is archived.
func (s *TaskService) checkProjectNotArchived(ctx context.Context, projectID uuid.UUID) error {
	p, err := s.projectRepo.GetByID(ctx, projectID)
	if err != nil {
		return err
	}
	if p.Status == "archived" {
		return domain.ErrProjectArchived
	}
	return nil
}

// ValidStatuses lists all valid task status values. Exported so handlers can validate
// enum membership and return 400 BAD_REQUEST before reaching the service layer.
var ValidStatuses = map[string]bool{
	"backlog": true, "todo": true, "in_progress": true, "in_review": true,
	"changes_requested": true, "approved": true, "done": true, "cancelled": true,
}

var validPriorities = map[string]bool{"urgent": true, "high": true, "medium": true, "low": true, "none": true}

// Create validates and persists a new task.
func (s *TaskService) Create(ctx context.Context, req CreateTaskRequest) (*models.Task, error) {
	if req.Title == "" {
		return nil, fmt.Errorf("%w: title is required", domain.ErrConflict)
	}
	if req.ProjectID == (uuid.UUID{}) {
		return nil, fmt.Errorf("%w: project_id is required", domain.ErrConflict)
	}
	if err := checkProjectAccess(ctx, req.ProjectID); err != nil {
		return nil, err
	}
	if err := s.checkProjectNotArchived(ctx, req.ProjectID); err != nil {
		return nil, err
	}

	if req.Status == "" {
		req.Status = "backlog"
	}
	if req.Priority == "" {
		req.Priority = "medium"
	}

	if !ValidStatuses[req.Status] {
		return nil, fmt.Errorf("%w: invalid status %q", domain.ErrConflict, req.Status)
	}
	if !validPriorities[req.Priority] {
		return nil, fmt.Errorf("%w: invalid priority %q", domain.ErrConflict, req.Priority)
	}

	t := &models.Task{
		ID:          uuid.New(),
		ProjectID:   req.ProjectID,
		ParentID:    req.ParentID,
		MilestoneID: req.MilestoneID,
		Title:       req.Title,
		Description: req.Description,
		Status:      req.Status,
		Priority:    req.Priority,
	}
	if err := s.repo.Create(ctx, t); err != nil {
		return nil, fmt.Errorf("create task: %w", err)
	}
	return t, nil
}

// List returns tasks matching the filter with pagination and a blocked map.
func (s *TaskService) List(ctx context.Context, filter ports.TaskFilter) ([]models.Task, map[uuid.UUID]bool, int, error) {
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	if filter.Limit > 200 {
		filter.Limit = 200
	}
	return s.repo.List(ctx, filter)
}

// GetChildrenCounts returns a map of task ID → child count for a batch of task IDs.
func (s *TaskService) GetChildrenCounts(ctx context.Context, parentIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	return s.repo.GetChildrenCounts(ctx, parentIDs)
}

// GetByID returns a task with its children, breadcrumbs, and recent history.
func (s *TaskService) GetByID(ctx context.Context, id uuid.UUID) (*TaskDetail, error) {
	task, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := checkProjectAccess(ctx, task.ProjectID); err != nil {
		return nil, err
	}

	children, count, err := s.repo.GetChildren(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get children: %w", err)
	}

	breadcrumbs, err := s.repo.GetBreadcrumbs(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get breadcrumbs: %w", err)
	}

	history, err := s.repo.GetHistory(ctx, id, 20)
	if err != nil {
		return nil, fmt.Errorf("get history: %w", err)
	}

	cfValues, err := s.getCustomFieldsWithMeta(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get custom field values: %w", err)
	}

	deps, err := s.depRepo.GetDependencies(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get dependencies: %w", err)
	}
	if deps == nil {
		deps = []models.DependencyDetail{}
	}

	dependents, err := s.depRepo.GetDependents(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get dependents: %w", err)
	}
	if dependents == nil {
		dependents = []models.DependencyDetail{}
	}
	if children == nil {
		children = []models.Task{}
	}
	if breadcrumbs == nil {
		breadcrumbs = []ports.BreadcrumbItem{}
	}
	if history == nil {
		history = []models.TaskHistory{}
	}

	return &TaskDetail{
		Task:          *task,
		Children:      children,
		ChildrenCount: count,
		Breadcrumbs:   breadcrumbs,
		History:       history,
		CustomFields:  cfValues,
		Dependencies:  deps,
		Dependents:    dependents,
		TimeSummary:   s.loadTimeSummary(ctx, id),
	}, nil
}

// GetByProjectAndNumber returns a task by project UUID and sequential task number.
func (s *TaskService) GetByProjectAndNumber(ctx context.Context, projectID uuid.UUID, taskNumber int) (*TaskDetail, error) {
	task, err := s.repo.GetByProjectAndNumber(ctx, projectID, taskNumber)
	if err != nil {
		return nil, err
	}

	children, count, err := s.repo.GetChildren(ctx, task.ID)
	if err != nil {
		return nil, fmt.Errorf("get children: %w", err)
	}

	breadcrumbs, err := s.repo.GetBreadcrumbs(ctx, task.ID)
	if err != nil {
		return nil, fmt.Errorf("get breadcrumbs: %w", err)
	}

	history, err := s.repo.GetHistory(ctx, task.ID, 20)
	if err != nil {
		return nil, fmt.Errorf("get history: %w", err)
	}

	cfValues, err := s.getCustomFieldsWithMeta(ctx, task.ID)
	if err != nil {
		return nil, fmt.Errorf("get custom field values: %w", err)
	}

	deps, err := s.depRepo.GetDependencies(ctx, task.ID)
	if err != nil {
		return nil, fmt.Errorf("get dependencies: %w", err)
	}
	if deps == nil {
		deps = []models.DependencyDetail{}
	}

	dependents, err := s.depRepo.GetDependents(ctx, task.ID)
	if err != nil {
		return nil, fmt.Errorf("get dependents: %w", err)
	}
	if dependents == nil {
		dependents = []models.DependencyDetail{}
	}
	if children == nil {
		children = []models.Task{}
	}
	if breadcrumbs == nil {
		breadcrumbs = []ports.BreadcrumbItem{}
	}
	if history == nil {
		history = []models.TaskHistory{}
	}

	return &TaskDetail{
		Task:          *task,
		Children:      children,
		ChildrenCount: count,
		Breadcrumbs:   breadcrumbs,
		History:       history,
		CustomFields:  cfValues,
		Dependencies:  deps,
		Dependents:    dependents,
		TimeSummary:   s.loadTimeSummary(ctx, task.ID),
	}, nil
}

// Update applies a partial update to a task and records field-level change history.
// If no fields changed, returns the existing task without writing to DB (per D-11).
// When status transitions to in_review, cr_round is auto-incremented and logged.
// When cr_round exceeds project.cr_round_limit, the REVIEW_LOOP label is attached (best-effort).
func (s *TaskService) Update(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest) (*models.Task, error) {
	old, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := checkProjectAccess(ctx, old.ProjectID); err != nil {
		return nil, err
	}
	if err := s.checkProjectNotArchived(ctx, old.ProjectID); err != nil {
		return nil, err
	}

	// Detect entry transition into in_review (only counts when coming FROM a non-in_review status).
	isEnteringReview := req.Status != nil && *req.Status == "in_review" && old.Status != "in_review"
	newCRRound := old.CRRound

	changes := diffTask(old, req)

	changedBy := middleware.GetChangedBy(ctx)
	// DB CHECK constraint allows only "user" or "api" — default "unknown" to "api" for safety
	if changedBy != "user" && changedBy != "api" {
		changedBy = "api"
	}

	if isEnteringReview {
		newCRRound = old.CRRound + 1
		req.CRRound = &newCRRound
		// Append history entry for cr_round change.
		changes = append(changes, models.TaskHistory{
			TaskID:    id,
			FieldName: "cr_round",
			OldValue:  strPtr(models.IntToString(old.CRRound)),
			NewValue:  strPtr(models.IntToString(newCRRound)),
			ChangedBy: changedBy,
		})
	}

	if len(changes) == 0 {
		return old, nil
	}

	for i := range changes {
		changes[i].TaskID = id
		changes[i].ChangedBy = changedBy
	}

	updatedTask, err := s.repo.UpdateWithHistory(ctx, id, req, changes)
	if err != nil {
		return nil, err
	}

	// Best-effort: record auto time window when leaving a tracked status.
	if req.Status != nil && *req.Status != old.Status && sourceForStatus(old.Status) != "" {
		if err := s.recordAutoWindowForStatus(ctx, id, old.Status); err != nil {
			slog.WarnContext(ctx, "auto time-entry creation failed", "task_id", id, "error", err)
		}
	}

	// Best-effort: attach REVIEW_LOOP label when cr_round exceeds project limit.
	if isEnteringReview && s.labelRepo != nil {
		project, projErr := s.projectRepo.GetByID(ctx, updatedTask.ProjectID)
		if projErr == nil && newCRRound > project.CRRoundLimit {
			if attachErr := s.attachReviewLoopLabel(ctx, updatedTask, changedBy); attachErr != nil {
				slog.WarnContext(ctx, "failed to attach REVIEW_LOOP label", "task_id", id, "error", attachErr)
			}
		}
	}

	return updatedTask, nil
}

// attachReviewLoopLabel finds or creates the REVIEW_LOOP label for the task's project,
// then attaches it to the task if not already present.
func (s *TaskService) attachReviewLoopLabel(ctx context.Context, task *models.Task, changedBy string) error {
	const reviewLoopName = "REVIEW_LOOP"
	const reviewLoopColor = "#ff6b6b"

	labels, err := s.labelRepo.ListByProject(ctx, task.ProjectID)
	if err != nil {
		return fmt.Errorf("list labels: %w", err)
	}

	var reviewLoopID uuid.UUID
	for _, l := range labels {
		if l.Name == reviewLoopName {
			reviewLoopID = l.ID
			break
		}
	}

	// Create the label if it doesn't exist yet.
	if reviewLoopID == (uuid.UUID{}) {
		newLabel := &models.Label{
			ID:        uuid.New(),
			ProjectID: task.ProjectID,
			Name:      reviewLoopName,
			Color:     reviewLoopColor,
		}
		if err := s.labelRepo.Create(ctx, newLabel); err != nil {
			return fmt.Errorf("create REVIEW_LOOP label: %w", err)
		}
		reviewLoopID = newLabel.ID
	}

	// Get current task labels to check if already attached.
	currentLabels, err := s.labelRepo.GetLabelsByTaskID(ctx, task.ID)
	if err != nil {
		return fmt.Errorf("get task labels: %w", err)
	}
	for _, l := range currentLabels {
		if l.ID == reviewLoopID {
			return nil // already attached
		}
	}

	// Attach REVIEW_LOOP alongside existing labels.
	newIDs := make([]uuid.UUID, 0, len(currentLabels)+1)
	for _, l := range currentLabels {
		newIDs = append(newIDs, l.ID)
	}
	newIDs = append(newIDs, reviewLoopID)

	if err := s.labelRepo.SetTaskLabels(ctx, task.ID, newIDs); err != nil {
		return fmt.Errorf("set task labels: %w", err)
	}

	// Log history entry for the label attachment.
	history := []models.TaskHistory{{
		TaskID:    task.ID,
		FieldName: "label",
		OldValue:  nil,
		NewValue:  strPtr(reviewLoopName),
		ChangedBy: changedBy,
	}}
	if err := s.repo.CreateHistoryBatch(ctx, nil, history); err != nil {
		return fmt.Errorf("create label history: %w", err)
	}
	return nil
}

// Delete removes a task. DB cascade handles children and history.
func (s *TaskService) Delete(ctx context.Context, id uuid.UUID) error {
	task, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := checkProjectAccess(ctx, task.ProjectID); err != nil {
		return err
	}
	if err := s.checkProjectNotArchived(ctx, task.ProjectID); err != nil {
		return err
	}
	return s.repo.Delete(ctx, id)
}

// GetHistory returns the full change history for a task.
func (s *TaskService) GetHistory(ctx context.Context, taskID uuid.UUID) ([]models.TaskHistory, error) {
	return s.repo.GetHistory(ctx, taskID, 0)
}

// BulkCreate creates multiple tasks sequentially, returning per-task results.
// Partial success is supported: errors on individual tasks do not abort the batch.
func (s *TaskService) BulkCreate(ctx context.Context, reqs []CreateTaskRequest) []BulkTaskResult {
	results := make([]BulkTaskResult, len(reqs))
	for i, req := range reqs {
		task, err := s.Create(ctx, req)
		results[i] = BulkTaskResult{Index: i, Task: task, Err: err}
	}
	return results
}

// BulkUpdate updates multiple tasks sequentially, reusing the existing Update method
// so history diffing and changed_by context propagation work correctly per-task.
func (s *TaskService) BulkUpdate(ctx context.Context, items []BulkUpdateItem) []BulkTaskResult {
	results := make([]BulkTaskResult, len(items))
	for i, item := range items {
		task, err := s.Update(ctx, item.ID, item.Req)
		results[i] = BulkTaskResult{Index: i, Task: task, Err: err}
	}
	return results
}

// beginTx starts a transaction using the override function if set, otherwise uses s.db.
func (s *TaskService) beginTx(ctx context.Context) (*sqlx.Tx, error) {
	if s.beginTxFn != nil {
		return s.beginTxFn(ctx)
	}
	return s.db.BeginTxx(ctx, nil)
}

// AddDependency creates a dependency: taskID depends on dependsOnID.
// Guards against self-dependency, missing tasks, and circular dependencies (BFS).
// Logs history on both tasks within a single transaction.
func (s *TaskService) AddDependency(ctx context.Context, taskID, dependsOnID uuid.UUID) error {
	if taskID == dependsOnID {
		return domain.ErrSelfDependency
	}

	task, err := s.repo.GetByID(ctx, taskID)
	if err != nil {
		return err
	}
	blocker, err := s.repo.GetByID(ctx, dependsOnID)
	if err != nil {
		return err
	}

	// BFS cycle detection: if taskID appears in blocker's transitive depends-on set, adding this edge creates a cycle.
	reachable, err := s.depRepo.GetAllDependsOn(ctx, dependsOnID)
	if err != nil {
		return fmt.Errorf("cycle check: %w", err)
	}
	for _, id := range reachable {
		if id == taskID {
			return domain.ErrCircularDependency
		}
	}

	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	if tx != nil {
		defer tx.Rollback() //nolint:errcheck
	}

	if err := s.depRepo.Add(ctx, tx, taskID, dependsOnID); err != nil {
		return err
	}

	changedBy := middleware.GetChangedBy(ctx)
	if changedBy != "user" && changedBy != "api" {
		changedBy = "api"
	}

	history := []models.TaskHistory{
		{TaskID: taskID, FieldName: "dependency", OldValue: nil, NewValue: &blocker.Title, ChangedBy: changedBy},
		{TaskID: dependsOnID, FieldName: "dependency", OldValue: nil, NewValue: &task.Title, ChangedBy: changedBy},
	}
	if err := s.repo.CreateHistoryBatch(ctx, tx, history); err != nil {
		return fmt.Errorf("create history: %w", err)
	}

	if tx != nil {
		return tx.Commit()
	}
	return nil
}

// RemoveDependency removes the dependency: taskID no longer depends on dependsOnID.
// Logs history on both tasks within a single transaction.
func (s *TaskService) RemoveDependency(ctx context.Context, taskID, dependsOnID uuid.UUID) error {
	task, err := s.repo.GetByID(ctx, taskID)
	if err != nil {
		return err
	}
	blocker, err := s.repo.GetByID(ctx, dependsOnID)
	if err != nil {
		return err
	}

	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	if tx != nil {
		defer tx.Rollback() //nolint:errcheck
	}

	if err := s.depRepo.Remove(ctx, tx, taskID, dependsOnID); err != nil {
		return err
	}

	changedBy := middleware.GetChangedBy(ctx)
	if changedBy != "user" && changedBy != "api" {
		changedBy = "api"
	}

	history := []models.TaskHistory{
		{TaskID: taskID, FieldName: "dependency", OldValue: &blocker.Title, NewValue: nil, ChangedBy: changedBy},
		{TaskID: dependsOnID, FieldName: "dependency", OldValue: &task.Title, NewValue: nil, ChangedBy: changedBy},
	}
	if err := s.repo.CreateHistoryBatch(ctx, tx, history); err != nil {
		return fmt.Errorf("create history: %w", err)
	}

	if tx != nil {
		return tx.Commit()
	}
	return nil
}

// strPtr returns a pointer to a copy of s.
func strPtr(s string) *string { return &s }

// diffTask computes field-level differences between the old task state and the update request.
// Returns TaskHistory entries for each changed field (without TaskID and ChangedBy set — caller sets those).
func diffTask(old *models.Task, req ports.UpdateTaskRequest) []models.TaskHistory {
	var changes []models.TaskHistory

	if req.Title != nil && *req.Title != old.Title {
		changes = append(changes, models.TaskHistory{
			FieldName: "title",
			OldValue:  strPtr(old.Title),
			NewValue:  strPtr(*req.Title),
		})
	}

	if req.Description != nil && *req.Description != old.Description {
		changes = append(changes, models.TaskHistory{
			FieldName: "description",
			OldValue:  strPtr(old.Description),
			NewValue:  strPtr(*req.Description),
		})
	}

	if req.Status != nil && *req.Status != old.Status {
		changes = append(changes, models.TaskHistory{
			FieldName: "status",
			OldValue:  strPtr(old.Status),
			NewValue:  strPtr(*req.Status),
		})
	}

	if req.Priority != nil && *req.Priority != old.Priority {
		changes = append(changes, models.TaskHistory{
			FieldName: "priority",
			OldValue:  strPtr(old.Priority),
			NewValue:  strPtr(*req.Priority),
		})
	}

	if req.MilestoneID != nil && req.MilestoneID.Set {
		oldVal := models.UUIDToString(old.MilestoneID)
		newVal := models.UUIDToString(req.MilestoneID.Value)
		if oldVal != newVal {
			changes = append(changes, models.TaskHistory{
				FieldName: "milestone_id",
				OldValue:  strPtr(oldVal),
				NewValue:  strPtr(newVal),
			})
		}
	}

	if req.ParentID != nil && req.ParentID.Set {
		oldVal := models.UUIDToString(old.ParentID)
		newVal := models.UUIDToString(req.ParentID.Value)
		if oldVal != newVal {
			changes = append(changes, models.TaskHistory{
				FieldName: "parent_id",
				OldValue:  strPtr(oldVal),
				NewValue:  strPtr(newVal),
			})
		}
	}

	if req.SortOrder != nil && *req.SortOrder != old.SortOrder {
		changes = append(changes, models.TaskHistory{
			FieldName: "sort_order",
			OldValue:  strPtr(models.IntToString(old.SortOrder)),
			NewValue:  strPtr(models.IntToString(*req.SortOrder)),
		})
	}

	return changes
}

// GetTimeMinutesByIDs returns a map of task_id → total_minutes for the given task IDs.
// Missing keys indicate 0 minutes. Delegates to timeEntryRepo if available.
func (s *TaskService) GetTimeMinutesByIDs(ctx context.Context, taskIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	if s.timeEntryRepo == nil {
		return map[uuid.UUID]int{}, nil
	}
	return s.timeEntryRepo.SumMinutesByTaskIDs(ctx, taskIDs)
}

// recordAutoWindowForStatus creates an auto_* time entry for a task that just left fromStatus.
// Delegates to the shared package-level recordAutoWindow helper in task_time_entry_service.go.
func (s *TaskService) recordAutoWindowForStatus(ctx context.Context, taskID uuid.UUID, fromStatus string) error {
	return recordAutoWindow(ctx, s.repo, s.timeEntryRepo, taskID, fromStatus)
}

// loadTimeSummary fetches time summary for a task from the repository.
// Returns nil (not an error) if timeEntryRepo is not configured.
// Total is computed in Go from the already-loaded entries; no extra SumMinutesByTask round-trip.
func (s *TaskService) loadTimeSummary(ctx context.Context, taskID uuid.UUID) *models.TaskTimeSummary {
	if s.timeEntryRepo == nil {
		return nil
	}
	entries, err := s.timeEntryRepo.ListByTask(ctx, taskID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load time summary entries", "task_id", taskID, "error", err)
		return nil
	}
	if entries == nil {
		entries = []models.TaskTimeEntry{}
	}
	total := 0
	for _, e := range entries {
		total += e.DurationMinutes
	}
	return &models.TaskTimeSummary{TotalMinutes: total, Entries: entries}
}

// getCustomFieldsWithMeta returns custom field values for a task, with DiffMeta populated for diff/markdown fields.
func (s *TaskService) getCustomFieldsWithMeta(ctx context.Context, taskID uuid.UUID) ([]models.CustomFieldValue, error) {
	values, err := s.cfRepo.GetValuesByTaskID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if values == nil {
		return []models.CustomFieldValue{}, nil
	}
	enrichWithDiffMeta(ctx, s.cfRepo, taskID, values)
	return values, nil
}
