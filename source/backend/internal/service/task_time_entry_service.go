package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
	"taskboard/internal/middleware"
)

// maxDurationMinutes is the upper bound for manual time entries (1 week = 10080 minutes).
const maxDurationMinutes = 10080

// TaskTimeEntryService handles business logic for task time tracking.
type TaskTimeEntryService struct {
	repo     ports.TaskTimeEntryRepository
	taskRepo ports.TaskRepository
}

// NewTaskTimeEntryService creates a new TaskTimeEntryService.
func NewTaskTimeEntryService(repo ports.TaskTimeEntryRepository, taskRepo ports.TaskRepository) *TaskTimeEntryService {
	return &TaskTimeEntryService{repo: repo, taskRepo: taskRepo}
}

// AddManualEntry creates a manual time entry for a task.
// Validates duration > 0 and task existence. Logs a task_history row (best-effort).
func (s *TaskTimeEntryService) AddManualEntry(ctx context.Context, taskID uuid.UUID, durationMinutes int, note string) (*models.TaskTimeEntry, error) {
	if durationMinutes <= 0 {
		return nil, fmt.Errorf("%w: duration_minutes must be > 0", domain.ErrConflict)
	}
	if durationMinutes > maxDurationMinutes {
		return nil, fmt.Errorf("%w: duration_minutes must be <= %d (1 week)", domain.ErrConflict, maxDurationMinutes)
	}

	// Validate task exists and enforce project isolation for project-scoped tokens.
	task, err := s.taskRepo.GetByID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if err := checkProjectAccess(ctx, task.ProjectID); err != nil {
		return nil, err
	}

	changedBy := middleware.GetChangedBy(ctx)
	if changedBy != "user" && changedBy != "api" {
		changedBy = "api"
	}

	entry := &models.TaskTimeEntry{
		ID:              uuid.New(),
		TaskID:          taskID,
		DurationMinutes: durationMinutes,
		Note:            note,
		Source:          models.TimeEntrySourceManual,
		CreatedBy:       changedBy,
		TokenID:         middleware.TokenIDFromContext(ctx),
	}

	if err := s.repo.Create(ctx, entry); err != nil {
		return nil, fmt.Errorf("create time entry: %w", err)
	}

	// Best-effort history log
	history := []models.TaskHistory{{
		TaskID:    taskID,
		FieldName: "time_entry",
		OldValue:  nil,
		NewValue:  strPtr(fmt.Sprintf("+%dmin", durationMinutes)),
		ChangedBy: changedBy,
	}}
	if err := s.taskRepo.CreateHistoryBatch(ctx, nil, history); err != nil {
		slog.WarnContext(ctx, "failed to log time entry history", "task_id", taskID, "error", err)
	}

	return entry, nil
}

// GetSummary returns the aggregated time summary for a task.
func (s *TaskTimeEntryService) GetSummary(ctx context.Context, taskID uuid.UUID) (*models.TaskTimeSummary, error) {
	task, err := s.taskRepo.GetByID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if err := checkProjectAccess(ctx, task.ProjectID); err != nil {
		return nil, err
	}

	entries, err := s.repo.ListByTask(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("list time entries: %w", err)
	}

	if entries == nil {
		entries = []models.TaskTimeEntry{}
	}
	total := 0
	for _, e := range entries {
		total += e.DurationMinutes
	}
	return &models.TaskTimeSummary{TotalMinutes: total, Entries: entries}, nil
}

// UpdateManualEntry updates duration_minutes and/or note on a manual entry.
// Nil pointer fields retain their existing values (partial update).
// Returns ErrInvalidOperation when entry is auto_*.
func (s *TaskTimeEntryService) UpdateManualEntry(ctx context.Context, id uuid.UUID, durationMinutes *int, note *string) (*models.TaskTimeEntry, error) {
	old, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	task, err := s.taskRepo.GetByID(ctx, old.TaskID)
	if err != nil {
		return nil, err
	}
	if err := checkProjectAccess(ctx, task.ProjectID); err != nil {
		return nil, err
	}

	// Merge: use existing values for fields not provided
	dur := old.DurationMinutes
	if durationMinutes != nil {
		dur = *durationMinutes
	}
	n := old.Note
	if note != nil {
		n = *note
	}

	if dur <= 0 {
		return nil, fmt.Errorf("%w: duration_minutes must be > 0", domain.ErrConflict)
	}
	if dur > maxDurationMinutes {
		return nil, fmt.Errorf("%w: duration_minutes must be <= %d (1 week)", domain.ErrConflict, maxDurationMinutes)
	}

	if err := s.repo.Update(ctx, id, dur, n); err != nil {
		return nil, err
	}

	changedBy := middleware.GetChangedBy(ctx)
	if changedBy != "user" && changedBy != "api" {
		changedBy = "api"
	}

	// Best-effort history log
	oldVal := fmt.Sprintf("%dmin", old.DurationMinutes)
	newVal := fmt.Sprintf("%dmin", dur)
	history := []models.TaskHistory{{
		TaskID:    old.TaskID,
		FieldName: "time_entry",
		OldValue:  strPtr(oldVal),
		NewValue:  strPtr(newVal),
		ChangedBy: changedBy,
	}}
	if err := s.taskRepo.CreateHistoryBatch(ctx, nil, history); err != nil {
		slog.WarnContext(ctx, "failed to log time entry update history", "entry_id", id, "error", err)
	}

	// Re-fetch to get updated entry
	updated, err := s.repo.GetByID(ctx, id)
	if err != nil {
		// Return a partial result if re-fetch fails (update succeeded)
		old.DurationMinutes = dur
		old.Note = n
		return old, nil
	}
	return updated, nil
}

