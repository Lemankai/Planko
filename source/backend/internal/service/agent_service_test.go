package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
	"taskboard/internal/middleware"
)

// mockCFRepository is a test double implementing ports.CustomFieldRepository.
type mockCFRepository struct {
	listDefinitionsByProjectAndTypeFn func(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error)
	getValuesByTaskIDFn               func(ctx context.Context, taskID uuid.UUID) ([]models.CustomFieldValue, error)
	upsertValuesFn                    func(ctx context.Context, tx *sqlx.Tx, values []models.CustomFieldValue) error
}

func (m *mockCFRepository) CreateDefinition(ctx context.Context, d *models.CustomFieldDefinition) error {
	return nil
}
func (m *mockCFRepository) ListDefinitionsByProject(ctx context.Context, projectID uuid.UUID) ([]models.CustomFieldDefinition, error) {
	return nil, nil
}
func (m *mockCFRepository) ListDefinitionsByProjectAndType(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
	if m.listDefinitionsByProjectAndTypeFn != nil {
		return m.listDefinitionsByProjectAndTypeFn(ctx, projectID, entityType)
	}
	return nil, nil
}
func (m *mockCFRepository) GetDefinitionByID(ctx context.Context, id uuid.UUID) (*models.CustomFieldDefinition, error) {
	return nil, domain.ErrNotFound
}
func (m *mockCFRepository) UpdateDefinition(ctx context.Context, d *models.CustomFieldDefinition) error {
	return nil
}
func (m *mockCFRepository) DeleteDefinition(ctx context.Context, id uuid.UUID) error { return nil }
func (m *mockCFRepository) GetValuesByTaskID(ctx context.Context, taskID uuid.UUID) ([]models.CustomFieldValue, error) {
	if m.getValuesByTaskIDFn != nil {
		return m.getValuesByTaskIDFn(ctx, taskID)
	}
	return nil, nil
}
func (m *mockCFRepository) GetValuesByFieldIDs(ctx context.Context, taskID uuid.UUID, fieldIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	return nil, nil
}
func (m *mockCFRepository) UpsertValues(ctx context.Context, tx *sqlx.Tx, values []models.CustomFieldValue) error {
	if m.upsertValuesFn != nil {
		return m.upsertValuesFn(ctx, tx, values)
	}
	return nil
}
func (m *mockCFRepository) GetValuesByMilestoneID(ctx context.Context, milestoneID uuid.UUID) ([]models.MilestoneCFValue, error) {
	return nil, nil
}
func (m *mockCFRepository) GetMilestoneValuesByFieldIDs(ctx context.Context, milestoneID uuid.UUID, fieldIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	return nil, nil
}
func (m *mockCFRepository) UpsertMilestoneValues(ctx context.Context, tx *sqlx.Tx, values []models.MilestoneCFValue) error {
	return nil
}
func (m *mockCFRepository) GetValueIDByTaskAndField(ctx context.Context, taskID, fieldID uuid.UUID) (uuid.UUID, error) {
	return uuid.UUID{}, nil
}
func (m *mockCFRepository) GetValueIDByTaskAndFieldTx(ctx context.Context, tx *sqlx.Tx, taskID, fieldID uuid.UUID) (uuid.UUID, error) {
	return uuid.UUID{}, nil
}
func (m *mockCFRepository) GetMaxVersionNumber(ctx context.Context, tx *sqlx.Tx, valueID uuid.UUID) (int, error) {
	return 0, nil
}
func (m *mockCFRepository) CreateDiffVersion(ctx context.Context, tx *sqlx.Tx, v *models.DiffVersion) error {
	return nil
}
func (m *mockCFRepository) ListDiffVersions(ctx context.Context, valueID uuid.UUID) ([]models.DiffVersion, error) {
	return nil, nil
}
func (m *mockCFRepository) GetDiffVersion(ctx context.Context, versionID uuid.UUID) (*models.DiffVersion, error) {
	return nil, nil
}
func (m *mockCFRepository) GetDiffVersionStats(ctx context.Context, valueID uuid.UUID) (int, int, string, error) {
	return 0, 0, "", nil
}

// buildAgentService builds an AgentService with mocks and a no-op transaction for tests.
// The beginTxFn is set to return nil (no real transaction), which the service handles gracefully.
func buildAgentService(taskRepo ports.TaskRepository, cfRepo ports.CustomFieldRepository, projRepo ports.ProjectRepository) *AgentService {
	svc := NewAgentService(taskRepo, cfRepo, projRepo, &mockTaskDependencyRepository{}, nil, nil, nil)
	svc.beginTxFn = func(ctx context.Context) (*sqlx.Tx, error) {
		return nil, nil // no real tx in unit tests
	}
	return svc
}

// makeAgentTask creates a minimal task for agent tests.
func makeAgentTask(projectID uuid.UUID, status string) *models.Task {
	return &models.Task{
		ID:         uuid.New(),
		ProjectID:  projectID,
		Title:      "Agent Test Task",
		Status:     status,
		Priority:   "medium",
		CRRound:    0,
		TaskNumber: 1,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
}

// apiCtx returns a context with changed_by = "api".
func apiCtx() context.Context {
	return middleware.SetChangedBy(context.Background(), "api")
}

// assertAgentValidationError asserts that err is an *AgentValidationError with the given code.
func assertAgentValidationError(t *testing.T, err error, wantCode string) {
	t.Helper()
	var verr *AgentValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("expected *AgentValidationError, got %T: %v", err, err)
	}
	if verr.Code != wantCode {
		t.Errorf("expected code %q, got %q (message: %s)", wantCode, verr.Code, verr.Message)
	}
}

// --- TestAgentService_ChangeStatus ---

