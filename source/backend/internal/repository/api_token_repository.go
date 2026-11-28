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
)

// APITokenRepository is the sqlx implementation of ports.APITokenRepository.
type APITokenRepository struct {
	db *sqlx.DB
}

// NewAPITokenRepository creates a new APITokenRepository.
func NewAPITokenRepository(db *sqlx.DB) *APITokenRepository {
	return &APITokenRepository{db: db}
}

// Create inserts a new API token into the database.
func (r *APITokenRepository) Create(ctx context.Context, t *models.APIToken) error {
	const q = `
		INSERT INTO api_tokens (id, name, token_hash, token_prefix, scope, project_id, is_active, expires_at, created_by)
		VALUES (:id, :name, :token_hash, :token_prefix, :scope, :project_id, :is_active, :expires_at, :created_by)
		RETURNING id, name, token_hash, token_prefix, scope, project_id, is_active, expires_at, last_used_at, created_at, created_by`
	rows, err := r.db.NamedQueryContext(ctx, q, t)
	if err != nil {
		return fmt.Errorf("create api token: %w", err)
	}
	defer rows.Close()
	if rows.Next() {
		if err := rows.StructScan(t); err != nil {
			return fmt.Errorf("create api token scan: %w", err)
		}
	}
	return nil
}

// List returns all tokens ordered by created_at DESC.
func (r *APITokenRepository) List(ctx context.Context) ([]models.APIToken, error) {
	var tokens []models.APIToken
	const q = `SELECT * FROM api_tokens ORDER BY created_at DESC`
	if err := r.db.SelectContext(ctx, &tokens, q); err != nil {
		return nil, fmt.Errorf("list api tokens: %w", err)
	}
	return tokens, nil
}

// ListByProject returns all tokens scoped to a specific project.
func (r *APITokenRepository) ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.APIToken, error) {
	var tokens []models.APIToken
	const q = `SELECT * FROM api_tokens WHERE project_id = $1 ORDER BY created_at DESC`
	if err := r.db.SelectContext(ctx, &tokens, q, projectID); err != nil {
		return nil, fmt.Errorf("list api tokens for project %s: %w", projectID, err)
	}
	return tokens, nil
}

// GetByID fetches a single token by UUID.
// Returns domain.ErrNotFound if no row exists.
func (r *APITokenRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.APIToken, error) {
	var t models.APIToken
	err := r.db.GetContext(ctx, &t, `SELECT * FROM api_tokens WHERE id = $1`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrTokenNotFound
		}
		return nil, fmt.Errorf("get api token %s: %w", id, err)
	}
	return &t, nil
}

// FindActiveByHash returns the active token matching the given SHA-256 hash.
// Returns domain.ErrTokenNotFound if no active token matches.
func (r *APITokenRepository) FindActiveByHash(ctx context.Context, hash string) (*models.APIToken, error) {
	var t models.APIToken
	const q = `SELECT * FROM api_tokens WHERE token_hash = $1 AND is_active = true`
	err := r.db.GetContext(ctx, &t, q, hash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrTokenNotFound
		}
		return nil, fmt.Errorf("find active api token by hash: %w", err)
	}
	return &t, nil
}

// Delete hard-deletes a token.
// Returns domain.ErrNotFound if the token does not exist.
func (r *APITokenRepository) Delete(ctx context.Context, id uuid.UUID) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM api_tokens WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete api token %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete api token rows affected: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Deactivate sets is_active=false for the given token.
// Returns domain.ErrNotFound if the token does not exist.
func (r *APITokenRepository) Deactivate(ctx context.Context, id uuid.UUID) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE api_tokens SET is_active = false WHERE id = $1`,
		id)
	if err != nil {
		return fmt.Errorf("deactivate api token %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("deactivate api token rows affected: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// TouchLastUsed sets last_used_at=NOW() for the given token.
func (r *APITokenRepository) TouchLastUsed(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE api_tokens SET last_used_at = NOW() WHERE id = $1`,
		id)
	if err != nil {
		return fmt.Errorf("touch last used api token %s: %w", id, err)
	}
	return nil
}
