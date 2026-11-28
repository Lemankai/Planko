package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
	"taskboard/internal/middleware"
)

// LabelServicer defines the business logic interface for labels.
// Handlers depend on this interface, not the concrete struct.
type LabelServicer interface {
	Create(ctx context.Context, projectID uuid.UUID, name, color string) (*models.Label, error)
	ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.Label, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Label, error)
	Update(ctx context.Context, id uuid.UUID, name, color *string) (*models.Label, error)
	Delete(ctx context.Context, id uuid.UUID) error
	SetTaskLabels(ctx context.Context, taskID uuid.UUID, labelIDs []uuid.UUID) error
	GetLabelsByTaskIDs(ctx context.Context, taskIDs []uuid.UUID) (map[uuid.UUID][]models.Label, error)
	GetLabelsByTaskID(ctx context.Context, taskID uuid.UUID) ([]models.Label, error)
}

// LabelService implements LabelServicer.
type LabelService struct {
	repo        ports.LabelRepository
	taskRepo    ports.TaskRepository
	projectRepo ports.ProjectRepository
}

// NewLabelService creates a new LabelService backed by the given repositories.
func NewLabelService(repo ports.LabelRepository, taskRepo ports.TaskRepository, projectRepo ports.ProjectRepository) *LabelService {
	return &LabelService{repo: repo, taskRepo: taskRepo, projectRepo: projectRepo}
}

// checkProjectNotArchived returns ErrProjectArchived if the project is archived.
func (s *LabelService) checkProjectNotArchived(ctx context.Context, projectID uuid.UUID) error {
	p, err := s.projectRepo.GetByID(ctx, projectID)
	if err != nil {
		return err
	}
	if p.Status == "archived" {
		return domain.ErrProjectArchived
	}
	return nil
}

// Create builds a new label and persists it.
// Returns an error if name or color is empty.
func (s *LabelService) Create(ctx context.Context, projectID uuid.UUID, name, color string) (*models.Label, error) {
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	if color == "" {
		return nil, fmt.Errorf("color is required")
	}
	if err := checkProjectAccess(ctx, projectID); err != nil {
		return nil, err
	}
	if err := s.checkProjectNotArchived(ctx, projectID); err != nil {
		return nil, err
	}
	l := &models.Label{
		ID:        uuid.New(),
		ProjectID: projectID,
		Name:      name,
		Color:     color,
	}
	if err := s.repo.Create(ctx, l); err != nil {
		return nil, fmt.Errorf("create label: %w", err)
	}
	return l, nil
}

// ListByProject returns all labels for a project.
func (s *LabelService) ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.Label, error) {
	return s.repo.ListByProject(ctx, projectID)
}

// GetByID returns a single label by ID.
func (s *LabelService) GetByID(ctx context.Context, id uuid.UUID) (*models.Label, error) {
	return s.repo.GetByID(ctx, id)
}

// Update applies non-nil fields to the existing label and persists.
func (s *LabelService) Update(ctx context.Context, id uuid.UUID, name, color *string) (*models.Label, error) {
	l, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := checkProjectAccess(ctx, l.ProjectID); err != nil {
		return nil, err
	}
	if err := s.checkProjectNotArchived(ctx, l.ProjectID); err != nil {
		return nil, err
	}

	if name != nil {
		l.Name = *name
	}
	if color != nil {
		l.Color = *color
	}

	if err := s.repo.Update(ctx, l); err != nil {
		return nil, fmt.Errorf("update label: %w", err)
	}
	return l, nil
}

// Delete removes a label. DB cascade removes task_labels entries.
func (s *LabelService) Delete(ctx context.Context, id uuid.UUID) error {
	l, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := checkProjectAccess(ctx, l.ProjectID); err != nil {
		return err
	}
	if err := s.checkProjectNotArchived(ctx, l.ProjectID); err != nil {
		return err
	}
	return s.repo.Delete(ctx, id)
}

// SetTaskLabels replaces all labels on a task and records the change in task_history.
func (s *LabelService) SetTaskLabels(ctx context.Context, taskID uuid.UUID, labelIDs []uuid.UUID) error {
	task, err := s.taskRepo.GetByID(ctx, taskID)
	if err != nil {
		return fmt.Errorf("set task labels get task: %w", err)
	}
	if err := s.checkProjectNotArchived(ctx, task.ProjectID); err != nil {
		return err
	}
	oldLabels, err := s.repo.GetLabelsByTaskID(ctx, taskID)
	if err != nil {
		return fmt.Errorf("set task labels get old: %w", err)
	}

	if err := s.repo.SetTaskLabels(ctx, taskID, labelIDs); err != nil {
		return fmt.Errorf("set task labels: %w", err)
	}

	newLabels, err := s.repo.GetLabelsByTaskID(ctx, taskID)
	if err != nil {
		return fmt.Errorf("set task labels get new: %w", err)
	}

	oldStr := labelsToString(oldLabels)
	newStr := labelsToString(newLabels)
	if oldStr == newStr {
		return nil
	}

	changedBy := middleware.GetChangedBy(ctx)
	if changedBy != "user" && changedBy != "api" {
		changedBy = "api"
	}

	entry := models.TaskHistory{
		TaskID:    taskID,
		FieldName: "labels",
		OldValue:  &oldStr,
		NewValue:  &newStr,
		ChangedBy: changedBy,
	}

	// Use a nil tx — history is written in a separate, non-atomic operation after labels committed.
	if err := s.taskRepo.CreateHistoryBatch(ctx, nil, []models.TaskHistory{entry}); err != nil {
		return fmt.Errorf("set task labels history: %w", err)
	}
	return nil
}

// GetLabelsByTaskIDs returns labels for multiple tasks, keyed by task ID.
func (s *LabelService) GetLabelsByTaskIDs(ctx context.Context, taskIDs []uuid.UUID) (map[uuid.UUID][]models.Label, error) {
	return s.repo.GetLabelsByTaskIDs(ctx, taskIDs)
}

// GetLabelsByTaskID returns all labels for a single task.
func (s *LabelService) GetLabelsByTaskID(ctx context.Context, taskID uuid.UUID) ([]models.Label, error) {
	return s.repo.GetLabelsByTaskID(ctx, taskID)
}

// labelsToString returns a sorted, comma-joined string of label names for diffing.
func labelsToString(labels []models.Label) string {
	names := make([]string, len(labels))
	for i, l := range labels {
		names[i] = l.Name
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}
