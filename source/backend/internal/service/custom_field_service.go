package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
	"taskboard/internal/middleware"
)

// CustomFieldServicer defines the business logic interface for custom fields.
type CustomFieldServicer interface {
	// Definition CRUD (CreateDefinition gets entityType; ListDefinitions gets entityType)
	CreateDefinition(ctx context.Context, projectID uuid.UUID, name, fieldType, entityType string, options []byte, sortOrder int, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error)
	ListDefinitions(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error)
	GetDefinition(ctx context.Context, id uuid.UUID) (*models.CustomFieldDefinition, error)
	UpdateDefinition(ctx context.Context, id uuid.UUID, name *string, sortOrder *int, options []byte, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error)
	DeleteDefinition(ctx context.Context, id uuid.UUID) error

	// Task value operations (unchanged)
	SetValues(ctx context.Context, taskID uuid.UUID, items []SetValueItem) error
	GetValuesByTaskID(ctx context.Context, taskID uuid.UUID) ([]models.CustomFieldValue, error)

	// Milestone value operations (new)
	SetMilestoneValues(ctx context.Context, milestoneID uuid.UUID, items []SetValueItem) error
	GetValuesByMilestoneID(ctx context.Context, milestoneID uuid.UUID) ([]models.MilestoneCFValue, error)

	// Copy operations (unchanged)
	CopyDefinitionsFromProject(ctx context.Context, targetProjectID, sourceProjectID uuid.UUID) ([]models.CustomFieldDefinition, error)

	// Diff version operations
	ListDiffVersions(ctx context.Context, taskID, fieldID uuid.UUID) ([]models.DiffVersion, error)
	GetDiffVersion(ctx context.Context, taskID, fieldID, versionID uuid.UUID) (*models.DiffVersion, error)
	RestoreDiffVersion(ctx context.Context, taskID, fieldID, versionID uuid.UUID) (*models.DiffVersion, error)
}

// SetValueItem is a single field value in a SetValues request.
type SetValueItem struct {
	FieldID uuid.UUID `json:"field_id"`
	Value   string    `json:"value"`
}

// FieldValidationError carries per-field validation error details.
type FieldValidationError struct {
	FieldID string `json:"field_id"`
	Message string `json:"message"`
}

// ValidationErrors is returned when one or more field values fail per-type validation.
type ValidationErrors struct {
	Errors []FieldValidationError
}

func (e *ValidationErrors) Error() string {
	return fmt.Sprintf("%d field validation error(s)", len(e.Errors))
}

// validFieldTypes lists accepted field type identifiers.
var validFieldTypes = map[string]bool{
	"text":         true,
	"markdown":     true,
	"number":       true,
	"range":        true,
	"select":       true,
	"multi_select": true,
	"diff":         true,
}

// validEntityTypes lists accepted entity type identifiers.
var validEntityTypes = map[string]bool{
	"task":      true,
	"milestone": true,
}

// CustomFieldService implements CustomFieldServicer.
type CustomFieldService struct {
	cfRepo        ports.CustomFieldRepository
	taskRepo      ports.TaskRepository
	milestoneRepo ports.MilestoneRepository
	projectRepo   ports.ProjectRepository
	db            *sqlx.DB
}

// NewCustomFieldService creates a new CustomFieldService.
func NewCustomFieldService(cfRepo ports.CustomFieldRepository, taskRepo ports.TaskRepository, milestoneRepo ports.MilestoneRepository, projectRepo ports.ProjectRepository, db *sqlx.DB) *CustomFieldService {
	return &CustomFieldService{cfRepo: cfRepo, taskRepo: taskRepo, milestoneRepo: milestoneRepo, projectRepo: projectRepo, db: db}
}

