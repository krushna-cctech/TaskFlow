package transport

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/krushna-cctech/TaskFlow/internal/middleware"
	"github.com/krushna-cctech/TaskFlow/internal/service"
)

func TestHealthEndpoint(t *testing.T) {
	handler := NewHandler(service.New(), quietLogger())
	response := request(t, handler, http.MethodGet, "/health", "", http.StatusOK)

	if response.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("expected application/json content type, got %q", response.Header().Get("Content-Type"))
	}
	if body := strings.TrimSpace(response.Body.String()); body != `{"status":"ok"}` {
		t.Fatalf("unexpected health response: %s", body)
	}
}

func TestHealthEndpointRejectsOtherMethods(t *testing.T) {
	handler := NewHandler(service.New(), quietLogger())
	request(t, handler, http.MethodPost, "/health", "", http.StatusMethodNotAllowed)
}

func TestBoardAndTaskLifecycle(t *testing.T) {
	handler := NewHandler(service.New(), quietLogger())

	createdBoard := request(t, handler, http.MethodPost, "/api/v1/boards", `{"name":"  Demo board  "}`, http.StatusCreated)
	board := decodeObject(t, createdBoard)
	boardID := int64(board["id"].(float64))
	columns := board["columns"].([]interface{})
	column := columns[0].(map[string]interface{})
	columnID := int64(column["id"].(float64))
	if board["name"] != "Demo board" || len(columns) != 3 {
		t.Fatalf("unexpected board response: %#v", board)
	}

	createdTask := request(t, handler, http.MethodPost, "/api/v1/boards/"+strconv.FormatInt(boardID, 10)+"/tasks",
		`{"column_id":`+strconv.FormatInt(columnID, 10)+`,"title":"  First task  "}`, http.StatusCreated)
	task := decodeObject(t, createdTask)
	taskID := int64(task["id"].(float64))
	if task["title"] != "First task" || task["state"] != "active" {
		t.Fatalf("unexpected task response: %#v", task)
	}

	request(t, handler, http.MethodPost, "/api/v1/tasks/"+strconv.FormatInt(taskID, 10)+"/archive", "", http.StatusOK)
	archived := request(t, handler, http.MethodGet, "/api/v1/tasks/"+strconv.FormatInt(taskID, 10), "", http.StatusOK)
	if state := decodeObject(t, archived)["state"]; state != "archived" {
		t.Fatalf("expected archived task, got state %v", state)
	}

	trashed := request(t, handler, http.MethodPost, "/api/v1/tasks/"+strconv.FormatInt(taskID, 10)+"/trash", "", http.StatusOK)
	if state := decodeObject(t, trashed)["state"]; state != "trashed" {
		t.Fatalf("expected trashed task, got state %v", state)
	}
	restored := request(t, handler, http.MethodPost, "/api/v1/tasks/"+strconv.FormatInt(taskID, 10)+"/restore", "", http.StatusOK)
	if state := decodeObject(t, restored)["state"]; state != "archived" {
		t.Fatalf("expected restore to return task to archive, got state %v", state)
	}
	unarchived := request(t, handler, http.MethodPost, "/api/v1/tasks/"+strconv.FormatInt(taskID, 10)+"/unarchive", "", http.StatusOK)
	if state := decodeObject(t, unarchived)["state"]; state != "active" {
		t.Fatalf("expected unarchived task to be active, got state %v", state)
	}
	request(t, handler, http.MethodPost, "/api/v1/tasks/"+strconv.FormatInt(taskID, 10)+"/trash", "", http.StatusOK)
	request(t, handler, http.MethodDelete, "/api/v1/tasks/"+strconv.FormatInt(taskID, 10), "", http.StatusNoContent)
	request(t, handler, http.MethodGet, "/api/v1/tasks/"+strconv.FormatInt(taskID, 10), "", http.StatusNotFound)
}

