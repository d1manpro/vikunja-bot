// SPDX-License-Identifier: AGPL-3.0-only

package bot

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/d1manpro/vikunja-bot/internal/vikunja"
)

func (ui *interaction) showTask(ctx context.Context, a action, notice string) error {
	task, err := ui.session.Tasks.Task(ctx, a.task)
	if err != nil {
		return err
	}
	a.kind = taskAction
	text := taskText(task, ui.projectName(ctx, task.ProjectID), ui.tz(), true)
	if notice != "" {
		text = notice + "\n\n" + text
	}
	rows := keyboard{{{fmt.Sprintf("Подзадачи (%d)", len(task.Related["subtask"])), action{kind: subtasksAction, task: task.ID, back: &a}}}}
	if strings.HasSuffix(plainDescription(task.Description, detailDescriptionLimit), "…") {
		rows = append(rows, []button{{"Описание целиком", action{kind: readDescriptionAction, task: task.ID, back: &a}}})
	}
	if task.MaxPermission != nil && *task.MaxPermission >= 1 {
		rows = append(rows,
			[]button{{"Название", action{kind: titleAction, task: task.ID, back: &a}}, {"Описание", action{kind: descriptionAction, task: task.ID, back: &a}}},
			[]button{{"Срок", action{kind: dueAction, task: task.ID, back: &a}}, {"Приоритет", action{kind: priorityPickerAction, task: task.ID, back: &a}}},
			[]button{{"Переместить", action{kind: movePickerAction, task: task.ID, back: &a}}, {"Удалить", action{kind: deletePromptAction, task: task.ID, back: &a}}},
		)
		if !task.Done {
			rows = append(rows, []button{{"Завершить", action{kind: completeAction, task: task.ID, back: a.back}}})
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
	title := fmt.Sprintf("Описание задачи #%d%s", task.ID, pageLabel(page, len(sections)))
	text := sections[page-1]
	if text == "" {
		text = "Описание пустое."
	}
	return ui.render(ctx, title+"\n\n"+text, append(keyboard{pages(a, page, len(sections))}, ui.navigation(a.back)...))
}

func (ui *interaction) duePrompt(ctx context.Context, a action) error {
	text := "Введите дату в формате ГГГГ-ММ-ДД или ГГГГ-ММ-ДД ЧЧ:ММ.\nЧасовой пояс: " + ui.tz().String()
	clear := a
	clear.kind = clearDueAction
	return ui.promptWithRows(ctx, dueDialog, a, text, keyboard{{{"Удалить срок", clear}}})
}

func (ui *interaction) priorities(ctx context.Context, a action) error {
	rows := keyboard{}
	for n, label := range priorityNames {
		rows = append(rows, []button{{label, action{kind: setPriorityAction, task: a.task, priority: n, back: a.back}}})
	}
	return ui.render(ctx, "Приоритет задачи", append(rows, ui.navigation(a.back)...))
}

func (ui *interaction) changeTask(ctx context.Context, a action, changes vikunja.TaskChanges, notice string) error {
	task, err := ui.session.Tasks.Update(ctx, a.task, changes)
	if err != nil {
		return err
	}
	if changes.Done != nil && *changes.Done && !task.Done {
		notice = "Vikunja оставил повторяющуюся задачу открытой и обновил расписание."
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
	text := fmt.Sprintf("Удалить задачу #%d «%s»?", task.ID, shortenLine(task.Title, 220))
	rows := keyboard{{{"Да, удалить", confirm}}}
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
		ui.notice = "Задача удалена."
		return ui.dispatch(ctx, *back)
	}
	return ui.render(ctx, "Задача удалена.", ui.navigation(nil))
}

func (ui *interaction) subtasks(ctx context.Context, a action, notice string) error {
	task, err := ui.session.Tasks.Task(ctx, a.task)
	if err != nil {
		return err
	}
	a.kind = subtasksAction
	children := task.Related["subtask"]
	slices.SortFunc(children, func(a, b vikunja.Task) int { return cmp.Compare(a.ID, b.ID) })
	total := (len(children) + 5) / 6
	page := min(max(1, a.page), max(1, total))
	a.page = page
	writable := task.MaxPermission != nil && *task.MaxPermission >= 1
	var text strings.Builder
	if notice != "" {
		text.WriteString(notice)
		text.WriteString("\n\n")
	}
	fmt.Fprintf(&text, "Подзадачи #%d %s%s", task.ID, shortenLine(task.Title, 100), pageLabel(page, total))
	rows := keyboard{}
	if len(children) == 0 {
		text.WriteString("\n\nПодзадач нет.")
	}
	for _, child := range children[(page-1)*6 : min(page*6, len(children))] {
		status := "○"
		if child.Done {
			status = "✓"
		}
		row := []button{{fmt.Sprintf("%s #%d %s", status, child.ID, child.Title), action{kind: taskAction, task: child.ID, back: &a}}}
		if writable {
			row = append(row, button{"Отвязать", action{kind: unlinkPromptAction, task: task.ID, target: child.ID, back: &a}})
		}
		rows = append(rows, row)
	}
	rows = append(rows, pages(a, page, total))
	if writable {
		rows = append(rows,
			[]button{{"Новая подзадача", action{kind: addSubtaskAction, task: task.ID, back: &a}}},
			[]button{{"Привязать существующую", action{kind: linkPromptAction, task: task.ID, back: &a}}},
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
	rows := keyboard{{{"Да, удалить связь", confirm}}}
	text := fmt.Sprintf("Удалить связь задачи #%d с подзадачей #%d? Подзадача останется в проекте.", a.task, a.target)
	return ui.render(ctx, text, append(rows, ui.navigation(a.back)...))
}

func isMissingProject(err error) bool {
	return statusIs(err, http.StatusNotFound, http.StatusForbidden, http.StatusGone)
}
