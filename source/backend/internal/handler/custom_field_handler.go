package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	domain "taskboard/internal/domain"
	"taskboard/internal/domain/models"
	"taskboard/internal/service"
)

// CustomFieldHandler handles HTTP requests for custom field endpoints.
type CustomFieldHandler struct {
	svc service.CustomFieldServicer
}

// NewCustomFieldHandler creates a new CustomFieldHandler.
func NewCustomFieldHandler(svc service.CustomFieldServicer) *CustomFieldHandler {
	return &CustomFieldHandler{svc: svc}
}

// CreateCustomFieldRequest is the request body for POST /projects/{id}/custom-fields.
type CreateCustomFieldRequest struct {
	Name                 string          `json:"name"`
	FieldType            string          `json:"field_type" enums:"text,number,date,select,multi_select,checkbox"`
	EntityType           string          `json:"entity_type" enums:"task,milestone"`
	Options              json.RawMessage `json:"options,omitempty" swaggertype:"object"`
	SortOrder            int             `json:"sort_order"`
	CopyCheckedByDefault *bool           `json:"copy_checked_by_default,omitempty"`
}

// UpdateCustomFieldRequest is the request body for PATCH /custom-fields/{id}.
type UpdateCustomFieldRequest struct {
	Name                 *string         `json:"name,omitempty"`
	SortOrder            *int            `json:"sort_order,omitempty"`
	Options              json.RawMessage `json:"options,omitempty" swaggertype:"object"`
	CopyCheckedByDefault *bool           `json:"copy_checked_by_default,omitempty"`
}

// CopyCustomFieldsRequest is the request body for POST /projects/{id}/custom-fields/copy-from.
type CopyCustomFieldsRequest struct {
	SourceProjectID string `json:"source_project_id"`
}

// Create handles POST /api/v1/projects/{id}/custom-fields
//
// @Summary      Create custom field definition
// @Description  Creates a new custom field definition for a project. field_type: text|number|date|select|multi_select|checkbox. entity_type: task|milestone.
// @Tags         CustomFields
// @Accept       json
// @Produce      json
// @Param        id    path      string                    true  "Project UUID"
// @Param        body  body      CreateCustomFieldRequest  true  "Custom field payload"
// @Success      201   {object}  models.CustomFieldDefinition
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /projects/{id}/custom-fields  [post]
func (h *CustomFieldHandler) Create(w http.ResponseWriter, r *http.Request) {
	projectID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid project ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req CreateCustomFieldRequest

	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid request body")
		return
	}

	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "name is required")
		return
	}
	if req.FieldType == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "field_type is required")
		return
	}

	def, err := h.svc.CreateDefinition(r.Context(), projectID, req.Name, req.FieldType, req.EntityType, []byte(req.Options), req.SortOrder, req.CopyCheckedByDefault)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Project not found")
			return
		}
		if errors.Is(err, domain.ErrProjectAccessDenied) {
			writeError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "Token does not have access to this project")
			return
		}
		slog.ErrorContext(r.Context(), "failed to create custom field", "error", err, "project_id", projectID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create custom field")
		return
	}

	writeJSON(w, http.StatusCreated, def)
}

// ListForProject handles GET /api/v1/projects/{id}/custom-fields
//
// @Summary      List custom field definitions for project
// @Description  Returns custom field definitions for a project. Optionally filter by entity_type (task|milestone). Defaults to all types.
// @Tags         CustomFields
// @Produce      json
// @Param        id           path      string  true   "Project UUID"
// @Param        entity_type  query     string  false  "Filter by entity type"  Enums(task, milestone)
// @Success      200  {array}   models.CustomFieldDefinition
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /projects/{id}/custom-fields  [get]
func (h *CustomFieldHandler) ListForProject(w http.ResponseWriter, r *http.Request) {
	projectID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid project ID")
		return
	}

	entityType := r.URL.Query().Get("entity_type")
	defs, err := h.svc.ListDefinitions(r.Context(), projectID, entityType)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to list custom fields", "error", err, "project_id", projectID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list custom fields")
		return
	}

	if defs == nil {
		writeJSON(w, http.StatusOK, []struct{}{})
		return
	}

	writeJSON(w, http.StatusOK, defs)
}

// GetByID handles GET /api/v1/custom-fields/{id}
//
// @Summary      Get custom field definition
// @Description  Returns a custom field definition by UUID.
// @Tags         CustomFields
// @Produce      json
// @Param        id  path      string  true  "Custom field UUID"
// @Success      200  {object}  models.CustomFieldDefinition
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /custom-fields/{id}  [get]
func (h *CustomFieldHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid custom field ID")
		return
	}

	def, err := h.svc.GetDefinition(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Custom field definition not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to get custom field", "error", err, "field_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get custom field")
		return
	}

	writeJSON(w, http.StatusOK, def)
}

