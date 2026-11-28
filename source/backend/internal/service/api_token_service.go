package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
)

// CreateTokenResult is returned by Create and Regenerate — carries the one-time plaintext.
type CreateTokenResult struct {
	Token     *models.APIToken
	Plaintext string
}

// APITokenServicer defines the business logic interface for API tokens.
// Handlers and middleware depend on this interface.
type APITokenServicer interface {
	Create(ctx context.Context, req CreateTokenRequest) (*CreateTokenResult, error)
	List(ctx context.Context) ([]models.APIToken, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.APIToken, error)
	ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.APIToken, error)
	Delete(ctx context.Context, id uuid.UUID) error
	Regenerate(ctx context.Context, id uuid.UUID) (*CreateTokenResult, error)
	ValidateToken(ctx context.Context, plaintext string) (*models.APIToken, error)
	AuthorizeProject(token *models.APIToken, projectID uuid.UUID) error
}

// CreateTokenRequest carries the input for token creation.
type CreateTokenRequest struct {
	Name      string
	Scope     string
	ProjectID *uuid.UUID
	ExpiresAt *time.Time
	CreatedBy string
}

// APITokenService implements APITokenServicer.
type APITokenService struct {
	repo        ports.APITokenRepository
	projectRepo ports.ProjectRepository
}

// NewAPITokenService creates a new APITokenService.
func NewAPITokenService(repo ports.APITokenRepository, projectRepo ports.ProjectRepository) *APITokenService {
	return &APITokenService{repo: repo, projectRepo: projectRepo}
}

// Create generates a new token and persists its hash.
// Returns a CreateTokenResult containing the one-time plaintext.
func (s *APITokenService) Create(ctx context.Context, req CreateTokenRequest) (*CreateTokenResult, error) {
	if req.Name == "" {
		return nil, fmt.Errorf("name is required")
	}
	if req.Scope != models.ScopeGlobal && req.Scope != models.ScopeProject {
		return nil, fmt.Errorf("scope must be 'global' or 'project'")
	}
	if req.Scope == models.ScopeGlobal && req.ProjectID != nil {
		return nil, fmt.Errorf("global scope token must not have a project_id")
	}
	if req.Scope == models.ScopeProject && req.ProjectID == nil {
		return nil, fmt.Errorf("project scope token requires a project_id")
	}

	// Validate project exists for project-scoped tokens
	if req.Scope == models.ScopeProject {
		if _, err := s.projectRepo.GetByID(ctx, *req.ProjectID); err != nil {
			return nil, fmt.Errorf("validate project: %w", err)
		}
	}

	plaintext, hash, prefix, err := models.GenerateToken(req.Scope)
	if err != nil {
		return nil, fmt.Errorf("generate token: %w", err)
	}

	createdBy := req.CreatedBy
	if createdBy == "" {
		createdBy = "user"
	}

	t := &models.APIToken{
		ID:          uuid.New(),
		Name:        req.Name,
		TokenHash:   hash,
		TokenPrefix: prefix,
		Scope:       req.Scope,
		ProjectID:   req.ProjectID,
		IsActive:    true,
		ExpiresAt:   req.ExpiresAt,
		CreatedBy:   createdBy,
	}
	if err := s.repo.Create(ctx, t); err != nil {
		return nil, fmt.Errorf("persist api token: %w", err)
	}

	return &CreateTokenResult{Token: t, Plaintext: plaintext}, nil
}

// List returns all tokens.
func (s *APITokenService) List(ctx context.Context) ([]models.APIToken, error) {
	return s.repo.List(ctx)
}

// GetByID returns a single token by ID.
func (s *APITokenService) GetByID(ctx context.Context, id uuid.UUID) (*models.APIToken, error) {
	return s.repo.GetByID(ctx, id)
}

// ListByProject returns all tokens for a project.
func (s *APITokenService) ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.APIToken, error) {
	return s.repo.ListByProject(ctx, projectID)
}

// Delete deactivates a token (soft-delete), preserving audit history.
func (s *APITokenService) Delete(ctx context.Context, id uuid.UUID) error {
	return s.repo.Deactivate(ctx, id)
}

// Regenerate deactivates the old token and creates a new one with the same metadata.
// Returns a CreateTokenResult with the new one-time plaintext.
func (s *APITokenService) Regenerate(ctx context.Context, id uuid.UUID) (*CreateTokenResult, error) {
	old, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Deactivate old token immediately
	if err := s.repo.Deactivate(ctx, old.ID); err != nil {
		return nil, fmt.Errorf("deactivate old token: %w", err)
	}

	// Generate new token preserving name/scope/project_id/expires_at
	plaintext, hash, prefix, err := models.GenerateToken(old.Scope)
	if err != nil {
		return nil, fmt.Errorf("generate replacement token: %w", err)
	}

	newToken := &models.APIToken{
		ID:          uuid.New(),
		Name:        old.Name,
		TokenHash:   hash,
		TokenPrefix: prefix,
		Scope:       old.Scope,
		ProjectID:   old.ProjectID,
		IsActive:    true,
		ExpiresAt:   old.ExpiresAt,
		CreatedBy:   old.CreatedBy,
	}
	if err := s.repo.Create(ctx, newToken); err != nil {
		return nil, fmt.Errorf("persist regenerated token: %w", err)
	}

	return &CreateTokenResult{Token: newToken, Plaintext: plaintext}, nil
}

// ValidateToken hashes the plaintext, finds the active token, checks expiry,
// and fires TouchLastUsed asynchronously (non-blocking).
func (s *APITokenService) ValidateToken(ctx context.Context, plaintext string) (*models.APIToken, error) {
	hash := models.HashToken(plaintext)

	t, err := s.repo.FindActiveByHash(ctx, hash)
	if err != nil {
		return nil, domain.ErrTokenNotFound
	}

	if t.IsExpired() {
		return nil, domain.ErrTokenExpired
	}

	// Fire-and-forget: update last_used_at without blocking the request
	// or being cancelled when the request context is done.
	go func() {
		_ = s.repo.TouchLastUsed(context.Background(), t.ID) //nolint:errcheck
	}()

	return t, nil
}

// AuthorizeProject checks whether the token is allowed to access the given project.
// Global tokens are always allowed; project tokens are allowed only for their own project.
func (s *APITokenService) AuthorizeProject(token *models.APIToken, projectID uuid.UUID) error {
	if token.Scope == models.ScopeGlobal {
		return nil
	}
	if token.ProjectID == nil || *token.ProjectID != projectID {
		return domain.ErrProjectAccessDenied
	}
	return nil
}
