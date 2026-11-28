package domain

import "errors"

var (
	ErrNotFound           = errors.New("not found")
	ErrConflict           = errors.New("conflict")
	ErrProjectArchived    = errors.New("project is archived")
	ErrFieldTypeImmutable = errors.New("field_type cannot be changed after creation")
	ErrSelfDependency     = errors.New("task cannot depend on itself")
	ErrCircularDependency = errors.New("dependency would create a cycle")
	ErrDependencyExists   = errors.New("dependency already exists")

	ErrInvalidOperation = errors.New("invalid operation")

	// API token errors
	ErrTokenNotFound            = errors.New("api token not found")
	ErrTokenExpired             = errors.New("api token has expired")
	ErrTokenInactive            = errors.New("api token is inactive")
	ErrProjectAccessDenied      = errors.New("token does not have access to this project")
	ErrTokenManagementForbidden = errors.New("api tokens cannot manage other tokens")
)
