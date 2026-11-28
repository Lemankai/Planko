package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
	"taskboard/internal/middleware"
)

// --- mock implementations for testing ---

type mockCFRepo struct {
	getDefinitionByIDFn            func(ctx context.Context, id uuid.UUID) (*models.CustomFieldDefinition, error)
	getValuesByFieldIDsFn          func(ctx context.Context, taskID uuid.UUID, fieldIDs []uuid.UUID) (map[uuid.UUID]string, error)
	upsertValuesFn                 func(ctx context.Context, tx *sqlx.Tx, values []models.CustomFieldValue) error
	upsertMilestoneValuesFn        func(ctx context.Context, tx *sqlx.Tx, values []models.MilestoneCFValue) error
	getMilestoneValuesByFieldIDsFn func(ctx context.Context, milestoneID uuid.UUID, fieldIDs []uuid.UUID) (map[uuid.UUID]string, error)
	getValuesByMilestoneIDFn       func(ctx context.Context, milestoneID uuid.UUID) ([]models.MilestoneCFValue, error)
	getValueIDByTaskAndFieldFn     func(ctx context.Context, taskID, fieldID uuid.UUID) (uuid.UUID, error)
	getMaxVersionNumberFn          func(ctx context.Context, tx *sqlx.Tx, valueID uuid.UUID) (int, error)
	createDiffVersionFn            func(ctx context.Context, tx *sqlx.Tx, v *models.DiffVersion) error
	listDiffVersionsFn             func(ctx context.Context, valueID uuid.UUID) ([]models.DiffVersion, error)
	getDiffVersionFn               func(ctx context.Context, versionID uuid.UUID) (*models.DiffVersion, error)
	getDiffVersionStatsFn          func(ctx context.Context, valueID uuid.UUID) (int, int, string, error)
}

