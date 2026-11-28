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

// AgentHandler handles HTTP requests for agent-optimized atomic endpoints.
type AgentHandler struct {
	svc service.AgentServicer
}

// NewAgentHandler creates a new AgentHandler.
func NewAgentHandler(svc service.AgentServicer) *AgentHandler {
	return &AgentHandler{svc: svc}
}

// Request body structs

type agentChangeStatusRequest struct {
	Status string `json:"status"`
}

type agentSubmitForReviewRequest struct {
	// Deprecated: ignored since v2.1. Diff is sourced from local git via reviewed_commit hash.
	DiffContent    string `json:"diff_content,omitempty"`
	ReviewedCommit string `json:"reviewed_commit"`
}

type agentCRDecisionRequest struct {
	Decision string `json:"decision"`
	CRNotes  string `json:"cr_notes"`
}

type agentMergeCompleteRequest struct {
	Outcome     string `json:"outcome"`
	MergeIssues string `json:"merge_issues"`
}

// nextTaskResponse wraps the optional task for the next-task endpoint.
type nextTaskResponse struct {
	Task *service.TaskDetail `json:"task"`
}

// mapAgentError translates service errors to HTTP responses using the standard error envelope.
func mapAgentError(w http.ResponseWriter, r *http.Request, err error) {
	var verr *service.AgentValidationError
	switch {
	case errors.Is(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Task not found")
	case errors.Is(err, domain.ErrProjectArchived):
		writeError(w, http.StatusUnprocessableEntity, "PROJECT_ARCHIVED", err.Error())
	case errors.Is(err, domain.ErrProjectAccessDenied):
		writeError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", err.Error())
	case errors.As(err, &verr):
		writeError(w, http.StatusUnprocessableEntity, verr.Code, verr.Message)
	default:
		slog.ErrorContext(r.Context(), "agent handler error", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal error")
	}
}

// ChangeStatus handles POST /api/v1/agent/tasks/{id}/status
//
// @Summary      [AGENT ATOMIC] Change task status
// @Description  [AGENT ATOMIC] Atomically changes a task's status and records history. Idempotent: same-status calls return current state with no DB write. Entering in_review auto-increments cr_round.
// @Tags         Agent
// @Accept       json
// @Produce      json
// @Param        id    path      string                    true  "Task UUID"
// @Param        body  body      agentChangeStatusRequest  true  "Status payload"
// @Success      200   {object}  service.StatusChangeResult
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /agent/tasks/{id}/status [post]
func (h *AgentHandler) ChangeStatus(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var body agentChangeStatusRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if body.Status == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "status is required")
		return
	}
	if !service.ValidStatuses[body.Status] {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid status")
		return
	}

	result, err := h.svc.ChangeStatus(r.Context(), id, body.Status)
	if err != nil {
		mapAgentError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// SubmitForReview handles POST /api/v1/agent/tasks/{id}/submit-for-review
//
// @Summary      [AGENT ATOMIC] Submit task for code review
// @Description  [AGENT ATOMIC] Upserts the reviewed_commit custom field, then flips task status to in_review in a single transaction. Requires Reviewed Commit custom field definition on the project. `diff_content` in request body is accepted for backward compatibility and ignored.
// @Tags         Agent
// @Accept       json
// @Produce      json
// @Param        id    path      string                        true  "Task UUID"
// @Param        body  body      agentSubmitForReviewRequest   true  "Submission payload"
// @Success      200   {object}  service.TaskDetail
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /agent/tasks/{id}/submit-for-review [post]
func (h *AgentHandler) SubmitForReview(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var body agentSubmitForReviewRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	result, err := h.svc.SubmitForReview(r.Context(), id, body.ReviewedCommit)
	if err != nil {
		mapAgentError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// CRDecision handles POST /api/v1/agent/tasks/{id}/cr-decision
//
// @Summary      [AGENT ATOMIC] Apply code review decision
// @Description  [AGENT ATOMIC] Applies a CR decision (approved or changes_requested). For changes_requested: requires CR Notes CF definition, upserts cr_notes, increments cr_round, and enforces the project's CR round limit. For approved: optionally upserts cr_notes.
// @Tags         Agent
// @Accept       json
// @Produce      json
// @Param        id    path      string                  true  "Task UUID"
// @Param        body  body      agentCRDecisionRequest  true  "CR decision payload"
// @Success      200   {object}  service.TaskDetail
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /agent/tasks/{id}/cr-decision [post]
func (h *AgentHandler) CRDecision(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var body agentCRDecisionRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if body.Decision == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "decision is required")
		return
	}
	if body.Decision != "approved" && body.Decision != "changes_requested" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "decision must be 'approved' or 'changes_requested'")
		return
	}

	result, err := h.svc.CRDecision(r.Context(), id, body.Decision, body.CRNotes)
	if err != nil {
		mapAgentError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// MergeComplete handles POST /api/v1/agent/tasks/{id}/merge-complete
//
// @Summary      [AGENT ATOMIC] Record merge completion
// @Description  [AGENT ATOMIC] Handles 5 merge outcomes: done (status→done), blocked_conflicts/blocked_tests (status→changes_requested, cr_round++, merge_issues CF required), blocked_tamper (status→in_review, merge_issues CF required), blocked_push (no status change, merge_issues CF required).
// @Tags         Agent
// @Accept       json
// @Produce      json
// @Param        id    path      string                     true  "Task UUID"
// @Param        body  body      agentMergeCompleteRequest  true  "Merge completion payload"
// @Success      200   {object}  service.TaskDetail
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /agent/tasks/{id}/merge-complete [post]
func (h *AgentHandler) MergeComplete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var body agentMergeCompleteRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if body.Outcome == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "outcome is required")
		return
	}
	validOutcomes := map[string]bool{
		"done": true, "blocked_conflicts": true, "blocked_tests": true,
		"blocked_push": true, "blocked_tamper": true,
	}
	if !validOutcomes[body.Outcome] {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "outcome must be one of: done, blocked_conflicts, blocked_tests, blocked_push, blocked_tamper")
		return
	}

	result, err := h.svc.MergeComplete(r.Context(), id, body.Outcome, body.MergeIssues)
	if err != nil {
		mapAgentError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// NextTask handles GET /api/v1/agent/next-task
//
// @Summary      [AGENT ATOMIC] Get next task for role
// @Description  [AGENT ATOMIC] Returns the next recommended task for the given role: dev (todo|changes_requested, unblocked, by priority), cr (in_review, oldest first), merge (approved, oldest first). Returns {task: null} when queue is empty — never 404.
// @Tags         Agent
// @Produce      json
// @Param        project_id  query     string  true   "Project UUID"
// @Param        role        query     string  true   "Agent role"  Enums(dev, cr, merge)
// @Success      200         {object}  nextTaskResponse
// @Failure      400         {object}  errorResponse
// @Failure      401         {object}  errorResponse
// @Failure      500         {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /agent/next-task [get]
func (h *AgentHandler) NextTask(w http.ResponseWriter, r *http.Request) {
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

	role := r.URL.Query().Get("role")
	if role == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "role is required")
		return
	}
	if role != "dev" && role != "cr" && role != "merge" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "role must be dev, cr, or merge")
		return
	}

	task, err := h.svc.NextTask(r.Context(), projectID, role)
	if err != nil {
		mapAgentError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nextTaskResponse{Task: task})
}