func TestMoveTaskAndFilterTaskList(t *testing.T) {
	handler := NewHandler(service.New(), quietLogger())
	boardResponse := request(t, handler, http.MethodPost, "/api/v1/boards", `{"name":"Move test"}`, http.StatusCreated)
	board := decodeObject(t, boardResponse)
	boardID := int64(board["id"].(float64))
	columns := board["columns"].([]interface{})
	sourceID := int64(columns[0].(map[string]interface{})["id"].(float64))
	targetID := int64(columns[1].(map[string]interface{})["id"].(float64))
	boardPath := "/api/v1/boards/" + strconv.FormatInt(boardID, 10)

	firstResponse := request(t, handler, http.MethodPost, boardPath+"/tasks",
		`{"column_id":`+strconv.FormatInt(sourceID, 10)+`,"title":"Move this","priority":"high"}`, http.StatusCreated)
	firstID := int64(decodeObject(t, firstResponse)["id"].(float64))
	targetResponse := request(t, handler, http.MethodPost, boardPath+"/tasks",
		`{"column_id":`+strconv.FormatInt(targetID, 10)+`,"title":"Target","priority":"low"}`, http.StatusCreated)
	targetTask := decodeObject(t, targetResponse)
	targetTaskID := int64(targetTask["id"].(float64))

	moveBody := `{"column_id":` + strconv.FormatInt(targetID, 10) + `,"before_task_id":` + strconv.FormatInt(targetTaskID, 10) + `}`
	moved := request(t, handler, http.MethodPost, "/api/v1/tasks/"+strconv.FormatInt(firstID, 10)+"/move", moveBody, http.StatusOK)
	if movedTask := decodeObject(t, moved); int64(movedTask["column_id"].(float64)) != targetID {
		t.Fatalf("task was not moved to target column: %#v", movedTask)
	}

	list := request(t, handler, http.MethodGet, boardPath+"/tasks?column_id="+strconv.FormatInt(targetID, 10)+"&priority=high", "", http.StatusOK)
	items := decodeObject(t, list)["items"].([]interface{})
	if len(items) != 1 || int64(items[0].(map[string]interface{})["id"].(float64)) != firstID {
		t.Fatalf("unexpected filtered task list: %#v", items)
	}
}

func TestTaskPatchClearsDescriptionAndDetectsVersionConflict(t *testing.T) {
	handler := NewHandler(service.New(), quietLogger())
	boardResponse := request(t, handler, http.MethodPost, "/api/v1/boards", `{"name":"Patch test"}`, http.StatusCreated)
	board := decodeObject(t, boardResponse)
	boardID := int64(board["id"].(float64))
	column := board["columns"].([]interface{})[0].(map[string]interface{})
	columnID := int64(column["id"].(float64))

	taskResponse := request(t, handler, http.MethodPost, "/api/v1/boards/"+strconv.FormatInt(boardID, 10)+"/tasks",
		`{"column_id":`+strconv.FormatInt(columnID, 10)+`,"title":"Before","description":"remove me"}`, http.StatusCreated)
	taskID := int64(decodeObject(t, taskResponse)["id"].(float64))
	taskPath := "/api/v1/tasks/" + strconv.FormatInt(taskID, 10)

	updated := request(t, handler, http.MethodPatch, taskPath, `{"version":1,"title":"After","description":null}`, http.StatusOK)
	updatedTask := decodeObject(t, updated)
	if updatedTask["version"] != float64(2) || updatedTask["title"] != "After" || updatedTask["description"] != nil {
		t.Fatalf("unexpected updated task: %#v", updatedTask)
	}

	conflict := request(t, handler, http.MethodPatch, taskPath, `{"version":1,"title":"Stale"}`, http.StatusConflict)
	conflictBody := decodeObject(t, conflict)
	current := conflictBody["current"].(map[string]interface{})
	if current["title"] != "After" {
		t.Fatalf("conflict response missing current task: %#v", conflictBody)
	}
}

func TestMiddlewareAddsRequestID(t *testing.T) {
	handler := NewHandler(service.New(), quietLogger())
	response := request(t, handler, http.MethodGet, "/not-a-route", "", http.StatusNotFound)
	if response.Header().Get("X-Request-ID") == "" {
		t.Fatal("expected middleware to add X-Request-ID")
	}
}

func TestRecoveryMiddlewareReturnsServerError(t *testing.T) {
	handler := middleware.Recovery(quietLogger())(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("test panic")
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, response.Code)
	}
	if response.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("expected JSON error content type, got %q", response.Header().Get("Content-Type"))
	}
	if body := strings.TrimSpace(response.Body.String()); body != `{"error":{"code":"internal_error","message":"An unexpected error occurred."}}` {
		t.Fatalf("unexpected recovery response: %s", body)
	}
}

func request(t *testing.T, handler http.Handler, method, path, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(method, path, bytes.NewBufferString(body)))
	if response.Code != status {
		t.Fatalf("%s %s: expected status %d, got %d; body=%s", method, path, status, response.Code, response.Body.String())
	}
	return response
}

func decodeObject(t *testing.T, response *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var value map[string]interface{}
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatalf("decode response JSON: %v", err)
	}
	return value
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