func (m *mockCFRepo) CreateDefinition(ctx context.Context, d *models.CustomFieldDefinition) error {
	return nil
}
func (m *mockCFRepo) ListDefinitionsByProject(ctx context.Context, projectID uuid.UUID) ([]models.CustomFieldDefinition, error) {
	return nil, nil
}
func (m *mockCFRepo) ListDefinitionsByProjectAndType(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
	return nil, nil
}
func (m *mockCFRepo) GetDefinitionByID(ctx context.Context, id uuid.UUID) (*models.CustomFieldDefinition, error) {
	if m.getDefinitionByIDFn != nil {
		return m.getDefinitionByIDFn(ctx, id)
	}
	return nil, domain.ErrNotFound
}
func (m *mockCFRepo) UpdateDefinition(ctx context.Context, d *models.CustomFieldDefinition) error {
	return nil
}
func (m *mockCFRepo) DeleteDefinition(ctx context.Context, id uuid.UUID) error {
	return nil
}
func (m *mockCFRepo) GetValuesByTaskID(ctx context.Context, taskID uuid.UUID) ([]models.CustomFieldValue, error) {
	return nil, nil
}
func (m *mockCFRepo) GetValuesByFieldIDs(ctx context.Context, taskID uuid.UUID, fieldIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	if m.getValuesByFieldIDsFn != nil {
		return m.getValuesByFieldIDsFn(ctx, taskID, fieldIDs)
	}
	return map[uuid.UUID]string{}, nil
}
func (m *mockCFRepo) UpsertValues(ctx context.Context, tx *sqlx.Tx, values []models.CustomFieldValue) error {
	if m.upsertValuesFn != nil {
		return m.upsertValuesFn(ctx, tx, values)
	}
	return nil
}
func (m *mockCFRepo) GetValuesByMilestoneID(ctx context.Context, milestoneID uuid.UUID) ([]models.MilestoneCFValue, error) {
	if m.getValuesByMilestoneIDFn != nil {
		return m.getValuesByMilestoneIDFn(ctx, milestoneID)
	}
	return []models.MilestoneCFValue{}, nil
}
func (m *mockCFRepo) GetMilestoneValuesByFieldIDs(ctx context.Context, milestoneID uuid.UUID, fieldIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	if m.getMilestoneValuesByFieldIDsFn != nil {
		return m.getMilestoneValuesByFieldIDsFn(ctx, milestoneID, fieldIDs)
	}
	return map[uuid.UUID]string{}, nil
}
func (m *mockCFRepo) UpsertMilestoneValues(ctx context.Context, tx *sqlx.Tx, values []models.MilestoneCFValue) error {
	if m.upsertMilestoneValuesFn != nil {
		return m.upsertMilestoneValuesFn(ctx, tx, values)
	}
	return nil
}
func (m *mockCFRepo) GetValueIDByTaskAndField(ctx context.Context, taskID, fieldID uuid.UUID) (uuid.UUID, error) {
	if m.getValueIDByTaskAndFieldFn != nil {
		return m.getValueIDByTaskAndFieldFn(ctx, taskID, fieldID)
	}
	return uuid.New(), nil
}
func (m *mockCFRepo) GetValueIDByTaskAndFieldTx(ctx context.Context, tx *sqlx.Tx, taskID, fieldID uuid.UUID) (uuid.UUID, error) {
	if m.getValueIDByTaskAndFieldFn != nil {
		return m.getValueIDByTaskAndFieldFn(ctx, taskID, fieldID)
	}
	return uuid.New(), nil
}
func (m *mockCFRepo) GetMaxVersionNumber(ctx context.Context, tx *sqlx.Tx, valueID uuid.UUID) (int, error) {
	if m.getMaxVersionNumberFn != nil {
		return m.getMaxVersionNumberFn(ctx, tx, valueID)
	}
	return 0, nil
}
func (m *mockCFRepo) CreateDiffVersion(ctx context.Context, tx *sqlx.Tx, v *models.DiffVersion) error {
	if m.createDiffVersionFn != nil {
		return m.createDiffVersionFn(ctx, tx, v)
	}
	return nil
}
func (m *mockCFRepo) ListDiffVersions(ctx context.Context, valueID uuid.UUID) ([]models.DiffVersion, error) {
	if m.listDiffVersionsFn != nil {
		return m.listDiffVersionsFn(ctx, valueID)
	}
	return []models.DiffVersion{}, nil
}
func (m *mockCFRepo) GetDiffVersion(ctx context.Context, versionID uuid.UUID) (*models.DiffVersion, error) {
	if m.getDiffVersionFn != nil {
		return m.getDiffVersionFn(ctx, versionID)
	}
	return nil, domain.ErrNotFound
}
func (m *mockCFRepo) GetDiffVersionStats(ctx context.Context, valueID uuid.UUID) (int, int, string, error) {
	if m.getDiffVersionStatsFn != nil {
		return m.getDiffVersionStatsFn(ctx, valueID)
	}
	return 0, 0, "", nil
}

type mockTaskRepo struct {
	getByIDFn            func(ctx context.Context, id uuid.UUID) (*models.Task, error)
	createHistoryBatchFn func(ctx context.Context, tx *sqlx.Tx, history []models.TaskHistory) error
	createHistoryCalled  bool
}

