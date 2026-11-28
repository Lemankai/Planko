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
	"taskboard/internal/domain/ports"
	"taskboard/internal/service"
)

// MilestoneHandler handles HTTP requests for milestone endpoints.
type MilestoneHandler struct {
	svc   service.MilestoneServicer
	cfSvc service.CustomFieldServicer
}

// NewMilestoneHandler creates a new MilestoneHandler.
func NewMilestoneHandler(svc service.MilestoneServicer, cfSvc service.CustomFieldServicer) *MilestoneHandler {
	return &MilestoneHandler{svc: svc, cfSvc: cfSvc}
}

// CreateMilestoneRequest is the request body for POST /projects/{id}/milestones.
type CreateMilestoneRequest struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	DueDate     *time.Time `json:"due_date,omitempty"`
}

// UpdateMilestoneRequestBody is the request body for PATCH /milestones/{id}.
type UpdateMilestoneRequestBody struct {
	Name        *string         `json:"name,omitempty"`
	Description *string         `json:"description,omitempty"`
	Status      *string         `json:"status,omitempty" enums:"planned,in_progress,done,blocked,cancelled"`
	DueDate     **time.Time     `json:"due_date,omitempty"`
	SortOrder   *int            `json:"sort_order,omitempty"`
	Criteria    json.RawMessage `json:"criteria,omitempty" swaggertype:"object"`
}

// Create handles POST /api/v1/projects/:id/milestones
//
// @Summary      Create milestone
// @Description  Creates a new milestone for a project. Returns 422 if project is archived.
// @Tags         Milestones
// @Accept       json
// @Produce      json
// @Param        id    path      string                  true  "Project UUID"
// @Param        body  body      CreateMilestoneRequest  true  "Milestone payload"
// @Success      201   {object}  models.Milestone
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /projects/{id}/milestones  [post]
func (h *MilestoneHandler) Create(w http.ResponseWriter, r *http.Request) {
	projectID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid project ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req CreateMilestoneRequest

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

	milestone, err := h.svc.Create(r.Context(), projectID, req.Name, req.Description, req.DueDate)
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
		slog.ErrorContext(r.Context(), "failed to create milestone", "error", err, "project_id", projectID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create milestone")
		return
	}

	writeJSON(w, http.StatusCreated, milestone)
}

// ListForProject handles GET /api/v1/projects/:id/milestones
//
// @Summary      List milestones for project
// @Description  Returns all milestones for a project including progress counters.
// @Tags         Milestones
// @Produce      json
// @Param        id  path      string  true  "Project UUID"
// @Success      200  {object}  object
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /projects/{id}/milestones  [get]
func (h *MilestoneHandler) ListForProject(w http.ResponseWriter, r *http.Request) {
	projectID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid project ID")
		return
	}

	milestones, err := h.svc.ListByProject(r.Context(), projectID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to list milestones", "error", err, "project_id", projectID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list milestones")
		return
	}

	if milestones == nil {
		milestones = []models.MilestoneWithProgress{}
	}

	resp := listResponse[models.MilestoneWithProgress]{
		Data: milestones,
		Pagination: paginationMeta{
			Total:  len(milestones),
			Limit:  0,
			Offset: 0,
		},
	}
	writeJSON(w, http.StatusOK, resp)
}

// GetByID handles GET /api/v1/milestones/:id — returns MilestoneDetail (D-31).
//
// @Summary      Get milestone
// @Description  Returns milestone detail including progress, criteria, and custom field values.
// @Tags         Milestones
// @Produce      json
// @Param        id  path      string  true  "Milestone UUID"
// @Success      200  {object}  models.MilestoneDetail
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /milestones/{id}  [get]
func (h *MilestoneHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid milestone ID")
		return
	}

	detail, err := h.svc.GetDetail(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Milestone not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to get milestone detail", "error", err, "milestone_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get milestone")
		return
	}

	writeJSON(w, http.StatusOK, detail)
}

// Update handles PATCH /api/v1/milestones/:id — accepts criteria + 5-status (D-10, D-04).
//
// @Summary      Update milestone
// @Description  Updates milestone fields. Status values: planned|in_progress|done|blocked|cancelled. Send null due_date to clear it.
// @Tags         Milestones
// @Accept       json
// @Produce      json
// @Param        id    path      string                      true  "Milestone UUID"
// @Param        body  body      UpdateMilestoneRequestBody  true  "Fields to update"
// @Success      200   {object}  models.Milestone
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /milestones/{id}  [patch]
func (h *MilestoneHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid milestone ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req UpdateMilestoneRequestBody

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	updateReq := ports.UpdateMilestoneRequest{
		Name:        req.Name,
		Description: req.Description,
		Status:      req.Status,
		DueDate:     req.DueDate,
		SortOrder:   req.SortOrder,
	}
	if req.Criteria != nil {
		updateReq.Criteria = []byte(req.Criteria)
	}

	milestone, err := h.svc.Update(r.Context(), id, updateReq)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Milestone not found")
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
		if errors.Is(err, domain.ErrConflict) {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
			return
		}
		slog.ErrorContext(r.Context(), "failed to update milestone", "error", err, "milestone_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update milestone")
		return
	}

	writeJSON(w, http.StatusOK, milestone)
}

// Delete handles DELETE /api/v1/milestones/:id
//
// @Summary      Delete milestone
// @Description  Permanently deletes a milestone. Returns 422 if project is archived.
// @Tags         Milestones
// @Produce      json
// @Param        id  path      string  true  "Milestone UUID"
// @Success      204  "No content"
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      422  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /milestones/{id}  [delete]
func (h *MilestoneHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid milestone ID")
		return
	}

	if err := h.svc.Delete(r.Context(), id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Milestone not found")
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
		slog.ErrorContext(r.Context(), "failed to delete milestone", "error", err, "milestone_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to delete milestone")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// SetCustomFields handles PUT /api/v1/milestones/:id/custom-fields (D-16).
//
// @Summary      Set milestone custom field values
// @Description  Replaces all custom field values for a milestone (set semantics). Validates values against field definitions.
// @Tags         Milestones
// @Accept       json
// @Produce      json
// @Param        id    path      string                    true  "Milestone UUID"
// @Param        body  body      []service.SetValueItem    true  "Array of {field_id, value} items"
// @Success      204   "No content"
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /milestones/{id}/custom-fields  [put]
func (h *MilestoneHandler) SetCustomFields(w http.ResponseWriter, r *http.Request) {
	milestoneID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid milestone ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var items []service.SetValueItem
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&items); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	if err := h.cfSvc.SetMilestoneValues(r.Context(), milestoneID, items); err != nil {
		var ve *service.ValidationErrors
		if errors.As(err, &ve) {
			details := make([]validationDetail, len(ve.Errors))
			for i, e := range ve.Errors {
				details[i] = validationDetail{FieldID: e.FieldID, Message: e.Message}
			}
			writeValidationErrors(w, details)
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Milestone or field not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to set milestone custom field values", "error", err, "milestone_id", milestoneID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to set milestone custom field values")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
