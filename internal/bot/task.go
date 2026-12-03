// SPDX-License-Identifier: AGPL-3.0-only

package bot

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/d1manpro/vikunja-bot/internal/service"
	"github.com/d1manpro/vikunja-bot/internal/vikunja"
)

func (ui *interaction) showTask(ctx context.Context, a action, notice string) error {
	task, err := ui.session.Tasks.Task(ctx, a.task)
	if err != nil {
		return err
	}
	a.kind = taskAction
	text := ui.taskText(task, ui.projectName(ctx, task.ProjectID), ui.tz(), true)
	if notice != "" {
		text = notice + "\n\n" + text
	}
	rows := keyboard{{{fmt.Sprintf(ui.tr(msgSubtaskCount), len(activeSubtasks(task))), action{kind: subtasksAction, task: task.ID, back: &a}}}}
	if strings.HasSuffix(plainDescription(task.Description, detailDescriptionLimit), "…") {
		rows = append(rows, []button{{ui.tr(msgFullDescription), action{kind: readDescriptionAction, task: task.ID, back: &a}}})
	}
	if task.MaxPermission != nil && *task.MaxPermission >= 1 {
		rows = append(rows,
			[]button{{ui.tr(msgTitle), action{kind: titleAction, task: task.ID, back: &a}}, {ui.tr(msgDescription), action{kind: descriptionAction, task: task.ID, back: &a}}},
			[]button{{ui.tr(msgDueDate), action{kind: dueAction, task: task.ID, back: &a}}, {ui.tr(msgPriority), action{kind: priorityPickerAction, task: task.ID, back: &a}}},
			[]button{{ui.tr(msgMove), action{kind: movePickerAction, task: task.ID, back: &a}}, {ui.tr(msgDelete), action{kind: deletePromptAction, task: task.ID, back: &a}}},
		)
		if !task.Done {
			rows = append(rows, []button{{ui.tr(msgComplete), action{kind: completeAction, task: task.ID, back: a.back}}})
		}
	}
	return ui.render(ctx, text, append(rows, ui.navigation(a.back)...))
}

func (ui *interaction) showDescription(ctx context.Context, a action) error {
	task, err := ui.session.Tasks.Task(ctx, a.task)
	if err != nil {
		return err
	}
	rest := plainDescription(task.Description, 0)
	var sections []string
	for {
		end := textPrefix(rest, 3700)
		sections = append(sections, rest[:end])
		rest = rest[end:]
		if rest == "" {
			break
		}
	}
	page := min(max(1, a.page), len(sections))
	title := fmt.Sprintf(ui.tr(msgDescriptionTitle), task.ID, pageLabel(page, len(sections)))
	text := sections[page-1]
	if text == "" {
		text = ui.tr(msgEmptyDescription)
	}
	return ui.render(ctx, title+"\n\n"+text, append(keyboard{ui.pages(a, page, len(sections))}, ui.navigation(a.back)...))
}

func (ui *interaction) duePrompt(ctx context.Context, a action) error {
	text := fmt.Sprintf("%s\n%s: %s", ui.tr(msgEnterDueDate), ui.tr(msgTimezone), ui.tz())
	clear := a
	clear.kind = clearDueAction
	return ui.promptWithRows(ctx, dueDialog, a, text, keyboard{{{ui.tr(msgClearDueDate), clear}}})
}

func (ui *interaction) priorities(ctx context.Context, a action) error {
	rows := keyboard{}
	for n, label := range priorityNames {
		rows = append(rows, []button{{ui.tr(label), action{kind: setPriorityAction, task: a.task, priority: n, back: a.back}}})
	}
	return ui.render(ctx, ui.tr(msgPriorityPickerTitle), append(rows, ui.navigation(a.back)...))
}

func (ui *interaction) changeTask(ctx context.Context, a action, changes vikunja.TaskChanges, notice string) error {
	task, err := ui.session.Tasks.Update(ctx, a.task, changes)
	if err != nil {
		return err
	}
	if changes.Done != nil && *changes.Done && !task.Done {
		notice = ui.tr(msgRecurringTaskRescheduled)
	}
	back := a.back
	if back != nil && back.kind == taskAction {
		back = back.back
	}
	return ui.showTask(ctx, action{kind: taskAction, task: a.task, back: back}, notice)
}

