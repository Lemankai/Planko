package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"taskboard/internal/domain/models"
)

func TestProjectAuthMiddleware(t *testing.T) {
	projectA := uuid.New()
	projectB := uuid.New()

	projectTokenA := &models.APIToken{
		Scope:     models.ScopeProject,
		ProjectID: &projectA,
		IsActive:  true,
	}
	globalToken := &models.APIToken{
		Scope:    models.ScopeGlobal,
		IsActive: true,
	}

	tests := []struct {
		name       string
		token      *models.APIToken // nil = JWT user (no token in context)
		path       string
		method     string
		urlParamID string // set as chi "id" param
		queryParam string // project_id query param
		wantStatus int
	}{
		{
			name:       "jwt_user_passes_through",
			token:      nil,
			path:       "/api/v1/projects/some-uuid",
			method:     http.MethodGet,
			urlParamID: projectB.String(),
			wantStatus: http.StatusOK,
		},
		{
			name:       "global_token_any_project",
			token:      globalToken,
			path:       "/api/v1/projects/" + projectB.String(),
			method:     http.MethodGet,
			urlParamID: projectB.String(),
			wantStatus: http.StatusOK,
		},
		{
			name:       "project_token_own_project",
			token:      projectTokenA,
			path:       "/api/v1/projects/" + projectA.String(),
			method:     http.MethodGet,
			urlParamID: projectA.String(),
			wantStatus: http.StatusOK,
		},
		{
			name:       "project_token_other_project",
			token:      projectTokenA,
			path:       "/api/v1/projects/" + projectB.String(),
			method:     http.MethodGet,
			urlParamID: projectB.String(),
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "project_token_tasks_own_project_query",
			token:      projectTokenA,
			path:       "/api/v1/tasks",
			method:     http.MethodGet,
			queryParam: projectA.String(),
			wantStatus: http.StatusOK,
		},
		{
			name:       "project_token_tasks_other_project_query",
			token:      projectTokenA,
			path:       "/api/v1/tasks",
			method:     http.MethodGet,
			queryParam: projectB.String(),
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "project_token_no_project_identifier",
			token:      projectTokenA,
			path:       "/api/v1/tasks",
			method:     http.MethodPost,
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			})
			handler := ProjectAuthMiddleware()(next)

			url := tt.path
			if tt.queryParam != "" {
				url += "?project_id=" + tt.queryParam
			}
			req := httptest.NewRequest(tt.method, url, nil)

			// Build context: inject auth token first, then chi route context
			ctx := req.Context()
			if tt.token != nil {
				ctx = context.WithValue(ctx, authTokenKey, tt.token)
			}
			if tt.urlParamID != "" {
				rctx := chi.NewRouteContext()
				rctx.URLParams.Add("id", tt.urlParamID)
				ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
			}
			req = req.WithContext(ctx)

			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", rr.Code, tt.wantStatus)
			}
		})
	}
}
