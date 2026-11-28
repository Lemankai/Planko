package ports

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"taskboard/internal/domain/models"
)

// UpdateMilestoneRequest captures the field-level patch applied by MilestoneRepo.UpdateWithHistory.
// Pointer fields: nil = not provided. DueDate is **time.Time so caller can set-to-null vs leave-unchanged.
// Criteria is *json bytes (nil = unchanged; non-nil (may be "[]") = replace) using the project's JSONText convention.
type UpdateMilestoneRequest struct {
	Name        *string
	Description *string
	Status      *string
	DueDate     **time.Time
	SortOrder   *int
	Criteria    []byte // nil = unchanged; non-nil (may be "[]") = replace
}

// MilestoneRepository defines the persistence contract for milestones.
type MilestoneRepository interface {
	Create(ctx context.Context, m *models.Milestone) error
	ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.Milestone, error)
	ListByProjectWithProgress(ctx context.Context, projectID uuid.UUID) ([]models.MilestoneWithProgress, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Milestone, error)
	GetByIDWithProgress(ctx context.Context, id uuid.UUID) (*models.MilestoneWithProgress, error)
	Update(ctx context.Context, m *models.Milestone) error
	UpdateWithHistory(ctx context.Context, id uuid.UUID, req UpdateMilestoneRequest, history []models.MilestoneHistory) (*models.MilestoneWithProgress, error)
	Delete(ctx context.Context, id uuid.UUID) error

	// Append-only helper. tx may be nil; when nil the repo uses its own *sqlx.DB.
	CreateHistoryBatch(ctx context.Context, tx *sqlx.Tx, history []models.MilestoneHistory) error
}
