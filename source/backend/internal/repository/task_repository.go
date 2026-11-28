package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
)

// TaskRepository is the sqlx implementation of ports.TaskRepository.
type TaskRepository struct {
	db *sqlx.DB
}

// NewTaskRepository creates a new TaskRepository.
func NewTaskRepository(db *sqlx.DB) *TaskRepository {
	return &TaskRepository{db: db}
}

// Create inserts a new task into the database.
func (r *TaskRepository) Create(ctx context.Context, t *models.Task) error {
	const q = `
		INSERT INTO tasks (id, project_id, parent_id, milestone_id, title, description, status, priority, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, project_id, parent_id, milestone_id, title, description, status, priority, sort_order, cr_round, task_number, created_at, updated_at`
	return r.db.QueryRowxContext(ctx, q,
		t.ID, t.ProjectID, t.ParentID, t.MilestoneID,
		t.Title, t.Description, t.Status, t.Priority, t.SortOrder,
	).StructScan(t)
}

// taskWithCountAndBlocked is used for scanning List results with a window-function total count and blocked status.
type taskWithCountAndBlocked struct {
	models.Task
	TotalCount int  `db:"total_count"`
	IsBlocked  bool `db:"is_blocked"`
}

// List returns tasks matching the given filter with pagination and a blocked map.
// ProjectID is required. Other fields are optional.
func (r *TaskRepository) List(ctx context.Context, filter ports.TaskFilter) ([]models.Task, map[uuid.UUID]bool, int, error) {
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	if filter.Limit > 200 {
		filter.Limit = 200
	}

	args := []interface{}{filter.ProjectID}
	conditions := []string{"t.project_id = $1"}
	paramIdx := 2

	if len(filter.Statuses) > 0 {
		conditions = append(conditions, fmt.Sprintf("t.status = ANY($%d)", paramIdx))
		args = append(args, filter.Statuses)
		paramIdx++
	} else if filter.Status != "" {
		conditions = append(conditions, fmt.Sprintf("t.status = $%d", paramIdx))
		args = append(args, filter.Status)
		paramIdx++
	}
	if filter.Priority != "" {
		conditions = append(conditions, fmt.Sprintf("t.priority = $%d", paramIdx))
		args = append(args, filter.Priority)
		paramIdx++
	}
	if filter.MilestoneID != nil {
		conditions = append(conditions, fmt.Sprintf("t.milestone_id = $%d", paramIdx))
		args = append(args, *filter.MilestoneID)
		paramIdx++
	}
	if filter.ParentID != nil {
		conditions = append(conditions, fmt.Sprintf("t.parent_id = $%d", paramIdx))
		args = append(args, *filter.ParentID)
		paramIdx++
	} else {
		conditions = append(conditions, "t.parent_id IS NULL")
	}
	if filter.Search != "" {
		escaped := strings.NewReplacer("%", "\\%", "_", "\\_").Replace(filter.Search)
		pattern := "%" + escaped + "%"
		conditions = append(conditions, fmt.Sprintf("(t.title ILIKE $%d ESCAPE '\\' OR t.description ILIKE $%d ESCAPE '\\')", paramIdx, paramIdx))
		args = append(args, pattern)
		paramIdx++
	}
	if len(filter.LabelIDs) > 0 {
		conditions = append(conditions, fmt.Sprintf(
			"EXISTS (SELECT 1 FROM task_labels tl WHERE tl.task_id = t.id AND tl.label_id = ANY($%d))",
			paramIdx,
		))
		args = append(args, filter.LabelIDs)
		paramIdx++
	}

	where := strings.Join(conditions, " AND ")

	orderBy := "ORDER BY t.sort_order ASC, t.created_at ASC"
	switch filter.Sort {
	case "priority":
		orderBy = "ORDER BY CASE t.priority WHEN 'urgent' THEN 1 WHEN 'high' THEN 2 WHEN 'medium' THEN 3 WHEN 'low' THEN 4 WHEN 'none' THEN 5 END ASC, t.sort_order ASC"
	case "created_at":
		orderBy = "ORDER BY t.created_at DESC"
	case "updated_at":
		orderBy = "ORDER BY t.updated_at DESC"
	}

	q := fmt.Sprintf(`
		SELECT t.*, COUNT(*) OVER() AS total_count,
		EXISTS (
			SELECT 1 FROM task_dependencies td
			JOIN tasks blocker ON td.depends_on_id = blocker.id
			WHERE td.task_id = t.id
			AND blocker.status NOT IN ('done', 'cancelled')
		) AS is_blocked
		FROM tasks t
		WHERE %s
		%s
		LIMIT $%d OFFSET $%d`,
		where, orderBy, paramIdx, paramIdx+1)
	args = append(args, filter.Limit, filter.Offset)

	var rows []taskWithCountAndBlocked
	if err := r.db.SelectContext(ctx, &rows, q, args...); err != nil {
		return nil, nil, 0, fmt.Errorf("list tasks: %w", err)
	}
	if len(rows) == 0 {
		return []models.Task{}, nil, 0, nil
	}

	tasks := make([]models.Task, len(rows))
	blockedMap := make(map[uuid.UUID]bool, len(rows))
	for i, row := range rows {
		tasks[i] = row.Task
		blockedMap[row.Task.ID] = row.IsBlocked
	}
	return tasks, blockedMap, rows[0].TotalCount, nil
}