func TestAgentService_ChangeStatus(t *testing.T) {
	projectID := uuid.New()

	tests := []struct {
		name       string
		task       *models.Task
		newStatus  string
		setupRepo  func(task *models.Task) *mockTaskRepository
		wantErr    bool
		errIs      error
		errCode    string
		idempotent bool // true = UpdateWithHistory should NOT be called
	}{
		{
			name:      "InvalidStatus",
			task:      makeAgentTask(projectID, "todo"),
			newStatus: "flying",
			wantErr:   true,
			errCode:   "INVALID_STATUS",
			setupRepo: func(task *models.Task) *mockTaskRepository {
				return &mockTaskRepository{}
			},
		},
		{
			name:      "SameStatus_Idempotent",
			task:      makeAgentTask(projectID, "todo"),
			newStatus: "todo",
			setupRepo: func(task *models.Task) *mockTaskRepository {
				return &mockTaskRepository{
					getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
						return task, nil
					},
					updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
						t.Error("UpdateWithHistory should NOT be called for idempotent same-status change")
						return nil, nil
					},
				}
			},
			idempotent: true,
		},
		{
			name:      "StatusChange_HappyPath",
			task:      makeAgentTask(projectID, "todo"),
			newStatus: "in_progress",
			setupRepo: func(task *models.Task) *mockTaskRepository {
				updated := *task
				updated.Status = "in_progress"
				return &mockTaskRepository{
					getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
						return task, nil
					},
					updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
						if len(history) != 1 {
							t.Errorf("expected 1 history entry, got %d", len(history))
						}
						if history[0].FieldName != "status" {
							t.Errorf("expected history field 'status', got %q", history[0].FieldName)
						}
						return &updated, nil
					},
				}
			},
		},
		{
			name:      "InReview_AutoIncrementsCRRound",
			task:      makeAgentTask(projectID, "todo"),
			newStatus: "in_review",
			setupRepo: func(task *models.Task) *mockTaskRepository {
				updated := *task
				updated.Status = "in_review"
				updated.CRRound = 1
				return &mockTaskRepository{
					getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
						return task, nil
					},
					updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
						if req.CRRound == nil || *req.CRRound != 1 {
							t.Error("expected CRRound=1 in request")
						}
						// Should have status + cr_round history
						if len(history) != 2 {
							t.Errorf("expected 2 history entries, got %d", len(history))
						}
						return &updated, nil
					},
				}
			},
		},
		{
			name:      "NotFound",
			task:      makeAgentTask(projectID, "todo"),
			newStatus: "in_progress",
			wantErr:   true,
			errIs:     domain.ErrNotFound,
			setupRepo: func(task *models.Task) *mockTaskRepository {
				return &mockTaskRepository{
					getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
						return nil, domain.ErrNotFound
					},
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := tt.setupRepo(tt.task)
			projRepo := &mockProjectRepository{}
			svc := buildAgentService(repo, &mockCFRepository{}, projRepo)

			result, err := svc.ChangeStatus(apiCtx(), tt.task.ID, tt.newStatus)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tt.errIs != nil && !errors.Is(err, tt.errIs) {
					t.Errorf("expected error to wrap %v, got %v", tt.errIs, err)
				}
				if tt.errCode != "" {
					assertAgentValidationError(t, err, tt.errCode)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result == nil {
				t.Fatal("expected result, got nil")
			}
			if !tt.idempotent && result.Status != tt.newStatus {
				t.Errorf("expected status %q, got %q", tt.newStatus, result.Status)
			}
			if tt.idempotent && result.PreviousStatus != result.Status {
				t.Errorf("idempotent: previous_status should equal status")
			}
		})
	}
}

// --- TestAgentService_SubmitForReview ---

