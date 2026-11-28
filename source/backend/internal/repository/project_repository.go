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
	"taskboard/internal/domain/ports"
)

// ProjectRepo is the sqlx implementation of ports.ProjectRepository.
type ProjectRepo struct {
	db *sqlx.DB
}

// NewProjectRepository creates a new ProjectRepo.
func NewProjectRepository(db *sqlx.DB) *ProjectRepo {
	return &ProjectRepo{db: db}
}

// Create inserts a new project into the database.
func (r *ProjectRepo) Create(ctx context.Context, p *models.Project) error {
	const q = `
		INSERT INTO projects (id, name, slug, prefix, description, status)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, name, slug, prefix, description, status, created_at, updated_at`
	return r.db.QueryRowxContext(ctx, q, p.ID, p.Name, p.Slug, p.Prefix, p.Description, p.Status).StructScan(p)
}

// List returns all projects filtered by statusFilter, with task counts via LEFT JOIN.
// statusFilter: "active", "archived", or "all".
func (r *ProjectRepo) List(ctx context.Context, statusFilter string) ([]ports.ProjectWithTaskCount, error) {
	var whereClause string
	switch statusFilter {
	case "archived":
		whereClause = "WHERE p.status = 'archived'"
	case "all":
		whereClause = ""
	default: // "active" is the default
		whereClause = "WHERE p.status = 'active'"
	}

	q := fmt.Sprintf(`
		SELECT p.id, p.name, p.slug, p.prefix, p.description, p.status, p.created_at, p.updated_at,
		       COALESCE(COUNT(t.id), 0) AS task_count
		FROM projects p
		LEFT JOIN tasks t ON t.project_id = p.id AND t.status != 'cancelled'
		%s
		GROUP BY p.id
		ORDER BY p.created_at DESC`, whereClause)

	var projects []ports.ProjectWithTaskCount
	if err := r.db.SelectContext(ctx, &projects, q); err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return projects, nil
}

// GetByID fetches a single project by UUID.
// Returns domain.ErrNotFound if no row exists.
func (r *ProjectRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.Project, error) {
	var p models.Project
	err := r.db.GetContext(ctx, &p, `SELECT * FROM projects WHERE id = $1`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get project %s: %w", id, err)
	}
	return &p, nil
}

// GetBySlug fetches a single project by slug.
// Returns domain.ErrNotFound if no row exists.
func (r *ProjectRepo) GetBySlug(ctx context.Context, slug string) (*models.Project, error) {
	var p models.Project
	err := r.db.GetContext(ctx, &p, `SELECT * FROM projects WHERE slug = $1`, slug)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get project by slug %s: %w", slug, err)
	}
	return &p, nil
}

// Update persists changes to an existing project.
// Returns domain.ErrNotFound if the project does not exist.
func (r *ProjectRepo) Update(ctx context.Context, p *models.Project) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE projects SET name=$1, description=$2, status=$3, cr_round_limit=$4, updated_at=NOW() WHERE id=$5`,
		p.Name, p.Description, p.Status, p.CRRoundLimit, p.ID)
	if err != nil {
		return fmt.Errorf("update project %s: %w", p.ID, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update project rows affected: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Archive sets a project's status to "archived".
// Returns domain.ErrNotFound if the project does not exist.
func (r *ProjectRepo) Archive(ctx context.Context, id uuid.UUID) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE projects SET status='archived', updated_at=NOW() WHERE id=$1`, id)
	if err != nil {
		return fmt.Errorf("archive project %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("archive project rows affected: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}
