package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/ports"
	"taskboard/internal/service"
)

// BulkTaskHandler handles HTTP requests for bulk task endpoints.
type BulkTaskHandler struct {
	svc service.TaskServicer
}

// NewBulkTaskHandler creates a new BulkTaskHandler.
func NewBulkTaskHandler(svc service.TaskServicer) *BulkTaskHandler {
	return &BulkTaskHandler{svc: svc}
}

// bulkCreateRequest is the request body for POST /api/v1/tasks/bulk.
type bulkCreateRequest struct {
	Tasks []service.CreateTaskRequest `json:"tasks"`
}

// bulkUpdateItemRaw is the raw JSON shape for a single item in a bulk update request.
type bulkUpdateItemRaw struct {
	ID          string  `json:"id"`
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
	Priority    *string `json:"priority"`
	SortOrder   *int    `json:"sort_order"`
	MilestoneID *string `json:"milestone_id"`
	ParentID    *string `json:"parent_id"`
}

// bulkUpdateRequest is the request body for PATCH /api/v1/tasks/bulk.
type bulkUpdateRequest struct {
	Tasks []bulkUpdateItemRaw `json:"tasks"`
}

// bulkResultItem represents the outcome of a single task in a bulk operation response.
type bulkResultItem struct {
	ID     string       `json:"id"`
	Status string       `json:"status"`
	Task   interface{}  `json:"task,omitempty"`
	Error  *errorDetail `json:"error,omitempty"`
}

// bulkResponse is the envelope for bulk operation responses.
type bulkResponse struct {
	Results []bulkResultItem `json:"results"`
}

// mapErrorCode maps domain errors to API error codes.
func mapErrorCode(err error) string {
	if errors.Is(err, domain.ErrNotFound) {
		return "NOT_FOUND"
	}
	if errors.Is(err, domain.ErrConflict) {
		return "VALIDATION_ERROR"
	}
	if errors.Is(err, domain.ErrProjectArchived) {
		return "PROJECT_ARCHIVED"
	}
	if errors.Is(err, domain.ErrProjectAccessDenied) {
		return "PROJECT_ACCESS_DENIED"
	}
	return "INTERNAL_ERROR"
}

// BulkCreate handles POST /api/v1/tasks/bulk
//
// @Summary      Bulk create tasks
// @Description  Creates up to 100 tasks in one request. Returns 207 Multi-Status if any task fails. Inspect each result's status and error fields.
// @Tags         BulkTasks
// @Accept       json
// @Produce      json
// @Param        body  body      bulkCreateRequest  true  "Bulk create payload (max 100 tasks)"
// @Success      200   {object}  bulkResponse        "All tasks succeeded"
// @Success      207   {object}  bulkResponse        "Partial success — inspect per-item status/error"
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks/bulk  [post]
func (h *BulkTaskHandler) BulkCreate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req bulkCreateRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	if len(req.Tasks) == 0 {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "request body must contain at least one task")
		return
	}
	if len(req.Tasks) > 100 {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "request exceeds maximum of 100 tasks")
		return
	}

	svcResults := h.svc.BulkCreate(r.Context(), req.Tasks)

	results := make([]bulkResultItem, len(svcResults))
	successCount := 0
	for _, r := range svcResults {
		if r.Err == nil {
			results[r.Index] = bulkResultItem{
				ID:     r.Task.ID.String(),
				Status: "success",
				Task:   r.Task,
			}
			successCount++
		} else {
			results[r.Index] = bulkResultItem{
				ID:     "",
				Status: "error",
				Error:  &errorDetail{Code: mapErrorCode(r.Err), Message: r.Err.Error()},
			}
		}
	}

	status := http.StatusOK
	if successCount < len(svcResults) {
		status = http.StatusMultiStatus
	}

	writeJSON(w, status, bulkResponse{Results: results})
}

// BulkUpdate handles PATCH /api/v1/tasks/bulk
//
// @Summary      Bulk update tasks
// @Description  Updates up to 100 tasks in one request. Returns 207 Multi-Status if any task fails. Each item must include id. All other fields are optional.
// @Tags         BulkTasks
// @Accept       json
// @Produce      json
// @Param        body  body      bulkUpdateRequest  true  "Bulk update payload (max 100 tasks)"
// @Success      200   {object}  bulkResponse        "All tasks succeeded"
// @Success      207   {object}  bulkResponse        "Partial success — inspect per-item status/error"
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks/bulk  [patch]
func (h *BulkTaskHandler) BulkUpdate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req bulkUpdateRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	if len(req.Tasks) == 0 {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "request body must contain at least one task")
		return
	}
	if len(req.Tasks) > 100 {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "request exceeds maximum of 100 tasks")
		return
	}

	// Pre-allocate results preserving input order.
	// Items with UUID parse errors are recorded immediately; valid items are collected for the service call.
	results := make([]bulkResultItem, len(req.Tasks))
	validItems := make([]service.BulkUpdateItem, 0, len(req.Tasks))
	// validIndexMap maps position in validItems -> original index in req.Tasks
	validIndexMap := make([]int, 0, len(req.Tasks))

	for i, raw := range req.Tasks {
		parsedID, err := uuid.Parse(raw.ID)
		if err != nil {
			results[i] = bulkResultItem{
				ID:     raw.ID,
				Status: "error",
				Error:  &errorDetail{Code: "BAD_REQUEST", Message: "invalid task id: " + raw.ID},
			}
			continue
		}

		updateReq := ports.UpdateTaskRequest{
			Title:       raw.Title,
			Description: raw.Description,
			Status:      raw.Status,
			Priority:    raw.Priority,
			SortOrder:   raw.SortOrder,
		}

		if raw.MilestoneID != nil {
			opt := &ports.OptionalUUID{Set: true}
			if *raw.MilestoneID != "" {
				if msID, err := uuid.Parse(*raw.MilestoneID); err == nil {
					opt.Value = &msID
				}
			}
			updateReq.MilestoneID = opt
		}

		if raw.ParentID != nil {
			opt := &ports.OptionalUUID{Set: true}
			if *raw.ParentID != "" {
				if pID, err := uuid.Parse(*raw.ParentID); err == nil {
					opt.Value = &pID
				}
			}
			updateReq.ParentID = opt
		}

		validItems = append(validItems, service.BulkUpdateItem{ID: parsedID, Req: updateReq})
		validIndexMap = append(validIndexMap, i)
	}

	svcResults := h.svc.BulkUpdate(r.Context(), validItems)

	successCount := 0
	// Count pre-recorded errors (UUID parse failures)
	for _, item := range results {
		if item.Status == "" {
			// not yet filled — will be filled from svc results
			successCount++ // temporary — adjusted below
		}
	}
	successCount = 0

	for _, sr := range svcResults {
		origIdx := validIndexMap[sr.Index]
		if sr.Err == nil {
			results[origIdx] = bulkResultItem{
				ID:     sr.Task.ID.String(),
				Status: "success",
				Task:   sr.Task,
			}
			successCount++
		} else {
			results[origIdx] = bulkResultItem{
				ID:     validItems[sr.Index].ID.String(),
				Status: "error",
				Error:  &errorDetail{Code: mapErrorCode(sr.Err), Message: sr.Err.Error()},
			}
		}
	}

	// Count total successes across all results (including pre-recorded UUID errors)
	totalSuccess := 0
	for _, r := range results {
		if r.Status == "success" {
			totalSuccess++
		}
	}

	status := http.StatusOK
	if totalSuccess < len(results) {
		status = http.StatusMultiStatus
	}

	writeJSON(w, status, bulkResponse{Results: results})
}