func TestAgentService_SubmitForReview(t *testing.T) {
	projectID := uuid.New()
	diffDefID := uuid.New()
	rcDefID := uuid.New()

	rcOnlyDefs := []models.CustomFieldDefinition{
		{ID: rcDefID, ProjectID: projectID, Name: "Reviewed Commit", FieldType: "text", EntityType: "task"},
	}
	validDefsWithLegacyDiff := []models.CustomFieldDefinition{
		{ID: diffDefID, ProjectID: projectID, Name: "diff", FieldType: "diff", EntityType: "task"},
		{ID: rcDefID, ProjectID: projectID, Name: "Reviewed Commit", FieldType: "text", EntityType: "task"},
	}

	tests := []struct {
		name           string
		reviewedCommit string
		defs           []models.CustomFieldDefinition
		taskStatus     string
		wantErr        bool
		errCode        string
		// assertUpsert is called (if non-nil) with the values passed to UpsertValues.
		assertUpsert func(t *testing.T, values []models.CustomFieldValue)
	}{
		{
			name:           "EmptyReviewedCommit",
			reviewedCommit: "",
			defs:           rcOnlyDefs,
			taskStatus:     "in_progress",
			wantErr:        true,
			errCode:        "MISSING_REVIEWED_COMMIT",
		},
		{
			name:           "WrongStatus_Todo",
			reviewedCommit: "abc123",
			defs:           rcOnlyDefs,
			taskStatus:     "todo",
			wantErr:        true,
			errCode:        "INVALID_STATUS_TRANSITION",
		},
		{
			name:           "ChangesRequested_AllowedStatus",
			reviewedCommit: "abc123",
			defs:           rcOnlyDefs,
			taskStatus:     "changes_requested",
			wantErr:        false,
		},
		{
			name:           "MissingReviewedCommitDefinition",
			reviewedCommit: "abc123",
			defs:           []models.CustomFieldDefinition{},
			taskStatus:     "in_progress",
			wantErr:        true,
			errCode:        "MISSING_REVIEWED_COMMIT_FIELD",
		},
		{
			name:           "HappyPath",
			reviewedCommit: "abc123",
			defs:           rcOnlyDefs,
			taskStatus:     "in_progress",
			wantErr:        false,
		},
		{
			// Project has legacy 'diff' CF definition — endpoint must succeed and must NOT write to it.
			name:           "LegacyDiffDefStillPresent_NotWritten",
			reviewedCommit: "abc123",
			defs:           validDefsWithLegacyDiff,
			taskStatus:     "in_progress",
			wantErr:        false,
			assertUpsert: func(t *testing.T, values []models.CustomFieldValue) {
				t.Helper()
				for _, v := range values {
					if v.FieldID == diffDefID {
						t.Error("UpsertValues must NOT write to legacy 'diff' field")
					}
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := makeAgentTask(projectID, tt.taskStatus)
			taskID := task.ID

			taskRepo := &mockTaskRepository{
				getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
					return task, nil
				},
				getChildrenFn: func(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error) {
					return nil, 0, nil
				},
				getBreadcrumbsFn: func(ctx context.Context, id uuid.UUID) ([]ports.BreadcrumbItem, error) {
					return nil, nil
				},
				getHistoryFn: func(ctx context.Context, id uuid.UUID, limit int) ([]models.TaskHistory, error) {
					return nil, nil
				},
				updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
					updated := *task
					updated.Status = "in_review"
					return &updated, nil
				},
			}

			assertUpsert := tt.assertUpsert
			cfRepo := &mockCFRepository{
				listDefinitionsByProjectAndTypeFn: func(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
					return tt.defs, nil
				},
				getValuesByTaskIDFn: func(ctx context.Context, id uuid.UUID) ([]models.CustomFieldValue, error) {
					return nil, nil
				},
				upsertValuesFn: func(ctx context.Context, tx *sqlx.Tx, values []models.CustomFieldValue) error {
					if assertUpsert != nil {
						assertUpsert(t, values)
					}
					return nil
				},
			}

			svc := buildAgentService(taskRepo, cfRepo, &mockProjectRepository{})

			result, err := svc.SubmitForReview(apiCtx(), taskID, tt.reviewedCommit)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tt.errCode != "" {
					assertAgentValidationError(t, err, tt.errCode)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result == nil {
				t.Fatal("expected result, got nil")
			}
			if result.Status != "in_review" {
				t.Errorf("expected status in_review, got %q", result.Status)
			}
			_ = taskID // used above
		})
	}
}

// --- TestAgentService_CRDecision ---

func TestAgentService_CRDecision(t *testing.T) {
	projectID := uuid.New()
	crNotesDefID := uuid.New()

	crNotesDef := models.CustomFieldDefinition{
		ID: crNotesDefID, ProjectID: projectID, Name: "CR Notes", FieldType: "text", EntityType: "task",
	}

	tests := []struct {
		name       string
		decision   string
		crNotes    string
		taskStatus string
		crRound    int
		crLimit    int
		defs       []models.CustomFieldDefinition
		wantErr    bool
		errCode    string
		wantStatus string
	}{
		{
			name:       "WrongTaskStatus",
			decision:   "approved",
			taskStatus: "todo",
			crLimit:    5,
			wantErr:    true,
			errCode:    "INVALID_STATUS_TRANSITION",
		},
		{
			name:       "ChangesRequested_MissingCRNotesDef",
			decision:   "changes_requested",
			crNotes:    "fix this",
			taskStatus: "in_review",
			crRound:    0,
			crLimit:    5,
			defs:       []models.CustomFieldDefinition{},
			wantErr:    true,
			errCode:    "MISSING_CR_NOTES_FIELD",
		},
		{
			name:       "ChangesRequested_EmptyCRNotes",
			decision:   "changes_requested",
			crNotes:    "",
			taskStatus: "in_review",
			crRound:    0,
			crLimit:    5,
			defs:       []models.CustomFieldDefinition{crNotesDef},
			wantErr:    true,
			errCode:    "MISSING_CR_NOTES",
		},
		{
			name:       "ChangesRequested_CRRoundLimitExceeded",
			decision:   "changes_requested",
			crNotes:    "fix this",
			taskStatus: "in_review",
			crRound:    3,
			crLimit:    3,
			defs:       []models.CustomFieldDefinition{crNotesDef},
			wantErr:    true,
			errCode:    "CR_ROUND_LIMIT_EXCEEDED",
		},
		{
			name:       "ChangesRequested_NoLimit_CRLimitZero",
			decision:   "changes_requested",
			crNotes:    "fix this",
			taskStatus: "in_review",
			crRound:    100,
			crLimit:    0,
			defs:       []models.CustomFieldDefinition{crNotesDef},
			wantErr:    false,
			wantStatus: "changes_requested",
		},
		{
			name:       "ChangesRequested_HappyPath",
			decision:   "changes_requested",
			crNotes:    "please fix",
			taskStatus: "in_review",
			crRound:    1,
			crLimit:    5,
			defs:       []models.CustomFieldDefinition{crNotesDef},
			wantStatus: "changes_requested",
		},
		{
			name:       "Approved_HappyPath",
			decision:   "approved",
			crNotes:    "",
			taskStatus: "in_review",
			crRound:    1,
			crLimit:    5,
			defs:       []models.CustomFieldDefinition{crNotesDef},
			wantStatus: "approved",
		},
		{
			name:       "Approved_NoCRRoundBump",
			decision:   "approved",
			crNotes:    "",
			taskStatus: "in_review",
			crRound:    2,
			crLimit:    5,
			defs:       []models.CustomFieldDefinition{},
			wantStatus: "approved",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := makeAgentTask(projectID, tt.taskStatus)
			task.CRRound = tt.crRound

			taskRepo := &mockTaskRepository{
				getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
					return task, nil
				},
				getChildrenFn: func(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error) {
					return nil, 0, nil
				},
				getBreadcrumbsFn: func(ctx context.Context, id uuid.UUID) ([]ports.BreadcrumbItem, error) {
					return nil, nil
				},
				getHistoryFn: func(ctx context.Context, id uuid.UUID, limit int) ([]models.TaskHistory, error) {
					return nil, nil
				},
				updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
					updated := *task
					if req.Status != nil {
						updated.Status = *req.Status
					}
					// For changes_requested, CRRound should NOT auto-increment (done manually in service)
					if tt.decision == "changes_requested" && req.CRRound == nil {
						t.Error("expected CRRound in request for changes_requested")
					}
					if tt.decision == "approved" && req.CRRound != nil {
						t.Error("CRRound should NOT be set for approved")
					}
					return &updated, nil
				},
			}

			projRepo := &mockProjectRepository{
				getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Project, error) {
					return &models.Project{ID: id, Status: "active", CRRoundLimit: tt.crLimit}, nil
				},
			}

			cfRepo := &mockCFRepository{
				listDefinitionsByProjectAndTypeFn: func(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
					return tt.defs, nil
				},
				getValuesByTaskIDFn: func(ctx context.Context, id uuid.UUID) ([]models.CustomFieldValue, error) {
					return nil, nil
				},
			}

			svc := buildAgentService(taskRepo, cfRepo, projRepo)

			result, err := svc.CRDecision(apiCtx(), task.ID, tt.decision, tt.crNotes)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tt.errCode != "" {
					assertAgentValidationError(t, err, tt.errCode)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result == nil {
				t.Fatal("expected result, got nil")
			}
			if result.Status != tt.wantStatus {
				t.Errorf("expected status %q, got %q", tt.wantStatus, result.Status)
			}
		})
	}
}

