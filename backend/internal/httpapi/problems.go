package httpapi

import (
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

const problemTypeBase = "https://khronos.example/problems/"

// Códigos estables de error RFC 9457 definidos en spec 02 §1.1.
const (
	CodeValidationError               = "VALIDATION_ERROR"
	CodeUnauthenticated               = "UNAUTHENTICATED"
	CodeForbidden                     = "FORBIDDEN"
	CodeNotFound                      = "NOT_FOUND"
	CodeConflict                      = "CONFLICT"
	CodeIdempotencyConflict           = "IDEMPOTENCY_CONFLICT"
	CodeIdempotencyKeyRequired        = "IDEMPOTENCY_KEY_REQUIRED"
	CodeDisputeOutOfWindow            = "DISPUTE_OUT_OF_WINDOW"
	CodeInvalidStateTransition        = "INVALID_STATE_TRANSITION"
	CodeRetentionBelowMinimum         = "RETENTION_BELOW_MINIMUM"
	CodeOfflineDisabled               = "OFFLINE_DISABLED"
	CodeDeviceRevoked                 = "DEVICE_REVOKED"
	CodeTenantSuspended               = "TENANT_SUSPENDED"
	CodeTenantArchived                = "TENANT_ARCHIVED"
	CodeReasonRequired                = "REASON_REQUIRED"
	CodeSupportReadOnly               = "SUPPORT_READ_ONLY"
	CodeInvalidTenantStatusTransition = "INVALID_TENANT_STATUS_TRANSITION"
)

// ProblemError implementa RFC 9457 Problem Details con extensión estable "code" (spec 02 §1.1).
type ProblemError struct {
	Type   string              `json:"type"`
	Title  string              `json:"title"`
	Status int                 `json:"status"`
	Detail string              `json:"detail,omitempty"`
	Code   string              `json:"code"`
	Errors []*huma.ErrorDetail `json:"errors,omitempty"`
}

func (e *ProblemError) Error() string {
	if e.Detail != "" {
		return e.Detail
	}
	return e.Title
}

func (e *ProblemError) GetStatus() int {
	return e.Status
}

func (e *ProblemError) ContentType(_ string) string {
	return "application/problem+json"
}

func NewProblem(status int, code, detail string, errs ...*huma.ErrorDetail) *ProblemError {
	slug := strings.ToLower(strings.ReplaceAll(code, "_", "-"))
	return &ProblemError{
		Type:   problemTypeBase + slug,
		Title:  http.StatusText(status),
		Status: status,
		Detail: detail,
		Code:   code,
		Errors: errs,
	}
}

func errUnauthenticated(detail string) error {
	if detail == "" {
		detail = "Se requiere autenticación válida."
	}
	return NewProblem(http.StatusUnauthorized, CodeUnauthenticated, detail)
}

func errForbidden(detail string) error {
	if detail == "" {
		detail = "No tienes permiso para realizar esta operación."
	}
	return NewProblem(http.StatusForbidden, CodeForbidden, detail)
}

func errNotFound(detail string) error {
	if detail == "" {
		detail = "Recurso no encontrado."
	}
	return NewProblem(http.StatusNotFound, CodeNotFound, detail)
}

func errValidation(detail string, errs ...*huma.ErrorDetail) error {
	return NewProblem(http.StatusUnprocessableEntity, CodeValidationError, detail, errs...)
}

func errConflict(code, detail string) error {
	if code == "" {
		code = CodeConflict
	}
	return NewProblem(http.StatusConflict, code, detail)
}

func errTenantSuspended() error {
	return NewProblem(http.StatusForbidden, CodeTenantSuspended, "El empleador está suspendido; solo se permiten lecturas históricas y exportaciones de cumplimiento STPS.")
}

func errTenantArchived() error {
	return NewProblem(http.StatusForbidden, CodeTenantArchived, "El empleador está archivado; las cuentas del tenant no tienen acceso.")
}
