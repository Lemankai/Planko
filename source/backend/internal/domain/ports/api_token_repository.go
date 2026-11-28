package ports

import (
	"context"

	"github.com/google/uuid"
	"taskboard/internal/domain/models"
)

// APITokenRepository defines the persistence contract for API tokens.
type APITokenRepository interface {
	// Create inserts a new API token.
	Create(ctx context.Context, t *models.APIToken) error

	// List returns all tokens ordered by created_at DESC.
	List(ctx context.Context) ([]models.APIToken, error)

	// ListByProject returns all tokens scoped to a specific project.
	ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.APIToken, error)

	// GetByID fetches a single token by UUID.
	// Returns domain.ErrNotFound if no row exists.
	GetByID(ctx context.Context, id uuid.UUID) (*models.APIToken, error)

	// FindActiveByHash returns the active token matching the given SHA-256 hash.
	// Returns domain.ErrNotFound if no active token matches.
	FindActiveByHash(ctx context.Context, hash string) (*models.APIToken, error)

	// Delete hard-deletes a token.
	// Returns domain.ErrNotFound if the token does not exist.
	Delete(ctx context.Context, id uuid.UUID) error

	// Deactivate sets is_active=false for the given token.
	// Returns domain.ErrNotFound if the token does not exist.
	Deactivate(ctx context.Context, id uuid.UUID) error

	// TouchLastUsed sets last_used_at=NOW() for the given token.
	// Errors are intentionally ignored by callers (fire-and-forget).
	TouchLastUsed(ctx context.Context, id uuid.UUID) error
}