// --- TestAgentService_MergeComplete ---

func TestAgentService_MergeComplete(t *testing.T) {
	projectID := uuid.New()
	mergeIssuesDefID := uuid.New()

	mergeIssuesDef := models.CustomFieldDefinition{
		ID: mergeIssuesDefID, ProjectID: projectID, Name: "Merge Issues", FieldType: "text", EntityType: "task",
	}

	tests := []struct {
		name        string
		outcome     string
		mergeIssues string
		taskStatus  string
		defs        []models.CustomFieldDefinition
		wantErr     bool
		errCode     string
		wantStatus  string
		wantCRRound *int // nil = don't check
	}{
		{
			name:       "WrongTaskStatus",
			outcome:    "done",
			taskStatus: "in_review",
			wantErr:    true,
			errCode:    "INVALID_STATUS_TRANSITION",
		},
		{
			name:        "BlockedConflicts_MissingMergeIssuesDef",
			outcome:     "blocked_conflicts",
			mergeIssues: "conflict in file.go",
			taskStatus:  "approved",
			defs:        []models.CustomFieldDefinition{},
			wantErr:     true,
			errCode:     "MISSING_MERGE_ISSUES_FIELD",
		},
		{
			name:        "BlockedTests_EmptyMergeIssues",
			outcome:     "blocked_tests",
			mergeIssues: "",
			taskStatus:  "approved",
			defs:        []models.CustomFieldDefinition{mergeIssuesDef},
			wantErr:     true,
			errCode:     "MISSING_MERGE_ISSUES",
		},
		{
			name:       "Done_HappyPath",
			outcome:    "done",
			taskStatus: "approved",
			defs:       []models.CustomFieldDefinition{},
			wantStatus: "done",
		},
		{
			name:        "BlockedTests_HappyPath",
			outcome:     "blocked_tests",
			mergeIssues: "TestFoo failed",
			taskStatus:  "approved",
			defs:        []models.CustomFieldDefinition{mergeIssuesDef},
			wantStatus:  "changes_requested",
		},
		{
			name:        "BlockedConflicts_IncrementsRound",
			outcome:     "blocked_conflicts",
			mergeIssues: "conflict in file.go",
			taskStatus:  "approved",
			defs:        []models.CustomFieldDefinition{mergeIssuesDef},
			wantStatus:  "changes_requested",
			wantCRRound: func() *int { v := 1; return &v }(),
		},
		{
			name:        "BlockedTamper_StatusInReview",
			outcome:     "blocked_tamper",
			mergeIssues: "tampered file",
			taskStatus:  "approved",
			defs:        []models.CustomFieldDefinition{mergeIssuesDef},
			wantStatus:  "in_review",
		},
		{
			name:        "BlockedPush_NoStatusUpdate",
			outcome:     "blocked_push",
			mergeIssues: "push rejected",
			taskStatus:  "approved",
			defs:        []models.CustomFieldDefinition{mergeIssuesDef},
			wantStatus:  "approved", // status stays approved
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := makeAgentTask(projectID, tt.taskStatus)

			updateCalled := false
			taskRepo := &mockTaskRepository{
				getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
					return task, nil
				},
				getChildrenFn: func(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error) {
					return nil, 0, nil
				},
				getBreadcrumbsFn: func(ctx context.Context, id uuid.UUID) ([]ports.BreadcrumbItem, error) {
					return nil, nil
				},
				getHistoryFn: func(ctx context.Context, id uuid.UUID, limit int) ([]models.TaskHistory, error) {
					return nil, nil
				},
				updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
					updateCalled = true
					updated := *task
					if req.Status != nil {
						updated.Status = *req.Status
					}
					if tt.wantCRRound != nil {
						if req.CRRound == nil || *req.CRRound != *tt.wantCRRound {
							t.Errorf("expected CRRound=%d, got %v", *tt.wantCRRound, req.CRRound)
						}
					}
					return &updated, nil
				},
			}

			cfRepo := &mockCFRepository{
				listDefinitionsByProjectAndTypeFn: func(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
					return tt.defs, nil
				},
				getValuesByTaskIDFn: func(ctx context.Context, id uuid.UUID) ([]models.CustomFieldValue, error) {
					return nil, nil
				},
			}

			svc := buildAgentService(taskRepo, cfRepo, &mockProjectRepository{})

			result, err := svc.MergeComplete(apiCtx(), task.ID, tt.outcome, tt.mergeIssues)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tt.errCode != "" {
					assertAgentValidationError(t, err, tt.errCode)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result == nil {
				t.Fatal("expected result, got nil")
			}
			if result.Status != tt.wantStatus {
				t.Errorf("expected status %q, got %q", tt.wantStatus, result.Status)
			}
			// blocked_push: UpdateWithHistory should NOT be called
			if tt.outcome == "blocked_push" && updateCalled {
				t.Error("blocked_push: UpdateWithHistory should NOT be called")
			}
		})
	}
}

