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

// TaskDependencyHandler handles HTTP requests for task dependency endpoints.
type TaskDependencyHandler struct {
	svc service.TaskServicer
}

// NewTaskDependencyHandler creates a new TaskDependencyHandler.
func NewTaskDependencyHandler(svc service.TaskServicer) *TaskDependencyHandler {
	return &TaskDependencyHandler{svc: svc}
}

// addDependencyRequest is the request body for adding a dependency.
type addDependencyRequest struct {
	DependsOnID string `json:"depends_on_id"`
}

// AddDependency handles POST /api/v1/tasks/{id}/dependencies
//
// @Summary      Add task dependency
// @Description  Adds a "depends on" relationship: the task at {id} depends on depends_on_id. Returns 409 if already exists, 422 for SELF_DEPENDENCY, CIRCULAR_DEPENDENCY, or PROJECT_ARCHIVED.
// @Tags         TaskDependencies
// @Accept       json
// @Produce      json
// @Param        id    path      string               true  "Task UUID (the dependent task)"
// @Param        body  body      addDependencyRequest  true  "ID of the task this task depends on"
// @Success      201   {object}  map[string]string
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      409   {object}  errorResponse
// @Failure      422   {object}  errorResponse  "Codes: VALIDATION_ERROR, SELF_DEPENDENCY, CIRCULAR_DEPENDENCY, PROJECT_ARCHIVED"
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks/{id}/dependencies  [post]
func (h *TaskDependencyHandler) AddDependency(w http.ResponseWriter, r *http.Request) {
	taskID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var body addDependencyRequest
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid request body")
		return
	}

	dependsOnID, err := uuid.Parse(body.DependsOnID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid depends_on_id")
		return
	}

	if err := h.svc.AddDependency(r.Context(), taskID, dependsOnID); err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Task not found")
		case errors.Is(err, domain.ErrSelfDependency):
			writeError(w, http.StatusUnprocessableEntity, "SELF_DEPENDENCY", err.Error())
		case errors.Is(err, domain.ErrCircularDependency):
			writeError(w, http.StatusUnprocessableEntity, "CIRCULAR_DEPENDENCY", err.Error())
		case errors.Is(err, domain.ErrDependencyExists):
			writeError(w, http.StatusConflict, "CONFLICT", "Dependency already exists")
		case errors.Is(err, domain.ErrProjectArchived):
			writeError(w, http.StatusUnprocessableEntity, "PROJECT_ARCHIVED", err.Error())
		default:
			slog.ErrorContext(r.Context(), "failed to add dependency", "error", err, "task_id", taskID, "depends_on_id", dependsOnID)
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to add dependency")
		}
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{"status": "created"})
}

// RemoveDependency handles DELETE /api/v1/tasks/{id}/dependencies/{dependsOnID}
//
// @Summary      Remove task dependency
// @Description  Removes the "depends on" relationship between the task and depends_on_id.
// @Tags         TaskDependencies
// @Produce      json
// @Param        id           path      string  true  "Task UUID (the dependent task)"
// @Param        dependsOnID  path      string  true  "UUID of the task to remove from dependencies"
// @Success      204  "No content"
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      422  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks/{id}/dependencies/{dependsOnID}  [delete]
func (h *TaskDependencyHandler) RemoveDependency(w http.ResponseWriter, r *http.Request) {
	taskID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	dependsOnID, err := uuid.Parse(chi.URLParam(r, "dependsOnID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid depends_on_id")
		return
	}

	if err := h.svc.RemoveDependency(r.Context(), taskID, dependsOnID); err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Task or dependency not found")
		case errors.Is(err, domain.ErrProjectArchived):
			writeError(w, http.StatusUnprocessableEntity, "PROJECT_ARCHIVED", err.Error())
		default:
			slog.ErrorContext(r.Context(), "failed to remove dependency", "error", err, "task_id", taskID, "depends_on_id", dependsOnID)
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to remove dependency")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
