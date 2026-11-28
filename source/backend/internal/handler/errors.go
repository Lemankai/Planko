package handler

import (
	"encoding/json"
	"net/http"
)

type validationDetail struct {
	FieldID string `json:"field_id"`
	Message string `json:"message"`
}

type validationErrorResponse struct {
	Error struct {
		Code    string             `json:"code"`
		Message string             `json:"message"`
		Details []validationDetail `json:"details"`
	} `json:"error"`
}

func writeValidationErrors(w http.ResponseWriter, details []validationDetail) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	resp := validationErrorResponse{}
	resp.Error.Code = "VALIDATION_ERROR"
	resp.Error.Message = "One or more custom field values are invalid"
	resp.Error.Details = details
	_ = json.NewEncoder(w).Encode(resp)
}

type errorResponse struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	resp := errorResponse{
		Error: errorDetail{
			Code:    code,
			Message: message,
		},
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
