package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/service"
)

// TaskTimeEntryHandler handles HTTP requests for task time-tracking endpoints.
type TaskTimeEntryHandler struct {
	svc *service.TaskTimeEntryService
}

// NewTaskTimeEntryHandler creates a new TaskTimeEntryHandler.
func NewTaskTimeEntryHandler(svc *service.TaskTimeEntryService) *TaskTimeEntryHandler {
	return &TaskTimeEntryHandler{svc: svc}
}

// addTimeEntryRequest is the request body for POST /tasks/{id}/time-entries.
type addTimeEntryRequest struct {
	DurationMinutes int    `json:"duration_minutes"`
	Note            string `json:"note,omitempty"`
}

// updateTimeEntryRequest is the request body for PATCH /time-entries/{id}.
type updateTimeEntryRequest struct {
	DurationMinutes *int    `json:"duration_minutes,omitempty"`
	Note            *string `json:"note,omitempty"`
}

// Add handles POST /api/v1/tasks/{id}/time-entries
//
// @Summary      Add manual time entry
// @Description  Adds a manual time entry for a task. source will always be 'manual'. Use PATCH to edit, DELETE to remove.
// @Tags         Time
// @Accept       json
// @Produce      json
// @Param        id    path      string               true  "Task UUID"
// @Param        body  body      addTimeEntryRequest  true  "Time entry payload"
// @Success      201   {object}  models.TaskTimeEntry
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      403   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks/{id}/time-entries  [post]
func (h *TaskTimeEntryHandler) Add(w http.ResponseWriter, r *http.Request) {
	taskID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var body addTimeEntryRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	entry, err := h.svc.AddManualEntry(r.Context(), taskID, body.DurationMinutes, body.Note)
	if err != nil {
		if errors.Is(err, domain.ErrProjectAccessDenied) {
			writeError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "Token does not have access to this project")
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Task not found")
			return
		}
		if errors.Is(err, domain.ErrConflict) {
			writeError(w, http.StatusBadRequest, "VALIDATION", err.Error())
			return
		}
		slog.ErrorContext(r.Context(), "failed to add time entry", "error", err, "task_id", taskID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to add time entry")
		return
	}

	writeJSON(w, http.StatusCreated, entry)
}

// List handles GET /api/v1/tasks/{id}/time-entries
//
// @Summary      Get task time summary
// @Description  Returns aggregated time summary with total_minutes and per-entry list for a task.
// @Tags         Time
// @Produce      json
// @Param        id  path      string  true  "Task UUID"
// @Success      200  {object}  models.TaskTimeSummary
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      403  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks/{id}/time-entries  [get]
func (h *TaskTimeEntryHandler) List(w http.ResponseWriter, r *http.Request) {
	taskID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	summary, err := h.svc.GetSummary(r.Context(), taskID)
	if err != nil {
		if errors.Is(err, domain.ErrProjectAccessDenied) {
			writeError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "Token does not have access to this project")
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Task not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to get time summary", "error", err, "task_id", taskID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get time summary")
		return
	}

	writeJSON(w, http.StatusOK, summary)
}

// Update handles PATCH /api/v1/time-entries/{id}
//
// @Summary      Update manual time entry
// @Description  Updates duration_minutes and/or note for a manual time entry. Returns 422 for auto_* entries.
// @Tags         Time
// @Accept       json
// @Produce      json
// @Param        id    path      string                  true  "Time entry UUID"
// @Param        body  body      updateTimeEntryRequest  true  "Fields to update"
// @Success      200   {object}  models.TaskTimeEntry
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      403   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse  "Returned for auto_* entries"
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /time-entries/{id}  [patch]
func (h *TaskTimeEntryHandler) Update(w http.ResponseWriter, r *http.Request) {
	entryID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid time entry ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var body updateTimeEntryRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	if body.DurationMinutes == nil && body.Note == nil {
		writeError(w, http.StatusBadRequest, "VALIDATION", "at least one field must be provided")
		return
	}

	updated, err := h.svc.UpdateManualEntry(r.Context(), entryID, body.DurationMinutes, body.Note)
	if err != nil {
		if errors.Is(err, domain.ErrProjectAccessDenied) {
			writeError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "Token does not have access to this project")
			return
		}
		if errors.Is(err, domain.ErrInvalidOperation) {
			writeError(w, http.StatusUnprocessableEntity, "INVALID_OPERATION", "Cannot update auto-tracked time entry")
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Time entry not found")
			return
		}
		if errors.Is(err, domain.ErrConflict) {
			writeError(w, http.StatusBadRequest, "VALIDATION", err.Error())
			return
		}
		slog.ErrorContext(r.Context(), "failed to update time entry", "error", err, "entry_id", entryID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update time entry")
		return
	}

	writeJSON(w, http.StatusOK, updated)
}

// Delete handles DELETE /api/v1/time-entries/{id}
//
// @Summary      Delete manual time entry
// @Description  Deletes a manual time entry. Returns 422 for auto_* entries which are immutable.
// @Tags         Time
// @Produce      json
// @Param        id  path      string  true  "Time entry UUID"
// @Success      204  "No content"
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      403  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      422  {object}  errorResponse  "Returned for auto_* entries"
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /time-entries/{id}  [delete]
func (h *TaskTimeEntryHandler) Delete(w http.ResponseWriter, r *http.Request) {
	entryID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid time entry ID")
		return
	}

	if err := h.svc.DeleteManualEntry(r.Context(), entryID); err != nil {
		if errors.Is(err, domain.ErrProjectAccessDenied) {
			writeError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "Token does not have access to this project")
			return
		}
		if errors.Is(err, domain.ErrInvalidOperation) {
			writeError(w, http.StatusUnprocessableEntity, "INVALID_OPERATION", "Cannot delete auto-tracked time entry")
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Time entry not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to delete time entry", "error", err, "entry_id", entryID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to delete time entry")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