// DeleteManualEntry removes a manual time entry.
// Returns ErrInvalidOperation when entry is auto_*.
func (s *TaskTimeEntryService) DeleteManualEntry(ctx context.Context, id uuid.UUID) error {
	entry, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}

	task, err := s.taskRepo.GetByID(ctx, entry.TaskID)
	if err != nil {
		return err
	}
	if err := checkProjectAccess(ctx, task.ProjectID); err != nil {
		return err
	}

	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}

	changedBy := middleware.GetChangedBy(ctx)
	if changedBy != "user" && changedBy != "api" {
		changedBy = "api"
	}

	// Best-effort history log
	oldVal := fmt.Sprintf("%dmin", entry.DurationMinutes)
	history := []models.TaskHistory{{
		TaskID:    entry.TaskID,
		FieldName: "time_entry",
		OldValue:  strPtr(oldVal),
		NewValue:  nil,
		ChangedBy: changedBy,
	}}
	if err := s.taskRepo.CreateHistoryBatch(ctx, nil, history); err != nil {
		slog.WarnContext(ctx, "failed to log time entry delete history", "entry_id", id, "error", err)
	}

	return nil
}

// sourceForStatus returns the TimeEntrySource for the status the task was IN
// when the auto-window closes. Returns "" for statuses that are not auto-tracked.
// This is a package-level helper so it can be used by task_service.go and agent_service.go
// in the same package without circular imports.
func sourceForStatus(status string) models.TimeEntrySource {
	switch status {
	case "in_progress":
		return models.TimeEntrySourceAutoDev
	case "in_review":
		return models.TimeEntrySourceAutoCR
	case "approved":
		return models.TimeEntrySourceAutoMerge
	default:
		return ""
	}
}

// recordAutoWindow is the canonical implementation of auto_* time-entry recording.
// Returns nil (no DB write) when:
//   - timeRepo is nil (time tracking disabled)
//   - sourceForStatus(fromStatus) == "" (status not auto-tracked)
//   - GetLastStatusEntry returns ErrNotFound (no prior status entry)
//   - window duration < 60s (sub-minute, skipped)
//
// Idempotency note: ended_at = time.Now(), so the partial unique index alone is NOT sufficient.
// Callers MUST gate on actual status change before invoking.
func recordAutoWindow(ctx context.Context, taskRepo ports.TaskRepository, timeRepo ports.TaskTimeEntryRepository, taskID uuid.UUID, fromStatus string) error {
	if timeRepo == nil {
		return nil
	}
	src := sourceForStatus(fromStatus)
	if src == "" {
		return nil
	}
	startedAt, err := taskRepo.GetLastStatusEntry(ctx, taskID, fromStatus)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		return fmt.Errorf("get last %s entry: %w", fromStatus, err)
	}
	endedAt := time.Now().UTC()
	windowSec := endedAt.Sub(*startedAt).Seconds()
	if windowSec < 60 {
		return nil
	}
	durationMin := int(math.Ceil(windowSec / 60.0))
	entry := &models.TaskTimeEntry{
		ID:              uuid.New(),
		TaskID:          taskID,
		DurationMinutes: durationMin,
		Note:            "",
		Source:          src,
		CreatedBy:       normalizeChangedBy(ctx),
		TokenID:         middleware.TokenIDFromContext(ctx),
		StartedAt:       startedAt,
		EndedAt:         &endedAt,
	}
	_, err = timeRepo.CreateAutoEntryIfNotExists(ctx, entry)
	return err
}

// RecordAutoWindow creates an auto_* time entry for a task that just left fromStatus.
// Looks up the last time the task entered fromStatus from task_history.
// Sub-minute windows are silently skipped.
// Idempotent: duplicate windows are rejected by the partial unique index.
// Returns nil without DB writes for statuses not mapped by sourceForStatus.
func (s *TaskTimeEntryService) RecordAutoWindow(ctx context.Context, taskID uuid.UUID, fromStatus string) error {
	return recordAutoWindow(ctx, s.taskRepo, s.repo, taskID, fromStatus)
}

// GetTimeMinutesByIDs returns a map of task_id → total_minutes for the given task IDs.
// Only tasks with at least one time entry are included in the result.
// Callers should treat missing keys as 0.
func (s *TaskTimeEntryService) GetTimeMinutesByIDs(ctx context.Context, taskIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	return s.repo.SumMinutesByTaskIDs(ctx, taskIDs)
}