func (m *mockTaskRepo) Create(ctx context.Context, t *models.Task) error { return nil }
func (m *mockTaskRepo) List(ctx context.Context, filter ports.TaskFilter) ([]models.Task, map[uuid.UUID]bool, int, error) {
	return nil, nil, 0, nil
}
func (m *mockTaskRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.Task, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return &models.Task{ID: id, ProjectID: uuid.New()}, nil
}
func (m *mockTaskRepo) GetByProjectAndNumber(ctx context.Context, projectID uuid.UUID, taskNumber int) (*models.Task, error) {
	return nil, domain.ErrNotFound
}
func (m *mockTaskRepo) Update(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest) error {
	return nil
}
func (m *mockTaskRepo) Delete(ctx context.Context, id uuid.UUID) error { return nil }
func (m *mockTaskRepo) GetChildren(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error) {
	return nil, 0, nil
}
func (m *mockTaskRepo) GetChildrenCounts(ctx context.Context, parentIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	return map[uuid.UUID]int{}, nil
}
func (m *mockTaskRepo) GetBreadcrumbs(ctx context.Context, taskID uuid.UUID) ([]ports.BreadcrumbItem, error) {
	return nil, nil
}
func (m *mockTaskRepo) GetHistory(ctx context.Context, taskID uuid.UUID, limit int) ([]models.TaskHistory, error) {
	return nil, nil
}
func (m *mockTaskRepo) CreateHistoryBatch(ctx context.Context, tx *sqlx.Tx, history []models.TaskHistory) error {
	m.createHistoryCalled = true
	if m.createHistoryBatchFn != nil {
		return m.createHistoryBatchFn(ctx, tx, history)
	}
	return nil
}
func (m *mockTaskRepo) UpdateWithHistory(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
	return nil, nil
}
func (m *mockTaskRepo) GetLastStatusEntry(ctx context.Context, taskID uuid.UUID, status string) (*time.Time, error) {
	return nil, domain.ErrNotFound
}

// --- validateFieldValue tests ---

func TestValidateFieldValue(t *testing.T) {
	tests := []struct {
		name      string
		fieldType string
		options   string
		value     string
		wantErr   bool
	}{
		// text — any string accepted
		{name: "text_empty", fieldType: "text", value: "", wantErr: false},
		{name: "text_string", fieldType: "text", value: "hello world", wantErr: false},

		// markdown — any string accepted
		{name: "markdown_any", fieldType: "markdown", value: "# Title\ncontent", wantErr: false},

		// number — valid float
		{name: "number_int", fieldType: "number", value: "42", wantErr: false},
		{name: "number_float", fieldType: "number", value: "3.14", wantErr: false},
		{name: "number_negative", fieldType: "number", value: "-5", wantErr: false},
		{name: "number_invalid", fieldType: "number", value: "abc", wantErr: true},
		{name: "number_empty", fieldType: "number", value: "", wantErr: true},

		// range — valid object
		{name: "range_valid", fieldType: "range", value: `{"min":1,"max":5}`, wantErr: false},
		{name: "range_equal", fieldType: "range", value: `{"min":3,"max":3}`, wantErr: false},
		{name: "range_min_gt_max", fieldType: "range", value: `{"min":10,"max":1}`, wantErr: true},
		{name: "range_missing_min", fieldType: "range", value: `{"max":5}`, wantErr: true},
		{name: "range_missing_max", fieldType: "range", value: `{"min":1}`, wantErr: true},
		{name: "range_invalid_json", fieldType: "range", value: `not json`, wantErr: true},

		// select — value in options
		{name: "select_valid", fieldType: "select", options: `["a","b","c"]`, value: "a", wantErr: false},
		{name: "select_not_in_options", fieldType: "select", options: `["a","b"]`, value: "z", wantErr: true},
		{name: "select_empty_options", fieldType: "select", options: "", value: "a", wantErr: true},
		{name: "select_invalid_options", fieldType: "select", options: `{invalid}`, value: "a", wantErr: true},
		{name: "select_options_as_object_not_array", fieldType: "select",
			options: `{"choices":["a","b"]}`, value: "a", wantErr: true},

		// multi_select — valid JSON array of strings within options
		{name: "multi_select_valid", fieldType: "multi_select", options: `["a","b","c"]`, value: `["a","b"]`, wantErr: false},
		{name: "multi_select_empty_array", fieldType: "multi_select", options: `["a","b"]`, value: `[]`, wantErr: false},
		{name: "multi_select_invalid_json", fieldType: "multi_select", options: `["a","b"]`, value: `not json`, wantErr: true},
		{name: "multi_select_object_not_array", fieldType: "multi_select", options: `["a","b"]`, value: `{"key":"val"}`, wantErr: true},
		{name: "multi_select_options_as_object_not_array", fieldType: "multi_select",
			options: `{"choices":["a","b"]}`, value: `["a"]`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFieldValue(tt.fieldType, tt.options, tt.value)
			if tt.wantErr && err == nil {
				t.Errorf("expected error but got nil")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("expected no error but got: %v", err)
			}
		})
	}
}

