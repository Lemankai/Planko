package ports

import (
	"context"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"taskboard/internal/domain/models"
)

// CustomFieldRepository defines the persistence contract for custom fields.
type CustomFieldRepository interface {
	// Definition CRUD
	CreateDefinition(ctx context.Context, d *models.CustomFieldDefinition) error
	ListDefinitionsByProject(ctx context.Context, projectID uuid.UUID) ([]models.CustomFieldDefinition, error)
	ListDefinitionsByProjectAndType(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error)
	GetDefinitionByID(ctx context.Context, id uuid.UUID) (*models.CustomFieldDefinition, error)
	UpdateDefinition(ctx context.Context, d *models.CustomFieldDefinition) error
	DeleteDefinition(ctx context.Context, id uuid.UUID) error

	// Task value operations (unchanged)
	GetValuesByTaskID(ctx context.Context, taskID uuid.UUID) ([]models.CustomFieldValue, error)
	GetValuesByFieldIDs(ctx context.Context, taskID uuid.UUID, fieldIDs []uuid.UUID) (map[uuid.UUID]string, error)
	UpsertValues(ctx context.Context, tx *sqlx.Tx, values []models.CustomFieldValue) error

	// Milestone value operations (new)
	GetValuesByMilestoneID(ctx context.Context, milestoneID uuid.UUID) ([]models.MilestoneCFValue, error)
	GetMilestoneValuesByFieldIDs(ctx context.Context, milestoneID uuid.UUID, fieldIDs []uuid.UUID) (map[uuid.UUID]string, error)
	UpsertMilestoneValues(ctx context.Context, tx *sqlx.Tx, values []models.MilestoneCFValue) error

	// Diff version operations
	GetValueIDByTaskAndField(ctx context.Context, taskID, fieldID uuid.UUID) (uuid.UUID, error)
	GetValueIDByTaskAndFieldTx(ctx context.Context, tx *sqlx.Tx, taskID, fieldID uuid.UUID) (uuid.UUID, error)
	GetMaxVersionNumber(ctx context.Context, tx *sqlx.Tx, valueID uuid.UUID) (int, error)
	CreateDiffVersion(ctx context.Context, tx *sqlx.Tx, v *models.DiffVersion) error
	ListDiffVersions(ctx context.Context, valueID uuid.UUID) ([]models.DiffVersion, error)
	GetDiffVersion(ctx context.Context, versionID uuid.UUID) (*models.DiffVersion, error)
	GetDiffVersionStats(ctx context.Context, valueID uuid.UUID) (count int, current int, latestContent string, err error)
}
