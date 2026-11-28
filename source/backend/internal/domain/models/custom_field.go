package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx/types"
)

// CustomFieldDefinition represents a project-scoped custom field schema.
type CustomFieldDefinition struct {
	ID         uuid.UUID      `db:"id"          json:"id"`
	ProjectID  uuid.UUID      `db:"project_id"  json:"project_id"`
	Name       string         `db:"name"        json:"name"`
	FieldType  string         `db:"field_type"  json:"field_type"`
	EntityType string         `db:"entity_type" json:"entity_type"`
	Options    types.JSONText `db:"options"     json:"options"`
	SortOrder            int            `db:"sort_order"              json:"sort_order"`
	CopyCheckedByDefault bool           `db:"copy_checked_by_default" json:"copy_checked_by_default"`
	CreatedAt            time.Time      `db:"created_at"              json:"created_at"`
	UpdatedAt            time.Time      `db:"updated_at"              json:"updated_at"`
}

// CustomFieldValue represents a task's value for a specific custom field definition.
// FieldName and FieldType are populated via JOIN in repository queries (not stored columns).
type CustomFieldValue struct {
	ID        uuid.UUID `db:"id"         json:"id"`
	TaskID    uuid.UUID `db:"task_id"    json:"task_id"`
	FieldID   uuid.UUID `db:"field_id"   json:"field_id"`
	FieldName string    `db:"field_name" json:"field_name"`
	FieldType string    `db:"field_type" json:"field_type"`
	Value     string    `db:"value"      json:"value"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	// DiffMeta is populated for diff-type fields only; nil for all other types.
	DiffMeta *DiffMeta `db:"-" json:"diff_meta,omitempty"`
}

// DiffVersion represents a single version entry in the diff_versions table.
type DiffVersion struct {
	ID                 uuid.UUID `db:"id"                    json:"id"`
	CustomFieldValueID uuid.UUID `db:"custom_field_value_id" json:"custom_field_value_id"`
	VersionNumber      int       `db:"version_number"        json:"version_number"`
	Content            string    `db:"content"               json:"content,omitempty"` // omitted in list responses
	CreatedBy          string    `db:"created_by"            json:"created_by"`
	CreatedAt          time.Time `db:"created_at"            json:"created_at"`
}

// DiffMeta carries metadata about the diff versions of a custom field value.
type DiffMeta struct {
	VersionCount   int `json:"version_count"`
	CurrentVersion int `json:"current_version"`
	FilesChanged   int `json:"files_changed"`
	Additions      int `json:"additions"`
	Deletions      int `json:"deletions"`
}
