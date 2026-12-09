package transport

import (
	"net/http"
	"time"

	kitendpoint "github.com/go-kit/kit/endpoint"
	"github.com/go-kit/kit/transport"
	httptransport "github.com/go-kit/kit/transport/http"
	"github.com/go-kit/log"
	"github.com/gorilla/mux"

	"github.com/krushna-cctech/TaskFlow/endpoint"
	api "github.com/krushna-cctech/TaskFlow/internal/api/generated"
)

// MakeHTTPHandler connects every route of swagger.yaml to its endpoint,
// with a decoder (HTTP -> request struct) and an encoder (result -> JSON).
func MakeHTTPHandler(e endpoint.Endpoints, logger log.Logger) http.Handler {
	options := []httptransport.ServerOption{
		httptransport.ServerErrorHandler(transport.NewLogErrorHandler(logger)),
		httptransport.ServerErrorEncoder(encodeError),
	}
	// server builds a go-kit HTTP handler: decode, call the endpoint, encode.
	server := func(ep kitendpoint.Endpoint, dec httptransport.DecodeRequestFunc, enc httptransport.EncodeResponseFunc) http.Handler {
		return httptransport.NewServer(ep, dec, enc, options...)
	}

	r := mux.NewRouter()

	// Unknown paths and wrong methods also answer in the API error format.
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
	const v1 = "/api/v1"

	// Boards
	r.Path(v1 + "/boards").Methods(http.MethodGet).Handler(server(e.ListBoards, decodeNoRequest, encodeBoardList))
	r.Path(v1 + "/boards").Methods(http.MethodPost).Handler(server(e.CreateBoard, decodeCreateBoardRequest, encodeCreatedBoard))
	r.Path(v1 + "/boards/{boardId}").Methods(http.MethodGet).Handler(server(e.GetBoard, decodeIDRequest("boardId"), encodeBoard))
	r.Path(v1 + "/boards/{boardId}").Methods(http.MethodPatch).Handler(server(e.RenameBoard, decodeRenameBoardRequest, encodeBoard))
	r.Path(v1 + "/boards/{boardId}").Methods(http.MethodDelete).Handler(server(e.DeleteBoard, decodeDeleteBoardRequest, encodeNoContent))

	// Tasks
	r.Path(v1 + "/boards/{boardId}/tasks").Methods(http.MethodGet).Handler(server(e.ListTasks, decodeListTasksRequest, encodeTaskPage))
	r.Path(v1 + "/boards/{boardId}/tasks").Methods(http.MethodPost).Handler(server(e.CreateTask, decodeCreateTaskRequest, encodeCreatedTask))
	r.Path(v1 + "/tasks/{taskId}").Methods(http.MethodGet).Handler(server(e.GetTask, decodeIDRequest("taskId"), encodeTask))
	r.Path(v1 + "/tasks/{taskId}").Methods(http.MethodPatch).Handler(server(e.UpdateTask, decodeUpdateTaskRequest, encodeTask))
	r.Path(v1 + "/tasks/{taskId}/move").Methods(http.MethodPost).Handler(server(e.MoveTask, decodeMoveTaskRequest, encodeTask))

	// Archive and trash
	r.Path(v1 + "/tasks/{taskId}/archive").Methods(http.MethodPost).Handler(server(e.ArchiveTask, decodeIDRequest("taskId"), encodeTask))
	r.Path(v1 + "/tasks/{taskId}/unarchive").Methods(http.MethodPost).Handler(server(e.UnarchiveTask, decodeIDRequest("taskId"), encodeTask))
	r.Path(v1 + "/tasks/{taskId}/trash").Methods(http.MethodPost).Handler(server(e.TrashTask, decodeIDRequest("taskId"), encodeTask))
	r.Path(v1 + "/tasks/{taskId}/restore").Methods(http.MethodPost).Handler(server(e.RestoreTask, decodeIDRequest("taskId"), encodeTask))
	r.Path(v1 + "/tasks/{taskId}").Methods(http.MethodDelete).Handler(server(e.DeleteTask, decodeIDRequest("taskId"), encodeNoContent))
	r.Path(v1 + "/boards/{boardId}/trash").Methods(http.MethodDelete).Handler(server(e.EmptyTrash, decodeIDRequest("boardId"), encodeEmptyTrash))

	return logRequests(logger, r)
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

// logRequests writes one log line per request: method, path, status, time.
func logRequests(logger log.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(rec, r)
		_ = logger.Log("method", r.Method, "path", r.URL.Path, "status", rec.status, "took", time.Since(start))
	})
}