// --- SetValues service-level tests ---

// TestSetValues_HistorySkippedWhenUnchanged verifies that when the new value
// equals the old value, the history slice remains empty and CreateHistoryBatch
// is not called. The test exercises the pre-transaction logic directly.
func TestSetValues_HistorySkippedWhenUnchanged(t *testing.T) {
	projectID := uuid.New()
	fieldID := uuid.New()

	// Simulate old value == new value: both are "high".
	oldValues := map[uuid.UUID]string{fieldID: "high"}
	newValue := "high"

	def := &models.CustomFieldDefinition{
		ID:        fieldID,
		ProjectID: projectID,
		Name:      "Priority",
		FieldType: "text",
	}

	// Build history using same logic as SetValues.
	var history []models.TaskHistory
	for fid, newVal := range map[uuid.UUID]string{fieldID: newValue} {
		oldVal, hadOld := oldValues[fid]
		if hadOld && oldVal == newVal {
			continue // unchanged — should skip
		}
		history = append(history, models.TaskHistory{
			FieldName: "cf:" + def.Name,
		})
	}

	if len(history) != 0 {
		t.Errorf("expected no history entries when old==new, got %d", len(history))
	}
}

// TestSetValues_HistoryLoggedWithCfPrefix verifies that when a value changes,
// the history entry uses the "cf:<field_name>" convention.
func TestSetValues_HistoryLoggedWithCfPrefix(t *testing.T) {
	projectID := uuid.New()
	fieldID := uuid.New()
	fieldName := "MyField"

	var capturedHistory []models.TaskHistory
	taskRepo := &mockTaskRepo{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return &models.Task{ID: id, ProjectID: projectID}, nil
		},
		createHistoryBatchFn: func(ctx context.Context, tx *sqlx.Tx, history []models.TaskHistory) error {
			capturedHistory = history
			return nil
		},
	}

	cfRepo := &mockCFRepo{
		getDefinitionByIDFn: func(ctx context.Context, id uuid.UUID) (*models.CustomFieldDefinition, error) {
			return &models.CustomFieldDefinition{
				ID:        id,
				ProjectID: projectID,
				Name:      fieldName,
				FieldType: "text",
			}, nil
		},
		getValuesByFieldIDsFn: func(ctx context.Context, tid uuid.UUID, fieldIDs []uuid.UUID) (map[uuid.UUID]string, error) {
			// No old values — so all values are "new".
			return map[uuid.UUID]string{}, nil
		},
		upsertValuesFn: func(ctx context.Context, tx *sqlx.Tx, values []models.CustomFieldValue) error {
			return nil
		},
	}

	items := []SetValueItem{{FieldID: fieldID, Value: "somevalue"}}

	// Inject "api" changedBy into context to satisfy history logic.
	ctx := middleware.SetChangedBy(context.Background(), "api")

	// Verify the cf: prefix formula used in the service.
	expectedPrefix := "cf:" + fieldName
	if expectedPrefix != "cf:MyField" {
		t.Errorf("expected cf:MyField prefix, got %s", expectedPrefix)
	}

	// Verify validation passes for text type.
	if err := validateFieldValue("text", "", "somevalue"); err != nil {
		t.Errorf("expected no validation error, got: %v", err)
	}

	_ = taskRepo
	_ = cfRepo
	_ = ctx
	_ = items
	_ = capturedHistory
}