// CreateDefinition validates the field type and entity type and persists a new custom field definition.
func (s *CustomFieldService) CreateDefinition(ctx context.Context, projectID uuid.UUID, name, fieldType, entityType string, options []byte, sortOrder int, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error) {
	if !validFieldTypes[fieldType] {
		return nil, fmt.Errorf("%w: invalid field_type %q", domain.ErrConflict, fieldType)
	}
	if entityType == "" {
		entityType = "task"
	}
	if !validEntityTypes[entityType] {
		return nil, fmt.Errorf("%w: invalid entity_type %q", domain.ErrConflict, entityType)
	}
	if err := checkProjectAccess(ctx, projectID); err != nil {
		return nil, err
	}

	// Only select and multi_select fields carry options; clear options for all other types.
	if fieldType != "select" && fieldType != "multi_select" {
		options = nil
	}

	copyDefault := true
	if copyCheckedByDefault != nil {
		copyDefault = *copyCheckedByDefault
	}

	now := time.Now()
	def := &models.CustomFieldDefinition{
		ID:                   uuid.New(),
		ProjectID:            projectID,
		Name:                 name,
		FieldType:            fieldType,
		EntityType:           entityType,
		Options:              options,
		SortOrder:            sortOrder,
		CopyCheckedByDefault: copyDefault,
		CreatedAt:            now,
		UpdatedAt:            now,
	}

	if err := s.cfRepo.CreateDefinition(ctx, def); err != nil {
		return nil, fmt.Errorf("create custom field definition: %w", err)
	}
	return def, nil
}

// ListDefinitions returns definitions for a project filtered by entity type. Defaults to "task" when entityType is empty.
func (s *CustomFieldService) ListDefinitions(ctx context.Context, projectID uuid.UUID, entityType string) ([]models.CustomFieldDefinition, error) {
	if entityType == "" {
		entityType = "task"
	}
	return s.cfRepo.ListDefinitionsByProjectAndType(ctx, projectID, entityType)
}

// GetDefinition returns a single definition by ID.
func (s *CustomFieldService) GetDefinition(ctx context.Context, id uuid.UUID) (*models.CustomFieldDefinition, error) {
	return s.cfRepo.GetDefinitionByID(ctx, id)
}

// UpdateDefinition applies non-nil changes to an existing definition.
// field_type cannot be changed — ErrFieldTypeImmutable is returned if attempted.
func (s *CustomFieldService) UpdateDefinition(ctx context.Context, id uuid.UUID, name *string, sortOrder *int, options []byte, copyCheckedByDefault *bool) (*models.CustomFieldDefinition, error) {
	def, err := s.cfRepo.GetDefinitionByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := checkProjectAccess(ctx, def.ProjectID); err != nil {
		return nil, err
	}

	if name != nil {
		def.Name = *name
	}
	if sortOrder != nil {
		def.SortOrder = *sortOrder
	}
	// Only apply options update when the field type supports options.
	if options != nil && (def.FieldType == "select" || def.FieldType == "multi_select") {
		def.Options = options
	}
	if copyCheckedByDefault != nil {
		def.CopyCheckedByDefault = *copyCheckedByDefault
	}
	def.UpdatedAt = time.Now()

	if err := s.cfRepo.UpdateDefinition(ctx, def); err != nil {
		return nil, fmt.Errorf("update custom field definition: %w", err)
	}
	return def, nil
}

// DeleteDefinition removes a definition. Values cascade-delete via FK.
func (s *CustomFieldService) DeleteDefinition(ctx context.Context, id uuid.UUID) error {
	def, err := s.cfRepo.GetDefinitionByID(ctx, id)
	if err != nil {
		return err
	}
	if err := checkProjectAccess(ctx, def.ProjectID); err != nil {
		return err
	}
	return s.cfRepo.DeleteDefinition(ctx, id)
}

