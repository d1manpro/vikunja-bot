// SPDX-License-Identifier: AGPL-3.0-only

package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/d1manpro/vikunja-bot/internal/vikunja"
)

type fakeAPI struct {
	TaskAPI
	projectID, linkParent, linkChild int64
	filter                           string
	page, size, creates              int
	linkErr                          error
}

func (f *fakeAPI) Tasks(_ context.Context, projectID int64, filter string, page, size int) (vikunja.Page[vikunja.Task], error) {
	f.projectID, f.filter, f.page, f.size = projectID, filter, page, size
	return vikunja.Page[vikunja.Task]{}, nil
}

func (f *fakeAPI) Task(_ context.Context, id int64) (vikunja.Task, error) {
	return vikunja.Task{ID: id, ProjectID: 32, MaxPermission: new(2), Related: map[string][]vikunja.Task{
		"subtask": {{ID: 48}},
	}}, nil
}

func (f *fakeAPI) CreateTask(_ context.Context, projectID int64, title string) (vikunja.Task, error) {
	f.creates++
	return vikunja.Task{ID: 48, ProjectID: projectID, Title: title}, nil
}

func (f *fakeAPI) AddSubtask(_ context.Context, parent, child int64) error {
	f.linkParent, f.linkChild = parent, child
	return f.linkErr
}

func TestListAndSettings(t *testing.T) {
	api := &fakeAPI{}
	var account vikunja.Account
	account.Settings.DefaultProjectID = 12
	account.Settings.Timezone = "Europe/Berlin"
	tasks := New(api, account)
	if got := tasks.InboxID(0); got != 12 || tasks.InboxID(27) != 27 {
		t.Fatal("Inbox override did not take precedence")
	}
	tz := tasks.Location("")
	now := time.Date(2026, 3, 29, 12, 0, 0, 0, time.UTC)
	_, err := tasks.List(t.Context(), Today, 42, 0, now, tz)
	const todayFilter = "done = false && due_date >= '2026-03-28T23:00:00Z' && due_date < '2026-03-29T22:00:00Z'"
	if err != nil || api.projectID != 0 || api.page != 1 || api.size != TaskPageSize || api.filter != todayFilter {
		t.Fatalf("today query %q, project %d, page %d, size %d, error %v", api.filter, api.projectID, api.page, api.size, err)
	}
	_, err = tasks.List(t.Context(), Upcoming, 0, 2, now, tz)
	if err != nil || api.page != 2 || api.filter != "done = false && due_date >= '2026-03-29T22:00:00Z'" {
		t.Fatalf("upcoming query %q: %v", api.filter, err)
	}
	if _, err := tasks.List(t.Context(), Inbox, 0, 1, now, tz); !errors.Is(err, ErrNoInbox) {
		t.Fatalf("expected a missing Inbox, got %v", err)
	}
	for _, view := range []TaskView{Inbox, Project} {
		_, err := tasks.List(t.Context(), view, 12, 2, now, tz)
		if err != nil || api.projectID != 12 || api.page != 2 || api.size != TaskPageSize || api.filter != "done = false" {
			t.Errorf("%s query %q, project %d, page %d, size %d, error %v", view, api.filter, api.projectID, api.page, api.size, err)
		}
	}
}

func TestTodayWhenMidnightIsSkipped(t *testing.T) {
	tz, err := ParseTimezone("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2024, 9, 8, 12, 0, 0, 0, time.UTC)
	want := "done = false && due_date >= '2024-09-08T04:00:00Z' && due_date < '2024-09-09T03:00:00Z'"
	if got := taskFilter(Today, now, tz); got != want {
		t.Errorf("midnight clock change produced %s, want %s", got, want)
	}
}

func TestSubtaskPartialFailureAndRetry(t *testing.T) {
	api := &fakeAPI{linkErr: errors.New("connection lost")}
	tasks := New(api, vikunja.Account{})
	child, err := tasks.CreateSubtask(t.Context(), 10, "  child  ")
	var partial *UnlinkedSubtask
	if !errors.As(err, &partial) || child.ID != 48 || partial.Task.ID != 48 || child.ProjectID != 32 ||
		child.Title != "child" || api.linkParent != 10 || api.linkChild != 48 || api.creates != 1 {
		t.Fatalf("created subtask and unconfirmed link should be recoverable: %+v, %v", child, err)
	}
	api.linkErr = &vikunja.APIError{Status: 409}
	if err = tasks.EnsureLink(t.Context(), 10, child.ID); err != nil || api.creates != 1 {
		t.Fatalf("link retry should recognize an existing relation without creating a new task: %v", err)
	}
	if err = tasks.Link(t.Context(), 10, 10); err == nil {
		t.Fatal("self-link was accepted")
	}
	if _, err = tasks.Task(t.Context(), -7); err == nil {
		t.Fatal("negative task ID was accepted")
	}
	if _, err = tasks.Update(t.Context(), 5, vikunja.TaskChanges{Priority: new(6)}); err == nil {
		t.Fatal("invalid priority was accepted")
	}
}

func TestInput(t *testing.T) {
	tz, err := ParseTimezone("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseDue("2026-03-29 02:30", tz); err == nil {
		t.Error("nonexistent DST time was accepted")
	}
	tm, err := ParseDue("2026-03-29", tz)
	if err != nil || tm.Format(time.RFC3339) != "2026-03-29T21:59:00Z" {
		t.Errorf("date-only deadlines use end of local day, got %v, %v", tm, err)
	}
	desc, err := Description("<script>x</script>\r\n&")
	if err != nil || desc != "&lt;script&gt;x&lt;/script&gt;<br>&amp;" {
		t.Errorf("description was not escaped: %q, %v", desc, err)
	}
	for _, invalid := range []string{"", "hello\nworld", strings.Repeat("я", 251)} {
		if _, err := Title(invalid); err == nil {
			t.Errorf("invalid title was accepted")
		}
	}
}
