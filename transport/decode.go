package transport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	httptransport "github.com/go-kit/kit/transport/http"
	"github.com/gorilla/mux"

	"github.com/krushna-cctech/TaskFlow/endpoint"
	api "github.com/krushna-cctech/TaskFlow/internal/api/generated"
	"github.com/krushna-cctech/TaskFlow/model"
	"github.com/krushna-cctech/TaskFlow/service"
)

// Errors for requests that can't be read at all (400).
var (
	ErrInvalidID   = errors.New("invalid id")
	ErrInvalidJSON = errors.New("invalid JSON body")
)

const (
	maxBodySize  = 1 << 20 // 1 MiB
	defaultLimit = 50      // page size when ?limit= is left out
	dateLayout   = "2006-01-02"
)

// ---------- Boards ----------

// decodeNoRequest is for routes that need nothing from the request.
func decodeNoRequest(_ context.Context, _ *http.Request) (interface{}, error) {
	return nil, nil
}

func decodeCreateBoardRequest(_ context.Context, r *http.Request) (interface{}, error) {
	var body api.BoardNameRequest
	if err := decodeBody(r, &body); err != nil {
		return nil, err
	}
	return endpoint.BoardNameRequest{Name: body.Name}, nil
}

func decodeRenameBoardRequest(_ context.Context, r *http.Request) (interface{}, error) {
	id, err := pathID(r, "boardId")
	if err != nil {
		return nil, err
	}
	var body api.BoardNameRequest
	if err := decodeBody(r, &body); err != nil {
		return nil, err
	}
	return endpoint.BoardNameRequest{ID: id, Name: body.Name}, nil
}

// decodeDeleteBoardRequest reads ?confirm_name=, the name the user typed.
func decodeDeleteBoardRequest(_ context.Context, r *http.Request) (interface{}, error) {
	id, err := pathID(r, "boardId")
	if err != nil {
		return nil, err
	}
	return endpoint.DeleteBoardRequest{ID: id, ConfirmName: r.URL.Query().Get("confirm_name")}, nil
}

// ---------- Tasks ----------

// decodeListTasksRequest turns the query string into a TaskFilter. Values
// that are not even the right type (a bad date, limit=abc) are collected
// and returned as one validation error.
func decodeListTasksRequest(_ context.Context, r *http.Request) (interface{}, error) {
	boardID, err := pathID(r, "boardId")
	if err != nil {
		return nil, err
	}

	q := r.URL.Query()
	f := model.TaskFilter{
		State:      model.StateActive, // the board view is the default
		Query:      q.Get("q"),
		Priorities: q["priority"],
		Limit:      defaultLimit,
		Cursor:     q.Get("cursor"),
	}
	if s := q.Get("state"); s != "" {
		f.State = s
	}

	var v service.ValidationError
	if s := q.Get("column_id"); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 1 {
			v.Add("column_id", "column_id must be a positive integer.")
		}
		f.ColumnID = n
	}
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			v.Add("limit", "Limit must be between 1 and 200.")
		}
		f.Limit = n
	}
	if s := q.Get("overdue"); s != "" {
		b, err := strconv.ParseBool(s)
		if err != nil {
			v.Add("overdue", "overdue must be true or false.")
		}
		f.Overdue = b
	}
	f.DueFrom = queryDate(&v, q.Get("due_from"), "due_from")
	f.DueTo = queryDate(&v, q.Get("due_to"), "due_to")
	if err := v.Err(); err != nil {
		return nil, err
	}
	return endpoint.ListTasksRequest{BoardID: boardID, Filter: f}, nil
}

// decodeCreateTaskRequest reads the new task. due_date is read as a plain
// string (not the generated date type) so a wrong date gives a 422 with a
// clear message instead of a 400.
func decodeCreateTaskRequest(_ context.Context, r *http.Request) (interface{}, error) {
	boardID, err := pathID(r, "boardId")
	if err != nil {
		return nil, err
	}
	var body struct {
		ColumnID    int64   `json:"column_id"`
		Title       string  `json:"title"`
		Description *string `json:"description"`
		DueDate     *string `json:"due_date"`
		Priority    *string `json:"priority"`
	}
	if err := decodeBody(r, &body); err != nil {
		return nil, err
	}

	task := model.Task{
		BoardID:     boardID,
		ColumnID:    body.ColumnID,
		Title:       body.Title,
		Description: body.Description,
		Priority:    body.Priority,
	}
	if body.DueDate != nil {
		var v service.ValidationError
		task.DueDate = bodyDate(&v, *body.DueDate)
		if err := v.Err(); err != nil {
			return nil, err
		}
	}
	return endpoint.CreateTaskRequest{Task: task}, nil
}

