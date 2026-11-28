package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
)

// isDuplicateKey checks if err wraps a PostgreSQL unique_violation (23505).
func isDuplicateKey(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

var prefixRe = regexp.MustCompile(`^[A-Z]{2,3}$`)

// ProjectServicer defines the business logic interface for projects.
// Handlers depend on this interface, not the concrete struct.
type ProjectServicer interface {
	Create(ctx context.Context, name, prefix, description string) (*models.Project, error)
	List(ctx context.Context, statusFilter string) ([]ports.ProjectWithTaskCount, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Project, error)
	GetBySlug(ctx context.Context, slug string) (*models.Project, error)
	Update(ctx context.Context, id uuid.UUID, name, description, status string, crRoundLimit *int) (*models.Project, error)
	Archive(ctx context.Context, id uuid.UUID) error
}

// ProjectService implements ProjectServicer.
type ProjectService struct {
	repo ports.ProjectRepository
}

// NewProjectService creates a new ProjectService backed by the given repository.
func NewProjectService(repo ports.ProjectRepository) *ProjectService {
	return &ProjectService{repo: repo}
}

// Create builds a new project and persists it.
func (s *ProjectService) Create(ctx context.Context, name, prefix, description string) (*models.Project, error) {
	if len(name) < 4 {
		return nil, fmt.Errorf("project name must be at least 4 characters: %w", fmt.Errorf("validation"))
	}
	prefix = strings.ToUpper(strings.TrimSpace(prefix))
	if !prefixRe.MatchString(prefix) {
		return nil, fmt.Errorf("prefix must be 2-3 uppercase letters: %w", fmt.Errorf("validation"))
	}

	slug, err := s.uniqueSlug(ctx, generateSlug(name))
	if err != nil {
		return nil, fmt.Errorf("generate slug: %w", err)
	}

	p := &models.Project{
		ID:          uuid.New(),
		Name:        name,
		Slug:        slug,
		Prefix:      prefix,
		Description: description,
		Status:      "active",
	}
	if err := s.repo.Create(ctx, p); err != nil {
		if isDuplicateKey(err) {
			return nil, fmt.Errorf("project with this name or prefix already exists: %w", domain.ErrConflict)
		}
		return nil, fmt.Errorf("create project: %w", err)
	}
	return p, nil
}

// uniqueSlug returns a slug that doesn't collide with existing projects.
// Tries base slug first, then base-2, base-3, etc.
func (s *ProjectService) uniqueSlug(ctx context.Context, base string) (string, error) {
	candidate := base
	for i := 2; i <= 100; i++ {
		_, err := s.repo.GetBySlug(ctx, candidate)
		if err != nil {
			// Not found means the slug is available
			return candidate, nil
		}
		candidate = fmt.Sprintf("%s-%d", base, i)
	}
	return "", fmt.Errorf("could not generate unique slug for %q", base)
}

// List returns projects filtered by statusFilter.
// Defaults to "active" if statusFilter is empty.
func (s *ProjectService) List(ctx context.Context, statusFilter string) ([]ports.ProjectWithTaskCount, error) {
	if statusFilter == "" {
		statusFilter = "active"
	}
	return s.repo.List(ctx, statusFilter)
}

// GetByID returns a single project by ID.
func (s *ProjectService) GetByID(ctx context.Context, id uuid.UUID) (*models.Project, error) {
	return s.repo.GetByID(ctx, id)
}

// GetBySlug returns a single project by its slug.
func (s *ProjectService) GetBySlug(ctx context.Context, slug string) (*models.Project, error) {
	return s.repo.GetBySlug(ctx, slug)
}

// Update applies the provided changes to an existing project.
// Only non-empty/non-nil values are applied; existing values are preserved otherwise.
// crRoundLimit nil means "do not change".
func (s *ProjectService) Update(ctx context.Context, id uuid.UUID, name, description, status string, crRoundLimit *int) (*models.Project, error) {
	p, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if name != "" {
		p.Name = name
	}
	// description is always applied (even empty string means "clear description")
	if description != "" || status != "" {
		if description != "" {
			p.Description = description
		}
	}
	if status != "" {
		p.Status = status
	}
	if crRoundLimit != nil {
		p.CRRoundLimit = *crRoundLimit
	}

	if err := s.repo.Update(ctx, p); err != nil {
		return nil, fmt.Errorf("update project: %w", err)
	}
	return p, nil
}

// Archive sets the project status to "archived".
func (s *ProjectService) Archive(ctx context.Context, id uuid.UUID) error {
	return s.repo.Archive(ctx, id)
}
