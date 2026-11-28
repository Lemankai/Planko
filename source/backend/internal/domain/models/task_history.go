package models

import (
	"time"

	"github.com/google/uuid"
)

type TaskHistory struct {
	ID        uuid.UUID `db:"id" json:"id"`
	TaskID    uuid.UUID `db:"task_id" json:"task_id"`
	FieldName string    `db:"field_name" json:"field_name"`
	OldValue  *string   `db:"old_value" json:"old_value"`
	NewValue  *string   `db:"new_value" json:"new_value"`
	ChangedBy string    `db:"changed_by" json:"changed_by"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}
