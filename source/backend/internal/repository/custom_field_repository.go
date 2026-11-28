package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
)

// CustomFieldRepository is the sqlx implementation of ports.CustomFieldRepository.
type CustomFieldRepository struct {
	db *sqlx.DB
}

// NewCustomFieldRepository creates a new CustomFieldRepository.
func NewCustomFieldRepository(db *sqlx.DB) *CustomFieldRepository {
	return &CustomFieldRepository{db: db}
}

// CreateDefinition inserts a new custom field definition into the database.
func (r *CustomFieldRepository) CreateDefinition(ctx context.Context, d *models.CustomFieldDefinition) error {
	d.ID = uuid.New()
	now := time.Now()
	d.CreatedAt = now
	d.UpdatedAt = now
	if d.EntityType == "" {
		d.EntityType = "task" // safe default for old callers (D-17 backward compat)
	}
	const q = `
		INSERT INTO custom_field_definitions (id, project_id, name, field_type, entity_type, options, sort_order, copy_checked_by_default, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, project_id, name, field_type, entity_type, options, sort_order, copy_checked_by_default, created_at, updated_at`
	return r.db.QueryRowxContext(ctx, q,
		d.ID, d.ProjectID, d.Name, d.FieldType, d.EntityType, d.Options, d.SortOrder, d.CopyCheckedByDefault, d.CreatedAt, d.UpdatedAt,
	).StructScan(d)
}

// ListDefinitionsByProject returns all task-scoped custom field definitions for a project.
// Backward-compatible wrapper — delegates to ListDefinitionsByProjectAndType with entityType="task".
func (r *CustomFieldRepository) ListDefinitionsByProject(ctx context.Context, projectID uuid.UUID) ([]models.CustomFieldDefinition, error) {
	return r.ListDefinitionsByProjectAndType(ctx, projectID, "task")
}

// ListDefinitionsByProjectAndType returns all custom field definitions for a project filtered by entity_type.
func (r *CustomFieldRepository) ListDefinitionsByProjectAndType(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
	var defs []models.CustomFieldDefinition
	const q = `SELECT * FROM custom_field_definitions WHERE project_id = $1 AND entity_type = $2 ORDER BY sort_order DESC, created_at ASC`
	if err := r.db.SelectContext(ctx, &defs, q, projectID, entityType); err != nil {
		return nil, fmt.Errorf("list custom field definitions for project %s entity_type %s: %w", projectID, entityType, err)
	}
	return defs, nil
}

// GetDefinitionByID fetches a single custom field definition by UUID.
// Returns domain.ErrNotFound if no row exists.
func (r *CustomFieldRepository) GetDefinitionByID(ctx context.Context, id uuid.UUID) (*models.CustomFieldDefinition, error) {
	var d models.CustomFieldDefinition
	err := r.db.GetContext(ctx, &d, `SELECT * FROM custom_field_definitions WHERE id = $1`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get custom field definition %s: %w", id, err)
	}
	return &d, nil
}

