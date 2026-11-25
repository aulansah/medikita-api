package httpx

import (
	"errors"
	"fmt"
	"net/http"
)

// Kode error bisnis. Nilainya ikut di body response dan dipakai klien untuk mengambil keputusan.
const (
	CodeValidation       = "VALIDATION_ERROR"
	CodeUnauthorized     = "UNAUTHORIZED"
	CodeForbidden        = "FORBIDDEN"
	CodeNotFound         = "NOT_FOUND"
	CodeConflict         = "CONFLICT"
	CodeQuotaFull        = "QUOTA_FULL"
	CodeDuplicateBooking = "DUPLICATE_BOOKING"
	CodeInvalidStatus    = "INVALID_STATUS_TRANSITION"
	CodeScheduleMismatch = "SCHEDULE_DATE_MISMATCH"
	CodeDateInPast       = "DATE_IN_PAST"
	CodeTooManyRequests  = "TOO_MANY_REQUESTS"
	CodeInternal         = "INTERNAL_ERROR"
)

var statusByCode = map[string]int{
	CodeValidation:       http.StatusBadRequest,
	CodeUnauthorized:     http.StatusUnauthorized,
	CodeForbidden:        http.StatusForbidden,
	CodeNotFound:         http.StatusNotFound,
	CodeConflict:         http.StatusConflict,
	CodeQuotaFull:        http.StatusConflict,
	CodeDuplicateBooking: http.StatusConflict,
	CodeInvalidStatus:    http.StatusConflict,
	CodeScheduleMismatch: http.StatusUnprocessableEntity,
	CodeDateInPast:       http.StatusUnprocessableEntity,
	CodeTooManyRequests:  http.StatusTooManyRequests,
	CodeInternal:         http.StatusInternalServerError,
}

// AppError adalah error yang aman ditampilkan ke klien. Error lain dianggap bug
// dan dibalas INTERNAL_ERROR tanpa membocorkan detail.
type AppError struct {
	Code    string
	Message string
	Fields  []FieldErr
	Err     error
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *AppError) Unwrap() error { return e.Err }

// HTTPStatus memetakan kode bisnis ke status HTTP.
func (e *AppError) HTTPStatus() int {
	if s, ok := statusByCode[e.Code]; ok {
		return s
	}
	return http.StatusInternalServerError
}

func New(code, message string) *AppError { return &AppError{Code: code, Message: message} }

func Wrap(code, message string, err error) *AppError {
	return &AppError{Code: code, Message: message, Err: err}
}

func NotFound(what string) *AppError {
	return New(CodeNotFound, what+" tidak ditemukan")
}

func Forbidden() *AppError {
	return New(CodeForbidden, "Kamu tidak punya akses ke data ini")
}

func Validation(message string, fields ...FieldErr) *AppError {
	return &AppError{Code: CodeValidation, Message: message, Fields: fields}
}

// As mengambil *AppError dari rantai error; false kalau error biasa.
func As(err error) (*AppError, bool) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}
