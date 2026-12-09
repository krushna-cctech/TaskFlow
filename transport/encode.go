package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/krushna-cctech/TaskFlow/endpoint"
	api "github.com/krushna-cctech/TaskFlow/internal/api/generated"
	"github.com/krushna-cctech/TaskFlow/model"
	"github.com/krushna-cctech/TaskFlow/repository"
	"github.com/krushna-cctech/TaskFlow/service"
)

// ---------- Boards ----------

// A board is sent as the generated BoardSummary: id, name, created_at and
// updated_at. boardList is the body of GET /boards.
type boardList struct {
	Items []api.BoardSummary `json:"items"`
}

func encodeBoardList(_ context.Context, w http.ResponseWriter, response interface{}) error {
	boards := response.([]model.Board)
	body := boardList{Items: make([]api.BoardSummary, len(boards))}
	for i, b := range boards {
		body.Items[i] = boardToAPI(b)
	}
	return writeJSON(w, http.StatusOK, body)
}

func encodeBoard(_ context.Context, w http.ResponseWriter, response interface{}) error {
	return writeJSON(w, http.StatusOK, boardToAPI(response.(model.Board)))
}

// encodeCreatedBoard answers 201 with a Location header pointing at the
// new board.
func encodeCreatedBoard(_ context.Context, w http.ResponseWriter, response interface{}) error {
	board := response.(model.Board)
	w.Header().Set("Location", fmt.Sprintf("/api/v1/boards/%d", board.ID))
	return writeJSON(w, http.StatusCreated, boardToAPI(board))
}

func encodeEmptyTrash(_ context.Context, w http.ResponseWriter, response interface{}) error {
	result := response.(endpoint.EmptyTrashResponse)
	return writeJSON(w, http.StatusOK, api.EmptyTrashResponse{DeletedCount: result.DeletedCount})
}

func boardToAPI(b model.Board) api.BoardSummary {
	return api.BoardSummary{Id: b.ID, Name: b.Name, CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt}
}

// ---------- Tasks ----------

// taskResponse is the JSON shape of a task. Nullable fields are always
// sent, as null when they are not set.
type taskResponse struct {
	ID          int64      `json:"id"`
	BoardID     int64      `json:"board_id"`
	Title       string     `json:"title"`
	Description *string    `json:"description"`
	DueDate     *string    `json:"due_date"`
	Priority    *string    `json:"priority"`
	Status      string     `json:"status"`
	State       string     `json:"state"`
	ArchivedAt  *time.Time `json:"archived_at"`
	TrashedAt   *time.Time `json:"trashed_at"`
	Version     int        `json:"version"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type taskPage struct {
	Items      []taskResponse `json:"items"`
	NextCursor *string        `json:"next_cursor"`
}

func encodeTask(_ context.Context, w http.ResponseWriter, response interface{}) error {
	return writeJSON(w, http.StatusOK, taskToAPI(response.(model.Task)))
}

// encodeCreatedTask answers 201 with a Location header pointing at the new task.
func encodeCreatedTask(_ context.Context, w http.ResponseWriter, response interface{}) error {
	task := response.(model.Task)
	w.Header().Set("Location", fmt.Sprintf("/api/v1/tasks/%d", task.ID))
	return writeJSON(w, http.StatusCreated, taskToAPI(task))
}

func encodeTaskPage(_ context.Context, w http.ResponseWriter, response interface{}) error {
	page := response.(model.TaskPage)
	body := taskPage{Items: make([]taskResponse, len(page.Items)), NextCursor: page.NextCursor}
	for i, t := range page.Items {
		body.Items[i] = taskToAPI(t)
	}
	return writeJSON(w, http.StatusOK, body)
}

func taskToAPI(t model.Task) taskResponse {
	out := taskResponse{
		ID:          t.ID,
		BoardID:     t.BoardID,
		Title:       t.Title,
		Description: t.Description,
		Priority:    t.Priority,
		Status:      t.Status,
		State:       t.State,
		ArchivedAt:  t.ArchivedAt,
		TrashedAt:   t.TrashedAt,
		Version:     t.Version,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
	}
	if t.DueDate != nil {
		date := t.DueDate.Format(dateLayout)
		out.DueDate = &date
	}
	return out
}

// ---------- Shared ----------

// encodeNoContent is for deletes: 204 and no body.
func encodeNoContent(_ context.Context, w http.ResponseWriter, _ interface{}) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type fieldError = struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// conflictResponse is the 409 body for an edit based on an old version: the
// usual error plus the task as it is stored now.
type conflictResponse struct {
	Error struct {
		Code    api.ErrorErrorCode `json:"code"`
		Message string             `json:"message"`
	} `json:"error"`
	Current taskResponse `json:"current"`
}

// encodeError maps every error from the decoders and the service to a status
// code and an error code.
func encodeError(_ context.Context, err error, w http.ResponseWriter) {
	var (
		validation *service.ValidationError
		conflict   *service.ConflictError
	)

	switch {
	// 409 with the latest task, so the client can show what changed.
	case errors.As(err, &conflict):
		var body conflictResponse
		body.Error.Code = api.ErrorErrorCodeVersionConflict
		body.Error.Message = "This task was changed by someone else."
		body.Current = taskToAPI(conflict.Current)
		_ = writeJSON(w, http.StatusConflict, body)

	// 422 with one entry per invalid field.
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
	case errors.Is(err, repository.ErrBoardNotFound):
		writeError(w, http.StatusNotFound, api.ErrorErrorCodeNotFound, "Board not found.", nil)
	case errors.Is(err, repository.ErrTaskNotFound):
		writeError(w, http.StatusNotFound, api.ErrorErrorCodeNotFound, "Task not found.", nil)
	case errors.Is(err, service.ErrTaskNotActive):
		writeError(w, http.StatusConflict, api.ErrorErrorCodeTaskNotActive, "Archived and trashed tasks are read-only.", nil)
	case errors.Is(err, service.ErrTaskNotTrashed):
		writeError(w, http.StatusConflict, api.ErrorErrorCodeTaskNotTrashed, "Only tasks in the trash can be permanently deleted.", nil)
	case errors.Is(err, service.ErrInvalidStateTransition):
		writeError(w, http.StatusConflict, api.ErrorErrorCodeInvalidStateTransition, "The task is not in a state that allows this action.", nil)
	default:
		writeError(w, http.StatusInternalServerError, api.ErrorErrorCodeInternalError, "Something went wrong. Please try again.", nil)
	}
}

// writeError writes the {"error": {code, message, details}} body.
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