// decodeUpdateTaskRequest reads a PATCH body. It is decoded into a map
// first, because we must know which fields were sent at all: a field left
// out is kept, a field sent as null is cleared.
func decodeUpdateTaskRequest(_ context.Context, r *http.Request) (interface{}, error) {
	id, err := pathID(r, "taskId")
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := decodeBody(r, &fields); err != nil {
		return nil, err
	}

	// A map accepts any key, so reject unknown fields by hand.
	for key := range fields {
		switch key {
		case "version", "title", "description", "due_date", "priority":
		default:
			return nil, ErrInvalidJSON
		}
	}

	var u model.TaskUpdate
	var v service.ValidationError

	if raw, ok := fields["version"]; !ok || isNull(raw) {
		v.Add("version", "Version is required.")
	} else if json.Unmarshal(raw, &u.Version) != nil {
		return nil, ErrInvalidJSON
	}
	if len(fields) < 2 {
		v.Add("body", "Send at least one field to change besides version.")
	}

	if raw, ok := fields["title"]; ok {
		if isNull(raw) {
			v.Add("title", "Title can't be removed.")
		} else if json.Unmarshal(raw, &u.Title) != nil {
			return nil, ErrInvalidJSON
		}
	}
	if raw, ok := fields["description"]; ok {
		u.DescriptionSet = true
		if json.Unmarshal(raw, &u.Description) != nil {
			return nil, ErrInvalidJSON
		}
	}
	if raw, ok := fields["priority"]; ok {
		u.PrioritySet = true
		if json.Unmarshal(raw, &u.Priority) != nil {
			return nil, ErrInvalidJSON
		}
	}
	if raw, ok := fields["due_date"]; ok {
		u.DueDateSet = true
		var date *string
		if json.Unmarshal(raw, &date) != nil {
			return nil, ErrInvalidJSON
		}
		if date != nil {
			u.DueDate = bodyDate(&v, *date)
		}
	}

	if err := v.Err(); err != nil {
		return nil, err
	}
	return endpoint.UpdateTaskRequest{ID: id, Update: u}, nil
}

func decodeMoveTaskRequest(_ context.Context, r *http.Request) (interface{}, error) {
	id, err := pathID(r, "taskId")
	if err != nil {
		return nil, err
	}
	var body api.MoveTaskRequest
	if err := decodeBody(r, &body); err != nil {
		return nil, err
	}
	return endpoint.MoveTaskRequest{ID: id, ColumnID: body.ColumnId, BeforeTaskID: body.BeforeTaskId}, nil
}

// ---------- Helpers ----------

// decodeIDRequest returns a decoder for routes that only need the id from
// the path, e.g. decodeIDRequest("taskId") for /tasks/{taskId}/archive.
func decodeIDRequest(name string) httptransport.DecodeRequestFunc {
	return func(_ context.Context, r *http.Request) (interface{}, error) {
		id, err := pathID(r, name)
		if err != nil {
			return nil, err
		}
		return endpoint.IDRequest{ID: id}, nil
	}
}

// pathID reads a positive integer id from the URL path.
func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(mux.Vars(r)[name], 10, 64)
	if err != nil || id < 1 {
		return 0, ErrInvalidID
	}
	return id, nil
}

// decodeBody reads a strict JSON body: at most 1 MiB, no unknown fields
// (so a typo like "titel" is not silently ignored) and exactly one value.
func decodeBody(r *http.Request, v interface{}) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxBodySize))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return ErrInvalidJSON
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		return ErrInvalidJSON // something after the first JSON value
	}
	return nil
}

func isNull(raw json.RawMessage) bool {
	return string(raw) == "null"
}

// bodyDate parses a due_date from a request body.
func bodyDate(v *service.ValidationError, s string) *time.Time {
	d, err := time.Parse(dateLayout, s)
	if err != nil {
		v.Add("due_date", "Due date must be a valid date (YYYY-MM-DD).")
		return nil
	}
	return &d
}

// queryDate parses an optional date from the query string ("" = not sent).
func queryDate(v *service.ValidationError, s, field string) *time.Time {
	if s == "" {
		return nil
	}
	d, err := time.Parse(dateLayout, s)
	if err != nil {
		v.Add(field, field+" must be a valid date (YYYY-MM-DD).")
		return nil
	}
	return &d
}