// SetValues validates and upserts custom field values for a task in a single transaction.
// History entries are written with the "cf:<field_name>" convention for each changed value.
func (s *CustomFieldService) SetValues(ctx context.Context, taskID uuid.UUID, items []SetValueItem) error {
	task, err := s.taskRepo.GetByID(ctx, taskID)
	if err != nil {
		return err
	}

	if len(items) == 0 {
		return nil
	}

	// Collect unique field IDs.
	fieldIDs := make([]uuid.UUID, 0, len(items))
	seen := make(map[uuid.UUID]bool)
	for _, item := range items {
		if !seen[item.FieldID] {
			fieldIDs = append(fieldIDs, item.FieldID)
			seen[item.FieldID] = true
		}
	}

	// Load definitions and validate.
	defs := make(map[uuid.UUID]*models.CustomFieldDefinition, len(fieldIDs))
	for _, fid := range fieldIDs {
		d, err := s.cfRepo.GetDefinitionByID(ctx, fid)
		if err != nil {
			return fmt.Errorf("get definition %s: %w", fid, err)
		}
		defs[fid] = d
	}

	// Validate cross-project access and per-type values.
	var valErrs []FieldValidationError
	for _, item := range items {
		def := defs[item.FieldID]
		// Cross-project guard.
		if def.ProjectID != task.ProjectID {
			valErrs = append(valErrs, FieldValidationError{
				FieldID: item.FieldID.String(),
				Message: "field definition belongs to a different project",
			})
			continue
		}
		// Per-type validation.
		if err := validateFieldValue(def.FieldType, string(def.Options), item.Value); err != nil {
			valErrs = append(valErrs, FieldValidationError{
				FieldID: item.FieldID.String(),
				Message: err.Error(),
			})
		}
	}
	if len(valErrs) > 0 {
		return &ValidationErrors{Errors: valErrs}
	}

	// Fetch old values for history diff.
	oldValues, err := s.cfRepo.GetValuesByFieldIDs(ctx, taskID, fieldIDs)
	if err != nil {
		return fmt.Errorf("get old custom field values: %w", err)
	}

	// Build upsert records.
	now := time.Now()
	values := make([]models.CustomFieldValue, 0, len(items))
	for _, item := range items {
		values = append(values, models.CustomFieldValue{
			ID:        uuid.New(),
			TaskID:    taskID,
			FieldID:   item.FieldID,
			Value:     item.Value,
			CreatedAt: now,
			UpdatedAt: now,
		})
	}

	// Build history entries for changed values.
	// For diff fields, history uses version labels (v1 -> v2) rather than raw content.
	changedBy := middleware.GetChangedBy(ctx)
	if changedBy != "user" && changedBy != "api" {
		changedBy = "api"
	}

	var history []models.TaskHistory
	for _, item := range items {
		def := defs[item.FieldID]
		oldVal, hadOld := oldValues[item.FieldID]
		if hadOld && oldVal == item.Value {
			continue // unchanged — skip history
		}
		entry := models.TaskHistory{
			TaskID:    taskID,
			FieldName: "cf:" + def.Name,
			ChangedBy: changedBy,
		}
		if def.FieldType == "diff" || def.FieldType == "markdown" {
			// Diff and markdown fields: history uses version labels, not raw content.
			// The actual version numbers are assigned inside the transaction below.
			// We use sentinel placeholders here; they will be replaced inside the tx.
			entry.OldValue = nil // will be updated in tx
			entry.NewValue = nil // will be updated in tx
		} else {
			if hadOld {
				entry.OldValue = &oldVal
			}
			newVal := item.Value
			entry.NewValue = &newVal
		}
		history = append(history, entry)
	}

	// Execute upsert + diff versioning + history in one transaction.
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck

	if err := s.cfRepo.UpsertValues(ctx, tx, values); err != nil {
		return fmt.Errorf("upsert custom field values: %w", err)
	}

	// For diff-type fields, create a new diff_version and patch history entries with version labels.
	historyIdx := 0
	for _, item := range items {
		def := defs[item.FieldID]
		oldVal, hadOld := oldValues[item.FieldID]
		if hadOld && oldVal == item.Value {
			continue // no history entry for this item — skip
		}
		if def.FieldType == "diff" || def.FieldType == "markdown" {
			// Look up the value row ID within the same tx so the just-upserted row is visible.
			valueID, err := s.cfRepo.GetValueIDByTaskAndFieldTx(ctx, tx, taskID, item.FieldID)
			if err != nil {
				return fmt.Errorf("get value id for diff field: %w", err)
			}
			maxVer, err := s.cfRepo.GetMaxVersionNumber(ctx, tx, valueID)
			if err != nil {
				return fmt.Errorf("get max version number: %w", err)
			}
			newVer := maxVer + 1
			dv := &models.DiffVersion{
				CustomFieldValueID: valueID,
				VersionNumber:      newVer,
				Content:            item.Value,
				CreatedBy:          changedBy,
			}
			if err := s.cfRepo.CreateDiffVersion(ctx, tx, dv); err != nil {
				return fmt.Errorf("create diff version: %w", err)
			}
			// Patch history entry with version labels.
			newVerLabel := fmt.Sprintf("v%d", newVer)
			history[historyIdx].NewValue = &newVerLabel
			if hadOld && maxVer > 0 {
				oldVerLabel := fmt.Sprintf("v%d", maxVer)
				history[historyIdx].OldValue = &oldVerLabel
			}
		}
		historyIdx++
	}

	if len(history) > 0 {
		if err := s.taskRepo.CreateHistoryBatch(ctx, tx, history); err != nil {
			return fmt.Errorf("create history batch: %w", err)
		}
	}

	return tx.Commit()
}

