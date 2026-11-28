package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
	"taskboard/internal/middleware"
)

// validMilestoneStatuses is the allowed set of milestone status values (D-04).
var validMilestoneStatuses = map[string]bool{
	"planning":  true,
	"active":    true,
	"on_hold":   true,
	"closed":    true,
	"cancelled": true,
}

// MilestoneServicer defines the business logic interface for milestones.
// Handlers depend on this interface, not the concrete struct.
type MilestoneServicer interface {
	Create(ctx context.Context, projectID uuid.UUID, name, description string, dueDate *time.Time) (*models.MilestoneWithProgress, error)
	ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.MilestoneWithProgress, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.MilestoneWithProgress, error)
	GetDetail(ctx context.Context, id uuid.UUID) (*models.MilestoneDetail, error)
	Update(ctx context.Context, id uuid.UUID, req ports.UpdateMilestoneRequest) (*models.MilestoneWithProgress, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// MilestoneService implements MilestoneServicer.
type MilestoneService struct {
	repo        ports.MilestoneRepository
	projectRepo ports.ProjectRepository
	cfRepo      ports.CustomFieldRepository
}

// NewMilestoneService creates a new MilestoneService backed by the given repositories.
func NewMilestoneService(repo ports.MilestoneRepository, projectRepo ports.ProjectRepository, cfRepo ports.CustomFieldRepository) *MilestoneService {
	return &MilestoneService{repo: repo, projectRepo: projectRepo, cfRepo: cfRepo}
}

// checkProjectNotArchived returns ErrProjectArchived if the project is archived.
func (s *MilestoneService) checkProjectNotArchived(ctx context.Context, projectID uuid.UUID) error {
	p, err := s.projectRepo.GetByID(ctx, projectID)
	if err != nil {
		return err
	}
	if p.Status == "archived" {
		return domain.ErrProjectArchived
	}
	return nil
}

// Create builds a new milestone and persists it. Returns MilestoneWithProgress with TaskCount=0, CompletedTaskCount=0.
func (s *MilestoneService) Create(ctx context.Context, projectID uuid.UUID, name, description string, dueDate *time.Time) (*models.MilestoneWithProgress, error) {
	if err := checkProjectAccess(ctx, projectID); err != nil {
		return nil, err
	}
	if err := s.checkProjectNotArchived(ctx, projectID); err != nil {
		return nil, err
	}
	m := &models.Milestone{
		ID:          uuid.New(),
		ProjectID:   projectID,
		Name:        name,
		Description: description,
		Status:      "planning", // D-01: new milestones start in planning
		DueDate:     dueDate,
		SortOrder:   0,
	}
	if err := s.repo.Create(ctx, m); err != nil {
		return nil, fmt.Errorf("create milestone: %w", err)
	}
	return &models.MilestoneWithProgress{Milestone: *m, TaskCount: 0, CompletedTaskCount: 0}, nil
}

// ListByProject returns all milestones for a project with task progress counts.
func (s *MilestoneService) ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.MilestoneWithProgress, error) {
	return s.repo.ListByProjectWithProgress(ctx, projectID)
}

// GetByID returns a single milestone with task progress counts.
func (s *MilestoneService) GetByID(ctx context.Context, id uuid.UUID) (*models.MilestoneWithProgress, error) {
	return s.repo.GetByIDWithProgress(ctx, id)
}

// GetDetail returns a MilestoneDetail with task progress counts and custom field values.
func (s *MilestoneService) GetDetail(ctx context.Context, id uuid.UUID) (*models.MilestoneDetail, error) {
	m, err := s.repo.GetByIDWithProgress(ctx, id)
	if err != nil {
		return nil, err
	}
	cfValues, err := s.cfRepo.GetValuesByMilestoneID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get milestone custom field values: %w", err)
	}
	if cfValues == nil {
		cfValues = []models.MilestoneCFValue{}
	}
	return &models.MilestoneDetail{MilestoneWithProgress: *m, CustomFields: cfValues}, nil
}

