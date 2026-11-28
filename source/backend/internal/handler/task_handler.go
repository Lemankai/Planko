package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
	"taskboard/internal/service"
)

// TaskHandler handles HTTP requests for task endpoints.
type TaskHandler struct {
	svc        service.TaskServicer
	labelSvc   service.LabelServicer
	projectSvc service.ProjectServicer
}

// NewTaskHandler creates a new TaskHandler.
func NewTaskHandler(svc service.TaskServicer, labelSvc service.LabelServicer, projectSvc service.ProjectServicer) *TaskHandler {
	return &TaskHandler{svc: svc, labelSvc: labelSvc, projectSvc: projectSvc}
}

// UpdateTaskRequest is the request body for PATCH /tasks/{id}.
type UpdateTaskRequest struct {
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	Status      *string `json:"status,omitempty" enums:"backlog,todo,in_progress,in_review,changes_requested,approved,done,cancelled"`
	Priority    *string `json:"priority,omitempty" enums:"urgent,high,medium,low,none"`
	SortOrder   *int    `json:"sort_order,omitempty"`
	MilestoneID *string `json:"milestone_id,omitempty"`
	ParentID    *string `json:"parent_id,omitempty"`
}

// parsePagination extracts limit and offset from query params with sensible defaults.
func parsePagination(r *http.Request) (limit, offset int) {
	limit = 50
	offset = 0
	if l := r.URL.Query().Get("limit"); l != "" {
		if v, err := strconv.Atoi(l); err == nil && v > 0 && v <= 200 {
			limit = v
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if v, err := strconv.Atoi(o); err == nil && v >= 0 {
			offset = v
		}
	}
	return
}

// List handles GET /api/v1/tasks
//
// @Summary      List tasks
// @Description  Returns tasks for a project with optional filters. Includes labels, children_count, is_blocked.
// @Tags         Tasks
// @Produce      json
// @Param        project_id    query     string  true   "Project UUID"
// @Param        status        query     string  false  "Filter by status"    Enums(backlog, todo, in_progress, in_review, changes_requested, approved, done, cancelled)
// @Param        priority      query     string  false  "Filter by priority"  Enums(urgent, high, medium, low, none)
// @Param        milestone_id  query     string  false  "Filter by milestone UUID"
// @Param        parent_id     query     string  false  "Filter by parent task UUID"
// @Param        label_ids     query     string  false  "Comma-separated label UUIDs"
// @Param        search        query     string  false  "Full-text search over title and description"
// @Param        sort          query     string  false  "Sort order"          Enums(priority, created_at, updated_at)
// @Param        limit         query     int     false  "Page size (default 50, max 200)"
// @Param        offset        query     int     false  "Offset (default 0)"
// @Success      200  {object}  object
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks  [get]
func (h *TaskHandler) List(w http.ResponseWriter, r *http.Request) {
	projectIDStr := r.URL.Query().Get("project_id")
	if projectIDStr == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "project_id is required")
		return
	}

	projectID, err := uuid.Parse(projectIDStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid project_id")
		return
	}

	limit, offset := parsePagination(r)

	filter := ports.TaskFilter{
		ProjectID: projectID,
		Status:    r.URL.Query().Get("status"),
		Priority:  r.URL.Query().Get("priority"),
		Search:    r.URL.Query().Get("search"),
		Sort:      r.URL.Query().Get("sort"),
		Limit:     limit,
		Offset:    offset,
	}

	if msStr := r.URL.Query().Get("milestone_id"); msStr != "" {
		if msID, err := uuid.Parse(msStr); err == nil {
			filter.MilestoneID = &msID
		}
	}

	if pidStr := r.URL.Query().Get("parent_id"); pidStr != "" {
		if pid, err := uuid.Parse(pidStr); err == nil {
			filter.ParentID = &pid
		}
	}

	if labelIDsStr := r.URL.Query().Get("label_ids"); labelIDsStr != "" {
		for _, idStr := range strings.Split(labelIDsStr, ",") {
			if lid, err := uuid.Parse(strings.TrimSpace(idStr)); err == nil {
				filter.LabelIDs = append(filter.LabelIDs, lid)
			}
		}
	}

	tasks, blockedMap, total, err := h.svc.List(r.Context(), filter)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to list tasks", "error", err, "project_id", projectID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list tasks")
		return
	}

	taskIDs := make([]uuid.UUID, len(tasks))
	for i, t := range tasks {
		taskIDs[i] = t.ID
	}

	labelMap, err := h.labelSvc.GetLabelsByTaskIDs(r.Context(), taskIDs)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load labels for tasks", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load task labels")
		return
	}

	countMap, err := h.svc.GetChildrenCounts(r.Context(), taskIDs)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load children counts for tasks", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load task children counts")
		return
	}

	minutesMap, err := h.svc.GetTimeMinutesByIDs(r.Context(), taskIDs)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load time minutes for tasks", "error", err)
		// Non-fatal: proceed with zero totals
		minutesMap = map[uuid.UUID]int{}
	}

	withLabels := make([]service.TaskWithLabels, len(tasks))
	for i, t := range tasks {
		labels := labelMap[t.ID]
		if labels == nil {
			labels = []models.Label{}
		}
		withLabels[i] = service.TaskWithLabels{Task: t, Labels: labels, ChildrenCount: countMap[t.ID], IsBlocked: blockedMap[t.ID], TotalMinutes: minutesMap[t.ID]}
	}

	resp := listResponse[service.TaskWithLabels]{
		Data: withLabels,
		Pagination: paginationMeta{
			Total:  total,
			Limit:  limit,
			Offset: offset,
		},
	}
	writeJSON(w, http.StatusOK, resp)
}

