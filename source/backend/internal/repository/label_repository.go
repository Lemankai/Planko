package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
)

// LabelRepository is the sqlx implementation of ports.LabelRepository.
type LabelRepository struct {
	db *sqlx.DB
}

// NewLabelRepository creates a new LabelRepository.
func NewLabelRepository(db *sqlx.DB) *LabelRepository {
	return &LabelRepository{db: db}
}

// Create inserts a new label into the database.
func (r *LabelRepository) Create(ctx context.Context, l *models.Label) error {
	const q = `
		INSERT INTO labels (id, project_id, name, color)
		VALUES ($1, $2, $3, $4)
		RETURNING id, project_id, name, color, created_at, updated_at`
	return r.db.QueryRowxContext(ctx, q, l.ID, l.ProjectID, l.Name, l.Color).StructScan(l)
}

// ListByProject returns all labels for a project ordered by name.
func (r *LabelRepository) ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.Label, error) {
	var labels []models.Label
	const q = `SELECT * FROM labels WHERE project_id = $1 ORDER BY name ASC`
	if err := r.db.SelectContext(ctx, &labels, q, projectID); err != nil {
		return nil, fmt.Errorf("list labels for project %s: %w", projectID, err)
	}
	return labels, nil
}

// GetByID fetches a single label by UUID.
// Returns domain.ErrNotFound if no row exists.
func (r *LabelRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Label, error) {
	var l models.Label
	err := r.db.GetContext(ctx, &l, `SELECT * FROM labels WHERE id = $1`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get label %s: %w", id, err)
	}
	return &l, nil
}

// Update persists changes to an existing label.
// Returns domain.ErrNotFound if the label does not exist.
func (r *LabelRepository) Update(ctx context.Context, l *models.Label) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE labels SET name=$1, color=$2, updated_at=NOW() WHERE id=$3`,
		l.Name, l.Color, l.ID)
	if err != nil {
		return fmt.Errorf("update label %s: %w", l.ID, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update label rows affected: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// SetTaskLabels replaces all labels on a task (set semantics) within a transaction.
func (r *LabelRepository) SetTaskLabels(ctx context.Context, taskID uuid.UUID, labelIDs []uuid.UUID) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("set task labels begin tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck

	if _, err := tx.ExecContext(ctx, `DELETE FROM task_labels WHERE task_id = $1`, taskID); err != nil {
		return fmt.Errorf("set task labels delete: %w", err)
	}

	for _, labelID := range labelIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO task_labels (task_id, label_id) VALUES ($1, $2)`,
			taskID, labelID,
		); err != nil {
			return fmt.Errorf("set task labels insert: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("set task labels commit: %w", err)
	}
	return nil
}

// GetLabelsByTaskID returns all labels for a single task, ordered by name.
func (r *LabelRepository) GetLabelsByTaskID(ctx context.Context, taskID uuid.UUID) ([]models.Label, error) {
	var labels []models.Label
	const q = `
		SELECT l.id, l.project_id, l.name, l.color, l.created_at, l.updated_at
		FROM labels l
		JOIN task_labels tl ON tl.label_id = l.id
		WHERE tl.task_id = $1
		ORDER BY l.name`
	if err := r.db.SelectContext(ctx, &labels, q, taskID); err != nil {
		return nil, fmt.Errorf("get labels for task %s: %w", taskID, err)
	}
	return labels, nil
}

// labelRow is used to scan GetLabelsByTaskIDs results (label + which task it belongs to).
type labelRow struct {
	TaskID uuid.UUID `db:"task_id"`
	models.Label
}

// GetLabelsByTaskIDs returns labels for multiple tasks, keyed by task ID (no N+1 query).
func (r *LabelRepository) GetLabelsByTaskIDs(ctx context.Context, taskIDs []uuid.UUID) (map[uuid.UUID][]models.Label, error) {
	result := make(map[uuid.UUID][]models.Label)
	if len(taskIDs) == 0 {
		return result, nil
	}

	const q = `
		SELECT tl.task_id, l.id, l.project_id, l.name, l.color, l.created_at, l.updated_at
		FROM task_labels tl
		JOIN labels l ON l.id = tl.label_id
		WHERE tl.task_id = ANY($1)
		ORDER BY l.name`

	var rows []labelRow
	if err := r.db.SelectContext(ctx, &rows, q, taskIDs); err != nil {
		return nil, fmt.Errorf("get labels for tasks: %w", err)
	}

	for _, row := range rows {
		result[row.TaskID] = append(result[row.TaskID], row.Label)
	}
	return result, nil
}

// Delete hard-deletes a label. DB cascade removes task_labels entries.
// Returns domain.ErrNotFound if the label does not exist.
func (r *LabelRepository) Delete(ctx context.Context, id uuid.UUID) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM labels WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete label %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete label rows affected: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}
