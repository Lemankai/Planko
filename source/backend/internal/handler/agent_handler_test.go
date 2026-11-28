package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/middleware"
	"taskboard/internal/service"
)

// mockAgentService implements service.AgentServicer for handler tests.
type mockAgentService struct {
	changeStatusFn       func(ctx context.Context, taskID uuid.UUID, newStatus string) (*service.StatusChangeResult, error)
	submitForReviewFn    func(ctx context.Context, taskID uuid.UUID, reviewedCommit string) (*service.TaskDetail, error)
	crDecisionFn         func(ctx context.Context, taskID uuid.UUID, decision, crNotes string) (*service.TaskDetail, error)
	mergeCompleteFn      func(ctx context.Context, taskID uuid.UUID, outcome, mergeIssues string) (*service.TaskDetail, error)
	nextTaskFn           func(ctx context.Context, projectID uuid.UUID, role string) (*service.TaskDetail, error)
	getTaskWithContextFn func(ctx context.Context, taskID uuid.UUID, contextRole string) (*service.TaskWithAgentContext, error)
	getStatusFn          func(ctx context.Context, taskID uuid.UUID) (*service.StatusSnapshot, error)
}

func (m *mockAgentService) ChangeStatus(ctx context.Context, taskID uuid.UUID, newStatus string) (*service.StatusChangeResult, error) {
	if m.changeStatusFn != nil {
		return m.changeStatusFn(ctx, taskID, newStatus)
	}
	return nil, nil
}
func (m *mockAgentService) SubmitForReview(ctx context.Context, taskID uuid.UUID, reviewedCommit string) (*service.TaskDetail, error) {
	if m.submitForReviewFn != nil {
		return m.submitForReviewFn(ctx, taskID, reviewedCommit)
	}
	return nil, nil
}
func (m *mockAgentService) CRDecision(ctx context.Context, taskID uuid.UUID, decision, crNotes string) (*service.TaskDetail, error) {
	if m.crDecisionFn != nil {
		return m.crDecisionFn(ctx, taskID, decision, crNotes)
	}
	return nil, nil
}
func (m *mockAgentService) MergeComplete(ctx context.Context, taskID uuid.UUID, outcome, mergeIssues string) (*service.TaskDetail, error) {
	if m.mergeCompleteFn != nil {
		return m.mergeCompleteFn(ctx, taskID, outcome, mergeIssues)
	}
	return nil, nil
}
func (m *mockAgentService) NextTask(ctx context.Context, projectID uuid.UUID, role string) (*service.TaskDetail, error) {
	if m.nextTaskFn != nil {
		return m.nextTaskFn(ctx, projectID, role)
	}
	return nil, nil
}
func (m *mockAgentService) GetTaskWithContext(ctx context.Context, taskID uuid.UUID, contextRole string) (*service.TaskWithAgentContext, error) {
	if m.getTaskWithContextFn != nil {
		return m.getTaskWithContextFn(ctx, taskID, contextRole)
	}
	return nil, nil
}
func (m *mockAgentService) GetStatus(ctx context.Context, taskID uuid.UUID) (*service.StatusSnapshot, error) {
	if m.getStatusFn != nil {
		return m.getStatusFn(ctx, taskID)
	}
	return nil, nil
}

// makeAgentDetail returns a minimal TaskDetail for agent test responses.
func makeAgentDetail(projectID uuid.UUID) *service.TaskDetail {
	return &service.TaskDetail{}
}

// makeAgentStatusResult builds a minimal StatusChangeResult.
func makeAgentStatusResult(taskID uuid.UUID) *service.StatusChangeResult {
	return makeStatusChangeResult(taskID, "todo", "in_progress")
}

// makeStatusChangeResult builds a StatusChangeResult for handler tests.
func makeStatusChangeResult(taskID uuid.UUID, prev, next string) *service.StatusChangeResult {
	return &service.StatusChangeResult{
		TaskID:         taskID,
		TaskNumber:     1,
		PreviousStatus: prev,
		Status:         next,
		ChangedAt:      time.Now(),
	}
}

