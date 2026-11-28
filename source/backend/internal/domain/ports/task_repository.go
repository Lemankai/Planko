package ports

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"taskboard/internal/domain/models"
)

// TaskFilter holds all optional filter parameters for listing tasks.
// ProjectID is required — callers should return 400 if absent.
type TaskFilter struct {
	ProjectID   uuid.UUID   // REQUIRED
	Status      string      // optional: "backlog", "todo", "in_progress", "in_review", "changes_requested", "approved", "done", "cancelled"
	Priority    string      // optional: "urgent", "high", "medium", "low", "none"
	MilestoneID *uuid.UUID  // optional
	ParentID    *uuid.UUID  // optional — pointer to distinguish "not set" from "null parent"
	Search      string      // optional — ILIKE on title+description
	LabelIDs    []uuid.UUID // optional — OR semantics: task has at least one of these labels
	Limit       int         // default 50, max 200
	Offset      int         // default 0
	Sort        string      // optional: "priority", "created_at", "updated_at". Empty = default (sort_order, created_at).
	Statuses    []string    // optional: status IN (...) — takes precedence over Status if non-empty
}

// BreadcrumbItem represents a single node in a task's ancestor chain.
type BreadcrumbItem struct {
	ID         uuid.UUID `db:"id" json:"id"`
	Title      string    `db:"title" json:"title"`
	TaskNumber int       `db:"task_number" json:"task_number"`
}

// OptionalUUID represents a UUID field that may be explicitly set to null.
// Set=false means the field was not present in the request.
// Set=true, Value=nil means the field was explicitly set to null.
// Set=true, Value=non-nil means the field was set to a specific UUID.
type OptionalUUID struct {
	Set   bool
	Value *uuid.UUID
}

// UpdateTaskRequest holds optional fields for a task PATCH operation.
// Pointer fields: nil means "not provided in request".
// MilestoneID and ParentID use OptionalUUID to distinguish "not set" from "set to null".
// CRRound is NOT exposed in the HTTP API — it is set internally by TaskService during in_review transitions.
type UpdateTaskRequest struct {
	Title       *string
	Description *string
	Status      *string
	Priority    *string
	MilestoneID *OptionalUUID
	ParentID    *OptionalUUID
	SortOrder   *int
	CRRound     *int
}

// TaskRepository defines the persistence contract for tasks.
type TaskRepository interface {
	Create(ctx context.Context, t *models.Task) error
	List(ctx context.Context, filter TaskFilter) ([]models.Task, map[uuid.UUID]bool, int, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Task, error)
	GetByProjectAndNumber(ctx context.Context, projectID uuid.UUID, taskNumber int) (*models.Task, error)
	Update(ctx context.Context, id uuid.UUID, req UpdateTaskRequest) error
	Delete(ctx context.Context, id uuid.UUID) error
	GetChildren(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error)
	GetChildrenCounts(ctx context.Context, parentIDs []uuid.UUID) (map[uuid.UUID]int, error)
	GetBreadcrumbs(ctx context.Context, taskID uuid.UUID) ([]BreadcrumbItem, error)
	GetHistory(ctx context.Context, taskID uuid.UUID, limit int) ([]models.TaskHistory, error)
	CreateHistoryBatch(ctx context.Context, tx *sqlx.Tx, history []models.TaskHistory) error
	UpdateWithHistory(ctx context.Context, id uuid.UUID, req UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error)
	// GetLastStatusEntry returns the created_at of the most recent task_history row
	// where field_name='status' AND new_value=status for the given taskID.
	// Returns domain.ErrNotFound if no such row exists.
	GetLastStatusEntry(ctx context.Context, taskID uuid.UUID, status string) (*time.Time, error)
}