// GetByID fetches a single task by UUID.
// Returns domain.ErrNotFound if no row exists.
func (r *TaskRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Task, error) {
	var t models.Task
	err := r.db.GetContext(ctx, &t, `SELECT * FROM tasks WHERE id = $1`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get task %s: %w", id, err)
	}
	return &t, nil
}

// GetByProjectAndNumber fetches a single task by project ID and sequential task number.
// Returns domain.ErrNotFound if no row exists.
func (r *TaskRepository) GetByProjectAndNumber(ctx context.Context, projectID uuid.UUID, taskNumber int) (*models.Task, error) {
	var t models.Task
	err := r.db.GetContext(ctx, &t, `SELECT * FROM tasks WHERE project_id = $1 AND task_number = $2`, projectID, taskNumber)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get task by project %s and number %d: %w", projectID, taskNumber, err)
	}
	return &t, nil
}

// Update applies a partial update to a task using non-nil fields in req.
// Returns domain.ErrNotFound if the task does not exist.
func (r *TaskRepository) Update(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest) error {
	setClauses := []string{"updated_at = NOW()"}
	args := []interface{}{}
	paramIdx := 1

	if req.Title != nil {
		setClauses = append(setClauses, fmt.Sprintf("title = $%d", paramIdx))
		args = append(args, *req.Title)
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
	if req.Priority != nil {
		setClauses = append(setClauses, fmt.Sprintf("priority = $%d", paramIdx))
		args = append(args, *req.Priority)
		paramIdx++
	}
	if req.MilestoneID != nil && req.MilestoneID.Set {
		setClauses = append(setClauses, fmt.Sprintf("milestone_id = $%d", paramIdx))
		args = append(args, req.MilestoneID.Value)
		paramIdx++
	}
	if req.ParentID != nil && req.ParentID.Set {
		setClauses = append(setClauses, fmt.Sprintf("parent_id = $%d", paramIdx))
		args = append(args, req.ParentID.Value)
		paramIdx++
	}
	if req.SortOrder != nil {
		setClauses = append(setClauses, fmt.Sprintf("sort_order = $%d", paramIdx))
		args = append(args, *req.SortOrder)
		paramIdx++
	}
	if req.CRRound != nil {
		setClauses = append(setClauses, fmt.Sprintf("cr_round = $%d", paramIdx))
		args = append(args, *req.CRRound)
		paramIdx++
	}

	args = append(args, id)
	q := fmt.Sprintf("UPDATE tasks SET %s WHERE id = $%d",
		strings.Join(setClauses, ", "), paramIdx)

	result, err := r.db.ExecContext(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("update task %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update task rows affected: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Delete removes a task by ID. DB cascade handles children and history rows.
// Returns domain.ErrNotFound if the task does not exist.
func (r *TaskRepository) Delete(ctx context.Context, id uuid.UUID) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM tasks WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete task %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete task rows affected: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// GetChildrenCounts returns a map of parent task ID → child count for the given IDs.
// If parentIDs is empty, returns an empty map immediately.
func (r *TaskRepository) GetChildrenCounts(ctx context.Context, parentIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	counts := make(map[uuid.UUID]int)
	if len(parentIDs) == 0 {
		return counts, nil
	}
	type row struct {
		ParentID uuid.UUID `db:"parent_id"`
		Count    int       `db:"count"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT parent_id, COUNT(*) AS count FROM tasks WHERE parent_id = ANY($1) GROUP BY parent_id`,
		parentIDs,
	); err != nil {
		return nil, fmt.Errorf("get children counts: %w", err)
	}
	for _, row := range rows {
		counts[row.ParentID] = row.Count
	}
	return counts, nil
}

// GetChildren returns direct children of a task and their count.
func (r *TaskRepository) GetChildren(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error) {
	var tasks []models.Task
	err := r.db.SelectContext(ctx, &tasks,
		`SELECT * FROM tasks WHERE parent_id = $1 ORDER BY sort_order ASC, created_at ASC`, parentID)
	if err != nil {
		return nil, 0, fmt.Errorf("get children for task %s: %w", parentID, err)
	}

	var count int
	err = r.db.GetContext(ctx, &count,
		`SELECT COUNT(*) FROM tasks WHERE parent_id = $1`, parentID)
	if err != nil {
		return nil, 0, fmt.Errorf("count children for task %s: %w", parentID, err)
	}
	return tasks, count, nil
}

// GetBreadcrumbs returns the ancestor chain of a task, ordered root-first.
func (r *TaskRepository) GetBreadcrumbs(ctx context.Context, taskID uuid.UUID) ([]ports.BreadcrumbItem, error) {
	const q = `
		WITH RECURSIVE ancestors AS (
			SELECT id, title, task_number, parent_id, 0 AS depth
			FROM tasks WHERE id = $1
			UNION ALL
			SELECT t.id, t.title, t.task_number, t.parent_id, a.depth + 1
			FROM tasks t INNER JOIN ancestors a ON t.id = a.parent_id
		)
		SELECT id, title, task_number FROM ancestors ORDER BY depth DESC`

	var items []ports.BreadcrumbItem
	if err := r.db.SelectContext(ctx, &items, q, taskID); err != nil {
		return nil, fmt.Errorf("get breadcrumbs for task %s: %w", taskID, err)
	}
	return items, nil
}

// GetHistory returns history entries for a task.
// If limit > 0, returns up to that many entries. If limit == 0, returns all.
func (r *TaskRepository) GetHistory(ctx context.Context, taskID uuid.UUID, limit int) ([]models.TaskHistory, error) {
	var (
		history []models.TaskHistory
		err     error
	)
	if limit > 0 {
		err = r.db.SelectContext(ctx, &history,
			`SELECT * FROM task_history WHERE task_id = $1 ORDER BY created_at DESC LIMIT $2`,
			taskID, limit)
	} else {
		err = r.db.SelectContext(ctx, &history,
			`SELECT * FROM task_history WHERE task_id = $1 ORDER BY created_at DESC`,
			taskID)
	}
	if err != nil {
		return nil, fmt.Errorf("get history for task %s: %w", taskID, err)
	}
	return history, nil
}

// CreateHistoryBatch inserts history entries.
// Contract: when tx is non-nil, inserts run inside that transaction (caller commits/rolls back).
// When tx is nil, inserts use the repository's pool directly — used by best-effort log paths
// (e.g. label attach, time-entry add/update/delete) where the caller has no active transaction
// and a failed log must not abort the primary operation.
// Each entry is inserted independently; on partial failure the first error is returned and
// remaining entries are NOT inserted.
func (r *TaskRepository) CreateHistoryBatch(ctx context.Context, tx *sqlx.Tx, history []models.TaskHistory) error {
	const q = `
		INSERT INTO task_history (id, task_id, field_name, old_value, new_value, changed_by)
		VALUES ($1, $2, $3, $4, $5, $6)`
	for _, h := range history {
		var err error
		if tx != nil {
			_, err = tx.ExecContext(ctx, q, uuid.New(), h.TaskID, h.FieldName, h.OldValue, h.NewValue, h.ChangedBy)
		} else {
			_, err = r.db.ExecContext(ctx, q, uuid.New(), h.TaskID, h.FieldName, h.OldValue, h.NewValue, h.ChangedBy)
		}
		if err != nil {
			return fmt.Errorf("insert history entry for field %s: %w", h.FieldName, err)
		}
	}
	return nil
}

// updateWithHistoryTx runs the UPDATE and history inserts inside the given transaction.
func (r *TaskRepository) updateWithHistoryTx(ctx context.Context, tx *sqlx.Tx, id uuid.UUID, req ports.UpdateTaskRequest) error {
	setClauses := []string{"updated_at = NOW()"}
	args := []interface{}{}
	paramIdx := 1

	if req.Title != nil {
		setClauses = append(setClauses, fmt.Sprintf("title = $%d", paramIdx))
		args = append(args, *req.Title)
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
	if req.Priority != nil {
		setClauses = append(setClauses, fmt.Sprintf("priority = $%d", paramIdx))
		args = append(args, *req.Priority)
		paramIdx++
	}
	if req.MilestoneID != nil && req.MilestoneID.Set {
		setClauses = append(setClauses, fmt.Sprintf("milestone_id = $%d", paramIdx))
		args = append(args, req.MilestoneID.Value)
		paramIdx++
	}
	if req.ParentID != nil && req.ParentID.Set {
		setClauses = append(setClauses, fmt.Sprintf("parent_id = $%d", paramIdx))
		args = append(args, req.ParentID.Value)
		paramIdx++
	}
	if req.SortOrder != nil {
		setClauses = append(setClauses, fmt.Sprintf("sort_order = $%d", paramIdx))
		args = append(args, *req.SortOrder)
		paramIdx++
	}
	if req.CRRound != nil {
		setClauses = append(setClauses, fmt.Sprintf("cr_round = $%d", paramIdx))
		args = append(args, *req.CRRound)
		paramIdx++
	}

	args = append(args, id)
	q := fmt.Sprintf("UPDATE tasks SET %s WHERE id = $%d",
		strings.Join(setClauses, ", "), paramIdx)

	result, err := tx.ExecContext(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("update task in tx %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update task tx rows affected: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// GetLastStatusEntry returns the created_at of the most recent task_history row
// where field_name='status' AND new_value=status for the given taskID.
// Returns domain.ErrNotFound if no such row exists.
func (r *TaskRepository) GetLastStatusEntry(ctx context.Context, taskID uuid.UUID, status string) (*time.Time, error) {
	const q = `
		SELECT created_at FROM task_history
		WHERE task_id = $1 AND field_name = 'status' AND new_value = $2
		ORDER BY created_at DESC LIMIT 1`
	var t time.Time
	if err := r.db.QueryRowxContext(ctx, q, taskID, status).Scan(&t); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get last status entry %s/%s: %w", taskID, status, err)
	}
	return &t, nil
}

// UpdateWithHistory updates a task and inserts history entries in a single transaction.
// Returns the updated task fetched after commit.
func (r *TaskRepository) UpdateWithHistory(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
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

	return r.GetByID(ctx, id)
}