// Update handles PATCH /api/v1/custom-fields/{id}
//
// @Summary      Update custom field definition
// @Description  Updates custom field name, sort order, or select options. field_type cannot be changed.
// @Tags         CustomFields
// @Accept       json
// @Produce      json
// @Param        id    path      string                    true  "Custom field UUID"
// @Param        body  body      UpdateCustomFieldRequest  true  "Fields to update"
// @Success      200   {object}  models.CustomFieldDefinition
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /custom-fields/{id}  [patch]
func (h *CustomFieldHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid custom field ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req UpdateCustomFieldRequest

	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid request body")
		return
	}

	var opts []byte
	if req.Options != nil {
		opts = []byte(req.Options)
	}

	def, err := h.svc.UpdateDefinition(r.Context(), id, req.Name, req.SortOrder, opts, req.CopyCheckedByDefault)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Custom field definition not found")
			return
		}
		if errors.Is(err, domain.ErrFieldTypeImmutable) {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
			return
		}
		if errors.Is(err, domain.ErrProjectAccessDenied) {
			writeError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "Token does not have access to this project")
			return
		}
		slog.ErrorContext(r.Context(), "failed to update custom field", "error", err, "field_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update custom field")
		return
	}

	writeJSON(w, http.StatusOK, def)
}

// Delete handles DELETE /api/v1/custom-fields/{id}
//
// @Summary      Delete custom field definition
// @Description  Soft-deletes a custom field definition. Existing values are preserved but hidden.
// @Tags         CustomFields
// @Produce      json
// @Param        id  path      string  true  "Custom field UUID"
// @Success      204  "No content"
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /custom-fields/{id}  [delete]
func (h *CustomFieldHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid custom field ID")
		return
	}

	if err := h.svc.DeleteDefinition(r.Context(), id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Custom field definition not found")
			return
		}
		if errors.Is(err, domain.ErrProjectAccessDenied) {
			writeError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "Token does not have access to this project")
			return
		}
		slog.ErrorContext(r.Context(), "failed to delete custom field", "error", err, "field_id", id)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to delete custom field")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// CopyFromProject handles POST /api/v1/projects/{id}/custom-fields/copy-from
//
// @Summary      Copy custom field definitions from another project
// @Description  Copies all custom field definitions from the source project to the target project.
// @Tags         CustomFields
// @Accept       json
// @Produce      json
// @Param        id    path      string                    true  "Target project UUID"
// @Param        body  body      CopyCustomFieldsRequest   true  "Source project ID"
// @Success      201   {array}   models.CustomFieldDefinition
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /projects/{id}/custom-fields/copy-from  [post]
func (h *CustomFieldHandler) CopyFromProject(w http.ResponseWriter, r *http.Request) {
	targetProjectID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid project ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req CopyCustomFieldsRequest

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid request body")
		return
	}

	if req.SourceProjectID == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "source_project_id is required")
		return
	}

	sourceProjectID, err := uuid.Parse(req.SourceProjectID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid source_project_id")
		return
	}

	defs, err := h.svc.CopyDefinitionsFromProject(r.Context(), targetProjectID, sourceProjectID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Project not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to copy custom fields", "error", err, "target_project_id", targetProjectID, "source_project_id", sourceProjectID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to copy custom fields")
		return
	}

	writeJSON(w, http.StatusCreated, defs)
}

// ListDiffVersions handles GET /api/v1/tasks/{id}/custom-fields/{fieldId}/diff-versions
//
// @Summary      List diff versions for a custom field
// @Description  Returns version metadata (without content) for a diff-type custom field value. Ordered by version_number ASC.
// @Tags         CustomFields
// @Produce      json
// @Param        id       path      string  true  "Task UUID"
// @Param        fieldId  path      string  true  "Custom field UUID"
// @Success      200  {array}   models.DiffVersion
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks/{id}/custom-fields/{fieldId}/diff-versions  [get]
func (h *CustomFieldHandler) ListDiffVersions(w http.ResponseWriter, r *http.Request) {
	taskID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}
	fieldID, err := uuid.Parse(chi.URLParam(r, "fieldId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid field ID")
		return
	}

	versions, err := h.svc.ListDiffVersions(r.Context(), taskID, fieldID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Custom field value not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to list diff versions", "error", err, "task_id", taskID, "field_id", fieldID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list diff versions")
		return
	}
	if versions == nil {
		versions = []models.DiffVersion{}
	}
	writeJSON(w, http.StatusOK, versions)
}

