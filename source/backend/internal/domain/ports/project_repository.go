package ports

import (
	"context"

	"github.com/google/uuid"
	"taskboard/internal/domain/models"
)

// ProjectWithTaskCount extends Project with a task count for list responses.
type ProjectWithTaskCount struct {
	models.Project
	TaskCount int `db:"task_count" json:"task_count"`
}

// ProjectRepository defines the persistence contract for projects.
// statusFilter accepts "active" (default), "archived", or "all".
type ProjectRepository interface {
	Create(ctx context.Context, p *models.Project) error
	List(ctx context.Context, statusFilter string) ([]ProjectWithTaskCount, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Project, error)
	GetBySlug(ctx context.Context, slug string) (*models.Project, error)
	Update(ctx context.Context, p *models.Project) error
	Archive(ctx context.Context, id uuid.UUID) error
}
