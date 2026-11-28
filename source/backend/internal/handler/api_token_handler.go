package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/middleware"
	"taskboard/internal/service"
)

// APITokenHandler handles HTTP requests for API token management endpoints.
// All management endpoints are JWT-only — agent (X-API-Key) callers receive 403.
type APITokenHandler struct {
	svc service.APITokenServicer
}

// NewAPITokenHandler creates a new APITokenHandler.
func NewAPITokenHandler(svc service.APITokenServicer) *APITokenHandler {
	return &APITokenHandler{svc: svc}
}

// createAPITokenRequest is the request body for POST /api-tokens.
type createAPITokenRequest struct {
	Name      string     `json:"name"`
	Scope     string     `json:"scope"`
	ProjectID *string    `json:"project_id,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// apiTokenResponse wraps an APIToken for list/get responses (no plaintext).
// We use the models.APIToken directly since TokenHash has json:"-".

// createAPITokenResponse includes the one-time plaintext.
type createAPITokenResponse struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	TokenPrefix string     `json:"token_prefix"`
	Scope       string     `json:"scope"`
	ProjectID   *uuid.UUID `json:"project_id"`
	IsActive    bool       `json:"is_active"`
	ExpiresAt   *time.Time `json:"expires_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	CreatedAt   time.Time  `json:"created_at"`
	CreatedBy   string     `json:"created_by"`
	Token       string     `json:"token"` // one-time plaintext
}

// requireJWT guards management endpoints — returns 403 if caller is an API token.
func requireJWT(w http.ResponseWriter, r *http.Request) bool {
	if middleware.GetChangedBy(r.Context()) == "api" {
		writeError(w, http.StatusForbidden, "TOKEN_MANAGEMENT_FORBIDDEN", "API tokens cannot manage tokens")
		return false
	}
	return true
}

// Create handles POST /api/v1/api-tokens
//
// @Summary      Create API token
// @Description  Creates a new DB-backed API token. Returns the plaintext exactly once. JWT-only endpoint.
// @Tags         APITokens
// @Accept       json
// @Produce      json
// @Param        body  body      createAPITokenRequest  true  "Token payload"
// @Success      201   {object}  createAPITokenResponse
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      403   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     BearerAuth
// @Router       /api-tokens  [post]
func (h *APITokenHandler) Create(w http.ResponseWriter, r *http.Request) {
	if !requireJWT(w, r) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req createAPITokenRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	if req.Name == "" {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "name is required")
		return
	}
	if req.Scope == "" {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "scope is required")
		return
	}

	svcReq := service.CreateTokenRequest{
		Name:      req.Name,
		Scope:     req.Scope,
		ExpiresAt: req.ExpiresAt,
		CreatedBy: middleware.GetChangedBy(r.Context()),
	}
	if req.ProjectID != nil {
		pid, err := uuid.Parse(*req.ProjectID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid project_id")
			return
		}
		svcReq.ProjectID = &pid
	}

	result, err := h.svc.Create(r.Context(), svcReq)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Project not found")
			return
		}
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
		return
	}

	t := result.Token
	writeJSON(w, http.StatusCreated, createAPITokenResponse{
		ID:          t.ID,
		Name:        t.Name,
		TokenPrefix: t.TokenPrefix,
		Scope:       t.Scope,
		ProjectID:   t.ProjectID,
		IsActive:    t.IsActive,
		ExpiresAt:   t.ExpiresAt,
		LastUsedAt:  t.LastUsedAt,
		CreatedAt:   t.CreatedAt,
		CreatedBy:   t.CreatedBy,
		Token:       result.Plaintext,
	})
}

// List handles GET /api/v1/api-tokens
//
// @Summary      List all API tokens
// @Description  Returns all API tokens (global list). JWT-only endpoint.
// @Tags         APITokens
// @Produce      json
// @Success      200  {object}  object
// @Failure      401  {object}  errorResponse
// @Failure      403  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     BearerAuth
// @Router       /api-tokens  [get]
func (h *APITokenHandler) List(w http.ResponseWriter, r *http.Request) {
	if !requireJWT(w, r) {
		return
	}

	tokens, err := h.svc.List(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to list api tokens", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list tokens")
		return
	}

	if tokens == nil {
		tokens = []models.APIToken{}
	}

	resp := listResponse[models.APIToken]{
		Data: tokens,
		Pagination: paginationMeta{
			Total:  len(tokens),
			Limit:  0,
			Offset: 0,
		},
	}
	writeJSON(w, http.StatusOK, resp)
}