// --- Auto time-window tests for CRDecision and MergeComplete ---

// buildAgentServiceWithTimeEntry builds an AgentService with a timeEntryRepo mock for auto-window tests.
func buildAgentServiceWithTimeEntry(taskRepo ports.TaskRepository, cfRepo ports.CustomFieldRepository, projRepo ports.ProjectRepository, teRepo ports.TaskTimeEntryRepository) *AgentService {
	svc := NewAgentService(taskRepo, cfRepo, projRepo, &mockTaskDependencyRepository{}, nil, nil, teRepo)
	svc.beginTxFn = func(ctx context.Context) (*sqlx.Tx, error) {
		return nil, nil
	}
	return svc
}

// mockTaskRepoWithStatusEntry extends mockTaskRepository with configurable GetLastStatusEntry.
type mockTaskRepoWithStatusEntry struct {
	*mockTaskRepository
	lastStatusEntry *time.Time
}

func (m *mockTaskRepoWithStatusEntry) GetLastStatusEntry(ctx context.Context, taskID uuid.UUID, status string) (*time.Time, error) {
	if m.lastStatusEntry == nil {
		return nil, domain.ErrNotFound
	}
	return m.lastStatusEntry, nil
}

// TestCRDecision_approved_records_auto_cr_window verifies that CRDecision with approved records an auto_cr window.
func TestCRDecision_approved_records_auto_cr_window(t *testing.T) {
	projectID := uuid.New()
	startedAt := time.Now().UTC().Add(-10 * time.Minute)
	task := makeAgentTask(projectID, "in_review")

	taskRepo := &mockTaskRepoWithStatusEntry{
		mockTaskRepository: &mockTaskRepository{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
				return task, nil
			},
			getChildrenFn: func(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error) {
				return nil, 0, nil
			},
			getBreadcrumbsFn: func(ctx context.Context, id uuid.UUID) ([]ports.BreadcrumbItem, error) {
				return nil, nil
			},
			getHistoryFn: func(ctx context.Context, id uuid.UUID, limit int) ([]models.TaskHistory, error) {
				return nil, nil
			},
			updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
				updated := *task
				if req.Status != nil {
					updated.Status = *req.Status
				}
				return &updated, nil
			},
		},
		lastStatusEntry: &startedAt,
	}

	projRepo := &mockProjectRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Project, error) {
			return &models.Project{ID: id, Status: "active", CRRoundLimit: 5}, nil
		},
	}
	cfRepo := &mockCFRepository{
		listDefinitionsByProjectAndTypeFn: func(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
			return []models.CustomFieldDefinition{}, nil
		},
		getValuesByTaskIDFn: func(ctx context.Context, id uuid.UUID) ([]models.CustomFieldValue, error) {
			return nil, nil
		},
	}

	var capturedSource models.TimeEntrySource
	writeCount := 0
	teRepo := &mockTimeEntryRepo{
		createAutoEntryIfNotExists: func(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
			writeCount++
			capturedSource = entry.Source
			return true, nil
		},
	}

	svc := buildAgentServiceWithTimeEntry(taskRepo, cfRepo, projRepo, teRepo)
	_, err := svc.CRDecision(apiCtx(), task.ID, "approved", "")
	if err != nil {
		t.Fatalf("CRDecision() error: %v", err)
	}
	if writeCount != 1 {
		t.Errorf("expected 1 auto-window write, got %d", writeCount)
	}
	if capturedSource != models.TimeEntrySourceAutoCR {
		t.Errorf("expected source auto_cr, got %q", capturedSource)
	}
}

// TestCRDecision_changesRequested_records_auto_cr_window verifies auto_cr is recorded for changes_requested decision.
func TestCRDecision_changesRequested_records_auto_cr_window(t *testing.T) {
	projectID := uuid.New()
	crNotesDefID := uuid.New()
	startedAt := time.Now().UTC().Add(-10 * time.Minute)
	task := makeAgentTask(projectID, "in_review")
	task.CRRound = 1

	crNotesDef := models.CustomFieldDefinition{
		ID: crNotesDefID, ProjectID: projectID, Name: "CR Notes", FieldType: "text", EntityType: "task",
	}

	taskRepo := &mockTaskRepoWithStatusEntry{
		mockTaskRepository: &mockTaskRepository{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
				return task, nil
			},
			getChildrenFn: func(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error) {
				return nil, 0, nil
			},
			getBreadcrumbsFn: func(ctx context.Context, id uuid.UUID) ([]ports.BreadcrumbItem, error) {
				return nil, nil
			},
			getHistoryFn: func(ctx context.Context, id uuid.UUID, limit int) ([]models.TaskHistory, error) {
				return nil, nil
			},
			updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
				updated := *task
				if req.Status != nil {
					updated.Status = *req.Status
				}
				return &updated, nil
			},
		},
		lastStatusEntry: &startedAt,
	}

	projRepo := &mockProjectRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Project, error) {
			return &models.Project{ID: id, Status: "active", CRRoundLimit: 5}, nil
		},
	}
	cfRepo := &mockCFRepository{
		listDefinitionsByProjectAndTypeFn: func(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
			return []models.CustomFieldDefinition{crNotesDef}, nil
		},
		getValuesByTaskIDFn: func(ctx context.Context, id uuid.UUID) ([]models.CustomFieldValue, error) {
			return nil, nil
		},
	}

	var capturedSource models.TimeEntrySource
	writeCount := 0
	teRepo := &mockTimeEntryRepo{
		createAutoEntryIfNotExists: func(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
			writeCount++
			capturedSource = entry.Source
			return true, nil
		},
	}

	svc := buildAgentServiceWithTimeEntry(taskRepo, cfRepo, projRepo, teRepo)
	_, err := svc.CRDecision(apiCtx(), task.ID, "changes_requested", "fix the tests")
	if err != nil {
		t.Fatalf("CRDecision() error: %v", err)
	}
	if writeCount != 1 {
		t.Errorf("expected 1 auto-window write, got %d", writeCount)
	}
	if capturedSource != models.TimeEntrySourceAutoCR {
		t.Errorf("expected source auto_cr, got %q", capturedSource)
	}
}

