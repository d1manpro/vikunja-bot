// SPDX-License-Identifier: AGPL-3.0-only

package vikunja

import "time"

type Page[T any] struct {
	Items      []T   `json:"items"`
	Page       int   `json:"page"`
	PerPage    int   `json:"per_page"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
}

type Project struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	Archived      bool   `json:"is_archived"`
	MaxPermission *int   `json:"max_permission"`
}

func (p Project) Writable() bool {
	return p.ID > 0 && !p.Archived && p.MaxPermission != nil && *p.MaxPermission >= 1
}

type Task struct {
	ID            int64             `json:"id"`
	Title         string            `json:"title"`
	Description   string            `json:"description"`
	ProjectID     int64             `json:"project_id"`
	DueDate       time.Time         `json:"due_date"`
	Priority      int               `json:"priority"`
	Done          bool              `json:"done"`
	Related       map[string][]Task `json:"related_tasks"`
	MaxPermission *int              `json:"max_permission"`
}

type TaskChanges struct {
	Title       *string    `json:"title,omitempty"`
	Description *string    `json:"description,omitempty"`
	ProjectID   *int64     `json:"project_id,omitempty"`
	DueDate     *time.Time `json:"due_date,omitempty"`
	Priority    *int       `json:"priority,omitempty"`
	Done        *bool      `json:"done,omitempty"`
}

type Account struct {
	ID       int64 `json:"id"`
	Settings struct {
		DefaultProjectID int64  `json:"default_project_id"`
		Timezone         string `json:"timezone"`
	} `json:"settings"`
}
