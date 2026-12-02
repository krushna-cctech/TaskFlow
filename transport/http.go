package transport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-kit/kit/transport"
	httptransport "github.com/go-kit/kit/transport/http"
	"github.com/go-kit/log"
	"github.com/gorilla/mux"

	"github.com/krushna-cctech/TaskFlow/endpoint"
	api "github.com/krushna-cctech/TaskFlow/internal/api/generated"
	"github.com/krushna-cctech/TaskFlow/model"
)

var (
	ErrInvalidID   = errors.New("invalid id")
	ErrInvalidJSON = errors.New("invalid JSON body")
)

func MakeHTTPHandler(e endpoint.Endpoints, logger log.Logger) http.Handler {
	options := []httptransport.ServerOption{
		httptransport.ServerErrorHandler(transport.NewLogErrorHandler(logger)),
		httptransport.ServerErrorEncoder(encodeError),
	}

	r := mux.NewRouter()
	r.NotFoundHandler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, api.ErrorErrorCodeNotFound, "Endpoint not found.", nil)
	})
	r.MethodNotAllowedHandler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, api.ErrorErrorCodeMethodNotAllowed, "The method is not allowed for this resource.", nil)
	})

	r.Path("/health").Methods(http.MethodGet).HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = writeJSON(w, http.StatusOK, api.Health{Status: api.Ok})
	})

	// Full paths on the main router (no subrouter), so a wrong method gets
	// 405 instead of 404.
	r.Path("/api/v1/boards/{boardId}/tasks").Methods(http.MethodPost).Handler(httptransport.NewServer(
		e.CreateTask, decodeCreateTaskRequest, encodeCreatedTask, options...))
	r.Path("/api/v1/boards/{boardId}/tasks").Methods(http.MethodGet).Handler(httptransport.NewServer(
		e.ListTasks, decodeListTasksRequest, encodeTaskList, options...))
	r.Path("/api/v1/tasks/{taskId}").Methods(http.MethodGet).Handler(httptransport.NewServer(
		e.GetTask, decodeTaskIDRequest, encodeTask, options...))
	r.Path("/api/v1/tasks/{taskId}").Methods(http.MethodPatch).Handler(httptransport.NewServer(
		e.UpdateTask, decodeUpdateTaskRequest, encodeTask, options...))
	r.Path("/api/v1/tasks/{taskId}").Methods(http.MethodDelete).Handler(httptransport.NewServer(
		e.DeleteTask, decodeTaskIDRequest, encodeNoContent, options...))

	return logRequests(logger, r)
}

func decodeCreateTaskRequest(_ context.Context, r *http.Request) (interface{}, error) {
	boardID, err := pathID(r, "boardId")
	if err != nil {
		return nil, err
	}
	var body api.CreateTaskRequest
	if err := decodeJSON(r, &body); err != nil {
		return nil, err
	}

	task := model.Task{
		BoardID:     boardID,
		ColumnID:    body.ColumnId,
		Title:       body.Title,
		Description: body.Description,
		Priority:    (*string)(body.Priority),
	}
	if body.DueDate != nil {
		d := body.DueDate.Time
		task.DueDate = &d
	}
	return endpoint.CreateTaskRequest{Task: task}, nil
}

func decodeListTasksRequest(_ context.Context, r *http.Request) (interface{}, error) {
	boardID, err := pathID(r, "boardId")
	if err != nil {
		return nil, err
	}
	req := endpoint.ListTasksRequest{BoardID: boardID, Query: r.URL.Query().Get("q")}
	if s := r.URL.Query().Get("column_id"); s != "" {
		if req.ColumnID, err = strconv.ParseInt(s, 10, 64); err != nil || req.ColumnID < 1 {
			return nil, ErrInvalidID
		}
	}
	return req, nil
}

func decodeTaskIDRequest(_ context.Context, r *http.Request) (interface{}, error) {
	id, err := pathID(r, "taskId")
	if err != nil {
		return nil, err
	}
	return endpoint.IDRequest{ID: id}, nil
}

func decodeUpdateTaskRequest(_ context.Context, r *http.Request) (interface{}, error) {
	id, err := pathID(r, "taskId")
	if err != nil {
		return nil, err
	}
	var body api.UpdateTaskRequest
	if err := decodeJSON(r, &body); err != nil {
		return nil, err
	}

	update := model.TaskUpdate{
		Version:     body.Version,
		Title:       body.Title,
		Description: body.Description,
		Priority:    (*string)(body.Priority),
	}
	if body.DueDate != nil {
		d := body.DueDate.Time
		update.DueDate = &d
	}
	return endpoint.UpdateTaskRequest{ID: id, Update: update}, nil
}

// pathID reads a positive integer id from the URL path.
func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(mux.Vars(r)[name], 10, 64)
	if err != nil || id < 1 {
		return 0, ErrInvalidID
	}
	return id, nil
}

// decodeJSON reads the body into v. Unknown fields are rejected so typos in
// field names do not go unnoticed.
func decodeJSON(r *http.Request, v interface{}) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return ErrInvalidJSON
	}
	return nil
}

// statusRecorder remembers the status code so it can be logged.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// logRequests writes one log line per request.
func logRequests(logger log.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(rec, r)
		_ = logger.Log("method", r.Method, "path", r.URL.Path, "status", rec.status, "took", time.Since(start))
	})
}
