package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/middleware"
)

func TestCheckProjectAccess(t *testing.T) {
	projectA := uuid.New()
	projectB := uuid.New()

	tests := []struct {
		name      string
		ctx       func() context.Context
		projectID uuid.UUID
		wantErr   error
	}{
		{
			name:      "no token in context (JWT user) returns nil",
			ctx:       func() context.Context { return context.Background() },
			projectID: projectA,
			wantErr:   nil,
		},
		{
			name: "global-scope token, any projectID returns nil",
			ctx: func() context.Context {
				tok := &models.APIToken{Scope: models.ScopeGlobal, ProjectID: &projectB}
				return middleware.SetAuthToken(context.Background(), tok)
			},
			projectID: projectA,
			wantErr:   nil,
		},
		{
			name: "project-scoped token matching projectID returns nil",
			ctx: func() context.Context {
				tok := &models.APIToken{Scope: models.ScopeProject, ProjectID: &projectA}
				return middleware.SetAuthToken(context.Background(), tok)
			},
			projectID: projectA,
			wantErr:   nil,
		},
		{
			name: "project-scoped token with different projectID returns ErrProjectAccessDenied",
			ctx: func() context.Context {
				tok := &models.APIToken{Scope: models.ScopeProject, ProjectID: &projectB}
				return middleware.SetAuthToken(context.Background(), tok)
			},
			projectID: projectA,
			wantErr:   domain.ErrProjectAccessDenied,
		},
		{
			name: "project-scoped token with nil ProjectID returns ErrProjectAccessDenied",
			ctx: func() context.Context {
				tok := &models.APIToken{Scope: models.ScopeProject, ProjectID: nil}
				return middleware.SetAuthToken(context.Background(), tok)
			},
			projectID: projectA,
			wantErr:   domain.ErrProjectAccessDenied,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkProjectAccess(tt.ctx(), tt.projectID)
			if tt.wantErr == nil {
				if err != nil {
					t.Errorf("expected nil error, got %v", err)
				}
			} else {
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("expected error %v, got %v", tt.wantErr, err)
				}
			}
		})
	}
}