// Update applies non-nil fields from req to the existing milestone, logs history, and persists atomically.
// Returns ErrConflict-wrapped error for invalid status values.
// Returns existing milestone (no DB write) when no fields changed.
func (s *MilestoneService) Update(ctx context.Context, id uuid.UUID, req ports.UpdateMilestoneRequest) (*models.MilestoneWithProgress, error) {
	old, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := checkProjectAccess(ctx, old.ProjectID); err != nil {
		return nil, err
	}
	if err := s.checkProjectNotArchived(ctx, old.ProjectID); err != nil {
		return nil, err
	}

	// Validate status (D-04): reject anything not in the 5-value set with ErrConflict wrap.
	if req.Status != nil && !validMilestoneStatuses[*req.Status] {
		return nil, fmt.Errorf("%w: invalid status %q", domain.ErrConflict, *req.Status)
	}

	changes := diffMilestone(old, req)
	if len(changes) == 0 {
		// No-op; return current state with progress.
		return s.repo.GetByIDWithProgress(ctx, id)
	}

	changedBy := middleware.GetChangedBy(ctx)
	if changedBy != "user" && changedBy != "api" {
		changedBy = "api"
	}
	for i := range changes {
		changes[i].MilestoneID = id
		changes[i].ChangedBy = changedBy
	}

	return s.repo.UpdateWithHistory(ctx, id, req, changes)
}

// Delete removes a milestone. DB cascade sets milestone_id=NULL on tasks.
func (s *MilestoneService) Delete(ctx context.Context, id uuid.UUID) error {
	m, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := checkProjectAccess(ctx, m.ProjectID); err != nil {
		return err
	}
	if err := s.checkProjectNotArchived(ctx, m.ProjectID); err != nil {
		return err
	}
	return s.repo.Delete(ctx, id)
}

// diffMilestone computes field-level changes between old milestone state and an update request.
// Mirrors diffTask from task_service.go.
func diffMilestone(old *models.Milestone, req ports.UpdateMilestoneRequest) []models.MilestoneHistory {
	var changes []models.MilestoneHistory

	if req.Name != nil && *req.Name != old.Name {
		changes = append(changes, models.MilestoneHistory{FieldName: "name", OldValue: strPtrMS(old.Name), NewValue: strPtrMS(*req.Name)})
	}
	if req.Description != nil && *req.Description != old.Description {
		changes = append(changes, models.MilestoneHistory{FieldName: "description", OldValue: strPtrMS(old.Description), NewValue: strPtrMS(*req.Description)})
	}
	if req.Status != nil && *req.Status != old.Status {
		changes = append(changes, models.MilestoneHistory{FieldName: "status", OldValue: strPtrMS(old.Status), NewValue: strPtrMS(*req.Status)})
	}
	if req.DueDate != nil {
		oldStr := timePtrToString(old.DueDate)
		newStr := timePtrToString(*req.DueDate)
		if oldStr != newStr {
			changes = append(changes, models.MilestoneHistory{FieldName: "due_date", OldValue: strPtrMS(oldStr), NewValue: strPtrMS(newStr)})
		}
	}
	if req.SortOrder != nil && *req.SortOrder != old.SortOrder {
		changes = append(changes, models.MilestoneHistory{
			FieldName: "sort_order",
			OldValue:  strPtrMS(fmt.Sprintf("%d", old.SortOrder)),
			NewValue:  strPtrMS(fmt.Sprintf("%d", *req.SortOrder)),
		})
	}
	if req.Criteria != nil {
		oldStr := string(old.Criteria)
		if oldStr == "" {
			oldStr = "[]"
		}
		newStr := string(req.Criteria)
		if !jsonEqual(oldStr, newStr) {
			changes = append(changes, models.MilestoneHistory{FieldName: "criteria", OldValue: strPtrMS(oldStr), NewValue: strPtrMS(newStr)})
		}
	}

	return changes
}

func strPtrMS(s string) *string { return &s }

func timePtrToString(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
}

func jsonEqual(a, b string) bool {
	var av, bv interface{}
	if err := json.Unmarshal([]byte(a), &av); err != nil {
		return a == b
	}
	if err := json.Unmarshal([]byte(b), &bv); err != nil {
		return a == b
	}
	ab, _ := json.Marshal(av)
	bb, _ := json.Marshal(bv)
	return string(ab) == string(bb)
}
