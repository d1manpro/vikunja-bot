// SPDX-License-Identifier: AGPL-3.0-only

package bot

import (
	"context"
	"time"

	"github.com/d1manpro/vikunja-bot/internal/vikunja"
)

func (ui *interaction) dispatch(ctx context.Context, a action) error {
	switch a.kind {
	case menuAction:
		return ui.menu(ctx)
	case helpAction:
		return ui.help(ctx)
	case listAction:
		return ui.showTasks(ctx, a)
	case projectsAction, addPickerAction, inboxPickerAction, movePickerAction:
		return ui.showProjects(ctx, a)
	case taskAction:
		return ui.showTask(ctx, a, "")
	case addAction:
		return ui.add(ctx, a)
	case settingsAction:
		return ui.settings(ctx)
	case setInboxAction, resetInboxAction:
		if a.kind == setInboxAction {
			if err := ui.session.Tasks.CheckWritableProject(ctx, a.project); err != nil {
				return err
			}
		}
		if err := ui.bot.store.SetInbox(ctx, ui.session.Key, a.project); err != nil {
			return dbError{err}
		}
		ui.prefs.InboxID = a.project
		return ui.settings(ctx)
	case timezoneAction:
		a.back = &action{kind: settingsAction}
		return ui.prompt(ctx, timezoneDialog, a, "Введите часовой пояс IANA, например Europe/Samara или UTC.")
	case resetTimezoneAction:
		if err := ui.bot.store.SetTimezone(ctx, ui.session.Key, ""); err != nil {
			return dbError{err}
		}
		ui.prefs.Timezone = ""
		return ui.settings(ctx)
	case titleAction:
		return ui.prompt(ctx, titleDialog, a, "Введите новое название.")
	case descriptionAction:
		return ui.prompt(ctx, descriptionDialog, a, "Введите новое описание. Отправьте «-», чтобы очистить его.")
	case readDescriptionAction:
		return ui.showDescription(ctx, a)
	case dueAction:
		return ui.duePrompt(ctx, a)
	case clearDueAction:
		return ui.changeTask(ctx, a, vikunja.TaskChanges{DueDate: new(time.Time)}, "Срок удалён.")
	case priorityPickerAction:
		return ui.priorities(ctx, a)
	case setPriorityAction:
		return ui.changeTask(ctx, a, vikunja.TaskChanges{Priority: &a.priority}, "Приоритет обновлён.")
	case moveAction:
		return ui.changeTask(ctx, a, vikunja.TaskChanges{ProjectID: &a.project}, "Задача перемещена.")
	case completeAction:
		done := true
		return ui.changeTask(ctx, a, vikunja.TaskChanges{Done: &done}, "Задача завершена.")
	case deletePromptAction:
		return ui.deletePrompt(ctx, a)
	case deleteAction:
		return ui.deleteTask(ctx, a)
	case subtasksAction:
		return ui.subtasks(ctx, a, "")
	case addSubtaskAction:
		return ui.prompt(ctx, subtaskDialog, a, "Введите название новой подзадачи.")
	case linkPromptAction:
		return ui.prompt(ctx, linkDialog, a, "Введите номер существующей задачи. Номер указан в её карточке после #.")
	case linkAction:
		if err := ui.session.Tasks.EnsureLink(ctx, a.task, a.target); err != nil {
			return err
		}
		return ui.subtasks(ctx, a, "Подзадача привязана.")
	case unlinkPromptAction:
		return ui.unlinkPrompt(ctx, a)
	case unlinkAction:
		if err := ui.session.Tasks.Unlink(ctx, a.task, a.target); err != nil {
			return err
		}
		return ui.subtasks(ctx, a, "Связь с подзадачей удалена.")
	}
	return ui.menu(ctx)
}
