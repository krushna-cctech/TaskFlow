package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	api "github.com/krushna-cctech/TaskFlow/internal/api/generated"
	"github.com/krushna-cctech/TaskFlow/model"
	"github.com/krushna-cctech/TaskFlow/repository"
	"github.com/krushna-cctech/TaskFlow/service"
)

func encodeCreatedTask(_ context.Context, w http.ResponseWriter, response interface{}) error {
	task := response.(model.Task)
	w.Header().Set("Location", fmt.Sprintf("/api/v1/tasks/%d", task.ID))
	return writeJSON(w, http.StatusCreated, taskToAPI(task))
}

func encodeTask(_ context.Context, w http.ResponseWriter, response interface{}) error {
	return writeJSON(w, http.StatusOK, taskToAPI(response.(model.Task)))
}

// encodeTaskList writes all tasks in one page, so next_cursor is always null.
func encodeTaskList(_ context.Context, w http.ResponseWriter, response interface{}) error {
	tasks := response.([]model.Task)
	page := api.TaskPage{Items: make([]api.Task, len(tasks))}
	for i, t := range tasks {
		page.Items[i] = taskToAPI(t)
	}
	return writeJSON(w, http.StatusOK, page)
}

func encodeNoContent(_ context.Context, w http.ResponseWriter, _ interface{}) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func taskToAPI(t model.Task) api.Task {
	overdue := t.IsOverdue
	out := api.Task{
		Id:          t.ID,
		BoardId:     t.BoardID,
		ColumnId:    t.ColumnID,
		Title:       t.Title,
		Description: t.Description,
		Priority:    (*api.TaskPriority)(t.Priority),
		State:       api.TaskState(t.State),
		Position:    t.Position,
		IsOverdue:   &overdue,
		Version:     t.Version,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
	}
	if t.DueDate != nil {
		out.DueDate = &openapi_types.Date{Time: *t.DueDate}
	}
	return out
}

type fieldError = struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// encodeError maps errors to the status codes and error codes in swagger.yaml.
func encodeError(_ context.Context, err error, w http.ResponseWriter) {
	var (
		validation *service.ValidationError
		conflict   *service.ConflictError
	)

	switch {
	case errors.As(err, &conflict):
		var body api.TaskConflictError
		current := taskToAPI(conflict.Current)
		body.Current = &current
		body.Error.Code = api.TaskConflictErrorErrorCodeVersionConflict
		body.Error.Message = "This task was changed by someone else."
		_ = writeJSON(w, http.StatusConflict, body)

	case errors.As(err, &validation):
		details := make([]fieldError, len(validation.Fields))
		for i, f := range validation.Fields {
			details[i] = fieldError{Field: f.Field, Message: f.Message}
		}
		writeError(w, http.StatusUnprocessableEntity, api.ErrorErrorCodeValidationFailed, "Some fields are invalid.", details)

	case errors.Is(err, ErrInvalidID):
		writeError(w, http.StatusBadRequest, api.ErrorErrorCodeInvalidId, "The id must be a positive integer.", nil)
	case errors.Is(err, ErrInvalidJSON):
		writeError(w, http.StatusBadRequest, api.ErrorErrorCodeInvalidJson, "The request body is not valid JSON.", nil)
	case errors.Is(err, service.ErrBoardNotFound):
		writeError(w, http.StatusNotFound, api.ErrorErrorCodeNotFound, "Board not found.", nil)
	case errors.Is(err, repository.ErrTaskNotFound):
		writeError(w, http.StatusNotFound, api.ErrorErrorCodeNotFound, "Task not found.", nil)
	default:
		writeError(w, http.StatusInternalServerError, api.ErrorErrorCodeInternalError, "An unexpected error occurred.", nil)
	}
}

func writeError(w http.ResponseWriter, status int, code api.ErrorErrorCode, message string, details []fieldError) {
	var body api.Error
	body.Error.Code = code
	body.Error.Message = message
	if len(details) > 0 {
		body.Error.Details = &details
	}
	_ = writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, body interface{}) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(body)
}
