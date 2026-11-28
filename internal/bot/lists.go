// SPDX-License-Identifier: AGPL-3.0-only

package bot

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/d1manpro/vikunja-bot/internal/service"
	"github.com/d1manpro/vikunja-bot/internal/vikunja"
)

func (ui *interaction) showProjects(ctx context.Context, a action) error {
	page := max(1, a.page)
	result, err := ui.session.Tasks.Projects(ctx, page)
	if err != nil {
		return err
	}
	if page > max(1, result.TotalPages) {
		a.page = max(1, result.TotalPages)
		return ui.showProjects(ctx, a)
	}
	a.page = page
	title := ui.tr(msgProjects)
	switch a.kind {
	case inboxPickerAction:
		title = ui.tr(msgInboxPickerTitle)
	case movePickerAction:
		title = ui.tr(msgMovePickerTitle)
	case addPickerAction:
		title = ui.tr(msgAddPickerTitle)
	}

	rows := keyboard{}
	for _, project := range result.Items {
		if project.ID <= 0 {
			continue
		}
		var next action
		switch a.kind {
		case inboxPickerAction:
			next = action{kind: setInboxAction, project: project.ID}
		case movePickerAction:
			next = action{kind: moveAction, task: a.task, project: project.ID, back: a.back}
		case addPickerAction:
			next = action{kind: addAction, project: project.ID, back: &a}
		default:
			next = action{kind: listAction, view: service.Project, project: project.ID, back: &a}
		}
		if next.kind == listAction || project.Writable() {
			rows = append(rows, []button{{project.Title, next}})
		}
	}
	if len(rows) == 0 {
		title += "\n\n" + ui.tr(msgNoMatchingProjects)
	}
	title += pageLabel(page, result.TotalPages)
	return ui.render(ctx, title, append(append(rows, ui.pages(a, page, result.TotalPages)), ui.navigation(a.back)...))
}

func (ui *interaction) showTasks(ctx context.Context, a action) error {
	var title string
	var project vikunja.Project
	if a.view == service.Inbox {
		a.project = ui.session.Tasks.InboxID(ui.prefs.InboxID)
		if a.project <= 0 {
			return ui.inboxUnavailable(ctx, a, ui.errorText(service.ErrNoInbox))
		}
	}
	if a.project > 0 {
		var err error
		project, err = ui.session.Tasks.Project(ctx, a.project)
		if a.view == service.Inbox && isMissingProject(err) {
			return ui.inboxUnavailable(ctx, a, ui.tr(msgInboxUnavailable))
		}
		if err != nil {
			return err
		}
	}
	switch a.view {
	case service.Today:
		title = ui.tr(msgToday) + " · " + ui.tz().String()
	case service.Upcoming:
		title = ui.tr(msgUpcoming) + " · " + ui.tz().String()
	case service.Inbox:
		title = "Inbox · " + shortenLine(project.Title, 90)
	case service.Project:
		title = shortenLine(project.Title, 90)
	}
	page := max(1, a.page)
	result, err := ui.session.Tasks.List(ctx, a.view, a.project, page, time.Now(), ui.tz())
	if err != nil {
		return err
	}
	if page > max(1, result.TotalPages) {
		a.page = max(1, result.TotalPages)
		return ui.showTasks(ctx, a)
	}
	a.page = page
	projects := ui.projectNames(ctx, project, result.Items)
	var text strings.Builder
	text.WriteString(title)
	text.WriteString(pageLabel(page, result.TotalPages))
	rows := keyboard{}
	for _, task := range result.Items {
		if task.ID <= 0 {
			continue
		}
		text.WriteString("\n\n")
		text.WriteString(ui.taskText(task, projects[task.ProjectID], ui.tz(), false))
		rows = append(rows, []button{{fmt.Sprintf("#%d %s", task.ID, task.Title), action{kind: taskAction, task: task.ID, back: &a}}})
	}
	if len(rows) == 0 {
		text.WriteString("\n\n")
		text.WriteString(ui.tr(msgNoTasks))
	}
	rows = append(rows, ui.pages(a, page, result.TotalPages))
	if project.Writable() {
		rows = append(rows, []button{{ui.tr(msgAddTask), action{kind: addAction, project: project.ID, back: &a}}})
	}
	return ui.render(ctx, text.String(), append(rows, ui.navigation(a.back)...))
}

func (ui *interaction) inboxUnavailable(ctx context.Context, a action, text string) error {
	rows := keyboard{{{ui.tr(msgPickInbox), action{kind: inboxPickerAction, back: &action{kind: settingsAction}}}}}
	return ui.render(ctx, text, append(rows, ui.navigation(a.back)...))
}

func pageLabel(page, total int) string {
	if total <= 1 {
		return ""
	}
	return fmt.Sprintf(" · %d/%d", page, total)
}

func (ui *interaction) projectNames(ctx context.Context, known vikunja.Project, tasks []vikunja.Task) map[int64]string {
	names := map[int64]string{known.ID: known.Title}
	for _, task := range tasks {
		if _, found := names[task.ProjectID]; !found {
			names[task.ProjectID] = ""
		}
	}
	var lock sync.Mutex
	var workers sync.WaitGroup
	ids := make([]int64, 0, len(names))
	for id := range names {
		if id != known.ID {
			ids = append(ids, id)
		}
	}
	for _, id := range ids {
		workers.Go(func() {
			name := ui.projectName(ctx, id)
			lock.Lock()
			names[id] = name
			lock.Unlock()
		})
	}
	workers.Wait()
	return names
}

func (ui *interaction) projectName(ctx context.Context, id int64) string {
	project, err := ui.session.Tasks.Project(ctx, id)
	if err != nil {
		ui.logError("read project name", err)
		return fmt.Sprintf("#%d", id)
	}
	return project.Title
}
