// SPDX-License-Identifier: AGPL-3.0-only

package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/d1manpro/vikunja-bot/internal/vikunja"
)

type TaskAPI interface {
	Projects(context.Context, int, int) (vikunja.Page[vikunja.Project], error)
	Project(context.Context, int64) (vikunja.Project, error)
	Tasks(context.Context, int64, string, int, int) (vikunja.Page[vikunja.Task], error)
	Task(context.Context, int64) (vikunja.Task, error)
	CreateTask(context.Context, int64, string) (vikunja.Task, error)
	UpdateTask(context.Context, int64, vikunja.TaskChanges) (vikunja.Task, error)
	DeleteTask(context.Context, int64) error
	AddSubtask(context.Context, int64, int64) error
	RemoveSubtask(context.Context, int64, int64) error
}

type Tasks struct {
	api     TaskAPI
	account vikunja.Account
}

func New(api TaskAPI, account vikunja.Account) Tasks {
	return Tasks{api: api, account: account}
}

const (
	TaskPageSize    = 6
	ProjectPageSize = 8
)

type TaskView string

const (
	Today    TaskView = "today"
	Upcoming TaskView = "upcoming"
	Inbox    TaskView = "inbox"
	Project  TaskView = "project"
)

type ValidationError string

func (e ValidationError) Error() string { return string(e) }

const (
	ErrNoInbox            ValidationError = "inbox project not configured"
	ErrInvalidProject     ValidationError = "invalid project"
	ErrInvalidView        ValidationError = "unknown task view"
	ErrInvalidTask        ValidationError = "invalid task ID"
	ErrProjectReadOnly    ValidationError = "project requires write access"
	ErrInvalidPriority    ValidationError = "invalid task priority"
	ErrInvalidRelation    ValidationError = "invalid task relation"
	ErrInvalidTaskIDInput ValidationError = "task ID input must be a positive integer"
	ErrParentReadOnly     ValidationError = "parent task requires write access"
	ErrInvalidTitle       ValidationError = "invalid task title"
	ErrInvalidDescription ValidationError = "invalid task description"
	ErrInvalidTimezone    ValidationError = "invalid IANA time zone"
	ErrInvalidDueDate     ValidationError = "invalid due date"
)

func (s Tasks) InboxID(override int64) int64 {
	if override > 0 {
		return override
	}
	return s.account.Settings.DefaultProjectID
}

func (s Tasks) Location(override string) *time.Location {
	for _, name := range []string{override, s.account.Settings.Timezone} {
		if tz, err := ParseTimezone(name); err == nil {
			return tz
		}
	}
	return time.UTC
}

func (s Tasks) List(ctx context.Context, view TaskView, projectID int64, page int, now time.Time, tz *time.Location) (vikunja.Page[vikunja.Task], error) {
	switch view {
	case Inbox:
		if projectID <= 0 {
			return vikunja.Page[vikunja.Task]{}, ErrNoInbox
		}
	case Project:
		if projectID <= 0 {
			return vikunja.Page[vikunja.Task]{}, ErrInvalidProject
		}
	case Today, Upcoming:
		projectID = 0
	default:
		return vikunja.Page[vikunja.Task]{}, ErrInvalidView
	}
	return s.api.Tasks(ctx, projectID, taskFilter(view, now, tz), max(1, page), TaskPageSize)
}

func taskFilter(view TaskView, now time.Time, tz *time.Location) string {
	const active = "done = false"
	if view != Today && view != Upcoming {
		return active
	}
	local := now.In(tz)
	date := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	tomorrow := dayStart(date.AddDate(0, 0, 1), tz).Format(time.RFC3339)
	if view == Today {
		return active + " && due_date >= '" + dayStart(date, tz).Format(time.RFC3339) + "' && due_date < '" + tomorrow + "'"
	}
	return active + " && due_date >= '" + tomorrow + "'"
}

// dayStart converts a civil date represented in UTC to its first instant in tz.
func dayStart(date time.Time, tz *time.Location) time.Time {
	year, month, day := date.Date()
	midnight := time.Date(year, month, day, 0, 0, 0, 0, tz)
	start, end := midnight.ZoneBounds()
	targetDate := date.Format(time.DateOnly)
	for _, transition := range []time.Time{start, end} {
		if transition.IsZero() {
			continue
		}
		localDate := transition.Format(time.DateOnly)
		previousDate := transition.Add(-time.Second).Format(time.DateOnly)
		if previousDate < targetDate && targetDate <= localDate &&
			(transition.Before(midnight) || midnight.Format(time.DateOnly) < targetDate) {
			// Some clock changes at midnight create a repeated midnight or skip it.
			return transition.UTC()
		}
	}
	return midnight.UTC()
}

