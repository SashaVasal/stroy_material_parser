// Package errors provides typed application errors mapped to HTTP status codes
// by the central middlewares.ErrorHandler. Controllers just `return err`.
package errors

import "net/http"

type AppError struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	StatusCode int    `json:"-"`
	cause      error
}

func (e *AppError) Error() string {
	if e.cause != nil {
		return e.Message + ": " + e.cause.Error()
	}
	return e.Message
}

func (e *AppError) Unwrap() error { return e.cause }

var (
	ErrDataNotFound        = &AppError{Code: "NOT_FOUND", Message: "data not found", StatusCode: http.StatusNotFound}
	ErrDuplicatedData      = &AppError{Code: "DUPLICATED", Message: "duplicated data", StatusCode: http.StatusConflict}
	ErrConflict            = &AppError{Code: "CONFLICT", Message: "conflict", StatusCode: http.StatusConflict}
	ErrInternalServerError = &AppError{Code: "INTERNAL", Message: "internal server error", StatusCode: http.StatusInternalServerError}
)

func NewValidationError(cause error) *AppError {
	return &AppError{Code: "VALIDATION", Message: "validation error", StatusCode: http.StatusBadRequest, cause: cause}
}

func NewNotFoundError(cause error) *AppError {
	return &AppError{Code: "NOT_FOUND", Message: "data not found", StatusCode: http.StatusNotFound, cause: cause}
}

func NewInternalError(cause error) *AppError {
	return &AppError{Code: "INTERNAL", Message: "internal server error", StatusCode: http.StatusInternalServerError, cause: cause}
}
