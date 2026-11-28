package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	// TODO(time-entry-batch): audit other ANY($N) call sites (task_repository.go LabelIDs) for the same serialization concern; out of scope here.
	"github.com/lib/pq"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
)

// TaskTimeEntryRepository is the sqlx implementation for time entries.
type TaskTimeEntryRepository struct {
	db *sqlx.DB
}

// NewTaskTimeEntryRepository creates a new TaskTimeEntryRepository.
func NewTaskTimeEntryRepository(db *sqlx.DB) *TaskTimeEntryRepository {
	return &TaskTimeEntryRepository{db: db}
}

// Create inserts a new time entry.
func (r *TaskTimeEntryRepository) Create(ctx context.Context, entry *models.TaskTimeEntry) error {
	const q = `
		INSERT INTO task_time_entries (id, task_id, duration_minutes, note, source, created_by, token_id, started_at, ended_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, task_id, duration_minutes, note, source, created_by, token_id, started_at, ended_at, created_at`
	return r.db.QueryRowxContext(ctx, q,
		entry.ID, entry.TaskID, entry.DurationMinutes, entry.Note, entry.Source,
		entry.CreatedBy, entry.TokenID, entry.StartedAt, entry.EndedAt,
	).StructScan(entry)
}

// GetByID returns a single time entry by ID.
func (r *TaskTimeEntryRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.TaskTimeEntry, error) {
	const q = `
		SELECT te.id, te.task_id, te.duration_minutes, te.note, te.source, te.created_by,
		       te.token_id, te.started_at, te.ended_at, te.created_at,
		       t.name AS token_name
		FROM task_time_entries te
		LEFT JOIN api_tokens t ON te.token_id = t.id
		WHERE te.id = $1`
	var entry models.TaskTimeEntry
	if err := r.db.QueryRowxContext(ctx, q, id).StructScan(&entry); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get time entry %s: %w", id, err)
	}
	return &entry, nil
}

// ListByTask returns all entries for a task ordered by created_at DESC.
func (r *TaskTimeEntryRepository) ListByTask(ctx context.Context, taskID uuid.UUID) ([]models.TaskTimeEntry, error) {
	const q = `
		SELECT te.id, te.task_id, te.duration_minutes, te.note, te.source, te.created_by,
		       te.token_id, te.started_at, te.ended_at, te.created_at,
		       t.name AS token_name
		FROM task_time_entries te
		LEFT JOIN api_tokens t ON te.token_id = t.id
		WHERE te.task_id = $1
		ORDER BY te.created_at DESC`
	var entries []models.TaskTimeEntry
	if err := r.db.SelectContext(ctx, &entries, q, taskID); err != nil {
		return nil, fmt.Errorf("list time entries for task %s: %w", taskID, err)
	}
	if entries == nil {
		entries = []models.TaskTimeEntry{}
	}
	return entries, nil
}

// SumMinutesByTask returns the sum of duration_minutes for a task (0 if no entries).
func (r *TaskTimeEntryRepository) SumMinutesByTask(ctx context.Context, taskID uuid.UUID) (int, error) {
	const q = `SELECT COALESCE(SUM(duration_minutes), 0) FROM task_time_entries WHERE task_id = $1`
	var total int
	if err := r.db.QueryRowxContext(ctx, q, taskID).Scan(&total); err != nil {
		return 0, fmt.Errorf("sum minutes for task %s: %w", taskID, err)
	}
	return total, nil
}

// SumMinutesByTaskIDs returns a map of task_id → total_minutes for tasks with at least one entry.
func (r *TaskTimeEntryRepository) SumMinutesByTaskIDs(ctx context.Context, taskIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	if len(taskIDs) == 0 {
		return map[uuid.UUID]int{}, nil
	}
	const q = `
		SELECT task_id, SUM(duration_minutes) AS total
		FROM task_time_entries
		WHERE task_id = ANY($1)
		GROUP BY task_id`
	type row struct {
		TaskID uuid.UUID `db:"task_id"`
		Total  int       `db:"total"`
	}
	var rows []row
	// pq.Array wraps the uuid slice for Postgres ANY($1) — required because pgx/stdlib does not auto-convert []uuid.UUID.
	if err := r.db.SelectContext(ctx, &rows, q, pq.Array(taskIDs)); err != nil {
		return nil, fmt.Errorf("sum minutes by task ids: %w", err)
	}
	result := make(map[uuid.UUID]int, len(rows))
	for _, rw := range rows {
		result[rw.TaskID] = rw.Total
	}
	return result, nil
}

// Update modifies duration_minutes and note on a manual entry.
// Returns domain.ErrInvalidOperation when entry is auto_* (SQL guard: WHERE source='manual').
func (r *TaskTimeEntryRepository) Update(ctx context.Context, id uuid.UUID, durationMinutes int, note string) error {
	const q = `UPDATE task_time_entries SET duration_minutes=$2, note=$3 WHERE id=$1 AND source='manual'`
	result, err := r.db.ExecContext(ctx, q, id, durationMinutes, note)
	if err != nil {
		return fmt.Errorf("update time entry %s: %w", id, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected check: %w", err)
	}
	if affected == 0 {
		var exists int
		scanErr := r.db.QueryRowxContext(ctx, `SELECT 1 FROM task_time_entries WHERE id=$1`, id).Scan(&exists)
		if errors.Is(scanErr, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if scanErr != nil {
			return fmt.Errorf("check entry existence after zero update for %s: %w", id, scanErr)
		}
		// Row exists with id but UPDATE WHERE source='manual' affected 0 rows -> auto_* entry.
		return domain.ErrInvalidOperation
	}
	return nil
}

// Delete removes a manual entry.
// Returns domain.ErrInvalidOperation when entry is auto_*.
func (r *TaskTimeEntryRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM task_time_entries WHERE id=$1 AND source='manual'`
	result, err := r.db.ExecContext(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete time entry %s: %w", id, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected check: %w", err)
	}
	if affected == 0 {
		var exists int
		scanErr := r.db.QueryRowxContext(ctx, `SELECT 1 FROM task_time_entries WHERE id=$1`, id).Scan(&exists)
		if errors.Is(scanErr, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if scanErr != nil {
			return fmt.Errorf("check entry existence after zero delete for %s: %w", id, scanErr)
		}
		// Row exists with id but DELETE WHERE source='manual' affected 0 rows -> auto_* entry.
		return domain.ErrInvalidOperation
	}
	return nil
}

// CreateAutoEntryIfNotExists inserts an auto_* entry idempotently.
// Uses ON CONFLICT on (task_id, started_at, ended_at) WHERE source IN ('auto_dev','auto_cr','auto_merge') DO NOTHING.
// Returns (created=true, nil) on insert, (created=false, nil) on conflict.
func (r *TaskTimeEntryRepository) CreateAutoEntryIfNotExists(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
	const q = `
		INSERT INTO task_time_entries (id, task_id, duration_minutes, note, source, created_by, token_id, started_at, ended_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (task_id, started_at, ended_at) WHERE source IN ('auto_dev', 'auto_cr', 'auto_merge') DO NOTHING
		RETURNING id`
	var returnedID uuid.UUID
	err := r.db.QueryRowxContext(ctx, q,
		entry.ID, entry.TaskID, entry.DurationMinutes, entry.Note, entry.Source,
		entry.CreatedBy, entry.TokenID, entry.StartedAt, entry.EndedAt,
	).Scan(&returnedID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// ON CONFLICT DO NOTHING — entry already exists
			return false, nil
		}
		return false, fmt.Errorf("create auto time entry: %w", err)
	}
	return true, nil
}
