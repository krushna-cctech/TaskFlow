package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/mux"
	api "github.com/krushna-cctech/TaskFlow/internal/api/generated"
	"github.com/krushna-cctech/TaskFlow/internal/service"
)

type Handler struct {
	service *service.Service
	logger  *slog.Logger
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Details []struct {
			Field   string `json:"field"`
			Message string `json:"message"`
		} `json:"details,omitempty"`
	} `json:"error"`
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

var requestSequence atomic.Uint64

func NewHandler(svc *service.Service, logger *slog.Logger) http.Handler {
	if svc == nil {
		panic("transport: service must not be nil")
	}
	if logger == nil {
		logger = slog.Default()
	}

	h := &Handler{service: svc, logger: logger}
	router := mux.NewRouter()
	router.NotFoundHandler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "Endpoint not found.")
	})
	router.HandleFunc("/health", h.health).Methods(http.MethodGet)
	apiRouter := router.PathPrefix("/api/v1").Subrouter()
	apiRouter.HandleFunc("/boards", h.listBoards).Methods(http.MethodGet)
	apiRouter.HandleFunc("/boards", h.createBoard).Methods(http.MethodPost)
	apiRouter.HandleFunc("/boards/{boardId:[0-9]+}", h.getBoard).Methods(http.MethodGet)
	apiRouter.HandleFunc("/boards/{boardId:[0-9]+}", h.renameBoard).Methods(http.MethodPatch)
	apiRouter.HandleFunc("/boards/{boardId:[0-9]+}", h.deleteBoard).Methods(http.MethodDelete)
	apiRouter.HandleFunc("/boards/{boardId:[0-9]+}/tasks", h.listTasks).Methods(http.MethodGet)
	apiRouter.HandleFunc("/boards/{boardId:[0-9]+}/tasks", h.createTask).Methods(http.MethodPost)
	apiRouter.HandleFunc("/boards/{boardId:[0-9]+}/trash", h.emptyTrash).Methods(http.MethodDelete)
	apiRouter.HandleFunc("/tasks/{taskId:[0-9]+}", h.getTask).Methods(http.MethodGet)
	apiRouter.HandleFunc("/tasks/{taskId:[0-9]+}", h.updateTask).Methods(http.MethodPatch)
	apiRouter.HandleFunc("/tasks/{taskId:[0-9]+}", h.deleteTask).Methods(http.MethodDelete)
	apiRouter.HandleFunc("/tasks/{taskId:[0-9]+}/move", h.moveTask).Methods(http.MethodPost)
	apiRouter.HandleFunc("/tasks/{taskId:[0-9]+}/archive", h.taskAction("archive")).Methods(http.MethodPost)
	apiRouter.HandleFunc("/tasks/{taskId:[0-9]+}/unarchive", h.taskAction("unarchive")).Methods(http.MethodPost)
	apiRouter.HandleFunc("/tasks/{taskId:[0-9]+}/trash", h.taskAction("trash")).Methods(http.MethodPost)
	apiRouter.HandleFunc("/tasks/{taskId:[0-9]+}/restore", h.taskAction("restore")).Methods(http.MethodPost)

	var handler http.Handler = router
	handler = h.recoveryMiddleware(handler)
	handler = h.loggingMiddleware(handler)
	handler = h.requestIDMiddleware(handler)
	return handler
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) listBoards(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": h.service.ListBoards()})
}

func (h *Handler) createBoard(w http.ResponseWriter, r *http.Request) {
	var request api.BoardNameRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	board, err := h.service.CreateBoard(request.Name)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	w.Header().Set("Location", fmt.Sprintf("/api/v1/boards/%d", board.Id))
	writeJSON(w, http.StatusCreated, board)
}

func (h *Handler) getBoard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "boardId")
	if !ok {
		return
	}
	board, err := h.service.GetBoard(id)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, board)
}

func (h *Handler) renameBoard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "boardId")
	if !ok {
		return
	}
	var request api.BoardNameRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	board, err := h.service.RenameBoard(id, request.Name)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, board)
}

