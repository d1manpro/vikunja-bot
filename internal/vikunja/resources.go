// SPDX-License-Identifier: AGPL-3.0-only

package vikunja

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

func (c *Client) Account(ctx context.Context) (Account, error) {
	var account Account
	err := c.request(ctx, http.MethodGet, "user", nil, nil, &account, http.StatusOK)
	if err == nil && account.ID <= 0 {
		err = errors.New("Vikunja returned an invalid account ID")
	}
	return account, err
}

func pageQuery(page, size int) url.Values {
	return url.Values{"page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(size)}}
}

func (c *Client) Projects(ctx context.Context, page, size int) (Page[Project], error) {
	q := pageQuery(page, size)
	q.Set("expand", "permissions")
	var result Page[Project]
	err := c.request(ctx, http.MethodGet, "projects", q, nil, &result, http.StatusOK)
	return result, err
}

func (c *Client) Project(ctx context.Context, projectID int64) (Project, error) {
	var project Project
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("projects/%d", projectID), nil, nil, &project, http.StatusOK)
	return project, err
}

func (c *Client) Tasks(ctx context.Context, projectID int64, filter string, page, size int) (Page[Task], error) {
	path := "tasks"
	if projectID > 0 {
		path = fmt.Sprintf("projects/%d/tasks", projectID)
	}
	q := pageQuery(page, size)
	q.Set("sort_by", "id")
	if filter != "" {
		q.Set("filter", filter)
	}
	if projectID <= 0 && filter != "" {
		q.Set("sort_by", "due_date")
		q.Add("sort_by", "id")
	}
	var tasks Page[Task]
	err := c.request(ctx, http.MethodGet, path, q, nil, &tasks, http.StatusOK)
	return tasks, err
}

func (c *Client) Task(ctx context.Context, id int64) (Task, error) {
	var task Task
	err := c.request(ctx, http.MethodGet, taskPath(id), url.Values{"expand": {"subtasks"}}, nil, &task, http.StatusOK)
	return task, err
}

func (c *Client) CreateTask(ctx context.Context, projectID int64, title string) (Task, error) {
	var task Task
	err := c.request(ctx, http.MethodPost, fmt.Sprintf("projects/%d/tasks", projectID), nil,
		TaskChanges{Title: &title}, &task, http.StatusCreated)
	return task, err
}

func (c *Client) UpdateTask(ctx context.Context, id int64, changes TaskChanges) (Task, error) {
	var task Task
	err := c.request(ctx, http.MethodPatch, taskPath(id), nil, changes, &task, http.StatusOK)
	return task, err
}

func (c *Client) DeleteTask(ctx context.Context, id int64) error {
	err := c.request(ctx, http.MethodDelete, taskPath(id), nil, nil, nil, http.StatusNoContent)
	return err
}

func (c *Client) AddSubtask(ctx context.Context, parent, child int64) error {
	body := struct {
		OtherTaskID int64  `json:"other_task_id"`
		Kind        string `json:"relation_kind"`
	}{child, "subtask"}
	err := c.request(ctx, http.MethodPost, taskPath(parent)+"/relations", nil, body, nil, http.StatusCreated)
	return err
}

func (c *Client) RemoveSubtask(ctx context.Context, parent, child int64) error {
	path := fmt.Sprintf("%s/relations/subtask/%d", taskPath(parent), child)
	err := c.request(ctx, http.MethodDelete, path, nil, nil, nil, http.StatusNoContent)
	return err
}

func taskPath(id int64) string {
	return fmt.Sprintf("tasks/%d", id)
}