// GetTaskWithContext handles GET /api/v1/agent/tasks/{id}
//
// @Summary      [AGENT ATOMIC] Get task with agent context
// @Description  [AGENT ATOMIC] Returns full TaskDetail enriched with agent_context: cr_round, project_cr_round_limit, cr_notes, merge_issues, reviewed_commit. context query param is optional.
// @Tags         Agent
// @Produce      json
// @Param        id       path      string  true   "Task UUID"
// @Param        context  query     string  false  "Optional agent context role"  Enums(dev, cr, merge)
// @Success      200      {object}  service.TaskWithAgentContext
// @Failure      400      {object}  errorResponse
// @Failure      401      {object}  errorResponse
// @Failure      404      {object}  errorResponse
// @Failure      422      {object}  errorResponse
// @Failure      500      {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /agent/tasks/{id} [get]
func (h *AgentHandler) GetTaskWithContext(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	contextRole := r.URL.Query().Get("context")
	if contextRole != "" && contextRole != "dev" && contextRole != "cr" && contextRole != "merge" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "context must be empty or one of: dev, cr, merge")
		return
	}

	result, err := h.svc.GetTaskWithContext(r.Context(), id, contextRole)
	if err != nil {
		mapAgentError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// GetStatus handles GET /api/v1/agent/tasks/{id}/status
//
// @Summary      [AGENT ATOMIC] Get task status snapshot
// @Description  [AGENT ATOMIC] Returns a lightweight status snapshot: task_id, task_number, status, cr_round, updated_at. No children, history, or custom fields loaded.
// @Tags         Agent
// @Produce      json
// @Param        id  path      string  true  "Task UUID"
// @Success      200  {object}  service.StatusSnapshot
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /agent/tasks/{id}/status [get]
func (h *AgentHandler) GetStatus(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	result, err := h.svc.GetStatus(r.Context(), id)
	if err != nil {
		mapAgentError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
