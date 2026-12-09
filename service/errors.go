package service

import (
	"errors"
	"strings"

	"github.com/krushna-cctech/TaskFlow/model"
)

// Errors the service can return. The transport turns each one into the
// status code and error code listed in swagger.yaml.
var (
	ErrConfirmNameMismatch    = errors.New("the typed name does not match the board name")
	ErrTaskNotActive          = errors.New("archived and trashed tasks are read-only")
	ErrTaskNotTrashed         = errors.New("only tasks in the trash can be permanently deleted")
	ErrInvalidStateTransition = errors.New("the task is not in a state that allows this action")
)

// ConflictError is returned when a PATCH was based on an old version.
// Current is the task as it is stored now, so the client can show it.
type ConflictError struct {
	Current model.Task
}

func (e *ConflictError) Error() string {
	return "task was changed by someone else"
}

type FieldError struct {
	Field   string
	Message string
}

// ValidationError collects every invalid field of a request, so the client
// can show all problems at once instead of one per try.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Add(field, message string) {
	e.Fields = append(e.Fields, FieldError{Field: field, Message: message})
}

// Err returns nil when nothing was added, so callers can write
// `if err := v.Err(); err != nil`.
func (e *ValidationError) Err() error {
	if len(e.Fields) == 0 {
		return nil
	}
	return e
}

func (e *ValidationError) Error() string {
	msgs := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		msgs[i] = f.Field + ": " + f.Message
	}
	return "validation failed: " + strings.Join(msgs, "; ")
}