// GetByID handles GET /api/v1/api-tokens/{id}
//
// @Summary      Get API token
// @Description  Returns a single API token by UUID. JWT-only endpoint.
// @Tags         APITokens
// @Produce      json
// @Param        id  path      string  true  "Token UUID"
// @Success      200  {object}  models.APIToken
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      403  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     BearerAuth
// @Router       /api-tokens/{id}  [get]
func (h *APITokenHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	if !requireJWT(w, r) {
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid token ID")
		return
	}

	t, err := h.svc.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrTokenNotFound) || errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Token not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to get api token", "error", err, "token_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get token")
		return
	}

	writeJSON(w, http.StatusOK, t)
}

// Delete handles DELETE /api/v1/api-tokens/{id}
//
// @Summary      Delete API token
// @Description  Deactivates (soft-delete) an API token. JWT-only endpoint.
// @Tags         APITokens
// @Produce      json
// @Param        id  path      string  true  "Token UUID"
// @Success      204  "No content"
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      403  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     BearerAuth
// @Router       /api-tokens/{id}  [delete]
func (h *APITokenHandler) Delete(w http.ResponseWriter, r *http.Request) {
	if !requireJWT(w, r) {
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid token ID")
		return
	}

	if err := h.svc.Delete(r.Context(), id); err != nil {
		if errors.Is(err, domain.ErrTokenNotFound) || errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Token not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to delete api token", "error", err, "token_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to delete token")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// Regenerate handles POST /api/v1/api-tokens/{id}/regenerate
//
// @Summary      Regenerate API token
// @Description  Deactivates the old token and issues a new one with identical metadata. Returns the new plaintext once. JWT-only endpoint.
// @Tags         APITokens
// @Produce      json
// @Param        id  path      string  true  "Token UUID"
// @Success      200  {object}  createAPITokenResponse
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      403  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     BearerAuth
// @Router       /api-tokens/{id}/regenerate  [post]
func (h *APITokenHandler) Regenerate(w http.ResponseWriter, r *http.Request) {
	if !requireJWT(w, r) {
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid token ID")
		return
	}

	result, err := h.svc.Regenerate(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrTokenNotFound) || errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Token not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to regenerate api token", "error", err, "token_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to regenerate token")
		return
	}

	t := result.Token
	writeJSON(w, http.StatusOK, createAPITokenResponse{
		ID:          t.ID,
		Name:        t.Name,
		TokenPrefix: t.TokenPrefix,
		Scope:       t.Scope,
		ProjectID:   t.ProjectID,
		IsActive:    t.IsActive,
		ExpiresAt:   t.ExpiresAt,
		LastUsedAt:  t.LastUsedAt,
		CreatedAt:   t.CreatedAt,
		CreatedBy:   t.CreatedBy,
		Token:       result.Plaintext,
	})
}

// ListForProject handles GET /api/v1/projects/{id}/api-tokens
//
// @Summary      List API tokens for project
// @Description  Returns all API tokens scoped to the given project. JWT-only endpoint.
// @Tags         APITokens
// @Produce      json
// @Param        id  path      string  true  "Project UUID"
// @Success      200  {object}  object
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      403  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     BearerAuth
// @Router       /projects/{id}/api-tokens  [get]
func (h *APITokenHandler) ListForProject(w http.ResponseWriter, r *http.Request) {
	if !requireJWT(w, r) {
		return
	}

	projectID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid project ID")
		return
	}

	tokens, err := h.svc.ListByProject(r.Context(), projectID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to list api tokens for project", "error", err, "project_id", projectID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list tokens")
		return
	}

	if tokens == nil {
		tokens = []models.APIToken{}
	}

	resp := listResponse[models.APIToken]{
		Data: tokens,
		Pagination: paginationMeta{
			Total:  len(tokens),
			Limit:  0,
			Offset: 0,
		},
	}
	writeJSON(w, http.StatusOK, resp)
}
