package service

import (
	"errors"
	"strings"

	"github.com/krushna-cctech/TaskFlow/model"
)

var ErrBoardNotFound = errors.New("board not found")

// ConflictError is returned when a PATCH was based on an old version.
// Current is the task as it is stored now.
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
// can show all problems at once.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Add(field, message string) {
	e.Fields = append(e.Fields, FieldError{Field: field, Message: message})
}

// Err returns nil when nothing was added.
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
