package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
)

// MilestoneRepo is the sqlx implementation of ports.MilestoneRepository.
type MilestoneRepo struct {
	db *sqlx.DB
}

// NewMilestoneRepository creates a new MilestoneRepo.
func NewMilestoneRepository(db *sqlx.DB) *MilestoneRepo {
	return &MilestoneRepo{db: db}
}

// Create inserts a new milestone into the database.
func (r *MilestoneRepo) Create(ctx context.Context, m *models.Milestone) error {
	const q = `
		INSERT INTO milestones (id, project_id, name, description, status, due_date, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, project_id, name, description, status, due_date, sort_order, criteria, created_at, updated_at`
	return r.db.QueryRowxContext(ctx, q, m.ID, m.ProjectID, m.Name, m.Description, m.Status, m.DueDate, m.SortOrder).StructScan(m)
}

// ListByProject returns all milestones for a project ordered by sort_order then created_at.
func (r *MilestoneRepo) ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.Milestone, error) {
	var milestones []models.Milestone
	const q = `SELECT * FROM milestones WHERE project_id = $1 ORDER BY sort_order ASC, created_at ASC`
	if err := r.db.SelectContext(ctx, &milestones, q, projectID); err != nil {
		return nil, fmt.Errorf("list milestones for project %s: %w", projectID, err)
	}
	return milestones, nil
}

// ListByProjectWithProgress returns milestones with computed task counts via LEFT JOIN + FILTER aggregate.
// task_count = total tasks in milestone; completed_task_count = tasks with status in ('done','cancelled').
func (r *MilestoneRepo) ListByProjectWithProgress(ctx context.Context, projectID uuid.UUID) ([]models.MilestoneWithProgress, error) {
	const q = `
		SELECT
			m.id, m.project_id, m.name, m.description, m.status, m.due_date,
			m.sort_order, m.criteria, m.created_at, m.updated_at,
			COUNT(t.id)::INT AS task_count,
			COUNT(t.id) FILTER (WHERE t.status IN ('done', 'cancelled'))::INT AS completed_task_count
		FROM milestones m
		LEFT JOIN tasks t ON t.milestone_id = m.id
		WHERE m.project_id = $1
		GROUP BY m.id
		ORDER BY m.sort_order ASC, m.created_at ASC`

	var result []models.MilestoneWithProgress
	if err := r.db.SelectContext(ctx, &result, q, projectID); err != nil {
		return nil, fmt.Errorf("list milestones with progress for project %s: %w", projectID, err)
	}
	if result == nil {
		result = []models.MilestoneWithProgress{}
	}
	return result, nil
}

// GetByID fetches a single milestone by UUID.
// Returns domain.ErrNotFound if no row exists.
func (r *MilestoneRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.Milestone, error) {
	var m models.Milestone
	err := r.db.GetContext(ctx, &m, `SELECT * FROM milestones WHERE id = $1`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get milestone %s: %w", id, err)
	}
	return &m, nil
}

// GetByIDWithProgress fetches a single milestone by UUID with computed task counts.
// Returns domain.ErrNotFound if no row exists.
func (r *MilestoneRepo) GetByIDWithProgress(ctx context.Context, id uuid.UUID) (*models.MilestoneWithProgress, error) {
	const q = `
		SELECT
			m.id, m.project_id, m.name, m.description, m.status, m.due_date,
			m.sort_order, m.criteria, m.created_at, m.updated_at,
			COUNT(t.id)::INT AS task_count,
			COUNT(t.id) FILTER (WHERE t.status IN ('done', 'cancelled'))::INT AS completed_task_count
		FROM milestones m
		LEFT JOIN tasks t ON t.milestone_id = m.id
		WHERE m.id = $1
		GROUP BY m.id`

	var m models.MilestoneWithProgress
	err := r.db.GetContext(ctx, &m, q, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get milestone with progress %s: %w", id, err)
	}
	return &m, nil
}