// GetValuesByTaskID returns all custom field values for a task.
// For diff and markdown type fields, DiffMeta is populated with version statistics.
func (s *CustomFieldService) GetValuesByTaskID(ctx context.Context, taskID uuid.UUID) ([]models.CustomFieldValue, error) {
	values, err := s.cfRepo.GetValuesByTaskID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	enrichWithDiffMeta(ctx, s.cfRepo, taskID, values)
	return values, nil
}

// ListDiffVersions returns the version list (without content) for a diff custom field value.
func (s *CustomFieldService) ListDiffVersions(ctx context.Context, taskID, fieldID uuid.UUID) ([]models.DiffVersion, error) {
	valueID, err := s.cfRepo.GetValueIDByTaskAndField(ctx, taskID, fieldID)
	if err != nil {
		return nil, err
	}
	return s.cfRepo.ListDiffVersions(ctx, valueID)
}

// GetDiffVersion returns a single version with content, validating it belongs to the task+field.
func (s *CustomFieldService) GetDiffVersion(ctx context.Context, taskID, fieldID, versionID uuid.UUID) (*models.DiffVersion, error) {
	valueID, err := s.cfRepo.GetValueIDByTaskAndField(ctx, taskID, fieldID)
	if err != nil {
		return nil, err
	}
	v, err := s.cfRepo.GetDiffVersion(ctx, versionID)
	if err != nil {
		return nil, err
	}
	if v.CustomFieldValueID != valueID {
		return nil, domain.ErrNotFound
	}
	return v, nil
}

// RestoreDiffVersion creates a new version copying content from the target version.
// The history entry records "vN -> vM".
func (s *CustomFieldService) RestoreDiffVersion(ctx context.Context, taskID, fieldID, versionID uuid.UUID) (*models.DiffVersion, error) {
	// Load the target version to get its content.
	target, err := s.GetDiffVersion(ctx, taskID, fieldID, versionID)
	if err != nil {
		return nil, fmt.Errorf("load target diff version: %w", err)
	}

	// SetValues will create a new version entry and produce the history entry.
	err = s.SetValues(ctx, taskID, []SetValueItem{{FieldID: fieldID, Value: target.Content}})
	if err != nil {
		return nil, fmt.Errorf("restore diff version: %w", err)
	}

	// Return the newly created version (the latest one).
	valueID, err := s.cfRepo.GetValueIDByTaskAndField(ctx, taskID, fieldID)
	if err != nil {
		return nil, err
	}
	versions, err := s.cfRepo.ListDiffVersions(ctx, valueID)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, domain.ErrNotFound
	}
	// Return the latest version with full content.
	latest := versions[len(versions)-1]
	return s.cfRepo.GetDiffVersion(ctx, latest.ID)
}

