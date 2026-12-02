package transport

import (
	"encoding/json"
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

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	svc := service.NewService(repository.NewTaskRepository())
	srv := httptest.NewServer(MakeHTTPHandler(endpoint.MakeServerEndpoints(svc), log.NewNopLogger()))
	t.Cleanup(srv.Close)
	return srv
}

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

func decode[T any](t *testing.T, data []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("bad JSON %s: %v", data, err)
	}
	return v
}

func TestTaskCRUD(t *testing.T) {
	srv := newServer(t)

	// Create
	resp, data := call(t, srv, "POST", "/api/v1/boards/1/tasks",
		`{"column_id":1,"title":"  Write docs  ","priority":"high","due_date":"2030-01-15"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: got %d %s", resp.StatusCode, data)
	}
	task := decode[api.Task](t, data)
	if task.Id != 1 || task.Title != "Write docs" || task.Version != 1 || task.Position != 1024 || task.State != api.Active {
		t.Fatalf("create: unexpected task %+v", task)
	}
	if loc := resp.Header.Get("Location"); loc != "/api/v1/tasks/1" {
		t.Fatalf("create: Location = %q", loc)
	}
	call(t, srv, "POST", "/api/v1/boards/1/tasks", `{"column_id":1,"title":"Second"}`)
	call(t, srv, "POST", "/api/v1/boards/1/tasks", `{"column_id":2,"title":"Doing"}`)

	// Get one
	resp, data = call(t, srv, "GET", "/api/v1/tasks/1", "")
	if resp.StatusCode != http.StatusOK || decode[api.Task](t, data).Title != "Write docs" {
		t.Fatalf("get: got %d %s", resp.StatusCode, data)
	}

	// Get many, all and filtered
	for _, tc := range []struct {
		query string
		want  int
	}{
		{"", 3},
		{"?column_id=1", 2},
		{"?q=DOCS", 1},
	} {
		resp, data = call(t, srv, "GET", "/api/v1/boards/1/tasks"+tc.query, "")
		page := decode[api.TaskPage](t, data)
		if resp.StatusCode != http.StatusOK || len(page.Items) != tc.want || page.NextCursor != nil {
			t.Fatalf("list %q: got %d, %d items", tc.query, resp.StatusCode, len(page.Items))
		}
	}

	// Update
	resp, data = call(t, srv, "PATCH", "/api/v1/tasks/1", `{"version":1,"title":"Write the docs"}`)
	updated := decode[api.Task](t, data)
	if resp.StatusCode != http.StatusOK || updated.Title != "Write the docs" || updated.Version != 2 {
		t.Fatalf("update: got %d %s", resp.StatusCode, data)
	}

	// Update with an old version is a conflict and returns the current task
	resp, data = call(t, srv, "PATCH", "/api/v1/tasks/1", `{"version":1,"title":"Old"}`)
	conflict := decode[api.TaskConflictError](t, data)
	if resp.StatusCode != http.StatusConflict || conflict.Current == nil || conflict.Current.Version != 2 {
		t.Fatalf("conflict: got %d %s", resp.StatusCode, data)
	}

	// Delete
	resp, _ = call(t, srv, "DELETE", "/api/v1/tasks/1", "")
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: got %d", resp.StatusCode)
	}
	resp, _ = call(t, srv, "GET", "/api/v1/tasks/1", "")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("get after delete: got %d", resp.StatusCode)
	}
}

func TestErrors(t *testing.T) {
	srv := newServer(t)
	call(t, srv, "POST", "/api/v1/boards/1/tasks", `{"column_id":1,"title":"Task"}`)

	tests := []struct {
		name, method, path, body string
		status                   int
		code                     api.ErrorErrorCode
	}{
		{"invalid id", "GET", "/api/v1/tasks/abc", "", 400, api.ErrorErrorCodeInvalidId},
		{"bad json", "POST", "/api/v1/boards/1/tasks", `{"title":`, 400, api.ErrorErrorCodeInvalidJson},
		{"unknown field", "PATCH", "/api/v1/tasks/1", `{"version":1,"color":"red"}`, 400, api.ErrorErrorCodeInvalidJson},
		{"task not found", "GET", "/api/v1/tasks/99", "", 404, api.ErrorErrorCodeNotFound},
		{"delete not found", "DELETE", "/api/v1/tasks/99", "", 404, api.ErrorErrorCodeNotFound},
		{"board not found", "POST", "/api/v1/boards/2/tasks", `{"column_id":1,"title":"x"}`, 404, api.ErrorErrorCodeNotFound},
		{"wrong method", "PUT", "/api/v1/tasks/1", "", 405, api.ErrorErrorCodeMethodNotAllowed},
		{"missing title", "POST", "/api/v1/boards/1/tasks", `{"column_id":1,"title":" "}`, 422, api.ErrorErrorCodeValidationFailed},
		{"bad column filter", "GET", "/api/v1/boards/1/tasks?column_id=9", "", 422, api.ErrorErrorCodeValidationFailed},
		{"empty update", "PATCH", "/api/v1/tasks/1", `{"version":1}`, 422, api.ErrorErrorCodeValidationFailed},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp, data := call(t, srv, tc.method, tc.path, tc.body)
			if resp.StatusCode != tc.status || decode[api.Error](t, data).Error.Code != tc.code {
				t.Fatalf("got %d %s", resp.StatusCode, data)
			}
		})
	}
}

func TestValidationListsAllFields(t *testing.T) {
	srv := newServer(t)
	_, data := call(t, srv, "POST", "/api/v1/boards/1/tasks", `{"column_id":9,"title":"","priority":"urgent"}`)
	details := decode[api.Error](t, data).Error.Details
	if details == nil || len(*details) != 3 {
		t.Fatalf("want 3 field errors, got %s", data)
	}
}