// Create handles POST /api/v1/tasks
//
// @Summary      Create task
// @Description  Creates a new task. title and project_id are required. Returns 422 if project is archived.
// @Tags         Tasks
// @Accept       json
// @Produce      json
// @Param        body  body      service.CreateTaskRequest  true  "Task payload"
// @Success      201   {object}  models.Task
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks  [post]
func (h *TaskHandler) Create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req service.CreateTaskRequest

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	if req.Title == "" {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "title is required")
		return
	}

	if req.ProjectID == (uuid.UUID{}) {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "project_id is required")
		return
	}

	task, err := h.svc.Create(r.Context(), req)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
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
		slog.ErrorContext(r.Context(), "failed to create task", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create task")
		return
	}

	writeJSON(w, http.StatusCreated, task)
}

// GetByID handles GET /api/v1/tasks/:id
//
// @Summary      Get task
// @Description  Returns task detail including labels, children, history, dependencies, and custom fields.
// @Tags         Tasks
// @Produce      json
// @Param        id  path      string  true  "Task UUID"
// @Success      200  {object}  service.TaskDetail
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks/{id}  [get]
func (h *TaskHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	detail, err := h.svc.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Task not found")
			return
		}
		if errors.Is(err, domain.ErrProjectAccessDenied) {
			writeError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "Token does not have access to this project")
			return
		}
		slog.ErrorContext(r.Context(), "failed to get task", "error", err, "task_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get task")
		return
	}

	labels, err := h.labelSvc.GetLabelsByTaskID(r.Context(), detail.ID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load labels for task", "error", err, "task_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load task labels")
		return
	}
	if labels == nil {
		labels = []models.Label{}
	}
	detail.Labels = labels

	writeJSON(w, http.StatusOK, detail)
}

// Update handles PATCH /api/v1/tasks/:id
//
// @Summary      Update task
// @Description  Updates task fields. All fields are optional. Send null milestone_id or parent_id to clear. Returns 422 if project is archived.
// @Tags         Tasks
// @Accept       json
// @Produce      json
// @Param        id    path      string             true  "Task UUID"
// @Param        body  body      UpdateTaskRequest  true  "Fields to update"
// @Success      200   {object}  models.Task
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks/{id}  [patch]
func (h *TaskHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var body UpdateTaskRequest

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	req := ports.UpdateTaskRequest{
		Title:       body.Title,
		Description: body.Description,
		Status:      body.Status,
		Priority:    body.Priority,
		SortOrder:   body.SortOrder,
	}

	if body.MilestoneID != nil {
		opt := &ports.OptionalUUID{Set: true}
		if *body.MilestoneID != "" {
			if msID, err := uuid.Parse(*body.MilestoneID); err == nil {
				opt.Value = &msID
			}
		}
		req.MilestoneID = opt
	}

	if body.ParentID != nil {
		opt := &ports.OptionalUUID{Set: true}
		if *body.ParentID != "" {
			if pID, err := uuid.Parse(*body.ParentID); err == nil {
				opt.Value = &pID
			}
		}
		req.ParentID = opt
	}

	task, err := h.svc.Update(r.Context(), id, req)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Task not found")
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
		slog.ErrorContext(r.Context(), "failed to update task", "error", err, "task_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update task")
		return
	}

	writeJSON(w, http.StatusOK, task)
}