// makeStatusSnapshot builds a StatusSnapshot.
func makeStatusSnapshot(taskID uuid.UUID) *service.StatusSnapshot {
	return &service.StatusSnapshot{
		TaskID:     taskID,
		TaskNumber: 1,
		Status:     "in_review",
		CRRound:    1,
		UpdatedAt:  time.Now(),
	}
}

// withAPIKeyCtx injects "api" as changed_by into the request context (mimics AuthMiddleware).
func withAPIKeyCtx(req *http.Request) *http.Request {
	ctx := middleware.SetChangedBy(req.Context(), "api")
	return req.WithContext(ctx)
}

// decodeErrorCode decodes the "error.code" field from a JSON response body.
func decodeErrorCode(t *testing.T, body string) string {
	t.Helper()
	var resp map[string]interface{}
	if err := json.NewDecoder(strings.NewReader(body)).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	errObj, ok := resp["error"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected error object, got: %v", resp)
	}
	code, _ := errObj["code"].(string)
	return code
}

// --- TestAgentHandler_ChangeStatus ---

func TestAgentHandler_ChangeStatus(t *testing.T) {
	taskID := uuid.New()
	projectID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		body       string
		svcFn      func(ctx context.Context, id uuid.UUID, status string) (*service.StatusChangeResult, error)
		wantStatus int
		wantCode   string
	}{
		{
			name:       "invalid_uuid",
			idParam:    "not-a-uuid",
			body:       `{"status":"done"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing_status",
			idParam:    taskID.String(),
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			// Handler validates status enum → 400 BAD_REQUEST before calling service
			name:    "invalid_status",
			idParam: taskID.String(),
			body:    `{"status":"flying"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, status string) (*service.StatusChangeResult, error) {
				t.Error("service should NOT be called when handler rejects invalid status")
				return nil, nil
			},
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "invalid_json",
			idParam:    taskID.String(),
			body:       `{bad`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:    "service_not_found",
			idParam: taskID.String(),
			body:    `{"status":"done"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, status string) (*service.StatusChangeResult, error) {
				return nil, domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			// Service returns typed AgentValidationError → 422 with correct code (errors.As path).
			// Uses a valid status so the handler passes it through; the mock simulates a service-level rejection.
			name:    "service_invalid_status_typed",
			idParam: taskID.String(),
			body:    `{"status":"done"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, status string) (*service.StatusChangeResult, error) {
				return nil, &service.AgentValidationError{Code: "INVALID_STATUS", Message: "invalid status"}
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "INVALID_STATUS",
		},
		{
			name:    "service_archived",
			idParam: taskID.String(),
			body:    `{"status":"done"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, status string) (*service.StatusChangeResult, error) {
				return nil, domain.ErrProjectArchived
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "PROJECT_ARCHIVED",
		},
		{
			name:    "happy_path",
			idParam: taskID.String(),
			body:    `{"status":"done"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, status string) (*service.StatusChangeResult, error) {
				return makeStatusChangeResult(id, "in_review", status), nil
			},
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockAgentService{changeStatusFn: tt.svcFn}
			h := NewAgentHandler(svc)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/agent/tasks/"+tt.idParam+"/status", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withAPIKeyCtx(req)
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.ChangeStatus(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}
			if tt.wantCode != "" {
				got := decodeErrorCode(t, rr.Body.String())
				if got != tt.wantCode {
					t.Errorf("got error code %q, want %q", got, tt.wantCode)
				}
			}
			_ = projectID
		})
	}
}

// --- TestAgentHandler_SubmitForReview ---