// GetDiffVersion handles GET /api/v1/tasks/{id}/custom-fields/{fieldId}/diff-versions/{versionId}
//
// @Summary      Get a specific diff version with content
// @Description  Returns full diff content for a specific version of a diff-type custom field.
// @Tags         CustomFields
// @Produce      json
// @Param        id         path      string  true  "Task UUID"
// @Param        fieldId    path      string  true  "Custom field UUID"
// @Param        versionId  path      string  true  "Diff version UUID"
// @Success      200  {object}  models.DiffVersion
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks/{id}/custom-fields/{fieldId}/diff-versions/{versionId}  [get]
func (h *CustomFieldHandler) GetDiffVersion(w http.ResponseWriter, r *http.Request) {
	taskID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}
	fieldID, err := uuid.Parse(chi.URLParam(r, "fieldId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid field ID")
		return
	}
	versionID, err := uuid.Parse(chi.URLParam(r, "versionId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid version ID")
		return
	}

	v, err := h.svc.GetDiffVersion(r.Context(), taskID, fieldID, versionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Diff version not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to get diff version", "error", err, "version_id", versionID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get diff version")
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// RestoreDiffVersionRequest is the request body for POST .../diff-versions/restore.
type RestoreDiffVersionRequest struct {
	VersionID string `json:"version_id"`
}

// RestoreDiffVersion handles POST /api/v1/tasks/{id}/custom-fields/{fieldId}/diff-versions/restore
//
// @Summary      Restore a prior diff version
// @Description  Creates a new diff version by copying content from an existing version. Returns the newly created version.
// @Tags         CustomFields
// @Accept       json
// @Produce      json
// @Param        id       path      string                     true  "Task UUID"
// @Param        fieldId  path      string                     true  "Custom field UUID"
// @Param        body     body      RestoreDiffVersionRequest  true  "Version to restore"
// @Success      201  {object}  models.DiffVersion
// @Failure      400  {object}  errorResponse
// @Failure      401  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      422  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks/{id}/custom-fields/{fieldId}/diff-versions/restore  [post]
func (h *CustomFieldHandler) RestoreDiffVersion(w http.ResponseWriter, r *http.Request) {
	taskID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}
	fieldID, err := uuid.Parse(chi.URLParam(r, "fieldId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid field ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req RestoreDiffVersionRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid request body")
		return
	}
	if req.VersionID == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "version_id is required")
		return
	}
	versionID, err := uuid.Parse(req.VersionID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid version_id")
		return
	}

	newVersion, err := h.svc.RestoreDiffVersion(r.Context(), taskID, fieldID, versionID)
	if err != nil {
		var ve *service.ValidationErrors
		if errors.As(err, &ve) {
			details := make([]validationDetail, len(ve.Errors))
			for i, e := range ve.Errors {
				details[i] = validationDetail{FieldID: e.FieldID, Message: e.Message}
			}
			writeValidationErrors(w, details)
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Diff version not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to restore diff version", "error", err, "version_id", versionID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to restore diff version")
		return
	}
	writeJSON(w, http.StatusCreated, newVersion)
}

// SetValues handles PUT /api/v1/tasks/{id}/custom-fields
//
// @Summary      Set task custom field values
// @Description  Replaces all custom field values for a task (set semantics). Validates values against field definitions.
// @Tags         CustomFields
// @Accept       json
// @Produce      json
// @Param        id    path      string                    true  "Task UUID"
// @Param        body  body      []service.SetValueItem    true  "Array of {field_id, value} items"
// @Success      204   "No content"
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      422   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     ApiKeyAuth
// @Security     BearerAuth
// @Router       /tasks/{id}/custom-fields  [put]
func (h *CustomFieldHandler) SetValues(w http.ResponseWriter, r *http.Request) {
	taskID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid task ID")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var items []service.SetValueItem
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&items); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid request body")
		return
	}

	if err := h.svc.SetValues(r.Context(), taskID, items); err != nil {
		var ve *service.ValidationErrors
		if errors.As(err, &ve) {
			details := make([]validationDetail, len(ve.Errors))
			for i, e := range ve.Errors {
				details[i] = validationDetail{FieldID: e.FieldID, Message: e.Message}
			}
			writeValidationErrors(w, details)
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Task or field not found")
			return
		}
		slog.ErrorContext(r.Context(), "failed to set custom field values", "error", err, "task_id", taskID)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to set custom field values")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