// UpdateDefinition persists changes to name, sort_order, and options of an existing definition.
// Returns domain.ErrNotFound if the definition does not exist.
func (r *CustomFieldRepository) UpdateDefinition(ctx context.Context, d *models.CustomFieldDefinition) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE custom_field_definitions SET name=$1, sort_order=$2, options=$3, copy_checked_by_default=$4, updated_at=NOW() WHERE id=$5`,
		d.Name, d.SortOrder, d.Options, d.CopyCheckedByDefault, d.ID)
	if err != nil {
		return fmt.Errorf("update custom field definition %s: %w", d.ID, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update custom field definition rows affected: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// DeleteDefinition hard-deletes a definition. DB cascade removes all associated values.
// Returns domain.ErrNotFound if the definition does not exist.
func (r *CustomFieldRepository) DeleteDefinition(ctx context.Context, id uuid.UUID) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM custom_field_definitions WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete custom field definition %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete custom field definition rows affected: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// GetValuesByTaskID returns all custom field values for a task, joined with definition metadata.
func (r *CustomFieldRepository) GetValuesByTaskID(ctx context.Context, taskID uuid.UUID) ([]models.CustomFieldValue, error) {
	var values []models.CustomFieldValue
	const q = `
		SELECT cfv.id, cfv.task_id, cfv.field_id, cfv.value, cfv.created_at, cfv.updated_at,
		       cfd.name AS field_name, cfd.field_type
		FROM custom_field_values cfv
		JOIN custom_field_definitions cfd ON cfd.id = cfv.field_id
		WHERE cfv.task_id = $1
		ORDER BY cfd.sort_order ASC`
	if err := r.db.SelectContext(ctx, &values, q, taskID); err != nil {
		return nil, fmt.Errorf("get custom field values for task %s: %w", taskID, err)
	}
	return values, nil
}

// GetValuesByFieldIDs returns a map of fieldID -> current value for the given task and field IDs.
// Used for history diffing before upsert.
func (r *CustomFieldRepository) GetValuesByFieldIDs(ctx context.Context, taskID uuid.UUID, fieldIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	result := make(map[uuid.UUID]string)
	if len(fieldIDs) == 0 {
		return result, nil
	}

	type row struct {
		FieldID uuid.UUID `db:"field_id"`
		Value   string    `db:"value"`
	}
	var rows []row
	const q = `SELECT field_id, value FROM custom_field_values WHERE task_id = $1 AND field_id = ANY($2)`
	if err := r.db.SelectContext(ctx, &rows, q, taskID, fieldIDs); err != nil {
		return nil, fmt.Errorf("get custom field values by field IDs for task %s: %w", taskID, err)
	}
	for _, row := range rows {
		result[row.FieldID] = row.Value
	}
	return result, nil
}

// UpsertValues inserts or updates custom field values within the provided transaction.
// ON CONFLICT (task_id, field_id) updates the value and updated_at.
func (r *CustomFieldRepository) UpsertValues(ctx context.Context, tx *sqlx.Tx, values []models.CustomFieldValue) error {
	const q = `
		INSERT INTO custom_field_values (id, task_id, field_id, value, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (task_id, field_id)
		DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`
	now := time.Now()
	for _, v := range values {
		id := uuid.New()
		if _, err := tx.ExecContext(ctx, q, id, v.TaskID, v.FieldID, v.Value, now, now); err != nil {
			return fmt.Errorf("upsert custom field value for task %s field %s: %w", v.TaskID, v.FieldID, err)
		}
	}
	return nil
}

// GetValuesByMilestoneID returns all custom field values for a milestone, joined with definition metadata.
func (r *CustomFieldRepository) GetValuesByMilestoneID(ctx context.Context, milestoneID uuid.UUID) ([]models.MilestoneCFValue, error) {
	var values []models.MilestoneCFValue
	const q = `
		SELECT mcfv.id, mcfv.milestone_id, mcfv.field_id, mcfv.value, mcfv.created_at, mcfv.updated_at,
		       cfd.name AS field_name, cfd.field_type
		FROM milestone_custom_field_values mcfv
		JOIN custom_field_definitions cfd ON cfd.id = mcfv.field_id
		WHERE mcfv.milestone_id = $1
		ORDER BY cfd.sort_order ASC`
	if err := r.db.SelectContext(ctx, &values, q, milestoneID); err != nil {
		return nil, fmt.Errorf("get custom field values for milestone %s: %w", milestoneID, err)
	}
	if values == nil {
		values = []models.MilestoneCFValue{}
	}
	return values, nil
}

// GetMilestoneValuesByFieldIDs returns a map of fieldID -> current value for the given milestone and field IDs.
// Used for history diffing before upsert.
func (r *CustomFieldRepository) GetMilestoneValuesByFieldIDs(ctx context.Context, milestoneID uuid.UUID, fieldIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	result := make(map[uuid.UUID]string)
	if len(fieldIDs) == 0 {
		return result, nil
	}
	type row struct {
		FieldID uuid.UUID `db:"field_id"`
		Value   string    `db:"value"`
	}
	var rows []row
	const q = `SELECT field_id, value FROM milestone_custom_field_values WHERE milestone_id = $1 AND field_id = ANY($2)`
	if err := r.db.SelectContext(ctx, &rows, q, milestoneID, fieldIDs); err != nil {
		return nil, fmt.Errorf("get milestone custom field values by field IDs for milestone %s: %w", milestoneID, err)
	}
	for _, row := range rows {
		result[row.FieldID] = row.Value
	}
	return result, nil
}

// GetValueIDByTaskAndField returns the UUID of the custom_field_values row for a given task + field pair.
// Returns domain.ErrNotFound if no row exists.
func (r *CustomFieldRepository) GetValueIDByTaskAndField(ctx context.Context, taskID, fieldID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	// TODO: Update to entity_id after milestone CF migration
	err := r.db.GetContext(ctx, &id,
		`SELECT id FROM custom_field_values WHERE task_id = $1 AND field_id = $2`, taskID, fieldID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return uuid.Nil, domain.ErrNotFound
		}
		return uuid.Nil, fmt.Errorf("get value id for task %s field %s: %w", taskID, fieldID, err)
	}
	return id, nil
}

// GetValueIDByTaskAndFieldTx is like GetValueIDByTaskAndField but reads within an active transaction,
// so it can see rows inserted earlier in the same transaction.
func (r *CustomFieldRepository) GetValueIDByTaskAndFieldTx(ctx context.Context, tx *sqlx.Tx, taskID, fieldID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.GetContext(ctx, &id,
		`SELECT id FROM custom_field_values WHERE task_id = $1 AND field_id = $2`, taskID, fieldID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return uuid.Nil, domain.ErrNotFound
		}
		return uuid.Nil, fmt.Errorf("get value id for task %s field %s: %w", taskID, fieldID, err)
	}
	return id, nil
}

// GetMaxVersionNumber returns the maximum version_number for a given custom_field_value_id within a transaction.
// Returns 0 if no versions exist yet.
func (r *CustomFieldRepository) GetMaxVersionNumber(ctx context.Context, tx *sqlx.Tx, valueID uuid.UUID) (int, error) {
	var max int
	err := tx.GetContext(ctx, &max,
		`SELECT COALESCE(MAX(version_number), 0) FROM diff_versions WHERE custom_field_value_id = $1`, valueID)
	if err != nil {
		return 0, fmt.Errorf("get max version number for value %s: %w", valueID, err)
	}
	return max, nil
}

// CreateDiffVersion inserts a new diff_versions row within a transaction.
func (r *CustomFieldRepository) CreateDiffVersion(ctx context.Context, tx *sqlx.Tx, v *models.DiffVersion) error {
	v.ID = uuid.New()
	const q = `
		INSERT INTO diff_versions (id, custom_field_value_id, version_number, content, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		RETURNING id, custom_field_value_id, version_number, content, created_by, created_at`
	return tx.QueryRowxContext(ctx, q,
		v.ID, v.CustomFieldValueID, v.VersionNumber, v.Content, v.CreatedBy,
	).StructScan(v)
}

// ListDiffVersions returns all versions for a custom_field_value_id without content (for listing).
func (r *CustomFieldRepository) ListDiffVersions(ctx context.Context, valueID uuid.UUID) ([]models.DiffVersion, error) {
	var versions []models.DiffVersion
	const q = `
		SELECT id, custom_field_value_id, version_number, created_by, created_at
		FROM diff_versions
		WHERE custom_field_value_id = $1
		ORDER BY version_number ASC`
	if err := r.db.SelectContext(ctx, &versions, q, valueID); err != nil {
		return nil, fmt.Errorf("list diff versions for value %s: %w", valueID, err)
	}
	return versions, nil
}

// GetDiffVersion returns a single diff_versions row by UUID including content.
func (r *CustomFieldRepository) GetDiffVersion(ctx context.Context, versionID uuid.UUID) (*models.DiffVersion, error) {
	var v models.DiffVersion
	err := r.db.GetContext(ctx, &v,
		`SELECT id, custom_field_value_id, version_number, content, created_by, created_at FROM diff_versions WHERE id = $1`,
		versionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get diff version %s: %w", versionID, err)
	}
	return &v, nil
}

// GetDiffVersionStats returns summary stats for diff_meta: total count, current (max) version number, and content of the latest version.
func (r *CustomFieldRepository) GetDiffVersionStats(ctx context.Context, valueID uuid.UUID) (count int, current int, latestContent string, err error) {
	type row struct {
		Count   int    `db:"cnt"`
		Current int    `db:"cur"`
		Content string `db:"content"`
	}
	var res row
	const q = `
		SELECT
			COUNT(*)                                              AS cnt,
			COALESCE(MAX(version_number), 0)                     AS cur,
			COALESCE((SELECT content FROM diff_versions
				WHERE custom_field_value_id = $1
				ORDER BY version_number DESC LIMIT 1), '')       AS content
		FROM diff_versions
		WHERE custom_field_value_id = $1`
	err = r.db.GetContext(ctx, &res, q, valueID)
	if err != nil {
		return 0, 0, "", fmt.Errorf("get diff version stats for value %s: %w", valueID, err)
	}
	return res.Count, res.Current, res.Content, nil
}

// UpsertMilestoneValues inserts or updates milestone custom field values within the provided transaction.
// ON CONFLICT (milestone_id, field_id) updates the value and updated_at.
func (r *CustomFieldRepository) UpsertMilestoneValues(ctx context.Context, tx *sqlx.Tx, values []models.MilestoneCFValue) error {
	const q = `
		INSERT INTO milestone_custom_field_values (id, milestone_id, field_id, value, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (milestone_id, field_id)
		DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`
	now := time.Now()
	for _, v := range values {
		id := uuid.New()
		if _, err := tx.ExecContext(ctx, q, id, v.MilestoneID, v.FieldID, v.Value, now, now); err != nil {
			return fmt.Errorf("upsert custom field value for milestone %s field %s: %w", v.MilestoneID, v.FieldID, err)
		}
	}
	return nil
}