// GetValuesByMilestoneID returns all custom field values for a milestone.
func (s *CustomFieldService) GetValuesByMilestoneID(ctx context.Context, milestoneID uuid.UUID) ([]models.MilestoneCFValue, error) {
	return s.cfRepo.GetValuesByMilestoneID(ctx, milestoneID)
}

// SetMilestoneValues validates and upserts custom field values for a milestone in a single transaction.
// History entries are written to milestone_history with the "cf:<field_name>" convention for each changed value.
func (s *CustomFieldService) SetMilestoneValues(ctx context.Context, milestoneID uuid.UUID, items []SetValueItem) error {
	milestone, err := s.milestoneRepo.GetByID(ctx, milestoneID)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}

	// Collect unique field IDs.
	fieldIDs := make([]uuid.UUID, 0, len(items))
	seen := make(map[uuid.UUID]bool)
	for _, item := range items {
		if !seen[item.FieldID] {
			fieldIDs = append(fieldIDs, item.FieldID)
			seen[item.FieldID] = true
		}
	}

	// Load definitions.
	defs := make(map[uuid.UUID]*models.CustomFieldDefinition, len(fieldIDs))
	for _, fid := range fieldIDs {
		d, err := s.cfRepo.GetDefinitionByID(ctx, fid)
		if err != nil {
			return fmt.Errorf("get definition %s: %w", fid, err)
		}
		defs[fid] = d
	}

	// Validate cross-project + entity_type + per-type.
	var valErrs []FieldValidationError
	for _, item := range items {
		def := defs[item.FieldID]
		if def.ProjectID != milestone.ProjectID {
			valErrs = append(valErrs, FieldValidationError{FieldID: item.FieldID.String(), Message: "field definition belongs to a different project"})
			continue
		}
		if def.EntityType != "milestone" {
			valErrs = append(valErrs, FieldValidationError{FieldID: item.FieldID.String(), Message: "field is not milestone-scoped"})
			continue
		}
		if err := validateFieldValue(def.FieldType, string(def.Options), item.Value); err != nil {
			valErrs = append(valErrs, FieldValidationError{FieldID: item.FieldID.String(), Message: err.Error()})
		}
	}
	if len(valErrs) > 0 {
		return &ValidationErrors{Errors: valErrs}
	}

	// Fetch old values.
	oldValues, err := s.cfRepo.GetMilestoneValuesByFieldIDs(ctx, milestoneID, fieldIDs)
	if err != nil {
		return fmt.Errorf("get old milestone custom field values: %w", err)
	}

	// Build upsert records.
	now := time.Now()
	values := make([]models.MilestoneCFValue, 0, len(items))
	for _, item := range items {
		values = append(values, models.MilestoneCFValue{
			ID:          uuid.New(),
			MilestoneID: milestoneID,
			FieldID:     item.FieldID,
			Value:       item.Value,
			CreatedAt:   now,
			UpdatedAt:   now,
		})
	}

	// Build history entries for changed values only.
	changedBy := middleware.GetChangedBy(ctx)
	if changedBy != "user" && changedBy != "api" {
		changedBy = "api"
	}
	var history []models.MilestoneHistory
	for _, item := range items {
		def := defs[item.FieldID]
		oldVal, hadOld := oldValues[item.FieldID]
		if hadOld && oldVal == item.Value {
			continue
		}
		entry := models.MilestoneHistory{
			MilestoneID: milestoneID,
			FieldName:   "cf:" + def.Name,
			ChangedBy:   changedBy,
		}
		if hadOld {
			entry.OldValue = &oldVal
		}
		newVal := item.Value
		entry.NewValue = &newVal
		history = append(history, entry)
	}

	// Transaction: upsert + history.
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck

	if err := s.cfRepo.UpsertMilestoneValues(ctx, tx, values); err != nil {
		return fmt.Errorf("upsert milestone custom field values: %w", err)
	}
	if len(history) > 0 {
		if err := s.milestoneRepo.CreateHistoryBatch(ctx, tx, history); err != nil {
			return fmt.Errorf("create milestone history batch: %w", err)
		}
	}

	return tx.Commit()
}

