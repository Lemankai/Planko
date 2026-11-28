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
	"taskboard/internal/domain/models"
	"taskboard/internal/service"
)

// makeTaskForBulk creates a minimal valid task for bulk handler tests.
func makeTaskForBulk(id uuid.UUID, projectID uuid.UUID, title string) *models.Task {
	return &models.Task{
		ID:        id,
		ProjectID: projectID,
		Title:     title,
		Status:    "todo",
		Priority:  "medium",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

func TestBulkCreate(t *testing.T) {
	projectID := uuid.New()

	tests := []struct {
		name         string
		body         string
		bulkCreateFn func(ctx context.Context, reqs []service.CreateTaskRequest) []service.BulkTaskResult
		wantStatus   int
		wantCode     string // for request-level errors
		wantLen      int    // expected number of results
		checkResults func(t *testing.T, results []interface{})
	}{
		{
			name: "all_success",
			body: fmt.Sprintf(`{"tasks":[{"title":"T1","project_id":%q},{"title":"T2","project_id":%q}]}`, projectID, projectID),
			bulkCreateFn: func(ctx context.Context, reqs []service.CreateTaskRequest) []service.BulkTaskResult {
				results := make([]service.BulkTaskResult, len(reqs))
				for i, req := range reqs {
					task := makeTaskForBulk(uuid.New(), req.ProjectID, req.Title)
					results[i] = service.BulkTaskResult{Index: i, Task: task}
				}
				return results
			},
			wantStatus: http.StatusOK,
			wantLen:    2,
		},
		{
			name: "partial_failure",
			body: fmt.Sprintf(`{"tasks":[{"title":"T1","project_id":%q},{"title":"T2","project_id":%q}]}`, projectID, projectID),
			bulkCreateFn: func(ctx context.Context, reqs []service.CreateTaskRequest) []service.BulkTaskResult {
				task := makeTaskForBulk(uuid.New(), reqs[0].ProjectID, reqs[0].Title)
				return []service.BulkTaskResult{
					{Index: 0, Task: task},
					{Index: 1, Err: domain.ErrConflict},
				}
			},
			wantStatus: http.StatusMultiStatus,
			wantLen:    2,
			checkResults: func(t *testing.T, results []interface{}) {
				item0 := results[0].(map[string]interface{})
				if item0["status"] != "success" {
					t.Errorf("results[0].status = %q, want %q", item0["status"], "success")
				}
				item1 := results[1].(map[string]interface{})
				if item1["status"] != "error" {
					t.Errorf("results[1].status = %q, want %q", item1["status"], "error")
				}
				if item1["error"] == nil {
					t.Error("results[1].error should not be nil")
				}
			},
		},
		{
			name:       "empty_array",
			body:       `{"tasks":[]}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "exceeds_limit",
			body:       buildBulkCreateBody(projectID, 101),
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "invalid_json",
			body:       `{broken`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockTaskService{bulkCreateFn: tt.bulkCreateFn}
			h := NewBulkTaskHandler(svc)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/bulk", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()

			h.BulkCreate(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}

			var resp map[string]interface{}
			if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
				t.Fatalf("failed to decode response: %v", err)
			}

			// Request-level error check
			if tt.wantCode != "" {
				errObj, ok := resp["error"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected error object, got: %v", resp)
				}
				if errObj["code"] != tt.wantCode {
					t.Errorf("got error code %q, want %q", errObj["code"], tt.wantCode)
				}
				return
			}

			// Results array check
			if tt.wantLen > 0 {
				resultsRaw, ok := resp["results"].([]interface{})
				if !ok {
					t.Fatalf("expected results array, got: %T", resp["results"])
				}
				if len(resultsRaw) != tt.wantLen {
					t.Errorf("got %d results, want %d", len(resultsRaw), tt.wantLen)
				}
				if tt.checkResults != nil {
					tt.checkResults(t, resultsRaw)
				}
			}
		})
	}
}

func TestBulkUpdate(t *testing.T) {
	projectID := uuid.New()
	id1 := uuid.New()
	id2 := uuid.New()
	id3 := uuid.New()

	tests := []struct {
		name         string
		body         string
		bulkUpdateFn func(ctx context.Context, items []service.BulkUpdateItem) []service.BulkTaskResult
		wantStatus   int
		wantCode     string
		wantLen      int
		checkResults func(t *testing.T, results []interface{})
	}{
		{
			name: "all_success",
			body: fmt.Sprintf(`{"tasks":[{"id":%q,"title":"T1"},{"id":%q,"title":"T2"}]}`, id1, id2),
			bulkUpdateFn: func(ctx context.Context, items []service.BulkUpdateItem) []service.BulkTaskResult {
				results := make([]service.BulkTaskResult, len(items))
				for i, item := range items {
					task := makeTaskForBulk(item.ID, projectID, "updated")
					results[i] = service.BulkTaskResult{Index: i, Task: task}
				}
				return results
			},
			wantStatus: http.StatusOK,
			wantLen:    2,
		},
		{
			name: "partial_failure_not_found",
			body: fmt.Sprintf(`{"tasks":[{"id":%q,"title":"T1"},{"id":%q,"title":"T2"}]}`, id1, id2),
			bulkUpdateFn: func(ctx context.Context, items []service.BulkUpdateItem) []service.BulkTaskResult {
				task := makeTaskForBulk(items[0].ID, projectID, "updated")
				return []service.BulkTaskResult{
					{Index: 0, Task: task},
					{Index: 1, Err: domain.ErrNotFound},
				}
			},
			wantStatus: http.StatusMultiStatus,
			wantLen:    2,
			checkResults: func(t *testing.T, results []interface{}) {
				item1 := results[1].(map[string]interface{})
				if item1["status"] != "error" {
					t.Errorf("results[1].status = %q, want %q", item1["status"], "error")
				}
				errObj, ok := item1["error"].(map[string]interface{})
				if !ok {
					t.Fatalf("results[1].error expected object, got: %T", item1["error"])
				}
				if errObj["code"] != "NOT_FOUND" {
					t.Errorf("results[1].error.code = %q, want NOT_FOUND", errObj["code"])
				}
			},
		},
		{
			name:       "invalid_uuid_in_item",
			body:       `{"tasks":[{"id":"not-a-uuid","title":"X"}]}`,
			wantStatus: http.StatusMultiStatus,
			wantLen:    1,
			bulkUpdateFn: func(ctx context.Context, items []service.BulkUpdateItem) []service.BulkTaskResult {
				// should not be called — UUID parse failed before service call
				return []service.BulkTaskResult{}
			},
			checkResults: func(t *testing.T, results []interface{}) {
				item0 := results[0].(map[string]interface{})
				if item0["status"] != "error" {
					t.Errorf("results[0].status = %q, want error", item0["status"])
				}
			},
		},
		{
			name:       "empty_array",
			body:       `{"tasks":[]}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name: "preserves_order",
			body: fmt.Sprintf(`{"tasks":[{"id":%q,"title":"T1"},{"id":%q,"title":"T2"},{"id":%q,"title":"T3"}]}`, id1, id2, id3),
			bulkUpdateFn: func(ctx context.Context, items []service.BulkUpdateItem) []service.BulkTaskResult {
				results := make([]service.BulkTaskResult, len(items))
				for i, item := range items {
					task := makeTaskForBulk(item.ID, projectID, "updated")
					results[i] = service.BulkTaskResult{Index: i, Task: task}
				}
				return results
			},
			wantStatus: http.StatusOK,
			wantLen:    3,
			checkResults: func(t *testing.T, results []interface{}) {
				expectedIDs := []string{id1.String(), id2.String(), id3.String()}
				for i, res := range results {
					item := res.(map[string]interface{})
					if item["id"] != expectedIDs[i] {
						t.Errorf("results[%d].id = %q, want %q", i, item["id"], expectedIDs[i])
					}
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockTaskService{bulkUpdateFn: tt.bulkUpdateFn}
			h := NewBulkTaskHandler(svc)

			req := httptest.NewRequest(http.MethodPatch, "/api/v1/tasks/bulk", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()

			h.BulkUpdate(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d; body: %s", rr.Code, tt.wantStatus, rr.Body.String())
			}

			var resp map[string]interface{}
			if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
				t.Fatalf("failed to decode response: %v", err)
			}

			// Request-level error check
			if tt.wantCode != "" {
				errObj, ok := resp["error"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected error object, got: %v", resp)
				}
				if errObj["code"] != tt.wantCode {
					t.Errorf("got error code %q, want %q", errObj["code"], tt.wantCode)
				}
				return
			}

			// Results array check
			if tt.wantLen > 0 {
				resultsRaw, ok := resp["results"].([]interface{})
				if !ok {
					t.Fatalf("expected results array, got: %T", resp["results"])
				}
				if len(resultsRaw) != tt.wantLen {
					t.Errorf("got %d results, want %d", len(resultsRaw), tt.wantLen)
				}
				if tt.checkResults != nil {
					tt.checkResults(t, resultsRaw)
				}
			}
		})
	}
}

// buildBulkCreateBody builds a JSON body with n tasks for the bulk create endpoint.
func buildBulkCreateBody(projectID uuid.UUID, n int) string {
	var sb strings.Builder
	sb.WriteString(`{"tasks":[`)
	for i := 0; i < n; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		sb.WriteString(fmt.Sprintf(`{"title":"Task %d","project_id":%q}`, i+1, projectID.String()))
	}
	sb.WriteString(`]}`)
	return sb.String()
}