// Update persists changes to an existing milestone.
// Returns domain.ErrNotFound if the milestone does not exist.
func (r *MilestoneRepo) Update(ctx context.Context, m *models.Milestone) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE milestones SET name=$1, description=$2, status=$3, due_date=$4, sort_order=$5, updated_at=NOW() WHERE id=$6`,
		m.Name, m.Description, m.Status, m.DueDate, m.SortOrder, m.ID)
	if err != nil {
		return fmt.Errorf("update milestone %s: %w", m.ID, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update milestone rows affected: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// updateWithHistoryTx builds a dynamic UPDATE for non-nil request fields and runs it inside tx.
// Returns domain.ErrNotFound if RowsAffected == 0.
func (r *MilestoneRepo) updateWithHistoryTx(ctx context.Context, tx *sqlx.Tx, id uuid.UUID, req ports.UpdateMilestoneRequest) error {
	setClauses := []string{"updated_at = NOW()"}
	args := []interface{}{}
	paramIdx := 1

	if req.Name != nil {
		setClauses = append(setClauses, fmt.Sprintf("name = $%d", paramIdx))
		args = append(args, *req.Name)
		paramIdx++
	}
	if req.Description != nil {
		setClauses = append(setClauses, fmt.Sprintf("description = $%d", paramIdx))
		args = append(args, *req.Description)
		paramIdx++
	}
	if req.Status != nil {
		setClauses = append(setClauses, fmt.Sprintf("status = $%d", paramIdx))
		args = append(args, *req.Status)
		paramIdx++
	}
	if req.DueDate != nil {
		setClauses = append(setClauses, fmt.Sprintf("due_date = $%d", paramIdx))
		args = append(args, *req.DueDate) // *req.DueDate is *time.Time (can be nil for set-to-null)
		paramIdx++
	}
	if req.SortOrder != nil {
		setClauses = append(setClauses, fmt.Sprintf("sort_order = $%d", paramIdx))
		args = append(args, *req.SortOrder)
		paramIdx++
	}
	if req.Criteria != nil {
		setClauses = append(setClauses, fmt.Sprintf("criteria = $%d", paramIdx))
		args = append(args, req.Criteria) // raw bytes; PostgreSQL accepts as JSONB
		paramIdx++
	}

	args = append(args, id)
	q := fmt.Sprintf("UPDATE milestones SET %s WHERE id = $%d",
		strings.Join(setClauses, ", "), paramIdx)

	result, err := tx.ExecContext(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("update milestone in tx %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update milestone tx rows affected: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// UpdateWithHistory updates a milestone and inserts history entries in a single transaction.
// Returns the updated milestone with progress counts fetched after commit.
func (r *MilestoneRepo) UpdateWithHistory(ctx context.Context, id uuid.UUID, req ports.UpdateMilestoneRequest, history []models.MilestoneHistory) (*models.MilestoneWithProgress, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck

	if err := r.updateWithHistoryTx(ctx, tx, id, req); err != nil {
		return nil, err
	}
	if err := r.CreateHistoryBatch(ctx, tx, history); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit tx: %w", err)
	}

	return r.GetByIDWithProgress(ctx, id)
}

// CreateHistoryBatch inserts milestone history entries. If tx is non-nil, uses the transaction;
// otherwise uses the repository's db connection directly.
func (r *MilestoneRepo) CreateHistoryBatch(ctx context.Context, tx *sqlx.Tx, history []models.MilestoneHistory) error {
	const q = `
		INSERT INTO milestone_history (id, milestone_id, field_name, old_value, new_value, changed_by)
		VALUES ($1, $2, $3, $4, $5, $6)`
	for _, h := range history {
		var err error
		if tx != nil {
			_, err = tx.ExecContext(ctx, q, uuid.New(), h.MilestoneID, h.FieldName, h.OldValue, h.NewValue, h.ChangedBy)
		} else {
			_, err = r.db.ExecContext(ctx, q, uuid.New(), h.MilestoneID, h.FieldName, h.OldValue, h.NewValue, h.ChangedBy)
		}
		if err != nil {
			return fmt.Errorf("insert milestone history entry for field %s: %w", h.FieldName, err)
		}
	}
	return nil
}

// Delete hard-deletes a milestone. DB cascade sets milestone_id=NULL on tasks.
// Returns domain.ErrNotFound if the milestone does not exist.
func (r *MilestoneRepo) Delete(ctx context.Context, id uuid.UUID) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM milestones WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete milestone %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete milestone rows affected: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}
