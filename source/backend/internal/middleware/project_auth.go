package middleware

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"taskboard/internal/domain/models"
)

// ProjectAuthMiddleware enforces project-scoped API token access control.
// Must run after AuthMiddleware (which sets the auth token in context).
func ProjectAuthMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := GetAuthToken(r.Context())
			if !ok || token.Scope == models.ScopeGlobal {
				next.ServeHTTP(w, r)
				return
			}

			projectID := extractProjectIDFromRequest(r)
			if projectID == nil {
				next.ServeHTTP(w, r)
				return
			}

			if token.ProjectID == nil || *token.ProjectID != *projectID {
				writeErrorJSON(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "Token does not have access to this project")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func extractProjectIDFromRequest(r *http.Request) *uuid.UUID {
	path := r.URL.Path

	if strings.Contains(path, "/projects/") {
		raw := chi.URLParam(r, "id")
		if raw == "" {
			raw = chi.URLParam(r, "projectId")
		}
		if id, err := uuid.Parse(raw); err == nil {
			return &id
		}
		return nil // slug — pass through
	}

	if path == "/api/v1/tasks" && r.Method == http.MethodGet {
		if raw := r.URL.Query().Get("project_id"); raw != "" {
			if id, err := uuid.Parse(raw); err == nil {
				return &id
			}
		}
	}

	return nil
}
