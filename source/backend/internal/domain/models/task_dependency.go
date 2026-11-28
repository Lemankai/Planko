package models

import (
	"time"

	"github.com/google/uuid"
)

// TaskDependency represents a directional dependency row: task_id depends on depends_on_id.
type TaskDependency struct {
	TaskID      uuid.UUID `db:"task_id"      json:"task_id"`
	DependsOnID uuid.UUID `db:"depends_on_id" json:"depends_on_id"`
	CreatedAt   time.Time `db:"created_at"   json:"created_at"`
}

// DependencyDetail carries task summary data used in dependency list responses.
type DependencyDetail struct {
	ID         uuid.UUID `db:"id"          json:"id"`
	Title      string    `db:"title"       json:"title"`
	Status     string    `db:"status"      json:"status"`
	TaskNumber int       `db:"task_number" json:"task_number"`
}
