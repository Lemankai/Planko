package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/service"
)

// LabelHandler handles HTTP requests for label endpoints.
type LabelHandler struct {
	svc service.LabelServicer
}

// NewLabelHandler creates a new LabelHandler.
func NewLabelHandler(svc service.LabelServicer) *LabelHandler {
	return &LabelHandler{svc: svc}
}

// CreateLabelRequest is the request body for POST /projects/{id}/labels.
type CreateLabelRequest struct {
	Name  string `json:"name"`
	Color string `json:"color" example:"#e74c3c"`
}

// UpdateLabelRequest is the request body for PATCH /labels/{id}.
type UpdateLabelRequest struct {
	Name  *string `json:"name,omitempty"`
	Color *string `json:"color,omitempty"`
}

// SetTaskLabelsRequest is the request body for PUT /tasks/{id}/labels.
type SetTaskLabelsRequest struct {
	LabelIDs []string `json:"label_ids"`
}

// Create handles POST /api/v1/projects/:id/labels
//
// @Summary      Create label
// @Description  Creates a new label for a project. Returns 422 if project is archived.
// @Tags         Labels
// @Accept       json
// @Produce      json
// @Param        id    path      string              true  "Project UUID"
// @Param        body  body      CreateLabelRequest  true  "Label payload"
// @Success      201   {object}  models.Label
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /projects/{id}/labels  [post]
func (h *LabelHandler) Create(w http.ResponseWriter, r *http.Request) {
	projectID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid project ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req CreateLabelRequest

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
	if req.Color == "" {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "color is required")
		return
	}

	label, err := h.svc.Create(r.Context(), projectID, req.Name, req.Color)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Project not found")
			return
		}
		if errors.Is(err, domain.ErrProjectArchived) {
			writeError(w, http.StatusUnprocessableEntity, "PROJECT_ARCHIVED", "project is archived")
			return
		}
		if errors.Is(err, domain.ErrProjectAccessDenied) {
			writeError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "Token does not have access to this project")
			return
		}
		slog.ErrorContext(r.Context(), "failed to create label", "error", err, "project_id", projectID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create label")
		return
	}

	writeJSON(w, http.StatusCreated, label)
}

// ListForProject handles GET /api/v1/projects/:id/labels
//
// @Summary      List labels for project
// @Description  Returns all labels for a project.
// @Tags         Labels
// @Produce      json
// @Param        id  path      string  true  "Project UUID"
// @Success      200  {object}  object
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /projects/{id}/labels  [get]
func (h *LabelHandler) ListForProject(w http.ResponseWriter, r *http.Request) {
	projectID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid project ID")
		return
	}

	labels, err := h.svc.ListByProject(r.Context(), projectID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to list labels", "error", err, "project_id", projectID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list labels")
		return
	}

	if labels == nil {
		labels = []models.Label{}
	}

	resp := listResponse[models.Label]{
		Data: labels,
		Pagination: paginationMeta{
			Total:  len(labels),
			Limit:  0,
			Offset: 0,
		},
	}
	writeJSON(w, http.StatusOK, resp)
}

// GetByID handles GET /api/v1/labels/:id
//
// @Summary      Get label
// @Description  Returns a label by UUID.
// @Tags         Labels
// @Produce      json
// @Param        id  path      string  true  "Label UUID"
// @Success      200  {object}  models.Label
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /labels/{id}  [get]
func (h *LabelHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid label ID")
		return
	}

	label, err := h.svc.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Label not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to get label", "error", err, "label_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get label")
		return
	}

	writeJSON(w, http.StatusOK, label)
}

// Update handles PATCH /api/v1/labels/:id
//
// @Summary      Update label
// @Description  Updates label name and/or color. Returns 422 if project is archived.
// @Tags         Labels
// @Accept       json
// @Produce      json
// @Param        id    path      string              true  "Label UUID"
// @Param        body  body      UpdateLabelRequest  true  "Fields to update"
// @Success      200   {object}  models.Label
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /labels/{id}  [patch]
func (h *LabelHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid label ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req UpdateLabelRequest

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid request body")
		return
	}

	label, err := h.svc.Update(r.Context(), id, req.Name, req.Color)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Label not found")
			return
		}
		if errors.Is(err, domain.ErrProjectArchived) {
			writeError(w, http.StatusUnprocessableEntity, "PROJECT_ARCHIVED", "project is archived")
			return
		}
		if errors.Is(err, domain.ErrProjectAccessDenied) {
			writeError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "Token does not have access to this project")
			return
		}
		slog.ErrorContext(r.Context(), "failed to update label", "error", err, "label_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update label")
		return
	}

	writeJSON(w, http.StatusOK, label)
}

// SetTaskLabels handles PUT /api/v1/tasks/:id/labels
//
// @Summary      Set task labels
// @Description  Replaces all labels on a task with the provided list (set semantics). Send empty array to remove all labels.
// @Tags         Labels
// @Accept       json
// @Produce      json
// @Param        id    path      string                true  "Task UUID"
// @Param        body  body      SetTaskLabelsRequest  true  "Label IDs to assign"
// @Success      204   "No content"
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks/{id}/labels  [put]
func (h *LabelHandler) SetTaskLabels(w http.ResponseWriter, r *http.Request) {
	taskID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req SetTaskLabelsRequest

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid request body")
		return
	}

	parsedIDs := make([]uuid.UUID, 0, len(req.LabelIDs))
	for _, s := range req.LabelIDs {
		id, err := uuid.Parse(s)
		if err != nil {
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid label ID: "+s)
			return
		}
		parsedIDs = append(parsedIDs, id)
	}

	if err := h.svc.SetTaskLabels(r.Context(), taskID, parsedIDs); err != nil {
		if errors.Is(err, domain.ErrProjectArchived) {
			writeError(w, http.StatusUnprocessableEntity, "PROJECT_ARCHIVED", "project is archived")
			return
		}
		slog.ErrorContext(r.Context(), "failed to set task labels", "error", err, "task_id", taskID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to set task labels")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// Delete handles DELETE /api/v1/labels/:id
//
// @Summary      Delete label
// @Description  Deletes a label. Returns 422 if project is archived.
// @Tags         Labels
// @Produce      json
// @Param        id  path      string  true  "Label UUID"
// @Success      204  "No content"
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      422  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /labels/{id}  [delete]
func (h *LabelHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid label ID")
		return
	}

	if err := h.svc.Delete(r.Context(), id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Label not found")
			return
		}
		if errors.Is(err, domain.ErrProjectArchived) {
			writeError(w, http.StatusUnprocessableEntity, "PROJECT_ARCHIVED", "project is archived")
			return
		}
		if errors.Is(err, domain.ErrProjectAccessDenied) {
			writeError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "Token does not have access to this project")
			return
		}
		slog.ErrorContext(r.Context(), "failed to delete label", "error", err, "label_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to delete label")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