func (ui *interaction) deletePrompt(ctx context.Context, a action) error {
	task, err := ui.session.Tasks.Task(ctx, a.task)
	if err != nil {
		return err
	}
	confirm := a
	confirm.kind = deleteAction
	text := fmt.Sprintf(ui.tr(msgDeletePrompt), task.ID, shortenLine(task.Title, 220))
	rows := keyboard{{{ui.tr(msgConfirmDelete), confirm}}}
	return ui.render(ctx, text, append(rows, ui.navigation(a.back)...))
}

func (ui *interaction) deleteTask(ctx context.Context, a action) error {
	if err := ui.session.Tasks.Delete(ctx, a.task); err != nil {
		return err
	}
	var back *action
	if a.back != nil {
		back = a.back.back
	}
	if back != nil {
		ui.notice = ui.tr(msgTaskDeleted)
		return ui.dispatch(ctx, *back)
	}
	return ui.render(ctx, ui.tr(msgTaskDeleted), ui.navigation(nil))
}

func activeSubtasks(task vikunja.Task) []vikunja.Task {
	var active []vikunja.Task
	for _, child := range task.Related["subtask"] {
		if !child.Done {
			active = append(active, child)
		}
	}
	return active
}

func (ui *interaction) subtasks(ctx context.Context, a action, notice string) error {
	task, err := ui.session.Tasks.Task(ctx, a.task)
	if err != nil {
		return err
	}
	a.kind = subtasksAction
	children := activeSubtasks(task)
	slices.SortFunc(children, func(a, b vikunja.Task) int { return cmp.Compare(a.ID, b.ID) })
	const size = service.TaskPageSize
	total := (len(children) + size - 1) / size
	page := min(max(1, a.page), max(1, total))
	a.page = page
	writable := task.MaxPermission != nil && *task.MaxPermission >= 1
	var text strings.Builder
	if notice != "" {
		text.WriteString(notice)
		text.WriteString("\n\n")
	}
	fmt.Fprintf(&text, ui.tr(msgSubtasksTitle), task.ID, shortenLine(task.Title, 100), pageLabel(page, total))
	rows := keyboard{}
	if len(children) == 0 {
		text.WriteString("\n\n")
		text.WriteString(ui.tr(msgNoSubtasks))
	}
	for _, child := range children[(page-1)*size : min(page*size, len(children))] {
		row := []button{{fmt.Sprintf("○ #%d %s", child.ID, child.Title), action{kind: taskAction, task: child.ID, back: &a}}}
		if writable {
			row = append(row, button{ui.tr(msgUnlink), action{kind: unlinkPromptAction, task: task.ID, target: child.ID, back: &a}})
		}
		rows = append(rows, row)
	}
	rows = append(rows, ui.pages(a, page, total))
	if writable {
		rows = append(rows,
			[]button{{ui.tr(msgNewSubtask), action{kind: addSubtaskAction, task: task.ID, back: &a}}},
			[]button{{ui.tr(msgLinkExisting), action{kind: linkPromptAction, task: task.ID, back: &a}}},
		)
	}
	return ui.render(ctx, text.String(), append(rows, ui.navigation(a.back)...))
}

func (ui *interaction) unlinkPrompt(ctx context.Context, a action) error {
	confirm := a
	confirm.kind = unlinkAction
	confirm.back = &action{kind: taskAction, task: a.task}
	if a.back != nil {
		confirm.page = a.back.page
		confirm.back = a.back.back
	}
	rows := keyboard{{{ui.tr(msgConfirmUnlink), confirm}}}
	text := fmt.Sprintf(ui.tr(msgUnlinkPrompt), a.task, a.target)
	return ui.render(ctx, text, append(rows, ui.navigation(a.back)...))
}

func isMissingProject(err error) bool {
	return statusIs(err, http.StatusNotFound, http.StatusForbidden, http.StatusGone)
}
