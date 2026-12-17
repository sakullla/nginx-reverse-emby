// Package servicespec normalizes and validates service definitions. It owns
// the field constraints that rule-era HTTP and L4 rules enforced (rules.go /
// l4.go) so web and port services keep exactly the same limits. Functions are
// pure: store-dependent facts are passed in through Catalog or the service
// lists given to CheckConflicts.
package servicespec

import (
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrInvalid wraps every ValidationError.
	ErrInvalid = errors.New("invalid service")
	// ErrConflict wraps every ConflictError.
	ErrConflict = errors.New("service conflict")
)

// FieldError locates one invalid field with a JSON path such as
// "entry.listen_port" or "backends[1].url".
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidationError carries every field error found in one pass.
type ValidationError struct {
	Fields []FieldError `json:"fields"`
}

func (e *ValidationError) Error() string {
	if e == nil || len(e.Fields) == 0 {
		return ErrInvalid.Error()
	}
	parts := make([]string, 0, len(e.Fields))
	for _, field := range e.Fields {
		parts = append(parts, field.Field+": "+field.Message)
	}
	return ErrInvalid.Error() + ": " + strings.Join(parts, "; ")
}

func (e *ValidationError) Unwrap() error { return ErrInvalid }

// ConflictError reports an entry that cannot coexist with another service or
// listener on the same agent.
type ConflictError struct {
	Field     string `json:"field"`
	AgentID   string `json:"agent_id"`
	ServiceID int    `json:"service_id,omitempty"`
	Message   string `json:"message"`
}

func (e *ConflictError) Error() string {
	if e == nil {
		return ErrConflict.Error()
	}
	return ErrConflict.Error() + ": " + e.Message
}

func (e *ConflictError) Unwrap() error { return ErrConflict }

// FieldErrors extracts field errors from a ValidationError or ConflictError.
func FieldErrors(err error) []FieldError {
	var validation *ValidationError
	if errors.As(err, &validation) {
		return append([]FieldError(nil), validation.Fields...)
	}
	var conflict *ConflictError
	if errors.As(err, &conflict) {
		return []FieldError{{Field: conflict.Field, Message: conflict.Message}}
	}
	return nil
}

type fieldErrors struct {
	fields []FieldError
}

func (e *fieldErrors) add(field, format string, args ...any) {
	e.fields = append(e.fields, FieldError{Field: field, Message: fmt.Sprintf(format, args...)})
}

func (e *fieldErrors) err() error {
	if len(e.fields) == 0 {
		return nil
	}
	return &ValidationError{Fields: e.fields}
}
