package models

import (
	"time"

	"github.com/google/uuid"
)

// TimeEntrySource represents the origin of a time entry.
type TimeEntrySource string

const (
	// TimeEntrySourceManual is a time entry logged explicitly by a user or agent.
	TimeEntrySourceManual TimeEntrySource = "manual"
	// TimeEntrySourceAutoDev is recorded when a task leaves in_progress (dev phase).
	TimeEntrySourceAutoDev TimeEntrySource = "auto_dev"
	// TimeEntrySourceAutoCR is recorded after a CR decision closes the in_review phase.
	TimeEntrySourceAutoCR TimeEntrySource = "auto_cr"
	// TimeEntrySourceAutoMerge is recorded after a successful MergeComplete closes the approved phase.
	TimeEntrySourceAutoMerge TimeEntrySource = "auto_merge"
)

// TaskTimeEntry represents a single time-tracking record for a task.
// Manual entries are editable/deletable; auto_* entries are immutable.
type TaskTimeEntry struct {
	ID              uuid.UUID       `db:"id"              json:"id"`
	TaskID          uuid.UUID       `db:"task_id"         json:"task_id"`
	DurationMinutes int             `db:"duration_minutes" json:"duration_minutes"`
	Note            string          `db:"note"            json:"note"`
	Source          TimeEntrySource `db:"source"          json:"source"`
	CreatedBy       string          `db:"created_by"      json:"created_by"`
	TokenID         *uuid.UUID      `db:"token_id"        json:"token_id,omitempty"`
	StartedAt       *time.Time      `db:"started_at"      json:"started_at,omitempty"`
	EndedAt         *time.Time      `db:"ended_at"        json:"ended_at,omitempty"`
	CreatedAt       time.Time       `db:"created_at"      json:"created_at"`
	// TokenName is populated via LEFT JOIN on api_tokens. Never written directly.
	TokenName *string `db:"token_name" json:"token_name,omitempty"`
}

// TaskTimeSummary is the aggregate time-tracking response for a task.
type TaskTimeSummary struct {
	TotalMinutes int             `json:"total_minutes"`
	Entries      []TaskTimeEntry `json:"entries"`
}
