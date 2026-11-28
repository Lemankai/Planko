package models

import (
	"strconv"

	"github.com/google/uuid"
)

// UUIDToString converts a *uuid.UUID to string.
// Returns empty string if nil — used for D-10 null UUID -> empty string in history.
func UUIDToString(v *uuid.UUID) string {
	if v == nil {
		return ""
	}
	return v.String()
}

// IntToString converts an int to its string representation.
// Used when logging int fields (e.g., sort_order) to task_history.
func IntToString(v int) string {
	return strconv.Itoa(v)
}