// TestMergeComplete_done_records_auto_merge_window verifies auto_merge is recorded when outcome=done.
func TestMergeComplete_done_records_auto_merge_window(t *testing.T) {
	projectID := uuid.New()
	startedAt := time.Now().UTC().Add(-10 * time.Minute)
	task := makeAgentTask(projectID, "approved")

	taskRepo := &mockTaskRepoWithStatusEntry{
		mockTaskRepository: &mockTaskRepository{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
				return task, nil
			},
			getChildrenFn: func(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error) {
				return nil, 0, nil
			},
			getBreadcrumbsFn: func(ctx context.Context, id uuid.UUID) ([]ports.BreadcrumbItem, error) {
				return nil, nil
			},
			getHistoryFn: func(ctx context.Context, id uuid.UUID, limit int) ([]models.TaskHistory, error) {
				return nil, nil
			},
			updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
				updated := *task
				if req.Status != nil {
					updated.Status = *req.Status
				}
				return &updated, nil
			},
		},
		lastStatusEntry: &startedAt,
	}

	cfRepo := &mockCFRepository{
		listDefinitionsByProjectAndTypeFn: func(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
			return nil, nil
		},
		getValuesByTaskIDFn: func(ctx context.Context, id uuid.UUID) ([]models.CustomFieldValue, error) {
			return nil, nil
		},
	}

	var capturedSource models.TimeEntrySource
	writeCount := 0
	teRepo := &mockTimeEntryRepo{
		createAutoEntryIfNotExists: func(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
			writeCount++
			capturedSource = entry.Source
			return true, nil
		},
	}

	svc := buildAgentServiceWithTimeEntry(taskRepo, cfRepo, &mockProjectRepository{}, teRepo)
	_, err := svc.MergeComplete(apiCtx(), task.ID, "done", "")
	if err != nil {
		t.Fatalf("MergeComplete() error: %v", err)
	}
	if writeCount != 1 {
		t.Errorf("expected 1 auto-window write, got %d", writeCount)
	}
	if capturedSource != models.TimeEntrySourceAutoMerge {
		t.Errorf("expected source auto_merge, got %q", capturedSource)
	}
}

// TestMergeComplete_blockedPush_does_NOT_record_window verifies no auto-window is recorded for blocked_push.
func TestMergeComplete_blockedPush_does_NOT_record_window(t *testing.T) {
	projectID := uuid.New()
	startedAt := time.Now().UTC().Add(-10 * time.Minute)
	task := makeAgentTask(projectID, "approved")
	mergeIssuesDefID := uuid.New()
	mergeIssuesDef := models.CustomFieldDefinition{
		ID: mergeIssuesDefID, ProjectID: projectID, Name: "Merge Issues", FieldType: "text", EntityType: "task",
	}

	taskRepo := &mockTaskRepoWithStatusEntry{
		mockTaskRepository: &mockTaskRepository{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
				return task, nil
			},
			getChildrenFn: func(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error) {
				return nil, 0, nil
			},
			getBreadcrumbsFn: func(ctx context.Context, id uuid.UUID) ([]ports.BreadcrumbItem, error) {
				return nil, nil
			},
			getHistoryFn: func(ctx context.Context, id uuid.UUID, limit int) ([]models.TaskHistory, error) {
				return nil, nil
			},
			// UpdateWithHistory should NOT be called for blocked_push
			updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
				t.Error("UpdateWithHistory should NOT be called for blocked_push")
				return nil, nil
			},
		},
		lastStatusEntry: &startedAt,
	}

	cfRepo := &mockCFRepository{
		listDefinitionsByProjectAndTypeFn: func(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
			return []models.CustomFieldDefinition{mergeIssuesDef}, nil
		},
		getValuesByTaskIDFn: func(ctx context.Context, id uuid.UUID) ([]models.CustomFieldValue, error) {
			return nil, nil
		},
	}

	writeCount := 0
	teRepo := &mockTimeEntryRepo{
		createAutoEntryIfNotExists: func(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
			writeCount++
			return true, nil
		},
	}

	svc := buildAgentServiceWithTimeEntry(taskRepo, cfRepo, &mockProjectRepository{}, teRepo)
	_, err := svc.MergeComplete(apiCtx(), task.ID, "blocked_push", "push rejected")
	if err != nil {
		t.Fatalf("MergeComplete() error: %v", err)
	}
	if writeCount != 0 {
		t.Errorf("expected NO auto-window write for blocked_push, got %d write(s)", writeCount)
	}
}

