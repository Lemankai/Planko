package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
)

// mockAPITokenRepo implements ports.APITokenRepository for service tests.
type mockAPITokenRepo struct {
	createFn         func(ctx context.Context, t *models.APIToken) error
	listFn           func(ctx context.Context) ([]models.APIToken, error)
	listByProjectFn  func(ctx context.Context, projectID uuid.UUID) ([]models.APIToken, error)
	getByIDFn        func(ctx context.Context, id uuid.UUID) (*models.APIToken, error)
	findActiveByHash func(ctx context.Context, hash string) (*models.APIToken, error)
	deleteFn         func(ctx context.Context, id uuid.UUID) error
	deactivateFn     func(ctx context.Context, id uuid.UUID) error
	touchLastUsedFn  func(ctx context.Context, id uuid.UUID) error
}

func (m *mockAPITokenRepo) Create(ctx context.Context, t *models.APIToken) error {
	if m.createFn != nil {
		return m.createFn(ctx, t)
	}
	return nil
}
func (m *mockAPITokenRepo) List(ctx context.Context) ([]models.APIToken, error) {
	if m.listFn != nil {
		return m.listFn(ctx)
	}
	return nil, nil
}
func (m *mockAPITokenRepo) ListByProject(ctx context.Context, pid uuid.UUID) ([]models.APIToken, error) {
	if m.listByProjectFn != nil {
		return m.listByProjectFn(ctx, pid)
	}
	return nil, nil
}
func (m *mockAPITokenRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.APIToken, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, domain.ErrTokenNotFound
}
func (m *mockAPITokenRepo) FindActiveByHash(ctx context.Context, hash string) (*models.APIToken, error) {
	if m.findActiveByHash != nil {
		return m.findActiveByHash(ctx, hash)
	}
	return nil, domain.ErrTokenNotFound
}
func (m *mockAPITokenRepo) Delete(ctx context.Context, id uuid.UUID) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}
func (m *mockAPITokenRepo) Deactivate(ctx context.Context, id uuid.UUID) error {
	if m.deactivateFn != nil {
		return m.deactivateFn(ctx, id)
	}
	return nil
}
func (m *mockAPITokenRepo) TouchLastUsed(ctx context.Context, id uuid.UUID) error {
	if m.touchLastUsedFn != nil {
		return m.touchLastUsedFn(ctx, id)
	}
	return nil
}

// mockProjectRepo minimal implementation for service tests.
type mockProjectRepoForToken struct {
	getByIDFn func(ctx context.Context, id uuid.UUID) (*models.Project, error)
}

func (m *mockProjectRepoForToken) GetByID(ctx context.Context, id uuid.UUID) (*models.Project, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return &models.Project{ID: id, Status: "active"}, nil
}
func (m *mockProjectRepoForToken) List(ctx context.Context, statusFilter string) ([]ports.ProjectWithTaskCount, error) {
	return nil, nil
}
func (m *mockProjectRepoForToken) Create(ctx context.Context, p *models.Project) error { return nil }
func (m *mockProjectRepoForToken) Update(ctx context.Context, p *models.Project) error { return nil }
func (m *mockProjectRepoForToken) Archive(ctx context.Context, id uuid.UUID) error     { return nil }
func (m *mockProjectRepoForToken) GetBySlug(ctx context.Context, slug string) (*models.Project, error) {
	return nil, nil
}

func TestAPITokenService_Create(t *testing.T) {
	projectID := uuid.New()

	tests := []struct {
		name    string
		req     CreateTokenRequest
		wantErr bool
		checkFn func(t *testing.T, result *CreateTokenResult)
	}{
		{
			name: "global_token_prefix",
			req: CreateTokenRequest{
				Name:  "My Global Token",
				Scope: models.ScopeGlobal,
			},
			checkFn: func(t *testing.T, result *CreateTokenResult) {
				if !strings.HasPrefix(result.Plaintext, "plk_g_") {
					t.Errorf("global token should start with plk_g_, got %s", result.Plaintext[:min(20, len(result.Plaintext))])
				}
				if result.Token.TokenHash == result.Plaintext {
					t.Error("TokenHash must not equal plaintext")
				}
				if result.Token.TokenHash != models.HashToken(result.Plaintext) {
					t.Error("persisted hash does not match HashToken(plaintext)")
				}
				if result.Token.TokenPrefix != result.Plaintext[:8] {
					t.Errorf("TokenPrefix = %q, want first 8 chars %q", result.Token.TokenPrefix, result.Plaintext[:8])
				}
				if !result.Token.IsActive {
					t.Error("new token should be active")
				}
			},
		},
		{
			name: "project_token_prefix",
			req: CreateTokenRequest{
				Name:      "Project Token",
				Scope:     models.ScopeProject,
				ProjectID: &projectID,
			},
			checkFn: func(t *testing.T, result *CreateTokenResult) {
				if !strings.HasPrefix(result.Plaintext, "plk_p_") {
					t.Errorf("project token should start with plk_p_, got %s", result.Plaintext[:min(20, len(result.Plaintext))])
				}
			},
		},
		{
			name: "global_with_project_id_rejected",
			req: CreateTokenRequest{
				Name:      "Bad Token",
				Scope:     models.ScopeGlobal,
				ProjectID: &projectID,
			},
			wantErr: true,
		},
		{
			name: "project_without_project_id_rejected",
			req: CreateTokenRequest{
				Name:  "Bad Token",
				Scope: models.ScopeProject,
			},
			wantErr: true,
		},
		{
			name: "empty_name_rejected",
			req: CreateTokenRequest{
				Scope: models.ScopeGlobal,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockAPITokenRepo{}
			projectRepo := &mockProjectRepoForToken{}
			svc := NewAPITokenService(repo, projectRepo)

			result, err := svc.Create(context.Background(), tt.req)
			if tt.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.checkFn != nil {
				tt.checkFn(t, result)
			}
		})
	}
}