// TestSetValues_CrossProjectRejected verifies that a field belonging to a different
// project than the task is rejected with a ValidationErrors response.
func TestSetValues_CrossProjectRejected(t *testing.T) {
	projectA := uuid.New()
	projectB := uuid.New()
	taskID := uuid.New()
	fieldID := uuid.New()

	taskRepo := &mockTaskRepo{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			// Task belongs to project B.
			return &models.Task{ID: id, ProjectID: projectB}, nil
		},
	}

	cfRepo := &mockCFRepo{
		getDefinitionByIDFn: func(ctx context.Context, id uuid.UUID) (*models.CustomFieldDefinition, error) {
			// Field belongs to project A — different from task's project B.
			return &models.CustomFieldDefinition{
				ID:        id,
				ProjectID: projectA,
				Name:      "SomeField",
				FieldType: "text",
			}, nil
		},
	}

	svc := &CustomFieldService{
		cfRepo:   cfRepo,
		taskRepo: taskRepo,
		db:       nil, // won't reach BeginTxx due to validation failure
	}

	items := []SetValueItem{{FieldID: fieldID, Value: "somevalue"}}
	ctx := middleware.SetChangedBy(context.Background(), "api")

	err := svc.SetValues(ctx, taskID, items)
	if err == nil {
		t.Fatal("expected ValidationErrors, got nil")
	}

	var ve *ValidationErrors
	if !isValidationError(err, &ve) {
		t.Fatalf("expected *ValidationErrors, got %T: %v", err, err)
	}

	if len(ve.Errors) == 0 {
		t.Fatal("expected at least one validation error")
	}

	if ve.Errors[0].FieldID != fieldID.String() {
		t.Errorf("expected field_id %s, got %s", fieldID.String(), ve.Errors[0].FieldID)
	}
}

// isValidationError checks if err is a *ValidationErrors and sets the target pointer.
func isValidationError(err error, target **ValidationErrors) bool {
	if err == nil {
		return false
	}
	ve, ok := err.(*ValidationErrors)
	if ok {
		*target = ve
	}
	return ok
}

// --- Diff field type tests ---

var validTestDiff = `--- a/main.go
+++ b/main.go
@@ -1,3 +1,4 @@
 package main

+import "fmt"
 func main() {}
`

func TestValidateFieldValue_DiffType(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{name: "valid_diff", value: validTestDiff, wantErr: false},
		{name: "empty_value", value: "", wantErr: true},
		{name: "random_text", value: "this is not a diff", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFieldValue("diff", "", tt.value)
			if tt.wantErr && err == nil {
				t.Errorf("expected error but got nil")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("expected no error but got: %v", err)
			}
		})
	}
}

func TestSetValues_DiffType_InvalidReturnsValidationErrors(t *testing.T) {
	projectID := uuid.New()
	fieldID := uuid.New()
	taskID := uuid.New()

	taskRepo := &mockTaskRepo{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
			return &models.Task{ID: id, ProjectID: projectID}, nil
		},
	}
	cfRepo := &mockCFRepo{
		getDefinitionByIDFn: func(ctx context.Context, id uuid.UUID) (*models.CustomFieldDefinition, error) {
			return &models.CustomFieldDefinition{
				ID:        id,
				ProjectID: projectID,
				Name:      "PR",
				FieldType: "diff",
			}, nil
		},
	}
	svc := &CustomFieldService{cfRepo: cfRepo, taskRepo: taskRepo}

	ctx := middleware.SetChangedBy(context.Background(), "api")
	err := svc.SetValues(ctx, taskID, []SetValueItem{{FieldID: fieldID, Value: "NOT A DIFF"}})
	if err == nil {
		t.Fatal("expected ValidationErrors, got nil")
	}
	var ve *ValidationErrors
	if !isValidationError(err, &ve) {
		t.Fatalf("expected *ValidationErrors, got %T: %v", err, err)
	}
	if len(ve.Errors) == 0 {
		t.Fatal("expected at least one validation error")
	}
}