func (h *Handler) deleteBoard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "boardId")
	if !ok {
		return
	}
	if err := h.service.DeleteBoard(id, r.URL.Query().Get("confirm_name")); err != nil {
		h.writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listTasks(w http.ResponseWriter, r *http.Request) {
	boardID, ok := pathID(w, r, "boardId")
	if !ok {
		return
	}
	query := r.URL.Query()
	filters := service.TaskFilters{
		State:  api.TaskState(query.Get("state")),
		Query:  query.Get("q"),
		Cursor: query.Get("cursor"),
		Limit:  50,
	}
	if raw := query.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", "Limit must be an integer.")
			return
		}
		filters.Limit = limit
	}
	if raw := query.Get("column_id"); raw != "" {
		columnID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || columnID < 1 {
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", "Column ID must be a positive integer.")
			return
		}
		filters.ColumnID = columnID
	}
	if raw := query.Get("assignee_id"); raw != "" {
		assigneeID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || assigneeID < 1 {
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", "Assignee ID must be a positive integer.")
			return
		}
		filters.AssigneeID = &assigneeID
	}
	if raw := query.Get("unassigned"); raw != "" {
		unassigned, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", "unassigned must be true or false.")
			return
		}
		filters.Unassigned = unassigned
	}
	for _, priority := range query["priority"] {
		filters.Priorities = append(filters.Priorities, api.TaskPriority(priority))
	}
	var err error
	filters.DueFrom, err = parseQueryDate(query.Get("due_from"))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "due_from must use YYYY-MM-DD format.")
		return
	}
	filters.DueTo, err = parseQueryDate(query.Get("due_to"))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "due_to must use YYYY-MM-DD format.")
		return
	}
	if raw := query.Get("overdue"); raw != "" {
		overdue, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", "overdue must be true or false.")
			return
		}
		filters.Overdue = &overdue
	}
	page, err := h.service.ListTasks(boardID, filters)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *Handler) createTask(w http.ResponseWriter, r *http.Request) {
	boardID, ok := pathID(w, r, "boardId")
	if !ok {
		return
	}
	var request api.CreateTaskRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	task, err := h.service.CreateTask(boardID, request)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	w.Header().Set("Location", fmt.Sprintf("/api/v1/tasks/%d", task.Id))
	writeJSON(w, http.StatusCreated, task)
}

func (h *Handler) getTask(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "taskId")
	if !ok {
		return
	}
	task, err := h.service.GetTask(id)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) updateTask(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "taskId")
	if !ok {
		return
	}
	input, err := decodeUpdateTask(w, r)
	if err != nil {
		if errors.Is(err, errJSONAlreadyWritten) {
			return
		}
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", err.Error())
		return
	}
	task, err := h.service.UpdateTask(id, input)
	if err != nil {
		if errors.Is(err, service.ErrVersionConflict) {
			writeTaskConflict(w, task)
			return
		}
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) moveTask(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "taskId")
	if !ok {
		return
	}
	var request api.MoveTaskRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	task, err := h.service.MoveTask(id, request.ColumnId, request.BeforeTaskId)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) taskAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "taskId")
		if !ok {
			return
		}
		task, err := h.service.ChangeTaskState(id, action)
		if err != nil {
			h.writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, task)
	}
}

func (h *Handler) deleteTask(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "taskId")
	if !ok {
		return
	}
	if err := h.service.DeleteTask(id); err != nil {
		h.writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) emptyTrash(w http.ResponseWriter, r *http.Request) {
	boardID, ok := pathID(w, r, "boardId")
	if !ok {
		return
	}
	count, err := h.service.EmptyTrash(boardID)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"deleted_count": count})
}

func (h *Handler) writeServiceError(w http.ResponseWriter, err error) {
	var fieldErr *service.FieldError
	switch {
	case errors.Is(err, service.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Resource not found.")
	case errors.Is(err, service.ErrValidation):
		message := "Request validation failed."
		if errors.As(err, &fieldErr) {
			message = fieldErr.Message
		}
		writeFieldError(w, http.StatusUnprocessableEntity, fieldErr, message)
	case errors.Is(err, service.ErrTaskNotActive):
		writeError(w, http.StatusConflict, "task_not_active", err.Error())
	case errors.Is(err, service.ErrInvalidTransition):
		writeError(w, http.StatusConflict, "invalid_state_transition", err.Error())
	case errors.Is(err, service.ErrTaskNotTrashed):
		writeError(w, http.StatusConflict, "task_not_trashed", err.Error())
	case errors.Is(err, service.ErrConfirmName):
		writeError(w, http.StatusUnprocessableEntity, "confirm_name_mismatch", "The typed name does not match the board name.")
	default:
		h.logger.Error("request failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
	}
}

func (h *Handler) requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := fmt.Sprintf("req-%d", requestSequence.Add(1))
		w.Header().Set("X-Request-ID", requestID)
		next.ServeHTTP(w, r.WithContext(contextWithRequestID(r, requestID)))
	})
}

