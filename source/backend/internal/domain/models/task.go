package models

import (
	"time"

	"github.com/google/uuid"
)

type Task struct {
	ID          uuid.UUID  `db:"id" json:"id"`
	ProjectID   uuid.UUID  `db:"project_id" json:"project_id"`
	ParentID    *uuid.UUID `db:"parent_id" json:"parent_id"`
	MilestoneID *uuid.UUID `db:"milestone_id" json:"milestone_id"`
	Title       string     `db:"title" json:"title"`
	Description string     `db:"description" json:"description"`
	Status      string     `db:"status" json:"status"`
	Priority    string     `db:"priority" json:"priority"`
	SortOrder   int        `db:"sort_order" json:"sort_order"`
	CRRound     int        `db:"cr_round" json:"cr_round"`
	TaskNumber  int        `db:"task_number" json:"task_number"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time  `db:"updated_at" json:"updated_at"`
}
