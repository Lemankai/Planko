package ports

import (
	"context"

	"github.com/google/uuid"
	"taskboard/internal/domain/models"
)

// TaskTimeEntryRepository defines the persistence contract for task time entries.
type TaskTimeEntryRepository interface {
	// Create inserts a new time entry. source, created_by, duration_minutes must be set.
	Create(ctx context.Context, entry *models.TaskTimeEntry) error

	// GetByID returns a single time entry by ID, or domain.ErrNotFound.
	GetByID(ctx context.Context, id uuid.UUID) (*models.TaskTimeEntry, error)

	// ListByTask returns all entries for a task ordered by created_at DESC.
	// TokenName is populated via LEFT JOIN on api_tokens.
	ListByTask(ctx context.Context, taskID uuid.UUID) ([]models.TaskTimeEntry, error)

	// SumMinutesByTask is retained for callers that need only the total; single-task summary paths
	// now compute the total in Go from already-loaded entries.
	SumMinutesByTask(ctx context.Context, taskID uuid.UUID) (int, error)

	// SumMinutesByTaskIDs returns a map of task_id → total_minutes for the given IDs.
	// Only tasks with at least one entry are included in the result map.
	// Callers should treat missing keys as 0.
	SumMinutesByTaskIDs(ctx context.Context, taskIDs []uuid.UUID) (map[uuid.UUID]int, error)

	// Update modifies duration_minutes and/or note on a manual entry.
	// Returns domain.ErrInvalidOperation if the entry source is auto_*
	// (enforced via SQL WHERE source='manual' guard, zero rows affected).
	// Returns domain.ErrNotFound if no entry with the given id exists.
	Update(ctx context.Context, id uuid.UUID, durationMinutes int, note string) error

	// Delete removes a manual entry.
	// Returns domain.ErrInvalidOperation if the entry source is auto_*.
	// Returns domain.ErrNotFound if no entry with the given id exists.
	Delete(ctx context.Context, id uuid.UUID) error

	// CreateAutoEntryIfNotExists inserts an auto_* entry using
	// INSERT ... ON CONFLICT (task_id, started_at, ended_at) WHERE source IN ('auto_dev','auto_cr','auto_merge') DO NOTHING.
	// Returns (created=true, nil) when a new row was inserted,
	// (created=false, nil) when the window already exists (idempotent).
	CreateAutoEntryIfNotExists(ctx context.Context, entry *models.TaskTimeEntry) (created bool, err error)
}
