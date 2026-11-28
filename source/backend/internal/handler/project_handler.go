package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/ports"
	"taskboard/internal/service"
)

// ProjectHandler handles HTTP requests for project endpoints.
type ProjectHandler struct {
	svc service.ProjectServicer
}

// NewProjectHandler creates a new ProjectHandler.
func NewProjectHandler(svc service.ProjectServicer) *ProjectHandler {
	return &ProjectHandler{svc: svc}
}

// CreateProjectRequest is the request body for POST /projects.
type CreateProjectRequest struct {
	Name        string `json:"name" example:"Planko"`
	Prefix      string `json:"prefix" example:"TB"`
	Description string `json:"description"`
}

// UpdateProjectRequest is the request body for PATCH /projects/{id}.
type UpdateProjectRequest struct {
	Name         *string `json:"name,omitempty"`
	Description  *string `json:"description,omitempty"`
	Status       *string `json:"status,omitempty" example:"archived" enums:"active,archived"`
	CRRoundLimit *int    `json:"cr_round_limit,omitempty" example:"5"`
}

// resolveProjectID resolves a raw URL param (UUID or slug) to a project UUID.
// Tries uuid.Parse first; falls back to GetBySlug for slug strings.
func (h *ProjectHandler) resolveProjectID(r *http.Request) (uuid.UUID, error) {
	raw := chi.URLParam(r, "id")
	if id, err := uuid.Parse(raw); err == nil {
		return id, nil
	}
	// Try slug resolution
	p, err := h.svc.GetBySlug(r.Context(), raw)
	if err != nil {
		return uuid.UUID{}, err
	}
	return p.ID, nil
}

// Create handles POST /api/v1/projects
//
// @Summary      Create project
// @Description  Creates a new project. Project name must be >=4 chars; prefix must be unique.
// @Tags         Projects
// @Accept       json
// @Produce      json
// @Param        body  body      CreateProjectRequest  true  "Project payload"
// @Success      201   {object}  models.Project
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      409   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /projects  [post]
func (h *ProjectHandler) Create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req CreateProjectRequest

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid request body")
		return
	}

	if req.Name == "" {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "name is required")
		return
	}

	if len(req.Name) < 4 {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "name must be at least 4 characters")
		return
	}

	if req.Prefix == "" {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "prefix is required")
		return
	}

	project, err := h.svc.Create(r.Context(), req.Name, req.Prefix, req.Description)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			writeError(w, http.StatusConflict, "CONFLICT", "Project with this name or prefix already exists")
			return
		}
		slog.ErrorContext(r.Context(), "failed to create project", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create project")
		return
	}

	writeJSON(w, http.StatusCreated, project)
}

// paginationMeta holds pagination metadata for list responses.
type paginationMeta struct {
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// listResponse is the envelope for list endpoints.
type listResponse[T any] struct {
	Data       []T            `json:"data"`
	Pagination paginationMeta `json:"pagination"`
}

// List handles GET /api/v1/projects
//
// @Summary      List projects
// @Description  Returns all projects. Optional status filter (active|archived).
// @Tags         Projects
// @Produce      json
// @Param        status  query     string  false  "Filter by status"  Enums(active, archived)
// @Success      200     {object}  object
// @Failure      401     {object}  errorResponse
// @Failure      500     {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /projects  [get]
func (h *ProjectHandler) List(w http.ResponseWriter, r *http.Request) {
	statusFilter := r.URL.Query().Get("status")

	projects, err := h.svc.List(r.Context(), statusFilter)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to list projects", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list projects")
		return
	}

	if projects == nil {
		projects = []ports.ProjectWithTaskCount{}
	}

	resp := listResponse[ports.ProjectWithTaskCount]{
		Data: projects,
		Pagination: paginationMeta{
			Total:  len(projects),
			Limit:  0,
			Offset: 0,
		},
	}
	writeJSON(w, http.StatusOK, resp)
}

// GetByID handles GET /api/v1/projects/:id (accepts UUID or slug)
//
// @Summary      Get project
// @Description  Returns a project by UUID or slug.
// @Tags         Projects
// @Produce      json
// @Param        id  path      string  true  "Project UUID or slug"
// @Success      200  {object}  models.Project
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /projects/{id}  [get]
func (h *ProjectHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := h.resolveProjectID(r)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Project not found")
			return
		}
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid project ID or slug")
		return
	}

	project, err := h.svc.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Project not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to get project", "error", err, "project_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get project")
		return
	}

	writeJSON(w, http.StatusOK, project)
}

// Update handles PATCH /api/v1/projects/:id (accepts UUID or slug)
//
// @Summary      Update project
// @Description  Updates project name, description, or status (active|archived). Accepts UUID or slug.
// @Tags         Projects
// @Accept       json
// @Produce      json
// @Param        id    path      string               true  "Project UUID or slug"
// @Param        body  body      UpdateProjectRequest  true  "Fields to update"
// @Success      200   {object}  models.Project
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /projects/{id}  [patch]
func (h *ProjectHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := h.resolveProjectID(r)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Project not found")
			return
		}
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid project ID or slug")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req UpdateProjectRequest

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid request body")
		return
	}

	// Validate status if provided
	if req.Status != nil {
		switch *req.Status {
		case "active", "archived":
			// valid
		default:
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "status must be 'active' or 'archived'")
			return
		}
	}

	// Validate cr_round_limit if provided
	if req.CRRoundLimit != nil && *req.CRRoundLimit < 0 {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "cr_round_limit must be >= 0")
		return
	}

	name := ""
	if req.Name != nil {
		name = *req.Name
	}
	description := ""
	if req.Description != nil {
		description = *req.Description
	}
	status := ""
	if req.Status != nil {
		status = *req.Status
	}

	project, err := h.svc.Update(r.Context(), id, name, description, status, req.CRRoundLimit)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Project not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to update project", "error", err, "project_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update project")
		return
	}

	writeJSON(w, http.StatusOK, project)
}

// Archive handles DELETE /api/v1/projects/:id (accepts UUID or slug)
//
// @Summary      Archive project
// @Description  Soft-deletes (archives) a project. Accepts UUID or slug. Archived projects cannot be modified.
// @Tags         Projects
// @Produce      json
// @Param        id  path      string  true  "Project UUID or slug"
// @Success      204  "No content"
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /projects/{id}  [delete]
func (h *ProjectHandler) Archive(w http.ResponseWriter, r *http.Request) {
	id, err := h.resolveProjectID(r)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Project not found")
			return
		}
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid project ID or slug")
		return
	}

	if err := h.svc.Archive(r.Context(), id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Project not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to archive project", "error", err, "project_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to archive project")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
