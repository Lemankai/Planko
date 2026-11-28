package ports

import (
	"context"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"taskboard/internal/domain/models"
)

// TaskDependencyRepository defines the persistence contract for task dependencies.
type TaskDependencyRepository interface {
	// Add inserts a dependency row within the given transaction.
	// Returns domain.ErrDependencyExists if the row already exists.
	Add(ctx context.Context, tx *sqlx.Tx, taskID, dependsOnID uuid.UUID) error

	// Remove deletes a dependency row within the given transaction.
	// Returns domain.ErrNotFound if no such row exists.
	Remove(ctx context.Context, tx *sqlx.Tx, taskID, dependsOnID uuid.UUID) error

	// GetDependencies returns the tasks that taskID directly depends on.
	GetDependencies(ctx context.Context, taskID uuid.UUID) ([]models.DependencyDetail, error)

	// GetDependents returns the tasks that directly depend on taskID.
	GetDependents(ctx context.Context, taskID uuid.UUID) ([]models.DependencyDetail, error)

	// GetAllDependsOn returns all transitively reachable blocker IDs starting from startID.
	// Used for BFS cycle detection before inserting a new dependency.
	GetAllDependsOn(ctx context.Context, startID uuid.UUID) ([]uuid.UUID, error)
}
