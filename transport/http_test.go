package transport

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-kit/log"

	"github.com/krushna-cctech/TaskFlow/endpoint"
	api "github.com/krushna-cctech/TaskFlow/internal/api/generated"
	"github.com/krushna-cctech/TaskFlow/repository"
	"github.com/krushna-cctech/TaskFlow/service"
)

// newServer starts the whole API (real service and repositories) on a
// local test port.
func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	svc := service.NewService(repository.NewBoardRepository(), repository.NewTaskRepository())
	srv := httptest.NewServer(MakeHTTPHandler(endpoint.MakeServerEndpoints(svc), log.NewNopLogger()))
	t.Cleanup(srv.Close)
	return srv
}

// call sends one request and returns the response and its body.
func call(t *testing.T, srv *httptest.Server, method, path, body string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

// expect checks the status code and decodes the body into T.
func expect[T any](t *testing.T, srv *httptest.Server, status int, method, path, body string) T {
	t.Helper()
	resp, data := call(t, srv, method, path, body)
	if resp.StatusCode != status {
		t.Fatalf("%s %s: want %d, got %d %s", method, path, status, resp.StatusCode, data)
	}
	var v T
	if len(data) > 0 {
		if err := json.Unmarshal(data, &v); err != nil {
			t.Fatalf("%s %s: bad JSON %s", method, path, data)
		}
	}
	return v
}

// TestFullFlow goes through every endpoint once, in the order a user would.
func TestFullFlow(t *testing.T) {
	srv := newServer(t)
	expect[api.Health](t, srv, 200, "GET", "/health", "")

	// Boards: create, list, get, rename
	resp, data := call(t, srv, "POST", "/api/v1/boards", `{"name":"  Website  "}`)
	if resp.StatusCode != 201 || resp.Header.Get("Location") != "/api/v1/boards/1" {
		t.Fatalf("create board: %d %s", resp.StatusCode, data)
	}
	var board api.Board
	json.Unmarshal(data, &board)
	if board.Name != "Website" || len(board.Columns) != 3 {
		t.Fatalf("board: %+v", board)
	}
	todo, doing := board.Columns[0].Id, board.Columns[1].Id
	b := fmt.Sprintf("/api/v1/boards/%d", board.Id)

	list := expect[struct{ Items []api.BoardSummary }](t, srv, 200, "GET", "/api/v1/boards", "")
	if len(list.Items) != 1 {
		t.Fatalf("boards: %+v", list)
	}
	expect[api.Board](t, srv, 200, "GET", b, "")
	if got := expect[api.Board](t, srv, 200, "PATCH", b, `{"name":"Site"}`); got.Name != "Site" {
		t.Fatalf("rename: %+v", got)
	}

	// Tasks: create two, list, search, get
	task := expect[api.Task](t, srv, 201, "POST", b+"/tasks",
		fmt.Sprintf(`{"column_id":%d,"title":"Write docs","priority":"high","due_date":"2030-01-15"}`, todo))
	second := expect[api.Task](t, srv, 201, "POST", b+"/tasks", fmt.Sprintf(`{"column_id":%d,"title":"Release"}`, todo))
	tk := fmt.Sprintf("/api/v1/tasks/%d", task.Id)

	if page := expect[api.TaskPage](t, srv, 200, "GET", b+"/tasks", ""); len(page.Items) != 2 {
		t.Fatalf("list: %d items", len(page.Items))
	}
	if page := expect[api.TaskPage](t, srv, 200, "GET", b+"/tasks?q=DOCS&priority=high&due_from=2030-01-01", ""); len(page.Items) != 1 {
		t.Fatalf("search: %d items", len(page.Items))
	}
	expect[api.Task](t, srv, 200, "GET", tk, "")

	// Update: null clears a field, the version goes up, an old version conflicts
	updated := expect[api.Task](t, srv, 200, "PATCH", tk, `{"version":1,"title":"Write the docs","due_date":null}`)
	if updated.Version != 2 || updated.DueDate != nil {
		t.Fatalf("update: %+v", updated)
	}
	conflict := expect[api.TaskConflictError](t, srv, 409, "PATCH", tk, `{"version":1,"title":"Old"}`)
	if conflict.Current == nil || conflict.Current.Version != 2 {
		t.Fatalf("conflict: %+v", conflict)
	}

	// Move and reorder
	moved := expect[api.Task](t, srv, 200, "POST", fmt.Sprintf("/api/v1/tasks/%d/move", second.Id), fmt.Sprintf(`{"column_id":%d}`, doing))
	if moved.ColumnId != doing {
		t.Fatalf("move: %+v", moved)
	}
	expect[api.Task](t, srv, 200, "POST", tk+"/move", fmt.Sprintf(`{"column_id":%d,"before_task_id":%d}`, doing, second.Id))

	// Archive, unarchive, trash, restore
	for _, step := range []struct{ action, state string }{
		{"archive", "archived"}, {"unarchive", "active"}, {"trash", "trashed"}, {"restore", "active"},
	} {
		got := expect[api.Task](t, srv, 200, "POST", tk+"/"+step.action, "")
		if string(got.State) != step.state {
			t.Fatalf("%s: state %s", step.action, got.State)
		}
	}

	// Permanent delete only works from the trash
	expect[api.Error](t, srv, 409, "DELETE", tk, "")
	expect[api.Task](t, srv, 200, "POST", tk+"/trash", "")
	expect[api.Error](t, srv, 204, "DELETE", tk, "")
	expect[api.Error](t, srv, 404, "GET", tk, "")

	// Empty trash and the board counts
	expect[api.Task](t, srv, 200, "POST", fmt.Sprintf("/api/v1/tasks/%d/trash", second.Id), "")
	if got := expect[api.EmptyTrashResponse](t, srv, 200, "DELETE", b+"/trash", ""); got.DeletedCount != 1 {
		t.Fatalf("empty trash: %+v", got)
	}
	if got := expect[api.Board](t, srv, 200, "GET", b, ""); got.TaskCounts.Active+got.TaskCounts.Trashed != 0 {
		t.Fatalf("counts: %+v", got.TaskCounts)
	}

	// Delete the board: the typed name must match
	expect[api.Error](t, srv, 422, "DELETE", b+"?confirm_name=site", "")
	expect[api.Error](t, srv, 204, "DELETE", b+"?confirm_name=Site", "")
	expect[api.Error](t, srv, 404, "GET", b, "")
}

// TestErrors checks the status and error code for each kind of bad request.
func TestErrors(t *testing.T) {
	srv := newServer(t)
	call(t, srv, "POST", "/api/v1/boards", `{"name":"Board"}`) // board 1, columns 1-3
	call(t, srv, "POST", "/api/v1/boards/1/tasks", `{"column_id":1,"title":"Task"}`)

	tests := []struct {
		name, method, path, body string
		status                   int
		code                     api.ErrorErrorCode
	}{
		{"invalid id", "GET", "/api/v1/tasks/abc", "", 400, api.ErrorErrorCodeInvalidId},
		{"zero id", "GET", "/api/v1/boards/0", "", 400, api.ErrorErrorCodeInvalidId},
		{"bad json", "POST", "/api/v1/boards", `{"name":`, 400, api.ErrorErrorCodeInvalidJson},
		{"unknown field", "POST", "/api/v1/boards", `{"name":"x","color":"red"}`, 400, api.ErrorErrorCodeInvalidJson},
		{"two json values", "POST", "/api/v1/boards", `{"name":"x"}{"name":"y"}`, 400, api.ErrorErrorCodeInvalidJson},
		{"unknown patch field", "PATCH", "/api/v1/tasks/1", `{"version":1,"color":"red"}`, 400, api.ErrorErrorCodeInvalidJson},
		{"board not found", "GET", "/api/v1/boards/99", "", 404, api.ErrorErrorCodeNotFound},
		{"task not found", "POST", "/api/v1/tasks/99/archive", "", 404, api.ErrorErrorCodeNotFound},
		{"unknown path", "GET", "/api/v1/nothing", "", 404, api.ErrorErrorCodeNotFound},
		{"wrong method", "PUT", "/api/v1/tasks/1", "", 405, api.ErrorErrorCodeMethodNotAllowed},
		{"blank board name", "POST", "/api/v1/boards", `{"name":"  "}`, 422, api.ErrorErrorCodeValidationFailed},
		{"bad due date", "POST", "/api/v1/boards/1/tasks", `{"column_id":1,"title":"x","due_date":"15-01-2030"}`, 422, api.ErrorErrorCodeValidationFailed},
		{"patch without version", "PATCH", "/api/v1/tasks/1", `{"title":"x"}`, 422, api.ErrorErrorCodeValidationFailed},
		{"patch only version", "PATCH", "/api/v1/tasks/1", `{"version":1}`, 422, api.ErrorErrorCodeValidationFailed},
		{"patch null title", "PATCH", "/api/v1/tasks/1", `{"version":1,"title":null}`, 422, api.ErrorErrorCodeValidationFailed},
		{"bad list filter", "GET", "/api/v1/boards/1/tasks?limit=0", "", 422, api.ErrorErrorCodeValidationFailed},
		{"move to other board's column", "POST", "/api/v1/tasks/1/move", `{"column_id":99}`, 422, api.ErrorErrorCodeValidationFailed},
		{"delete board without name", "DELETE", "/api/v1/boards/1", "", 422, api.ErrorErrorCodeValidationFailed},
		{"delete board wrong name", "DELETE", "/api/v1/boards/1?confirm_name=board", "", 422, api.ErrorErrorCodeConfirmNameMismatch},
		{"delete active task", "DELETE", "/api/v1/tasks/1", "", 409, api.ErrorErrorCodeTaskNotTrashed},
		{"unarchive active task", "POST", "/api/v1/tasks/1/unarchive", "", 409, api.ErrorErrorCodeInvalidStateTransition},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := expect[api.Error](t, srv, tc.status, tc.method, tc.path, tc.body)
			if got.Error.Code != tc.code {
				t.Fatalf("want code %s, got %s", tc.code, got.Error.Code)
			}
		})
	}

	// Archived tasks can't be edited or moved.
	call(t, srv, "POST", "/api/v1/tasks/1/archive", "")
	if got := expect[api.Error](t, srv, 409, "PATCH", "/api/v1/tasks/1", `{"version":2,"title":"x"}`); got.Error.Code != api.ErrorErrorCodeTaskNotActive {
		t.Fatalf("edit archived: %s", got.Error.Code)
	}
	if got := expect[api.Error](t, srv, 409, "POST", "/api/v1/tasks/1/move", `{"column_id":2}`); got.Error.Code != api.ErrorErrorCodeTaskNotActive {
		t.Fatalf("move archived: %s", got.Error.Code)
	}
}

// TestValidationListsAllFields: one response names every invalid field.
func TestValidationListsAllFields(t *testing.T) {
	srv := newServer(t)
	call(t, srv, "POST", "/api/v1/boards", `{"name":"Board"}`)

	got := expect[api.Error](t, srv, 422, "POST", "/api/v1/boards/1/tasks", `{"column_id":99,"title":"","priority":"urgent"}`)
	if got.Error.Details == nil || len(*got.Error.Details) != 3 {
		t.Fatalf("want 3 field errors, got %+v", got.Error)
	}
}
