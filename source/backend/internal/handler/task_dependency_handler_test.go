package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	domain "taskboard/internal/domain"
)

func TestAddDependency_Success(t *testing.T) {
	taskID := uuid.New()
	dependsOnID := uuid.New()

	svc := &mockTaskService{
		addDependencyFn: func(_ context.Context, tid, did uuid.UUID) error {
			return nil
		},
	}
	h := NewTaskDependencyHandler(svc)

	body := fmt.Sprintf(`{"depends_on_id":%q}`, dependsOnID.String())
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/tasks/%s/dependencies", taskID), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = withChiID(req, "id", taskID.String())
	rr := httptest.NewRecorder()

	h.AddDependency(rr, req)

	if rr.Code != http.StatusCreated {
		t.Errorf("got status %d, want 201; body: %s", rr.Code, rr.Body.String())
	}
}

func TestAddDependency_SelfDependency(t *testing.T) {
	taskID := uuid.New()

	svc := &mockTaskService{
		addDependencyFn: func(_ context.Context, tid, did uuid.UUID) error {
			return domain.ErrSelfDependency
		},
	}
	h := NewTaskDependencyHandler(svc)

	body := fmt.Sprintf(`{"depends_on_id":%q}`, taskID.String())
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/tasks/%s/dependencies", taskID), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = withChiID(req, "id", taskID.String())
	rr := httptest.NewRecorder()

	h.AddDependency(rr, req)

	if rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("got status %d, want 422; body: %s", rr.Code, rr.Body.String())
	}
	var resp map[string]interface{}
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	errObj, ok := resp["error"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected error object, got: %v", resp)
	}
	if errObj["code"] != "SELF_DEPENDENCY" {
		t.Errorf("got error code %q, want %q", errObj["code"], "SELF_DEPENDENCY")
	}
}

func TestAddDependency_CircularDependency(t *testing.T) {
	taskID := uuid.New()
	dependsOnID := uuid.New()

	svc := &mockTaskService{
		addDependencyFn: func(_ context.Context, tid, did uuid.UUID) error {
			return domain.ErrCircularDependency
		},
	}
	h := NewTaskDependencyHandler(svc)

	body := fmt.Sprintf(`{"depends_on_id":%q}`, dependsOnID.String())
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/tasks/%s/dependencies", taskID), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = withChiID(req, "id", taskID.String())
	rr := httptest.NewRecorder()

	h.AddDependency(rr, req)

	if rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("got status %d, want 422; body: %s", rr.Code, rr.Body.String())
	}
	var resp map[string]interface{}
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	errObj, ok := resp["error"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected error object, got: %v", resp)
	}
	if errObj["code"] != "CIRCULAR_DEPENDENCY" {
		t.Errorf("got error code %q, want %q", errObj["code"], "CIRCULAR_DEPENDENCY")
	}
}

func TestAddDependency_Conflict(t *testing.T) {
	taskID := uuid.New()
	dependsOnID := uuid.New()

	svc := &mockTaskService{
		addDependencyFn: func(_ context.Context, tid, did uuid.UUID) error {
			return domain.ErrDependencyExists
		},
	}
	h := NewTaskDependencyHandler(svc)

	body := fmt.Sprintf(`{"depends_on_id":%q}`, dependsOnID.String())
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/tasks/%s/dependencies", taskID), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = withChiID(req, "id", taskID.String())
	rr := httptest.NewRecorder()

	h.AddDependency(rr, req)

	if rr.Code != http.StatusConflict {
		t.Errorf("got status %d, want 409; body: %s", rr.Code, rr.Body.String())
	}
}

func TestAddDependency_NotFound(t *testing.T) {
	taskID := uuid.New()
	dependsOnID := uuid.New()

	svc := &mockTaskService{
		addDependencyFn: func(_ context.Context, tid, did uuid.UUID) error {
			return domain.ErrNotFound
		},
	}
	h := NewTaskDependencyHandler(svc)

	body := fmt.Sprintf(`{"depends_on_id":%q}`, dependsOnID.String())
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/tasks/%s/dependencies", taskID), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = withChiID(req, "id", taskID.String())
	rr := httptest.NewRecorder()

	h.AddDependency(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("got status %d, want 404; body: %s", rr.Code, rr.Body.String())
	}
}

func TestAddDependency_BadRequest_InvalidTaskID(t *testing.T) {
	svc := &mockTaskService{}
	h := NewTaskDependencyHandler(svc)

	body := fmt.Sprintf(`{"depends_on_id":%q}`, uuid.New().String())
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/not-a-uuid/dependencies", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = withChiID(req, "id", "not-a-uuid")
	rr := httptest.NewRecorder()

	h.AddDependency(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want 400; body: %s", rr.Code, rr.Body.String())
	}
}

// withTwoChi sets two chi URL params on the request.
func withTwoChi(req *http.Request, k1, v1, k2, v2 string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(k1, v1)
	rctx.URLParams.Add(k2, v2)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func TestRemoveDependency_Success(t *testing.T) {
	taskID := uuid.New()
	dependsOnID := uuid.New()

	svc := &mockTaskService{
		removeDependencyFn: func(_ context.Context, tid, did uuid.UUID) error {
			return nil
		},
	}
	h := NewTaskDependencyHandler(svc)

	req := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/tasks/%s/dependencies/%s", taskID, dependsOnID), nil)
	req = withTwoChi(req, "id", taskID.String(), "dependsOnID", dependsOnID.String())
	rr := httptest.NewRecorder()

	h.RemoveDependency(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Errorf("got status %d, want 204; body: %s", rr.Code, rr.Body.String())
	}
}

func TestRemoveDependency_NotFound(t *testing.T) {
	taskID := uuid.New()
	dependsOnID := uuid.New()

	svc := &mockTaskService{
		removeDependencyFn: func(_ context.Context, tid, did uuid.UUID) error {
			return domain.ErrNotFound
		},
	}
	h := NewTaskDependencyHandler(svc)

	req := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/tasks/%s/dependencies/%s", taskID, dependsOnID), nil)
	req = withTwoChi(req, "id", taskID.String(), "dependsOnID", dependsOnID.String())
	rr := httptest.NewRecorder()

	h.RemoveDependency(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("got status %d, want 404; body: %s", rr.Code, rr.Body.String())
	}
}
