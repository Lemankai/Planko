package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx/types"
)

type Milestone struct {
	ID          uuid.UUID      `db:"id" json:"id"`
	ProjectID   uuid.UUID      `db:"project_id" json:"project_id"`
	Name        string         `db:"name" json:"name"`
	Description string         `db:"description" json:"description"`
	Status      string         `db:"status" json:"status"`
	DueDate     *time.Time     `db:"due_date" json:"due_date"`
	SortOrder   int            `db:"sort_order" json:"sort_order"`
	Criteria    types.JSONText `db:"criteria" json:"criteria"`
	CreatedAt   time.Time      `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time      `db:"updated_at" json:"updated_at"`
}

// MilestoneWithProgress wraps Milestone with computed task counts for list/detail responses.
// task_count = total tasks in milestone; completed_task_count = tasks with status in ('done','cancelled').
type MilestoneWithProgress struct {
	Milestone
	TaskCount          int `db:"task_count" json:"task_count"`
	CompletedTaskCount int `db:"completed_task_count" json:"completed_task_count"`
}

// MilestoneDetail is returned by GET /api/v1/milestones/:id. Embeds MilestoneWithProgress
// and adds the custom field values for this milestone.
type MilestoneDetail struct {
	MilestoneWithProgress
	CustomFields []MilestoneCFValue `json:"custom_fields"`
}

// MilestoneCFValue is a custom field value attached to a milestone.
// Mirrors CustomFieldValue but with MilestoneID instead of TaskID.
// FieldName and FieldType are populated via JOIN in repository queries (not stored columns).
type MilestoneCFValue struct {
	ID          uuid.UUID `db:"id"           json:"id"`
	MilestoneID uuid.UUID `db:"milestone_id" json:"milestone_id"`
	FieldID     uuid.UUID `db:"field_id"     json:"field_id"`
	FieldName   string    `db:"field_name"   json:"field_name"`
	FieldType   string    `db:"field_type"   json:"field_type"`
	Value       string    `db:"value"        json:"value"`
	CreatedAt   time.Time `db:"created_at"   json:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"   json:"updated_at"`
}