func (h *Handler) recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				h.logger.ErrorContext(r.Context(), "panic handling HTTP request", "panic", recovered)
				if recorder, ok := w.(*statusWriter); !ok || !recorder.wroteHeader {
					writeError(w, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
				}
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder := &statusWriter{ResponseWriter: w}
		start := time.Now()
		next.ServeHTTP(recorder, r)
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		h.logger.InfoContext(r.Context(), "HTTP request",
			"request_id", requestIDFromContext(r),
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"duration", time.Since(start),
		)
	})
}

func (w *statusWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(body []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	value := mux.Vars(r)[name]
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID must be a positive integer.")
		return 0, false
	}
	return id, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination interface{}) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must contain valid JSON.")
		return false
	}
	var extra interface{}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must contain a single JSON value.")
		return false
	}
	return true
}

func decodeUpdateTask(w http.ResponseWriter, r *http.Request) (service.UpdateTaskInput, error) {
	var fields map[string]json.RawMessage
	if !decodeJSON(w, r, &fields) {
		return service.UpdateTaskInput{}, errJSONAlreadyWritten
	}
	versionRaw, ok := fields["version"]
	if !ok {
		return service.UpdateTaskInput{}, errors.New("version is required")
	}
	var input service.UpdateTaskInput
	if err := json.Unmarshal(versionRaw, &input.Version); err != nil || input.Version < 1 {
		return service.UpdateTaskInput{}, errors.New("version must be a positive integer")
	}
	if len(fields) < 2 {
		return service.UpdateTaskInput{}, errors.New("at least one task field must be provided with version")
	}
	for key, raw := range fields {
		switch key {
		case "version":
		case "title":
			var value string
			if err := json.Unmarshal(raw, &value); err != nil {
				return service.UpdateTaskInput{}, errors.New("title must be a string")
			}
			input.Title = &value
		case "description":
			input.DescriptionSet = true
			if !isJSONNull(raw) {
				var value string
				if err := json.Unmarshal(raw, &value); err != nil {
					return service.UpdateTaskInput{}, errors.New("description must be a string or null")
				}
				input.Description = &value
			}
		case "assignee_id":
			input.AssigneeSet = true
			if !isJSONNull(raw) {
				var value int64
				if err := json.Unmarshal(raw, &value); err != nil || value < 1 {
					return service.UpdateTaskInput{}, errors.New("assignee_id must be a positive integer or null")
				}
				input.AssigneeID = &value
			}
		case "due_date":
			input.DueDateSet = true
			if !isJSONNull(raw) {
				var value string
				if err := json.Unmarshal(raw, &value); err != nil {
					return service.UpdateTaskInput{}, errors.New("due_date must be a date or null")
				}
				date, err := time.Parse("2006-01-02", value)
				if err != nil {
					return service.UpdateTaskInput{}, errors.New("due_date must use YYYY-MM-DD format")
				}
				input.DueDate = &date
			}
		case "priority":
			input.PrioritySet = true
			if !isJSONNull(raw) {
				var value api.TaskPriority
				if err := json.Unmarshal(raw, &value); err != nil {
					return service.UpdateTaskInput{}, errors.New("priority must be a string or null")
				}
				input.Priority = &value
			}
		default:
			return service.UpdateTaskInput{}, fmt.Errorf("unknown field %q", key)
		}
	}
	return input, nil
}

var errJSONAlreadyWritten = errors.New("JSON error response already written")

type requestIDContextKey struct{}

func contextWithRequestID(r *http.Request, requestID string) context.Context {
	return context.WithValue(r.Context(), requestIDContextKey{}, requestID)
}

func requestIDFromContext(r *http.Request) string {
	requestID, _ := r.Context().Value(requestIDContextKey{}).(string)
	return requestID
}

func isJSONNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
}

func parseQueryDate(value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	date, err := time.Parse("2006-01-02", value)
	if err != nil {
		return nil, err
	}
	return &date, nil
}

func writeFieldError(w http.ResponseWriter, status int, fieldErr *service.FieldError, message string) {
	body := errorBody{}
	body.Error.Code = "validation_failed"
	body.Error.Message = message
	if fieldErr != nil {
		body.Error.Details = []struct {
			Field   string `json:"field"`
			Message string `json:"message"`
		}{{Field: fieldErr.Field, Message: fieldErr.Message}}
	}
	writeJSON(w, status, body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	body := errorBody{}
	body.Error.Code = code
	body.Error.Message = message
	writeJSON(w, status, body)
}

func writeTaskConflict(w http.ResponseWriter, task api.Task) {
	body := api.TaskConflictError{Current: &task}
	body.Error.Code = api.TaskConflictErrorErrorCode("version_conflict")
	body.Error.Message = "This task was changed by someone else."
	writeJSON(w, http.StatusConflict, body)
}

func writeJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Error("encode HTTP response", "error", err)
	}
}