func TestAgentHandler_SubmitForReview(t *testing.T) {
	taskID := uuid.New()
	projectID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		body       string
		svcFn      func(ctx context.Context, id uuid.UUID, rc string) (*service.TaskDetail, error)
		wantStatus int
		wantCode   string
		// capturedRC records the reviewedCommit arg passed to the mock, for backward-compat assertion.
		capturedRC *string
	}{
		{
			name:       "invalid_uuid",
			idParam:    "bad-uuid",
			body:       `{"reviewed_commit":"y"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "invalid_json",
			idParam:    taskID.String(),
			body:       `{bad`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:    "missing_reviewed_commit_field",
			idParam: taskID.String(),
			body:    `{"reviewed_commit":"y"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, rc string) (*service.TaskDetail, error) {
				return nil, &service.AgentValidationError{Code: "MISSING_REVIEWED_COMMIT_FIELD", Message: "project must have a 'Reviewed Commit' custom field definition"}
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "MISSING_REVIEWED_COMMIT_FIELD",
		},
		{
			name:    "not_found",
			idParam: taskID.String(),
			body:    `{"reviewed_commit":"y"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, rc string) (*service.TaskDetail, error) {
				return nil, domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			// Happy path: no diff_content in request body.
			name:    "happy_path",
			idParam: taskID.String(),
			body:    `{"reviewed_commit":"abc123"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, rc string) (*service.TaskDetail, error) {
				return makeAgentDetail(projectID), nil
			},
			wantStatus: http.StatusOK,
		},
		{
			// Backward compat: legacy client still sends diff_content — field is ignored, 200 returned.
			// The mock asserts it is called with reviewedCommit only (diff_content NOT forwarded).
			name:    "IgnoresDiffContentSilently",
			idParam: taskID.String(),
			body:    `{"diff_content":"old client still sends this","reviewed_commit":"abc123"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, rc string) (*service.TaskDetail, error) {
				if rc != "abc123" {
					t.Errorf("expected reviewedCommit %q, got %q", "abc123", rc)
				}
				return makeAgentDetail(projectID), nil
			},
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockAgentService{submitForReviewFn: tt.svcFn}
			h := NewAgentHandler(svc)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/agent/tasks/"+tt.idParam+"/submit-for-review", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withAPIKeyCtx(req)
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.SubmitForReview(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}
			if tt.wantCode != "" {
				got := decodeErrorCode(t, rr.Body.String())
				if got != tt.wantCode {
					t.Errorf("got error code %q, want %q", got, tt.wantCode)
				}
			}
		})
	}
}

// --- TestAgentHandler_CRDecision ---

func TestAgentHandler_CRDecision(t *testing.T) {
	taskID := uuid.New()
	projectID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		body       string
		svcFn      func(ctx context.Context, id uuid.UUID, decision, crNotes string) (*service.TaskDetail, error)
		wantStatus int
		wantCode   string
	}{
		{
			name:       "invalid_uuid",
			idParam:    "bad-uuid",
			body:       `{"decision":"approved"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing_decision",
			idParam:    taskID.String(),
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			// Handler validates decision enum → 400 BAD_REQUEST before calling service
			name:       "invalid_decision",
			idParam:    taskID.String(),
			body:       `{"decision":"maybe"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:    "invalid_status_transition",
			idParam: taskID.String(),
			body:    `{"decision":"approved"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, decision, crNotes string) (*service.TaskDetail, error) {
				return nil, &service.AgentValidationError{Code: "INVALID_STATUS_TRANSITION", Message: "task must be in_review status"}
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "INVALID_STATUS_TRANSITION",
		},
		{
			name:    "cr_round_limit_exceeded",
			idParam: taskID.String(),
			body:    `{"decision":"changes_requested","cr_notes":"fix it"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, decision, crNotes string) (*service.TaskDetail, error) {
				return nil, &service.AgentValidationError{Code: "CR_ROUND_LIMIT_EXCEEDED", Message: "CR round limit exceeded"}
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "CR_ROUND_LIMIT_EXCEEDED",
		},
		{
			name:    "project_archived",
			idParam: taskID.String(),
			body:    `{"decision":"approved"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, decision, crNotes string) (*service.TaskDetail, error) {
				return nil, domain.ErrProjectArchived
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "PROJECT_ARCHIVED",
		},
		{
			// typed AgentValidationError with CR_ROUND_LIMIT_EXCEEDED → 422
			name:    "typed_validation_error",
			idParam: taskID.String(),
			body:    `{"decision":"changes_requested","cr_notes":"fix"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, decision, crNotes string) (*service.TaskDetail, error) {
				return nil, &service.AgentValidationError{Code: "CR_ROUND_LIMIT_EXCEEDED", Message: "CR round limit exceeded"}
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "CR_ROUND_LIMIT_EXCEEDED",
		},
		{
			name:    "happy_path_approved",
			idParam: taskID.String(),
			body:    `{"decision":"approved"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, decision, crNotes string) (*service.TaskDetail, error) {
				return makeAgentDetail(projectID), nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:    "happy_path_changes_requested",
			idParam: taskID.String(),
			body:    `{"decision":"changes_requested","cr_notes":"please fix"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, decision, crNotes string) (*service.TaskDetail, error) {
				return makeAgentDetail(projectID), nil
			},
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockAgentService{crDecisionFn: tt.svcFn}
			h := NewAgentHandler(svc)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/agent/tasks/"+tt.idParam+"/cr-decision", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withAPIKeyCtx(req)
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.CRDecision(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}
			if tt.wantCode != "" {
				got := decodeErrorCode(t, rr.Body.String())
				if got != tt.wantCode {
					t.Errorf("got error code %q, want %q", got, tt.wantCode)
				}
			}
		})
	}
}

// --- TestAgentHandler_MergeComplete ---

func TestAgentHandler_MergeComplete(t *testing.T) {
	taskID := uuid.New()
	projectID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		body       string
		svcFn      func(ctx context.Context, id uuid.UUID, outcome, mergeIssues string) (*service.TaskDetail, error)
		wantStatus int
		wantCode   string
	}{
		{
			name:       "invalid_uuid",
			idParam:    "bad",
			body:       `{"outcome":"done"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing_outcome",
			idParam:    taskID.String(),
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			// Handler validates outcome enum → 400 BAD_REQUEST before calling service
			name:       "invalid_outcome",
			idParam:    taskID.String(),
			body:       `{"outcome":"blew_up"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:    "invalid_status_transition",
			idParam: taskID.String(),
			body:    `{"outcome":"done"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, outcome, mergeIssues string) (*service.TaskDetail, error) {
				return nil, &service.AgentValidationError{Code: "INVALID_STATUS_TRANSITION", Message: "task must be in approved status"}
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "INVALID_STATUS_TRANSITION",
		},
		{
			name:    "missing_merge_issues_field",
			idParam: taskID.String(),
			body:    `{"outcome":"blocked_conflicts","merge_issues":"conflict"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, outcome, mergeIssues string) (*service.TaskDetail, error) {
				return nil, &service.AgentValidationError{Code: "MISSING_MERGE_ISSUES_FIELD", Message: "project must have a 'Merge Issues' custom field definition"}
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "MISSING_MERGE_ISSUES_FIELD",
		},
		{
			name:    "project_archived",
			idParam: taskID.String(),
			body:    `{"outcome":"done"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, outcome, mergeIssues string) (*service.TaskDetail, error) {
				return nil, domain.ErrProjectArchived
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "PROJECT_ARCHIVED",
		},
		{
			name:    "happy_path_done",
			idParam: taskID.String(),
			body:    `{"outcome":"done"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, outcome, mergeIssues string) (*service.TaskDetail, error) {
				return makeAgentDetail(projectID), nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:    "happy_path_blocked",
			idParam: taskID.String(),
			body:    `{"outcome":"blocked_tests","merge_issues":"TestFoo failed"}`,
			svcFn: func(ctx context.Context, id uuid.UUID, outcome, mergeIssues string) (*service.TaskDetail, error) {
				return makeAgentDetail(projectID), nil
			},
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockAgentService{mergeCompleteFn: tt.svcFn}
			h := NewAgentHandler(svc)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/agent/tasks/"+tt.idParam+"/merge-complete", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = withAPIKeyCtx(req)
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.MergeComplete(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}
			if tt.wantCode != "" {
				got := decodeErrorCode(t, rr.Body.String())
				if got != tt.wantCode {
					t.Errorf("got error code %q, want %q", got, tt.wantCode)
				}
			}
		})
	}
}

// --- TestAgentHandler_NextTask ---

func TestAgentHandler_NextTask(t *testing.T) {
	projectID := uuid.New()

	tests := []struct {
		name       string
		query      string
		svcFn      func(ctx context.Context, pid uuid.UUID, role string) (*service.TaskDetail, error)
		wantStatus int
		wantCode   string
		wantNull   bool
	}{
		{
			name:       "missing_project_id",
			query:      "?role=dev",
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "invalid_project_id",
			query:      "?project_id=not-a-uuid&role=dev",
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing_role",
			query:      fmt.Sprintf("?project_id=%s", projectID),
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "invalid_role",
			query:      fmt.Sprintf("?project_id=%s&role=boss", projectID),
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:  "empty_queue_returns_null",
			query: fmt.Sprintf("?project_id=%s&role=dev", projectID),
			svcFn: func(ctx context.Context, pid uuid.UUID, role string) (*service.TaskDetail, error) {
				return nil, nil
			},
			wantStatus: http.StatusOK,
			wantNull:   true,
		},
		{
			name:  "happy_path_returns_task",
			query: fmt.Sprintf("?project_id=%s&role=cr", projectID),
			svcFn: func(ctx context.Context, pid uuid.UUID, role string) (*service.TaskDetail, error) {
				d := makeAgentDetail(projectID)
				return d, nil
			},
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockAgentService{nextTaskFn: tt.svcFn}
			h := NewAgentHandler(svc)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/next-task"+tt.query, nil)
			req = withAPIKeyCtx(req)
			rr := httptest.NewRecorder()

			h.NextTask(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}
			if tt.wantCode != "" {
				got := decodeErrorCode(t, rr.Body.String())
				if got != tt.wantCode {
					t.Errorf("got error code %q, want %q", got, tt.wantCode)
				}
			}
			if tt.wantNull && rr.Code == http.StatusOK {
				var resp map[string]interface{}
				if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
					t.Fatalf("failed to decode response: %v", err)
				}
				task, exists := resp["task"]
				if !exists {
					t.Error("expected 'task' key in response")
				}
				if task != nil {
					t.Errorf("expected task to be null, got: %v", task)
				}
			}
		})
	}
}

// --- TestAgentHandler_GetTaskWithContext ---

func TestAgentHandler_GetTaskWithContext(t *testing.T) {
	taskID := uuid.New()
	projectID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		query      string
		svcFn      func(ctx context.Context, id uuid.UUID, role string) (*service.TaskWithAgentContext, error)
		wantStatus int
		wantCode   string
	}{
		{
			name:       "invalid_uuid",
			idParam:    "bad",
			query:      "?context=dev",
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			// context is optional — empty context passes to service as ""
			name:    "empty_context_optional",
			idParam: taskID.String(),
			query:   "",
			svcFn: func(ctx context.Context, id uuid.UUID, role string) (*service.TaskWithAgentContext, error) {
				d := makeAgentDetail(projectID)
				return &service.TaskWithAgentContext{TaskDetail: *d}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "invalid_context",
			idParam:    taskID.String(),
			query:      "?context=boss",
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:    "not_found",
			idParam: taskID.String(),
			query:   "?context=dev",
			svcFn: func(ctx context.Context, id uuid.UUID, role string) (*service.TaskWithAgentContext, error) {
				return nil, domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:    "invalid_context_sentinel",
			idParam: taskID.String(),
			query:   "?context=dev",
			svcFn: func(ctx context.Context, id uuid.UUID, role string) (*service.TaskWithAgentContext, error) {
				return nil, &service.AgentValidationError{Code: "INVALID_CONTEXT", Message: "invalid context role"}
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "INVALID_CONTEXT",
		},
		{
			name:    "happy_path",
			idParam: taskID.String(),
			query:   "?context=cr",
			svcFn: func(ctx context.Context, id uuid.UUID, role string) (*service.TaskWithAgentContext, error) {
				d := makeAgentDetail(projectID)
				return &service.TaskWithAgentContext{
					TaskDetail:   *d,
					AgentContext: service.AgentContext{CRRound: 1, ProjectCRRoundLimit: 3},
				}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			// agent_context must not contain diff_content key in the JSON response.
			name:    "NoDiffContentInAgentContext",
			idParam: taskID.String(),
			query:   "?context=cr",
			svcFn: func(ctx context.Context, id uuid.UUID, role string) (*service.TaskWithAgentContext, error) {
				d := makeAgentDetail(projectID)
				return &service.TaskWithAgentContext{
					TaskDetail:   *d,
					AgentContext: service.AgentContext{CRRound: 1, ReviewedCommit: "abc123"},
				}, nil
			},
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockAgentService{getTaskWithContextFn: tt.svcFn}
			h := NewAgentHandler(svc)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/tasks/"+tt.idParam+tt.query, nil)
			req = withAPIKeyCtx(req)
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.GetTaskWithContext(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}
			if tt.wantCode != "" {
				got := decodeErrorCode(t, rr.Body.String())
				if got != tt.wantCode {
					t.Errorf("got error code %q, want %q", got, tt.wantCode)
				}
			}
			// For the NoDiffContentInAgentContext case: assert diff_content is absent.
			if tt.name == "NoDiffContentInAgentContext" && rr.Code == http.StatusOK {
				var resp map[string]interface{}
				if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
					t.Fatalf("failed to decode response: %v", err)
				}
				agentCtxRaw, exists := resp["agent_context"]
				if !exists {
					t.Fatal("expected 'agent_context' key in response")
				}
				agentCtx, ok := agentCtxRaw.(map[string]interface{})
				if !ok {
					t.Fatalf("expected agent_context to be an object, got %T", agentCtxRaw)
				}
				if _, hasDiff := agentCtx["diff_content"]; hasDiff {
					t.Error("agent_context must NOT contain 'diff_content' key")
				}
			}
		})
	}
}

// --- TestAgentHandler_GetStatus ---

func TestAgentHandler_GetStatus(t *testing.T) {
	taskID := uuid.New()

	tests := []struct {
		name       string
		idParam    string
		svcFn      func(ctx context.Context, id uuid.UUID) (*service.StatusSnapshot, error)
		wantStatus int
		wantCode   string
	}{
		{
			name:       "invalid_uuid",
			idParam:    "bad",
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:    "not_found",
			idParam: taskID.String(),
			svcFn: func(ctx context.Context, id uuid.UUID) (*service.StatusSnapshot, error) {
				return nil, domain.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:    "project_access_denied",
			idParam: taskID.String(),
			svcFn: func(ctx context.Context, id uuid.UUID) (*service.StatusSnapshot, error) {
				return nil, domain.ErrProjectAccessDenied
			},
			wantStatus: http.StatusForbidden,
			wantCode:   "PROJECT_ACCESS_DENIED",
		},
		{
			name:    "happy_path",
			idParam: taskID.String(),
			svcFn: func(ctx context.Context, id uuid.UUID) (*service.StatusSnapshot, error) {
				return makeStatusSnapshot(id), nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:    "auth_context_api",
			idParam: taskID.String(),
			svcFn: func(ctx context.Context, id uuid.UUID) (*service.StatusSnapshot, error) {
				// Verify changed_by is propagated via context
				changedBy := middleware.GetChangedBy(ctx)
				if changedBy != "api" {
					return nil, fmt.Errorf("expected changed_by=api, got %q", changedBy)
				}
				return makeStatusSnapshot(id), nil
			},
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockAgentService{getStatusFn: tt.svcFn}
			h := NewAgentHandler(svc)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/tasks/"+tt.idParam+"/status", nil)
			req = withAPIKeyCtx(req)
			req = withChiID(req, "id", tt.idParam)
			rr := httptest.NewRecorder()

			h.GetStatus(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}
			if tt.wantCode != "" {
				got := decodeErrorCode(t, rr.Body.String())
				if got != tt.wantCode {
					t.Errorf("got error code %q, want %q", got, tt.wantCode)
				}
			}
		})
	}
}
