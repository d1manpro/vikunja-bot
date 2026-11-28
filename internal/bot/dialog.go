// SPDX-License-Identifier: AGPL-3.0-only

package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/d1manpro/vikunja-bot/internal/service"
	"github.com/d1manpro/vikunja-bot/internal/storage"
	"github.com/d1manpro/vikunja-bot/internal/vikunja"
	"github.com/mymmrac/telego"
)

const (
	newTaskDialog     = "new_task"
	titleDialog       = "title"
	descriptionDialog = "description"
	dueDialog         = "due"
	timezoneDialog    = "timezone"
	subtaskDialog     = "subtask"
	linkDialog        = "link"
)

func (ui *interaction) prompt(ctx context.Context, kind string, a action, text string) error {
	return ui.promptWithRows(ctx, kind, a, text, nil)
}

func (ui *interaction) promptWithRows(ctx context.Context, kind string, a action, text string, rows keyboard) error {
	ui.edit = 0
	rows = append(rows, ui.navigation(a.back)...)
	messageID, err := ui.show(ctx, text+"\n/cancel — отмена", rows)
	if err != nil {
		return err
	}
	dialog := storage.Dialog{Kind: kind, TaskID: a.task, ProjectID: a.project, MessageID: messageID}
	if err = ui.bot.store.SetDialog(ctx, ui.session.Key, dialog); err != nil {
		ui.edit = messageID
		return dbError{err}
	}
	return nil
}

func (ui *interaction) receiveText(ctx context.Context, msg *telego.Message) error {
	dialog, err := ui.load(ctx)
	if err != nil {
		return err
	}
	if dialog.Kind == "" {
		return ui.render(ctx, "Откройте меню командой /start или создайте задачу командой /add.", ui.navigation(nil))
	}
	if msg.MessageID <= dialog.MessageID || (msg.ReplyToMessage != nil && msg.ReplyToMessage.MessageID != dialog.MessageID) {
		return nil
	}

	input := strings.TrimSpace(msg.Text)
	a := action{kind: taskAction, task: dialog.TaskID}
	var changes vikunja.TaskChanges
	var title string
	var childID int64
	switch dialog.Kind {
	case newTaskDialog, subtaskDialog, titleDialog:
		title, err = service.Title(input)
		changes.Title = &title
	case descriptionDialog:
		if input == "-" {
			input = ""
		}
		desc, inputErr := service.Description(input)
		changes.Description, err = &desc, inputErr
	case dueDialog:
		due, inputErr := service.ParseDue(input, ui.tz())
		changes.DueDate, err = &due, inputErr
	case timezoneDialog:
		_, err = service.ParseTimezone(input)
	case linkDialog:
		childID, err = service.ParseTaskID(input)
		if err == nil && childID == dialog.TaskID {
			err = service.ValidationError("Введите номер другой задачи.")
		}
	default:
		return service.ValidationError("Откройте меню командой /start и начните ввод заново.")
	}
	if err != nil {
		// The existing prompt and its cancel buttons remain active after invalid text.
		_, sendErr := ui.bot.telegram.SendMessage(ctx, &telego.SendMessageParams{
			ChatID: telego.ChatID{ID: ui.chat}, Text: errorText(err),
		})
		if sendErr != nil {
			return telegramError{sendErr}
		}
		return nil
	}

	var child vikunja.Task
	if dialog.Kind == linkDialog {
		child, err = ui.session.Tasks.Task(ctx, childID)
		if err != nil {
			return err
		}
	}
	consumed, err := ui.bot.store.ConsumeDialog(ctx, ui.session.Key, dialog)
	if err != nil {
		return dbError{err}
	}
	if !consumed {
		return service.ValidationError("Срок ввода истёк. Откройте меню командой /start.")
	}

	switch dialog.Kind {
	case newTaskDialog:
		task, err := ui.session.Tasks.Create(ctx, dialog.ProjectID, title)
		if err != nil {
			return err
		}
		back := action{kind: listAction, project: dialog.ProjectID, view: service.Project}
		return ui.showTask(ctx, action{kind: taskAction, task: task.ID, back: &back}, "Задача создана.")
	case subtaskDialog:
		return ui.createSubtask(ctx, a, title)
	case timezoneDialog:
		if err := ui.bot.store.SetTimezone(ctx, ui.session.Key, input); err != nil {
			return dbError{err}
		}
		ui.prefs.Timezone = input
		return ui.settings(ctx)
	case linkDialog:
		confirm := action{kind: linkAction, task: a.task, target: child.ID, back: &a}
		rows := keyboard{{{"Подтвердить", confirm}}}
		back := action{kind: subtasksAction, task: a.task, back: &a}
		return ui.render(ctx, fmt.Sprintf("Привязать #%d «%s» как подзадачу к #%d?", child.ID, shortenLine(child.Title, 220), a.task),
			append(rows, ui.navigation(&back)...))
	default:
		return ui.changeTask(ctx, a, changes, "Задача обновлена.")
	}
}

func (ui *interaction) createSubtask(ctx context.Context, parent action, title string) error {
	child, err := ui.session.Tasks.CreateSubtask(ctx, parent.task, title)
	if err != nil {
		var partial *service.UnlinkedSubtask
		if !errors.As(err, &partial) {
			return err
		}
		ui.logError("link newly created subtask", partial.Err)
		rows := keyboard{
			{{"Повторить привязку", action{kind: linkAction, task: parent.task, target: partial.Task.ID, back: &parent}}},
			{{"Открыть созданную задачу", action{kind: taskAction, task: partial.Task.ID, back: &parent}}},
		}
		return ui.render(ctx, fmt.Sprintf("Задача #%d создана. Vikunja не подтвердил привязку к родительской задаче.", partial.Task.ID),
			append(rows, ui.navigation(&parent)...))
	}
	back := action{kind: subtasksAction, task: parent.task, back: &parent}
	return ui.showTask(ctx, action{kind: taskAction, task: child.ID, back: &back}, "Подзадача создана.")
}
