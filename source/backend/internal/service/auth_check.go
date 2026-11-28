package service

import (
	"context"

	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/middleware"
)

// checkProjectAccess enforces project-scoped API token isolation.
// Returns nil for JWT users, unauthenticated callers, and global-scope tokens.
// Returns domain.ErrProjectAccessDenied when a project-scoped token targets a
// project other than its own. No DB query — the token is already in context.
func checkProjectAccess(ctx context.Context, projectID uuid.UUID) error {
	token, ok := middleware.GetAuthToken(ctx)
	if !ok {
		return nil // JWT user or no token
	}
	if token.Scope == models.ScopeGlobal {
		return nil
	}
	if token.ProjectID == nil || *token.ProjectID != projectID {
		return domain.ErrProjectAccessDenied
	}
	return nil
}