// TestCRDecision_Idempotent_NoDoubleAutoWindow verifies that calling CRDecision("approved") a second time
// (after the task is already approved) fails with INVALID_STATUS_TRANSITION and no second auto-window is written.
func TestCRDecision_Idempotent_NoDoubleAutoWindow(t *testing.T) {
	projectID := uuid.New()
	startedAt := time.Now().UTC().Add(-10 * time.Minute)

	// Task starts in_review; after first call the mock returns approved.
	callCount := 0
	task := makeAgentTask(projectID, "in_review")
	approvedTask := makeAgentTask(projectID, "approved")
	approvedTask.ID = task.ID

	taskRepo := &mockTaskRepoWithStatusEntry{
		mockTaskRepository: &mockTaskRepository{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
				callCount++
				if callCount == 1 {
					return task, nil
				}
				// Second call: task is now approved (already processed)
				return approvedTask, nil
			},
			getChildrenFn: func(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error) {
				return nil, 0, nil
			},
			getBreadcrumbsFn: func(ctx context.Context, id uuid.UUID) ([]ports.BreadcrumbItem, error) {
				return nil, nil
			},
			getHistoryFn: func(ctx context.Context, id uuid.UUID, limit int) ([]models.TaskHistory, error) {
				return nil, nil
			},
			updateWithHistoryFn: func(ctx context.Context, id uuid.UUID, req ports.UpdateTaskRequest, history []models.TaskHistory) (*models.Task, error) {
				updated := *task
				if req.Status != nil {
					updated.Status = *req.Status
				}
				return &updated, nil
			},
		},
		lastStatusEntry: &startedAt,
	}

	cfRepo := &mockCFRepository{
		listDefinitionsByProjectAndTypeFn: func(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
			return nil, nil
		},
		getValuesByTaskIDFn: func(ctx context.Context, id uuid.UUID) ([]models.CustomFieldValue, error) {
			return nil, nil
		},
	}
	projRepo := &mockProjectRepository{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Project, error) {
			return &models.Project{ID: id, Status: "active", CRRoundLimit: 5}, nil
		},
	}

	writeCount := 0
	teRepo := &mockTimeEntryRepo{
		createAutoEntryIfNotExists: func(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
			writeCount++
			return true, nil
		},
	}

	svc := buildAgentServiceWithTimeEntry(taskRepo, cfRepo, projRepo, teRepo)

	// First call: succeeds, records one auto-window
	_, err := svc.CRDecision(apiCtx(), task.ID, "approved", "")
	if err != nil {
		t.Fatalf("first CRDecision() error: %v", err)
	}
	if writeCount != 1 {
		t.Errorf("first call: expected 1 auto-window write, got %d", writeCount)
	}

	// Second call: task is now approved — must fail INVALID_STATUS_TRANSITION
	_, err = svc.CRDecision(apiCtx(), task.ID, "approved", "")
	assertAgentValidationError(t, err, "INVALID_STATUS_TRANSITION")

	// No additional auto-window must have been written
	if writeCount != 1 {
		t.Errorf("second call: expected still 1 auto-window write total, got %d", writeCount)
	}
}

// TestMergeComplete_BlockedPush_NoAutoWindow verifies that blocked_push outcome records zero auto windows.
// This is an alias/companion to TestMergeComplete_blockedPush_does_NOT_record_window for naming consistency.
func TestMergeComplete_BlockedPush_NoAutoWindow(t *testing.T) {
	projectID := uuid.New()
	startedAt := time.Now().UTC().Add(-5 * time.Minute)
	task := makeAgentTask(projectID, "approved")
	mergeIssuesDefID := uuid.New()
	mergeIssuesDef := models.CustomFieldDefinition{
		ID: mergeIssuesDefID, ProjectID: projectID, Name: "Merge Issues", FieldType: "text", EntityType: "task",
	}

	taskRepo := &mockTaskRepoWithStatusEntry{
		mockTaskRepository: &mockTaskRepository{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
				return task, nil
			},
			getChildrenFn: func(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error) {
				return nil, 0, nil
			},
			getBreadcrumbsFn: func(ctx context.Context, id uuid.UUID) ([]ports.BreadcrumbItem, error) {
				return nil, nil
			},
			getHistoryFn: func(ctx context.Context, id uuid.UUID, limit int) ([]models.TaskHistory, error) {
				return nil, nil
			},
		},
		lastStatusEntry: &startedAt,
	}

	cfRepo := &mockCFRepository{
		listDefinitionsByProjectAndTypeFn: func(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
			return []models.CustomFieldDefinition{mergeIssuesDef}, nil
		},
		getValuesByTaskIDFn: func(ctx context.Context, id uuid.UUID) ([]models.CustomFieldValue, error) {
			return nil, nil
		},
	}

	writeCount := 0
	teRepo := &mockTimeEntryRepo{
		createAutoEntryIfNotExists: func(ctx context.Context, entry *models.TaskTimeEntry) (bool, error) {
			writeCount++
			return true, nil
		},
	}

	svc := buildAgentServiceWithTimeEntry(taskRepo, cfRepo, &mockProjectRepository{}, teRepo)
	_, err := svc.MergeComplete(apiCtx(), task.ID, "blocked_push", "push rejected by CI")
	if err != nil {
		t.Fatalf("MergeComplete() error: %v", err)
	}
	if writeCount != 0 {
		t.Errorf("expected 0 auto-window writes for blocked_push, got %d", writeCount)
	}
}

// --- TestAgentService_NextTask ---