// Delete handles DELETE /api/v1/tasks/:id
//
// @Summary      Delete task
// @Description  Permanently deletes a task. Returns 422 if project is archived.
// @Tags         Tasks
// @Produce      json
// @Param        id  path      string  true  "Task UUID"
// @Success      204  "No content"
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      422  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks/{id}  [delete]
func (h *TaskHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	if err := h.svc.Delete(r.Context(), id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Task not found")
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
		slog.ErrorContext(r.Context(), "failed to delete task", "error", err, "task_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to delete task")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// GetHistory handles GET /api/v1/tasks/:id/history
//
// @Summary      Get task change history
// @Description  Returns the change history for a task in reverse chronological order. Each entry shows field, old/new values, and who changed it (user|api).
// @Tags         Tasks
// @Produce      json
// @Param        id  path      string  true  "Task UUID"
// @Success      200  {object}  object
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks/{id}/history  [get]
func (h *TaskHandler) GetHistory(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	history, err := h.svc.GetHistory(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Task not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to get task history", "error", err, "task_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get task history")
		return
	}

	if history == nil {
		history = []models.TaskHistory{}
	}

	resp := listResponse[models.TaskHistory]{
		Data: history,
		Pagination: paginationMeta{
			Total:  len(history),
			Limit:  0,
			Offset: 0,
		},
	}
	writeJSON(w, http.StatusOK, resp)
}

// resolveProjectFromParam resolves a URL param (UUID or slug) to a project UUID.
func (h *TaskHandler) resolveProjectFromParam(r *http.Request, param string) (uuid.UUID, error) {
	raw := chi.URLParam(r, param)
	if id, err := uuid.Parse(raw); err == nil {
		return id, nil
	}
	p, err := h.projectSvc.GetBySlug(r.Context(), raw)
	if err != nil {
		return uuid.UUID{}, err
	}
	return p.ID, nil
}

// GetByProjectAndNumber handles GET /api/v1/projects/{projectId}/tasks/{taskNumber}
//
// @Summary      Get task by project and sequential number
// @Description  Returns a task by its human-friendly sequential number within a project. projectId can be UUID or slug.
// @Tags         Tasks
// @Produce      json
// @Param        projectId   path      string  true  "Project UUID or slug"
// @Param        taskNumber  path      int     true  "Sequential task number (e.g. 42)"
// @Success      200  {object}  service.TaskDetail
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /projects/{projectId}/tasks/{taskNumber}  [get]
func (h *TaskHandler) GetByProjectAndNumber(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.resolveProjectFromParam(r, "projectId")
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Project not found")
			return
		}
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid project ID or slug")
		return
	}

	taskNumberStr := chi.URLParam(r, "taskNumber")
	taskNumber, err := strconv.Atoi(taskNumberStr)
	if err != nil || taskNumber <= 0 {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task number")
		return
	}

	detail, err := h.svc.GetByProjectAndNumber(r.Context(), projectID, taskNumber)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Task not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to get task by project and number", "error", err, "project_id", projectID, "task_number", taskNumber)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get task")
		return
	}

	labels, err := h.labelSvc.GetLabelsByTaskID(r.Context(), detail.ID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load labels for task", "error", err, "task_id", detail.ID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load task labels")
		return
	}
	if labels == nil {
		labels = []models.Label{}
	}
	detail.Labels = labels

	writeJSON(w, http.StatusOK, detail)
}