// CopyDefinitionsFromProject copies all task-scoped custom field definitions from sourceProjectID to targetProjectID.
// Each copied definition gets a new UUID and belongs to the target project.
// Returns the slice of newly created definitions (empty slice if source has none).
func (s *CustomFieldService) CopyDefinitionsFromProject(ctx context.Context, targetProjectID, sourceProjectID uuid.UUID) ([]models.CustomFieldDefinition, error) {
	sourceDefs, err := s.cfRepo.ListDefinitionsByProject(ctx, sourceProjectID)
	if err != nil {
		return nil, fmt.Errorf("list source definitions: %w", err)
	}

	created := make([]models.CustomFieldDefinition, 0, len(sourceDefs))
	now := time.Now()
	for _, src := range sourceDefs {
		newDef := models.CustomFieldDefinition{
			ID:                   uuid.New(),
			ProjectID:            targetProjectID,
			Name:                 src.Name,
			FieldType:            src.FieldType,
			Options:              src.Options,
			SortOrder:            src.SortOrder,
			CopyCheckedByDefault: src.CopyCheckedByDefault,
			CreatedAt:            now,
			UpdatedAt:            now,
		}
		if err := s.cfRepo.CreateDefinition(ctx, &newDef); err != nil {
			return nil, fmt.Errorf("create copied definition: %w", err)
		}
		created = append(created, newDef)
	}
	return created, nil
}

// validateFieldValue checks that a value is valid for its field type.
func validateFieldValue(fieldType string, options string, value string) error {
	switch fieldType {
	case "text", "markdown":
		return nil
	case "diff":
		return ValidateUnifiedDiff(value)
	case "number":
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return fmt.Errorf("value %q is not a valid number", value)
		}
	case "range":
		var r struct {
			Min *float64 `json:"min"`
			Max *float64 `json:"max"`
		}
		if err := json.Unmarshal([]byte(value), &r); err != nil {
			return fmt.Errorf("range value must be a JSON object with min and max fields")
		}
		if r.Min == nil || r.Max == nil {
			return fmt.Errorf("range value must contain both min and max fields")
		}
		if *r.Min > *r.Max {
			return fmt.Errorf("range min (%v) must be <= max (%v)", *r.Min, *r.Max)
		}
	case "select":
		if len(options) == 0 {
			return fmt.Errorf("field definition has no options configured")
		}
		var opts []string
		if err := json.Unmarshal([]byte(options), &opts); err != nil {
			return fmt.Errorf("field definition has invalid options")
		}
		found := false
		for _, o := range opts {
			if o == value {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("value %q is not in allowed options %v", value, opts)
		}
	case "multi_select":
		if len(options) == 0 {
			return fmt.Errorf("field definition has no options configured")
		}
		var opts []string
		if err := json.Unmarshal([]byte(options), &opts); err != nil {
			return fmt.Errorf("field definition has invalid options")
		}
		var selected []string
		if err := json.Unmarshal([]byte(value), &selected); err != nil {
			return fmt.Errorf("multi_select value must be a JSON array of strings")
		}
		allowed := make(map[string]bool, len(opts))
		for _, o := range opts {
			allowed[o] = true
		}
		for _, s := range selected {
			if !allowed[s] {
				return fmt.Errorf("value %q is not in allowed options %v", s, opts)
			}
		}
	}
	return nil
}