func TestAgentService_NextTask(t *testing.T) {
	projectID := uuid.New()

	urgentTodo := func() models.Task {
		t := *makeAgentTask(projectID, "todo")
		t.Priority = "urgent"
		t.CreatedAt = time.Now().Add(-2 * time.Hour)
		return t
	}()
	mediumTodo := func() models.Task {
		t := *makeAgentTask(projectID, "todo")
		t.Priority = "medium"
		t.CreatedAt = time.Now().Add(-1 * time.Hour)
		return t
	}()
	blockedTodo := func() models.Task {
		t := *makeAgentTask(projectID, "todo")
		t.Priority = "urgent"
		return t
	}()
	inReviewTask := func() models.Task {
		t := *makeAgentTask(projectID, "in_review")
		t.UpdatedAt = time.Now().Add(-1 * time.Hour)
		return t
	}()
	approvedTask := func() models.Task {
		t := *makeAgentTask(projectID, "approved")
		t.UpdatedAt = time.Now().Add(-1 * time.Hour)
		return t
	}()

	tests := []struct {
		name       string
		role       string
		tasks      []models.Task
		blockedMap map[uuid.UUID]bool
		wantErr    bool
		errCode    string
		wantNil    bool
		wantTask   *models.Task
		wantFilter func(t *testing.T, filter ports.TaskFilter) // optional filter assertion
	}{
		{
			name:    "InvalidRole",
			role:    "boss",
			tasks:   nil,
			wantErr: true,
			errCode: "INVALID_CONTEXT",
		},
		{
			name:    "Dev_EmptyQueue_ReturnsNil",
			role:    "dev",
			tasks:   []models.Task{},
			wantNil: true,
			wantFilter: func(t *testing.T, filter ports.TaskFilter) {
				expected := []string{"todo", "changes_requested"}
				if len(filter.Statuses) != len(expected) {
					t.Errorf("dev role: expected Statuses=%v, got %v", expected, filter.Statuses)
					return
				}
				for i, s := range expected {
					if filter.Statuses[i] != s {
						t.Errorf("dev role: expected Statuses[%d]=%q, got %q", i, s, filter.Statuses[i])
					}
				}
				if filter.Status != "" {
					t.Errorf("dev role: expected Status to be empty, got %q", filter.Status)
				}
			},
		},
		{
			name:       "Dev_RespectsBlockedFilter",
			role:       "dev",
			tasks:      []models.Task{blockedTodo, mediumTodo},
			blockedMap: map[uuid.UUID]bool{blockedTodo.ID: true},
			wantTask:   &mediumTodo,
		},
		{
			name:     "Dev_RespectsPriorityOrder",
			role:     "dev",
			tasks:    []models.Task{mediumTodo, urgentTodo},
			wantTask: &urgentTodo,
		},
		{
			name:     "CR_ReturnsOldestInReview",
			role:     "cr",
			tasks:    []models.Task{inReviewTask},
			wantTask: &inReviewTask,
		},
		{
			name:     "Merge_ReturnsOldestApproved",
			role:     "merge",
			tasks:    []models.Task{approvedTask},
			wantTask: &approvedTask,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bm := tt.blockedMap
			if bm == nil {
				bm = map[uuid.UUID]bool{}
			}
			taskRepo := &mockTaskRepository{
				listFn: func(ctx context.Context, filter ports.TaskFilter) ([]models.Task, map[uuid.UUID]bool, int, error) {
					if tt.wantFilter != nil {
						tt.wantFilter(t, filter)
					}
					return tt.tasks, bm, len(tt.tasks), nil
				},
				getChildrenFn: func(ctx context.Context, parentID uuid.UUID) ([]models.Task, int, error) {
					return nil, 0, nil
				},
				getBreadcrumbsFn: func(ctx context.Context, id uuid.UUID) ([]ports.BreadcrumbItem, error) {
					return nil, nil
				},
				getHistoryFn: func(ctx context.Context, id uuid.UUID, limit int) ([]models.TaskHistory, error) {
					return nil, nil
				},
				getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
					for _, task := range tt.tasks {
						if task.ID == id {
							return &task, nil
						}
					}
					return nil, domain.ErrNotFound
				},
			}

			cfRepo := &mockCFRepository{
				getValuesByTaskIDFn: func(ctx context.Context, id uuid.UUID) ([]models.CustomFieldValue, error) {
					return nil, nil
				},
			}

			svc := buildAgentService(taskRepo, cfRepo, &mockProjectRepository{})

			result, err := svc.NextTask(apiCtx(), projectID, tt.role)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tt.errCode != "" {
					assertAgentValidationError(t, err, tt.errCode)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantNil {
				if result != nil {
					t.Errorf("expected nil result, got task %v", result.ID)
				}
				return
			}
			if result == nil {
				t.Fatal("expected result, got nil")
			}
			if tt.wantTask != nil && result.ID != tt.wantTask.ID {
				t.Errorf("expected task ID %v, got %v", tt.wantTask.ID, result.ID)
			}
		})
	}
}

// --- TestAgentService_GetStatus ---

func TestAgentService_GetStatus(t *testing.T) {
	projectID := uuid.New()

	tests := []struct {
		name    string
		task    *models.Task
		wantErr bool
	}{
		{
			name:    "NotFound",
			task:    nil,
			wantErr: true,
		},
		{
			name: "HappyPath",
			task: makeAgentTask(projectID, "in_review"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			taskRepo := &mockTaskRepository{
				getByIDFn: func(ctx context.Context, id uuid.UUID) (*models.Task, error) {
					if tt.task == nil {
						return nil, domain.ErrNotFound
					}
					return tt.task, nil
				},
			}
			svc := buildAgentService(taskRepo, &mockCFRepository{}, &mockProjectRepository{})

			var taskID uuid.UUID
			if tt.task != nil {
				taskID = tt.task.ID
			} else {
				taskID = uuid.New()
			}

			result, err := svc.GetStatus(apiCtx(), taskID)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.task == nil {
				t.Fatal("test misconfigured: task is nil for non-error case")
			}
			if result == nil {
				t.Fatal("expected result, got nil")
			}
			if result.Status != tt.task.Status {
				t.Errorf("expected status %q, got %q", tt.task.Status, result.Status)
			}
			if result.TaskID != tt.task.ID {
				t.Errorf("expected task_id %v, got %v", tt.task.ID, result.TaskID)
			}
		})
	}
}
