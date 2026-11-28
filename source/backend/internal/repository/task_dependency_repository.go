package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
)

// TaskDependencyRepository is the sqlx implementation of ports.TaskDependencyRepository.
type TaskDependencyRepository struct {
	db *sqlx.DB
}

// NewTaskDependencyRepository creates a new TaskDependencyRepository.
func NewTaskDependencyRepository(db *sqlx.DB) *TaskDependencyRepository {
	return &TaskDependencyRepository{db: db}
}

// Add inserts a dependency row (task_id depends on depends_on_id) within the given transaction.
// Returns domain.ErrDependencyExists on unique violation or domain.ErrSelfDependency on CHECK violation.
func (r *TaskDependencyRepository) Add(ctx context.Context, tx *sqlx.Tx, taskID, dependsOnID uuid.UUID) error {
	const q = `INSERT INTO task_dependencies (task_id, depends_on_id) VALUES ($1, $2)`
	_, err := tx.ExecContext(ctx, q, taskID, dependsOnID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505": // unique_violation
				return domain.ErrDependencyExists
			case "23514": // check_violation
				return domain.ErrSelfDependency
			}
		}
		return fmt.Errorf("add dependency %s -> %s: %w", taskID, dependsOnID, err)
	}
	return nil
}

// Remove deletes a dependency row within the given transaction.
// Returns domain.ErrNotFound if no such row exists.
func (r *TaskDependencyRepository) Remove(ctx context.Context, tx *sqlx.Tx, taskID, dependsOnID uuid.UUID) error {
	const q = `DELETE FROM task_dependencies WHERE task_id = $1 AND depends_on_id = $2`
	result, err := tx.ExecContext(ctx, q, taskID, dependsOnID)
	if err != nil {
		return fmt.Errorf("remove dependency %s -> %s: %w", taskID, dependsOnID, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("remove dependency rows affected: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// GetDependencies returns the tasks that taskID directly depends on, ordered by task_number ASC.
func (r *TaskDependencyRepository) GetDependencies(ctx context.Context, taskID uuid.UUID) ([]models.DependencyDetail, error) {
	var deps []models.DependencyDetail
	const q = `
		SELECT t.id, t.title, t.status, t.task_number
		FROM task_dependencies td
		JOIN tasks t ON t.id = td.depends_on_id
		WHERE td.task_id = $1
		ORDER BY t.task_number ASC`
	if err := r.db.SelectContext(ctx, &deps, q, taskID); err != nil {
		return nil, fmt.Errorf("get dependencies for task %s: %w", taskID, err)
	}
	return deps, nil
}

// GetDependents returns the tasks that directly depend on taskID, ordered by task_number ASC.
func (r *TaskDependencyRepository) GetDependents(ctx context.Context, taskID uuid.UUID) ([]models.DependencyDetail, error) {
	var deps []models.DependencyDetail
	const q = `
		SELECT t.id, t.title, t.status, t.task_number
		FROM task_dependencies td
		JOIN tasks t ON t.id = td.task_id
		WHERE td.depends_on_id = $1
		ORDER BY t.task_number ASC`
	if err := r.db.SelectContext(ctx, &deps, q, taskID); err != nil {
		return nil, fmt.Errorf("get dependents for task %s: %w", taskID, err)
	}
	return deps, nil
}

// GetAllDependsOn returns all transitively reachable blocker IDs starting from startID via recursive CTE.
// Used for BFS cycle detection before inserting a new dependency.
// Returns an empty (non-nil) slice if there are no reachable blockers.
func (r *TaskDependencyRepository) GetAllDependsOn(ctx context.Context, startID uuid.UUID) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0)
	const q = `
		WITH RECURSIVE reachable AS (
			SELECT depends_on_id AS id FROM task_dependencies WHERE task_id = $1
			UNION
			SELECT td.depends_on_id FROM task_dependencies td
			JOIN reachable r ON td.task_id = r.id
		)
		SELECT id FROM reachable`
	if err := r.db.SelectContext(ctx, &ids, q, startID); err != nil {
		return nil, fmt.Errorf("get all depends-on for task %s: %w", startID, err)
	}
	return ids, nil
}