func TestAPITokenService_ValidateToken(t *testing.T) {
	plaintext := "plk_g_testtoken123"
	hash := models.HashToken(plaintext)

	expiredTime := time.Now().Add(-1 * time.Hour)
	futureTime := time.Now().Add(24 * time.Hour)

	tests := []struct {
		name        string
		plaintext   string
		repoToken   *models.APIToken
		repoErr     error
		wantErr     error
		wantSuccess bool
	}{
		{
			name:      "valid_non_expired_token",
			plaintext: plaintext,
			repoToken: &models.APIToken{
				ID:       uuid.New(),
				IsActive: true,
				Scope:    models.ScopeGlobal,
			},
			wantSuccess: true,
		},
		{
			name:      "valid_with_future_expiry",
			plaintext: plaintext,
			repoToken: &models.APIToken{
				ID:        uuid.New(),
				IsActive:  true,
				Scope:     models.ScopeGlobal,
				ExpiresAt: &futureTime,
			},
			wantSuccess: true,
		},
		{
			name:      "expired_token",
			plaintext: plaintext,
			repoToken: &models.APIToken{
				ID:        uuid.New(),
				IsActive:  true,
				ExpiresAt: &expiredTime,
			},
			wantErr: domain.ErrTokenExpired,
		},
		{
			name:      "not_found",
			plaintext: "plk_g_unknown",
			repoErr:   domain.ErrTokenNotFound,
			wantErr:   domain.ErrTokenNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockAPITokenRepo{
				findActiveByHash: func(ctx context.Context, h string) (*models.APIToken, error) {
					if tt.repoErr != nil {
						return nil, tt.repoErr
					}
					if h == hash {
						return tt.repoToken, nil
					}
					return nil, domain.ErrTokenNotFound
				},
				touchLastUsedFn: func(ctx context.Context, id uuid.UUID) error {
					return nil // fire-and-forget, ignore
				},
			}
			projectRepo := &mockProjectRepoForToken{}
			svc := NewAPITokenService(repo, projectRepo)

			result, err := svc.ValidateToken(context.Background(), tt.plaintext)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("got err %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantSuccess && result == nil {
				t.Error("expected non-nil token result")
			}
		})
	}
}

func TestAPITokenService_AuthorizeProject(t *testing.T) {
	projectID := uuid.New()
	otherProjectID := uuid.New()

	tests := []struct {
		name      string
		token     *models.APIToken
		projectID uuid.UUID
		wantErr   bool
	}{
		{
			name:      "global_always_allowed",
			token:     &models.APIToken{Scope: models.ScopeGlobal},
			projectID: projectID,
			wantErr:   false,
		},
		{
			name:      "project_scope_own_project",
			token:     &models.APIToken{Scope: models.ScopeProject, ProjectID: &projectID},
			projectID: projectID,
			wantErr:   false,
		},
		{
			name:      "project_scope_other_project",
			token:     &models.APIToken{Scope: models.ScopeProject, ProjectID: &projectID},
			projectID: otherProjectID,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewAPITokenService(&mockAPITokenRepo{}, &mockProjectRepoForToken{})
			err := svc.AuthorizeProject(tt.token, tt.projectID)
			if tt.wantErr && err == nil {
				t.Error("expected error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestAPITokenService_Regenerate(t *testing.T) {
	tokenID := uuid.New()
	projectID := uuid.New()
	expiresAt := time.Now().Add(24 * time.Hour)

	oldToken := &models.APIToken{
		ID:        tokenID,
		Name:      "My Token",
		Scope:     models.ScopeProject,
		ProjectID: &projectID,
		IsActive:  true,
		ExpiresAt: &expiresAt,
		CreatedBy: "user",
	}

	deactivateCalled := false
	repo := &mockAPITokenRepo{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.APIToken, error) {
			if id == tokenID {
				return oldToken, nil
			}
			return nil, domain.ErrTokenNotFound
		},
		deactivateFn: func(ctx context.Context, id uuid.UUID) error {
			deactivateCalled = true
			return nil
		},
	}

	svc := NewAPITokenService(repo, &mockProjectRepoForToken{})
	result, err := svc.Regenerate(context.Background(), tokenID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !deactivateCalled {
		t.Error("expected old token to be deactivated")
	}
	if result.Token.ID == tokenID {
		t.Error("regenerated token should have a new ID")
	}
	if result.Token.Name != oldToken.Name {
		t.Errorf("name not preserved: got %q, want %q", result.Token.Name, oldToken.Name)
	}
	if result.Token.Scope != oldToken.Scope {
		t.Errorf("scope not preserved: got %q, want %q", result.Token.Scope, oldToken.Scope)
	}
	if result.Plaintext == "" {
		t.Error("regenerated token should return a non-empty plaintext")
	}
	if !strings.HasPrefix(result.Plaintext, "plk_p_") {
		t.Errorf("project token should start with plk_p_, got: %s", result.Plaintext[:min(20, len(result.Plaintext))])
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
