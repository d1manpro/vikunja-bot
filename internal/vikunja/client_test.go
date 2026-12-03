// SPDX-License-Identifier: AGPL-3.0-only

package vikunja

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRESTContract(t *testing.T) {
	type exchange struct {
		method, path, query, body, response string
		status                              int
	}
	steps := []exchange{
		{"GET", "user", "", "", `{"id":7,"settings":{"default_project_id":3,"timezone":"Europe/Samara"}}`, 200},
		{"GET", "projects", "expand=permissions&page=2&per_page=8", "", `{"items":[{"id":3,"title":"Inbox","max_permission":2}],"page":2,"per_page":8,"total_pages":3}`, 200},
		{"GET", "projects/3", "", "", `{"id":3,"title":"Inbox","max_permission":2}`, 200},
		{"GET", "tasks", "filter=done+%3D+false&page=2&per_page=6&sort_by=due_date&sort_by=id", "", `{"items":[{"id":4,"title":"Task","project_id":3}],"page":2,"total_pages":4}`, 200},
		{"GET", "projects/3/tasks", "filter=done+%3D+false&page=1&per_page=6&sort_by=id", "", `{"items":[]}`, 200},
		{"GET", "tasks/4", "expand=subtasks", "", `{"id":4,"max_permission":1,"related_tasks":{"subtask":[{"id":5}]}}`, 200},
		{"POST", "projects/3/tasks", "", `{"title":"New"}`, `{"id":6,"project_id":3}`, 201},
		{"PATCH", "tasks/4", "", `{"description":"","project_id":8,"due_date":"0001-01-01T00:00:00Z","priority":0,"done":false}`, `{"id":4,"project_id":8}`, 200},
		{"POST", "tasks/4/relations", "", `{"other_task_id":6,"relation_kind":"subtask"}`, `{}`, 201},
		{"DELETE", "tasks/4/relations/subtask/6", "", "", "", 204},
		{"DELETE", "tasks/4", "", "", "", 204},
	}
	var completed atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		step := int(completed.Add(1)) - 1
		if step >= len(steps) {
			t.Error("unexpected extra request")
			w.WriteHeader(500)
			return
		}
		want := steps[step]
		if r.Method != want.method || r.URL.Path != "/prefix/api/v2/"+want.path || r.URL.RawQuery != want.query ||
			r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected %s %s or missing authorization for step %d", r.Method, r.URL, step)
		}
		if want.method == "PATCH" && r.Header.Get("Content-Type") != "application/merge-patch+json" {
			t.Error("PATCH must use JSON Merge Patch")
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		if want.body != "" {
			var actual, expected any
			if json.Unmarshal(body, &actual) != nil || json.Unmarshal([]byte(want.body), &expected) != nil || !reflect.DeepEqual(actual, expected) {
				t.Errorf("request body %s, want %s", body, want.body)
			}
		} else if len(body) > 0 {
			t.Error("unexpected request body")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(want.status)
		_, _ = io.WriteString(w, want.response)
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL + "/prefix")
	c := New(base, "test-token", HTTPClient())
	ctx := t.Context()
	account, err := c.Account(ctx)
	if err != nil || account.ID != 7 || account.Settings.DefaultProjectID != 3 {
		t.Fatalf("account: %+v, %v", account, err)
	}
	projects, err := c.Projects(ctx, 2, 8)
	if err != nil || projects.TotalPages != 3 || len(projects.Items) != 1 || !projects.Items[0].Writable() {
		t.Fatalf("projects: %+v, %v", projects, err)
	}
	project, err := c.Project(ctx, 3)
	if err != nil || !project.Writable() {
		t.Fatalf("project: %+v, %v", project, err)
	}
	tasks, err := c.Tasks(ctx, 0, "done = false", 2, 6)
	if err != nil || len(tasks.Items) != 1 || tasks.Items[0].ID != 4 || tasks.TotalPages != 4 {
		t.Fatalf("list tasks: %+v, %v", tasks, err)
	}
	if _, err = c.Tasks(ctx, 3, "done = false", 1, 6); err != nil {
		t.Fatal(err)
	}
	task, err := c.Task(ctx, 4)
	if err != nil || len(task.Related["subtask"]) != 1 || task.Related["subtask"][0].ID != 5 {
		t.Fatalf("task: %+v, %v", task, err)
	}
	task, err = c.CreateTask(ctx, 3, "New")
	if err != nil || task.ID != 6 {
		t.Fatalf("create: %+v, %v", task, err)
	}
	task, err = c.UpdateTask(ctx, 4, TaskChanges{Description: new(string), ProjectID: new(int64(8)), DueDate: new(time.Time), Priority: new(int), Done: new(bool)})
	if err != nil || task.ProjectID != 8 {
		t.Fatalf("update: %+v, %v", task, err)
	}
	if err := c.AddSubtask(ctx, 4, 6); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveSubtask(ctx, 4, 6); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteTask(ctx, 4); err != nil {
		t.Fatal(err)
	}
	if n := int(completed.Load()); n != len(steps) {
		t.Errorf("made %d requests, expected %d", n, len(steps))
	}
}

func TestAPIErrors(t *testing.T) {
	cases := []struct {
		status int
		body   string
		code   int
	}{
		{401, `{"status":401,"detail":"private-detail","code":11}`, 11},
		{422, `{"status":422,"detail":"private-detail","code":4001}`, 4001},
		{502, "<html>private-detail</html>", 0},
		{200, "<html>private-detail</html>", 0},
		{302, "", 0},
	}
	for _, tc := range cases {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/v2/tasks/8" {
					t.Error("unexpected redirect")
				}
				w.Header().Set("Location", "/catch-redirect")
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()
			base, _ := url.Parse(server.URL)
			client := New(base, "test-token", HTTPClient())
			_, err := client.Task(t.Context(), 8)
			if err == nil || strings.Contains(err.Error(), "private-detail") || strings.Contains(err.Error(), "test-token") {
				t.Fatalf("expected redacted error, got %v", err)
			}
			if tc.status != 200 {
				var apiError *APIError
				if !errors.As(err, &apiError) || apiError.Status != tc.status || apiError.Code != tc.code {
					t.Fatalf("expected status %d and code %d, got %v", tc.status, tc.code, err)
				}
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if _, err = client.Task(ctx, 8); !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation was not propagated: %v", err)
			}
		})
	}
}