func (s Tasks) Projects(ctx context.Context, page int) (vikunja.Page[vikunja.Project], error) {
	return s.api.Projects(ctx, max(1, page), ProjectPageSize)
}

func (s Tasks) Project(ctx context.Context, id int64) (vikunja.Project, error) {
	if id <= 0 {
		return vikunja.Project{}, ErrInvalidProject
	}
	return s.api.Project(ctx, id)
}

func (s Tasks) Task(ctx context.Context, id int64) (vikunja.Task, error) {
	if id <= 0 {
		return vikunja.Task{}, ErrInvalidTask
	}
	return s.api.Task(ctx, id)
}

func (s Tasks) CheckWritableProject(ctx context.Context, id int64) error {
	project, err := s.Project(ctx, id)
	if err != nil {
		return err
	}
	if !project.Writable() {
		return ErrProjectReadOnly
	}
	return nil
}

func (s Tasks) Create(ctx context.Context, projectID int64, title string) (vikunja.Task, error) {
	title, err := Title(title)
	if err != nil {
		return vikunja.Task{}, err
	}
	if projectID <= 0 {
		return vikunja.Task{}, ErrNoInbox
	}
	return s.api.CreateTask(ctx, projectID, title)
}

func (s Tasks) Update(ctx context.Context, id int64, changes vikunja.TaskChanges) (vikunja.Task, error) {
	if id <= 0 {
		return vikunja.Task{}, ErrInvalidTask
	}
	if changes.ProjectID != nil && *changes.ProjectID <= 0 {
		return vikunja.Task{}, ErrInvalidProject
	}
	if changes.Priority != nil && (*changes.Priority < 0 || *changes.Priority > 5) {
		return vikunja.Task{}, ErrInvalidPriority
	}
	return s.api.UpdateTask(ctx, id, changes)
}

func (s Tasks) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return ErrInvalidTask
	}
	return s.api.DeleteTask(ctx, id)
}

func (s Tasks) Link(ctx context.Context, parentID, childID int64) error {
	if err := checkRelation(parentID, childID); err != nil {
		return err
	}
	return s.api.AddSubtask(ctx, parentID, childID)
}

func (s Tasks) Unlink(ctx context.Context, parentID, childID int64) error {
	if err := checkRelation(parentID, childID); err != nil {
		return err
	}
	return s.api.RemoveSubtask(ctx, parentID, childID)
}

func checkRelation(parentID, childID int64) error {
	if parentID <= 0 || childID <= 0 || parentID == childID {
		return ErrInvalidRelation
	}
	return nil
}

func ParseTaskID(text string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil || id <= 0 {
		return 0, ErrInvalidTaskIDInput
	}
	return id, nil
}

type UnlinkedSubtask struct {
	Task vikunja.Task
	Err  error
}

func (e *UnlinkedSubtask) Error() string { return "subtask created without confirmed link" }
func (e *UnlinkedSubtask) Unwrap() error { return e.Err }

func (s Tasks) CreateSubtask(ctx context.Context, parentID int64, title string) (vikunja.Task, error) {
	parent, err := s.Task(ctx, parentID)
	if err != nil {
		return vikunja.Task{}, err
	}
	if parent.MaxPermission != nil && *parent.MaxPermission < 1 {
		return vikunja.Task{}, ErrParentReadOnly
	}
	child, err := s.Create(ctx, parent.ProjectID, title)
	if err != nil {
		return vikunja.Task{}, err
	}
	if err = s.Link(ctx, parentID, child.ID); err != nil {
		// The task already exists. Retrying only the link avoids creating duplicates.
		return child, &UnlinkedSubtask{Task: child, Err: err}
	}
	return child, nil
}

func (s Tasks) EnsureLink(ctx context.Context, parentID, childID int64) error {
	if err := s.Link(ctx, parentID, childID); err != nil {
		var apiErr *vikunja.APIError
		if !errors.As(err, &apiErr) || (apiErr.Status != 409 && apiErr.Status != 400 && apiErr.Status != 422) {
			return err
		}
		parent, readErr := s.Task(ctx, parentID)
		if readErr != nil {
			return err
		}
		for _, linked := range parent.Related["subtask"] {
			if linked.ID == childID {
				return nil
			}
		}
		return err
	}
	return nil
}
