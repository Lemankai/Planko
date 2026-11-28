package service

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
	"taskboard/internal/middleware"
)

// AgentValidationError represents a domain validation failure from an agent operation.
// It carries a machine-readable code (e.g. "MISSING_REVIEWED_COMMIT") and a human message.
// Handlers detect via errors.As and map to HTTP 422 with the embedded code.
type AgentValidationError struct {
	Code    string
	Message string
}

func (e *AgentValidationError) Error() string { return e.Message }

// AgentServicer defines the business logic interface for agent-optimized atomic endpoints.
type AgentServicer interface {
	ChangeStatus(ctx context.Context, taskID uuid.UUID, newStatus string) (*StatusChangeResult, error)
	SubmitForReview(ctx context.Context, taskID uuid.UUID, reviewedCommit string) (*TaskDetail, error)
	CRDecision(ctx context.Context, taskID uuid.UUID, decision, crNotes string) (*TaskDetail, error)
	MergeComplete(ctx context.Context, taskID uuid.UUID, outcome, mergeIssues string) (*TaskDetail, error)
	NextTask(ctx context.Context, projectID uuid.UUID, role string) (*TaskDetail, error)
	GetTaskWithContext(ctx context.Context, taskID uuid.UUID, contextRole string) (*TaskWithAgentContext, error)
	GetStatus(ctx context.Context, taskID uuid.UUID) (*StatusSnapshot, error)
}

// StatusChangeResult is the lightweight response for ChangeStatus.
type StatusChangeResult struct {
	TaskID         uuid.UUID `json:"task_id"`
	TaskNumber     int       `json:"task_number"`
	PreviousStatus string    `json:"previous_status"`
	Status         string    `json:"status"`
	ChangedAt      time.Time `json:"changed_at"`
}

