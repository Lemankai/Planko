package ports

import (
	"context"

	"github.com/google/uuid"
	"taskboard/internal/domain/models"
)

// LabelRepository defines the persistence contract for labels.
type LabelRepository interface {
	Create(ctx context.Context, l *models.Label) error
	ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.Label, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Label, error)
	Update(ctx context.Context, l *models.Label) error
	Delete(ctx context.Context, id uuid.UUID) error

	// SetTaskLabels replaces all labels on a task (set semantics, in a transaction).
	SetTaskLabels(ctx context.Context, taskID uuid.UUID, labelIDs []uuid.UUID) error

	// GetLabelsByTaskID returns all labels for a single task.
	GetLabelsByTaskID(ctx context.Context, taskID uuid.UUID) ([]models.Label, error)

	// GetLabelsByTaskIDs returns labels for multiple tasks, keyed by task ID (batch, no N+1).
	GetLabelsByTaskIDs(ctx context.Context, taskIDs []uuid.UUID) (map[uuid.UUID][]models.Label, error)
}
