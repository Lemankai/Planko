package models

import (
	"time"

	"github.com/google/uuid"
)

// MilestoneHistory records a single field-level change on a milestone.
// Mirrors TaskHistory; written by MilestoneService.Update via diffMilestone.
type MilestoneHistory struct {
	ID          uuid.UUID `db:"id" json:"id"`
	MilestoneID uuid.UUID `db:"milestone_id" json:"milestone_id"`
	FieldName   string    `db:"field_name" json:"field_name"`
	OldValue    *string   `db:"old_value" json:"old_value"`
	NewValue    *string   `db:"new_value" json:"new_value"`
	ChangedBy   string    `db:"changed_by" json:"changed_by"`
	CreatedAt   time.Time `db:"created_at" json:"created_at"`
}