// StatusSnapshot is the lightweight response for GetStatus.
type StatusSnapshot struct {
	TaskID     uuid.UUID `json:"task_id"`
	TaskNumber int       `json:"task_number"`
	Status     string    `json:"status"`
	CRRound    int       `json:"cr_round"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// AgentContext carries role-specific contextual data for an agent.
type AgentContext struct {
	CRRound             int    `json:"cr_round"`
	ProjectCRRoundLimit int    `json:"project_cr_round_limit"`
	CRNotes             string `json:"cr_notes"`
	MergeIssues         string `json:"merge_issues"`
	ReviewedCommit      string `json:"reviewed_commit"`
}

// TaskWithAgentContext wraps a TaskDetail with agent-specific context.
type TaskWithAgentContext struct {
	TaskDetail
	AgentContext AgentContext `json:"agent_context"`
}

// AgentService implements AgentServicer.
type AgentService struct {
	taskRepo      ports.TaskRepository
	cfRepo        ports.CustomFieldRepository
	projectRepo   ports.ProjectRepository
	depRepo       ports.TaskDependencyRepository
	labelRepo     ports.LabelRepository
	timeEntryRepo ports.TaskTimeEntryRepository
	db            *sqlx.DB
	// beginTxFn allows overriding transaction creation in tests.
	beginTxFn func(ctx context.Context) (*sqlx.Tx, error)
}

// NewAgentService creates a new AgentService.
// timeEntryRepo may be nil; auto time tracking will be skipped if nil.
func NewAgentService(
	taskRepo ports.TaskRepository,
	cfRepo ports.CustomFieldRepository,
	projectRepo ports.ProjectRepository,
	depRepo ports.TaskDependencyRepository,
	labelRepo ports.LabelRepository,
	db *sqlx.DB,
	timeEntryRepo ports.TaskTimeEntryRepository,
) *AgentService {
	return &AgentService{
		taskRepo:      taskRepo,
		cfRepo:        cfRepo,
		projectRepo:   projectRepo,
		depRepo:       depRepo,
		labelRepo:     labelRepo,
		timeEntryRepo: timeEntryRepo,
		db:            db,
	}
}

// beginTx starts a transaction using the override function if set.
func (s *AgentService) beginTx(ctx context.Context) (*sqlx.Tx, error) {
	if s.beginTxFn != nil {
		return s.beginTxFn(ctx)
	}
	return s.db.BeginTxx(ctx, nil)
}

// normalizeChangedBy normalizes the changedBy value from context.
func normalizeChangedBy(ctx context.Context) string {
	changedBy := middleware.GetChangedBy(ctx)
	if changedBy != "user" && changedBy != "api" {
		changedBy = "api"
	}
	return changedBy
}

// recordAutoWindowForStatus creates an auto_* time entry for a task that just left fromStatus.
// Delegates to the shared package-level recordAutoWindow helper in task_time_entry_service.go.
// Best-effort: errors are logged but do not block the caller.
func (s *AgentService) recordAutoWindowForStatus(ctx context.Context, taskID uuid.UUID, fromStatus string) {
	if err := recordAutoWindow(ctx, s.taskRepo, s.timeEntryRepo, taskID, fromStatus); err != nil {
		slog.WarnContext(ctx, "auto time-entry creation failed", "task_id", taskID, "from_status", fromStatus, "error", err)
	}
}

// findCFDefByName performs a case-sensitive exact match lookup by field name.
func findCFDefByName(defs []models.CustomFieldDefinition, name string) (*models.CustomFieldDefinition, bool) {
	for i := range defs {
		if defs[i].Name == name {
			return &defs[i], true
		}
	}
	return nil, false
}

// buildTaskDetail hydrates a task into a TaskDetail with all related data.
func (s *AgentService) buildTaskDetail(ctx context.Context, task *models.Task) (*TaskDetail, error) {
	children, count, err := s.taskRepo.GetChildren(ctx, task.ID)
	if err != nil {
		return nil, fmt.Errorf("get children: %w", err)
	}

	breadcrumbs, err := s.taskRepo.GetBreadcrumbs(ctx, task.ID)
	if err != nil {
		return nil, fmt.Errorf("get breadcrumbs: %w", err)
	}

	history, err := s.taskRepo.GetHistory(ctx, task.ID, 20)
	if err != nil {
		return nil, fmt.Errorf("get history: %w", err)
	}

	cfValues, err := s.cfRepo.GetValuesByTaskID(ctx, task.ID)
	if err != nil {
		return nil, fmt.Errorf("get custom field values: %w", err)
	}
	if cfValues == nil {
		cfValues = []models.CustomFieldValue{}
	}
	enrichWithDiffMeta(ctx, s.cfRepo, task.ID, cfValues)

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

	var labels []models.Label
	if s.labelRepo != nil {
		labels, err = s.labelRepo.GetLabelsByTaskID(ctx, task.ID)
		if err != nil {
			return nil, fmt.Errorf("get labels: %w", err)
		}
	}
	if labels == nil {
		labels = []models.Label{}
	}

	var timeSummary *models.TaskTimeSummary
	if s.timeEntryRepo != nil {
		entries, teErr := s.timeEntryRepo.ListByTask(ctx, task.ID)
		if teErr == nil {
			if entries == nil {
				entries = []models.TaskTimeEntry{}
			}
			total := 0
			for _, e := range entries {
				total += e.DurationMinutes
			}
			timeSummary = &models.TaskTimeSummary{TotalMinutes: total, Entries: entries}
		}
	}

	return &TaskDetail{
		Task:          *task,
		Labels:        labels,
		Children:      children,
		ChildrenCount: count,
		Breadcrumbs:   breadcrumbs,
		History:       history,
		CustomFields:  cfValues,
		Dependencies:  deps,
		Dependents:    dependents,
		TimeSummary:   timeSummary,
	}, nil
}

// getCFValueByName returns the value string for a named custom field, or "" if absent.
func getCFValueByName(values []models.CustomFieldValue, name string) string {
	for _, v := range values {
		if v.FieldName == name {
			return v.Value
		}
	}
	return ""
}

// ChangeStatus atomically changes a task's status and records history.
// Idempotent: if task is already in newStatus, returns current state with no DB write.
func (s *AgentService) ChangeStatus(ctx context.Context, taskID uuid.UUID, newStatus string) (*StatusChangeResult, error) {
	// Defense-in-depth: handler also validates against ValidStatuses and returns 400 BAD_REQUEST
	// before reaching here. This guard catches direct service callers (tests, future code).
	if !ValidStatuses[newStatus] {
		return nil, &AgentValidationError{Code: "INVALID_STATUS", Message: fmt.Sprintf("invalid status %q", newStatus)}
	}

	task, err := s.taskRepo.GetByID(ctx, taskID)
	if err != nil {
		return nil, err
	}

	if err := checkProjectAccess(ctx, task.ProjectID); err != nil {
		return nil, err
	}

	// Check project not archived
	project, err := s.projectRepo.GetByID(ctx, task.ProjectID)
	if err != nil {
		return nil, err
	}
	if project.Status == "archived" {
		return nil, domain.ErrProjectArchived
	}

	previousStatus := task.Status

	// Idempotent: same status → no write
	if task.Status == newStatus {
		return &StatusChangeResult{
			TaskID:         task.ID,
			TaskNumber:     task.TaskNumber,
			PreviousStatus: task.Status,
			Status:         task.Status,
			ChangedAt:      task.UpdatedAt,
		}, nil
	}

	changedBy := normalizeChangedBy(ctx)

	// Handle in_review transition: auto-increment cr_round (same as TaskService.Update)
	req := ports.UpdateTaskRequest{Status: &newStatus}
	changes := []models.TaskHistory{
		{TaskID: taskID, FieldName: "status", OldValue: strPtr(previousStatus), NewValue: strPtr(newStatus), ChangedBy: changedBy},
	}

	isEnteringReview := newStatus == "in_review" && task.Status != "in_review"
	if isEnteringReview {
		newCRRound := task.CRRound + 1
		req.CRRound = &newCRRound
		changes = append(changes, models.TaskHistory{
			TaskID:    taskID,
			FieldName: "cr_round",
			OldValue:  strPtr(models.IntToString(task.CRRound)),
			NewValue:  strPtr(models.IntToString(newCRRound)),
			ChangedBy: changedBy,
		})
	}

	updatedTask, err := s.taskRepo.UpdateWithHistory(ctx, taskID, req, changes)
	if err != nil {
		return nil, fmt.Errorf("update task status: %w", err)
	}

	// Best-effort: record auto time window when leaving a tracked status.
	if sourceForStatus(previousStatus) != "" && newStatus != previousStatus {
		s.recordAutoWindowForStatus(ctx, taskID, previousStatus)
	}

	return &StatusChangeResult{
		TaskID:         updatedTask.ID,
		TaskNumber:     updatedTask.TaskNumber,
		PreviousStatus: previousStatus,
		Status:         updatedTask.Status,
		ChangedAt:      updatedTask.UpdatedAt,
	}, nil
}

// SubmitForReview atomically upserts the reviewed_commit custom field and flips status to in_review.
// diff_content is no longer required or written — the diff is sourced from local git via the reviewed_commit hash.
func (s *AgentService) SubmitForReview(ctx context.Context, taskID uuid.UUID, reviewedCommit string) (*TaskDetail, error) {
	if reviewedCommit == "" {
		return nil, &AgentValidationError{Code: "MISSING_REVIEWED_COMMIT", Message: "reviewed_commit is required"}
	}

	task, err := s.taskRepo.GetByID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if err := checkProjectAccess(ctx, task.ProjectID); err != nil {
		return nil, err
	}
	project, err := s.projectRepo.GetByID(ctx, task.ProjectID)
	if err != nil {
		return nil, err
	}
	if project.Status == "archived" {
		return nil, domain.ErrProjectArchived
	}

	if task.Status != "in_progress" && task.Status != "changes_requested" {
		return nil, &AgentValidationError{
			Code:    "INVALID_STATUS_TRANSITION",
			Message: fmt.Sprintf("task must be in_progress or changes_requested to submit for review (current: %s)", task.Status),
		}
	}

	defs, err := s.cfRepo.ListDefinitionsByProjectAndType(ctx, task.ProjectID, "task")
	if err != nil {
		return nil, fmt.Errorf("list CF definitions: %w", err)
	}

	rcDef, ok := findCFDefByName(defs, "Reviewed Commit")
	if !ok || (rcDef.FieldType != "text" && rcDef.FieldType != "markdown") {
		return nil, &AgentValidationError{Code: "MISSING_REVIEWED_COMMIT_FIELD", Message: "project must have a 'Reviewed Commit' custom field definition"}
	}

	changedBy := normalizeChangedBy(ctx)
	newStatus := "in_review"
	isEnteringReview := task.Status != "in_review"
	newCRRound := task.CRRound
	if isEnteringReview {
		newCRRound = task.CRRound + 1
	}

	req := ports.UpdateTaskRequest{Status: &newStatus}
	changes := []models.TaskHistory{
		{TaskID: taskID, FieldName: "status", OldValue: strPtr(task.Status), NewValue: strPtr(newStatus), ChangedBy: changedBy},
	}
	if isEnteringReview {
		req.CRRound = &newCRRound
		changes = append(changes, models.TaskHistory{
			TaskID:    taskID,
			FieldName: "cr_round",
			OldValue:  strPtr(models.IntToString(task.CRRound)),
			NewValue:  strPtr(models.IntToString(newCRRound)),
			ChangedBy: changedBy,
		})
	}

	// NOTE: CF upsert (this tx) and task UpdateWithHistory (inner tx in repo)
	// are not fully atomic — a failure between commits leaves CF written but task status stale.
	// TODO(atomicity): introduce TaskRepository.UpdateWithHistoryTx(tx) so the whole
	// agent operation runs in a single transaction. Deferred — 6 production callers
	// across task_service, milestone_service, agent_service require coordinated update.
	tx, err := s.beginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	if tx != nil {
		defer tx.Rollback() //nolint:errcheck
	}

	cfValues := []models.CustomFieldValue{
		{TaskID: taskID, FieldID: rcDef.ID, Value: reviewedCommit},
	}
	if err := s.cfRepo.UpsertValues(ctx, tx, cfValues); err != nil {
		return nil, fmt.Errorf("upsert CF values: %w", err)
	}

	updatedTask, err := s.taskRepo.UpdateWithHistory(ctx, taskID, req, changes)
	if err != nil {
		return nil, fmt.Errorf("update task: %w", err)
	}

	if tx != nil {
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("commit: %w", err)
		}
	}

	// Best-effort: record auto time window for whichever tracked status the task is leaving.
	// changes_requested -> sourceForStatus("changes_requested") == "" -> no-op.
	// in_progress -> auto_dev window.
	s.recordAutoWindowForStatus(ctx, taskID, task.Status)

	return s.buildTaskDetail(ctx, updatedTask)
}

// CRDecision applies a code review decision (approved or changes_requested) to a task.
func (s *AgentService) CRDecision(ctx context.Context, taskID uuid.UUID, decision, crNotes string) (*TaskDetail, error) {
	task, err := s.taskRepo.GetByID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if err := checkProjectAccess(ctx, task.ProjectID); err != nil {
		return nil, err
	}

	if task.Status != "in_review" {
		return nil, &AgentValidationError{Code: "INVALID_STATUS_TRANSITION", Message: "task must be in_review status"}
	}

	project, err := s.projectRepo.GetByID(ctx, task.ProjectID)
	if err != nil {
		return nil, err
	}
	if project.Status == "archived" {
		return nil, domain.ErrProjectArchived
	}

	defs, err := s.cfRepo.ListDefinitionsByProjectAndType(ctx, task.ProjectID, "task")
	if err != nil {
		return nil, fmt.Errorf("list CF definitions: %w", err)
	}

	changedBy := normalizeChangedBy(ctx)

	// NOTE: CF upsert (this tx) and task UpdateWithHistory (inner tx in repo)
	// are not fully atomic — a failure between commits leaves CF written but task status stale.
	// TODO(atomicity): introduce TaskRepository.UpdateWithHistoryTx(tx) so the whole
	// agent operation runs in a single transaction. Deferred — 6 production callers
	// across task_service, milestone_service, agent_service require coordinated update.
	tx, err := s.beginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	if tx != nil {
		defer tx.Rollback() //nolint:errcheck
	}

	var (
		newStatus string
		req       ports.UpdateTaskRequest
		changes   []models.TaskHistory
	)

	switch decision {
	case "changes_requested":
		crNotesDef, ok := findCFDefByName(defs, "CR Notes")
		if !ok || (crNotesDef.FieldType != "text" && crNotesDef.FieldType != "markdown") {
			return nil, &AgentValidationError{Code: "MISSING_CR_NOTES_FIELD", Message: "project must have a 'CR Notes' custom field definition"}
		}
		if crNotes == "" {
			return nil, &AgentValidationError{Code: "MISSING_CR_NOTES", Message: "cr_notes is required for changes_requested"}
		}
		// Check CR round limit BEFORE incrementing; 0 means no limit
		newCRRound := task.CRRound + 1
		if project.CRRoundLimit > 0 && newCRRound > project.CRRoundLimit {
			return nil, &AgentValidationError{Code: "CR_ROUND_LIMIT_EXCEEDED", Message: fmt.Sprintf("CR round limit of %d exceeded", project.CRRoundLimit)}
		}

		newStatus = "changes_requested"
		req = ports.UpdateTaskRequest{
			Status:  &newStatus,
			CRRound: &newCRRound,
		}
		changes = []models.TaskHistory{
			{TaskID: taskID, FieldName: "status", OldValue: strPtr(task.Status), NewValue: strPtr(newStatus), ChangedBy: changedBy},
			{TaskID: taskID, FieldName: "cr_round", OldValue: strPtr(models.IntToString(task.CRRound)), NewValue: strPtr(models.IntToString(newCRRound)), ChangedBy: changedBy},
		}

		if err := s.cfRepo.UpsertValues(ctx, tx, []models.CustomFieldValue{
			{TaskID: taskID, FieldID: crNotesDef.ID, Value: crNotes},
		}); err != nil {
			return nil, fmt.Errorf("upsert CR Notes: %w", err)
		}

	case "approved":
		newStatus = "approved"
		req = ports.UpdateTaskRequest{Status: &newStatus}
		changes = []models.TaskHistory{
			{TaskID: taskID, FieldName: "status", OldValue: strPtr(task.Status), NewValue: strPtr(newStatus), ChangedBy: changedBy},
		}

		if crNotes != "" {
			crNotesDef, ok := findCFDefByName(defs, "CR Notes")
			if !ok || (crNotesDef.FieldType != "text" && crNotesDef.FieldType != "markdown") {
				return nil, &AgentValidationError{Code: "MISSING_CR_NOTES_FIELD", Message: "project must have a 'CR Notes' custom field definition"}
			}
			if err := s.cfRepo.UpsertValues(ctx, tx, []models.CustomFieldValue{
				{TaskID: taskID, FieldID: crNotesDef.ID, Value: crNotes},
			}); err != nil {
				return nil, fmt.Errorf("upsert CR Notes: %w", err)
			}
		}
	}

	updatedTask, err := s.taskRepo.UpdateWithHistory(ctx, taskID, req, changes)
	if err != nil {
		return nil, fmt.Errorf("update task: %w", err)
	}

	if tx != nil {
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("commit: %w", err)
		}
	}

	// Best-effort: record auto_cr window for the in_review phase the task just left.
	// Both approved and changes_requested decisions close the CR window.
	s.recordAutoWindowForStatus(ctx, taskID, "in_review")

	return s.buildTaskDetail(ctx, updatedTask)
}

// MergeComplete handles the 5 possible outcomes of a merge attempt.
func (s *AgentService) MergeComplete(ctx context.Context, taskID uuid.UUID, outcome, mergeIssues string) (*TaskDetail, error) {
	task, err := s.taskRepo.GetByID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if err := checkProjectAccess(ctx, task.ProjectID); err != nil {
		return nil, err
	}

	if task.Status != "approved" {
		return nil, &AgentValidationError{Code: "INVALID_STATUS_TRANSITION", Message: "task must be in approved status"}
	}

	project, err := s.projectRepo.GetByID(ctx, task.ProjectID)
	if err != nil {
		return nil, err
	}
	if project.Status == "archived" {
		return nil, domain.ErrProjectArchived
	}

	changedBy := normalizeChangedBy(ctx)

	var (
		newStatus           string
		incrementRound      bool
		requiresMergeIssues bool
		skipStatusUpdate    bool // true for blocked_push (status stays approved)
	)

	switch outcome {
	case "done":
		newStatus = "done"
	case "blocked_conflicts", "blocked_tests":
		newStatus = "changes_requested"
		incrementRound = true
		requiresMergeIssues = true
	case "blocked_tamper":
		newStatus = "in_review"
		requiresMergeIssues = true
	case "blocked_push":
		newStatus = task.Status // approved — no status change
		skipStatusUpdate = true
		requiresMergeIssues = true
	}

	if requiresMergeIssues && mergeIssues == "" {
		return nil, &AgentValidationError{Code: "MISSING_MERGE_ISSUES", Message: "merge_issues is required for this outcome"}
	}

	var mergeIssuesDef *models.CustomFieldDefinition
	if requiresMergeIssues {
		defs, err := s.cfRepo.ListDefinitionsByProjectAndType(ctx, task.ProjectID, "task")
		if err != nil {
			return nil, fmt.Errorf("list CF definitions: %w", err)
		}
		def, ok := findCFDefByName(defs, "Merge Issues")
		if !ok || (def.FieldType != "text" && def.FieldType != "markdown") {
			return nil, &AgentValidationError{Code: "MISSING_MERGE_ISSUES_FIELD", Message: "project must have a 'Merge Issues' custom field definition"}
		}
		mergeIssuesDef = def
	}

	// NOTE: CF upsert (this tx) and task UpdateWithHistory (inner tx in repo)
	// are not fully atomic — a failure between commits leaves CF written but task status stale.
	// TODO(atomicity): introduce TaskRepository.UpdateWithHistoryTx(tx) so the whole
	// agent operation runs in a single transaction. Deferred — 6 production callers
	// across task_service, milestone_service, agent_service require coordinated update.
	tx, err := s.beginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	if tx != nil {
		defer tx.Rollback() //nolint:errcheck
	}

	if mergeIssuesDef != nil && mergeIssues != "" {
		if err := s.cfRepo.UpsertValues(ctx, tx, []models.CustomFieldValue{
			{TaskID: taskID, FieldID: mergeIssuesDef.ID, Value: mergeIssues},
		}); err != nil {
			return nil, fmt.Errorf("upsert Merge Issues: %w", err)
		}
	}

	var updatedTask *models.Task
	if skipStatusUpdate {
		// blocked_push: commit CF upsert only, no status change
		if tx != nil {
			if err := tx.Commit(); err != nil {
				return nil, fmt.Errorf("commit: %w", err)
			}
		}
		// Re-fetch to get current state for buildTaskDetail
		updatedTask, err = s.taskRepo.GetByID(ctx, taskID)
		if err != nil {
			return nil, fmt.Errorf("re-fetch task after blocked_push: %w", err)
		}
	} else {
		req := ports.UpdateTaskRequest{Status: &newStatus}
		changes := []models.TaskHistory{
			{TaskID: taskID, FieldName: "status", OldValue: strPtr(task.Status), NewValue: strPtr(newStatus), ChangedBy: changedBy},
		}
		if incrementRound {
			newCRRound := task.CRRound + 1
			req.CRRound = &newCRRound
			changes = append(changes, models.TaskHistory{
				TaskID:    taskID,
				FieldName: "cr_round",
				OldValue:  strPtr(models.IntToString(task.CRRound)),
				NewValue:  strPtr(models.IntToString(newCRRound)),
				ChangedBy: changedBy,
			})
		}

		updatedTask, err = s.taskRepo.UpdateWithHistory(ctx, taskID, req, changes)
		if err != nil {
			return nil, fmt.Errorf("update task: %w", err)
		}

		if tx != nil {
			if err := tx.Commit(); err != nil {
				return nil, fmt.Errorf("commit: %w", err)
			}
		}

		// Best-effort: record auto_merge window for the approved phase the task just left.
		// Only fires when !skipStatusUpdate (i.e. outcome=done or blocked_conflicts/tests/tamper).
		// blocked_push (skipStatusUpdate=true) must NOT record a window.
		s.recordAutoWindowForStatus(ctx, taskID, "approved")
	}

	return s.buildTaskDetail(ctx, updatedTask)
}

// priorityWeight maps priority strings to sortable weights (lower = higher priority).
var priorityWeight = map[string]int{
	"urgent": 0,
	"high":   1,
	"medium": 2,
	"low":    3,
	"none":   4,
}

// NextTask returns the next recommended task for the given role, or nil if the queue is empty.
func (s *AgentService) NextTask(ctx context.Context, projectID uuid.UUID, role string) (*TaskDetail, error) {
	if role != "dev" && role != "cr" && role != "merge" {
		return nil, &AgentValidationError{Code: "INVALID_CONTEXT", Message: fmt.Sprintf("invalid role %q", role)}
	}

	if err := checkProjectAccess(ctx, projectID); err != nil {
		return nil, err
	}

	filter := ports.TaskFilter{
		ProjectID: projectID,
		Limit:     200,
	}
	switch role {
	case "dev":
		filter.Statuses = []string{"todo", "changes_requested"}
	case "cr":
		filter.Status = "in_review"
	case "merge":
		filter.Status = "approved"
	}

	tasks, blockedMap, _, err := s.taskRepo.List(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}

	var candidates []models.Task

	switch role {
	case "dev":
		for _, t := range tasks {
			if !blockedMap[t.ID] {
				candidates = append(candidates, t)
			}
		}
		// Sort by priority weight, then created_at asc
		sort.Slice(candidates, func(i, j int) bool {
			wi := priorityWeight[candidates[i].Priority]
			wj := priorityWeight[candidates[j].Priority]
			if wi != wj {
				return wi < wj
			}
			return candidates[i].CreatedAt.Before(candidates[j].CreatedAt)
		})

	case "cr":
		candidates = tasks
		// Sort by updated_at asc (oldest review queue first)
		sort.Slice(candidates, func(i, j int) bool {
			return candidates[i].UpdatedAt.Before(candidates[j].UpdatedAt)
		})

	case "merge":
		candidates = tasks
		// Sort by updated_at asc
		sort.Slice(candidates, func(i, j int) bool {
			return candidates[i].UpdatedAt.Before(candidates[j].UpdatedAt)
		})
	}

	if len(candidates) == 0 {
		return nil, nil //nolint:nilnil
	}

	return s.buildTaskDetail(ctx, &candidates[0])
}

// GetTaskWithContext returns a task's detail enriched with agent context fields.
func (s *AgentService) GetTaskWithContext(ctx context.Context, taskID uuid.UUID, contextRole string) (*TaskWithAgentContext, error) {
	if contextRole != "" && contextRole != "dev" && contextRole != "cr" && contextRole != "merge" {
		return nil, &AgentValidationError{Code: "INVALID_CONTEXT", Message: fmt.Sprintf("invalid context role %q", contextRole)}
	}

	task, err := s.taskRepo.GetByID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if err := checkProjectAccess(ctx, task.ProjectID); err != nil {
		return nil, err
	}

	project, err := s.projectRepo.GetByID(ctx, task.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("get project: %w", err)
	}

	detail, err := s.buildTaskDetail(ctx, task)
	if err != nil {
		return nil, err
	}

	agentCtx := AgentContext{
		CRRound:             task.CRRound,
		ProjectCRRoundLimit: project.CRRoundLimit,
		CRNotes:             getCFValueByName(detail.CustomFields, "CR Notes"),
		MergeIssues:         getCFValueByName(detail.CustomFields, "Merge Issues"),
		ReviewedCommit:      getCFValueByName(detail.CustomFields, "Reviewed Commit"),
	}

	return &TaskWithAgentContext{
		TaskDetail:   *detail,
		AgentContext: agentCtx,
	}, nil
}

// GetStatus returns a lightweight status snapshot for a task.
func (s *AgentService) GetStatus(ctx context.Context, taskID uuid.UUID) (*StatusSnapshot, error) {
	task, err := s.taskRepo.GetByID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if err := checkProjectAccess(ctx, task.ProjectID); err != nil {
		return nil, err
	}

	return &StatusSnapshot{
		TaskID:     task.ID,
		TaskNumber: task.TaskNumber,
		Status:     task.Status,
		CRRound:    task.CRRound,
		UpdatedAt:  task.UpdatedAt,
	}, nil
}
