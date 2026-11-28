// SPDX-License-Identifier: AGPL-3.0-only

package bot

import (
	"context"
	"fmt"
	"strings"

	"github.com/d1manpro/vikunja-bot/internal/service"
	"github.com/mymmrac/telego"
)

func (ui *interaction) menu(ctx context.Context) error {
	return ui.render(ctx, "Задачи Vikunja", keyboard{
		{{"Сегодня", action{kind: listAction, view: service.Today}}, {"Предстоящие", action{kind: listAction, view: service.Upcoming}}},
		{{"Inbox", action{kind: listAction, view: service.Inbox}}, {"Проекты", action{kind: projectsAction}}},
		{{"Добавить задачу", action{kind: addAction}}},
		{{"Настройки", action{kind: settingsAction}}, {"Помощь", action{kind: helpAction}}},
	})
}

func (ui *interaction) help(ctx context.Context) error {
	return ui.render(ctx, `/start — главное меню
/today — открытые задачи со сроком сегодня
/upcoming — открытые задачи со сроком начиная с завтра
/inbox — задачи в проекте Inbox
/projects — проекты и их задачи
/add — добавить задачу в Inbox или выбрать проект
/help — помощь
/cancel — отменить ввод

Inbox и часовой пояс можно изменить в настройках. В карточке задачи доступны действия и подзадачи. Для связи с существующей задачей используйте её номер #ID из карточки.`, ui.navigation(nil))
}

func (ui *interaction) settings(ctx context.Context) error {
	current := "не выбран"
	if id := ui.session.Tasks.InboxID(ui.prefs.InboxID); id > 0 {
		current = ui.projectName(ctx, id)
	}
	text := fmt.Sprintf("Настройки\n\nInbox: %s\nЧасовой пояс: %s", shortenLine(current, 100), ui.tz())
	rows := keyboard{
		{{"Выбрать проект Inbox", action{kind: inboxPickerAction}}},
		{{"Часовой пояс", action{kind: timezoneAction}}},
	}
	if ui.prefs.InboxID != 0 {
		rows = append(rows, []button{{"Inbox из Vikunja", action{kind: resetInboxAction}}})
	}
	if ui.prefs.Timezone != "" {
		rows = append(rows, []button{{"Часовой пояс из Vikunja", action{kind: resetTimezoneAction}}})
	}
	return ui.render(ctx, text, append(rows, ui.navigation(nil)...))
}

func (ui *interaction) add(ctx context.Context, a action) error {
	if a.project == 0 {
		a.project = ui.session.Tasks.InboxID(ui.prefs.InboxID)
	}
	if a.project <= 0 {
		return ui.showProjects(ctx, action{kind: addPickerAction, back: a.back})
	}
	project, err := ui.session.Tasks.Project(ctx, a.project)
	if err != nil && !isMissingProject(err) {
		return err
	}
	if !project.Writable() {
		return ui.showProjects(ctx, action{kind: addPickerAction, back: a.back})
	}
	return ui.prompt(ctx, newTaskDialog, a, "Введите название новой задачи.\nПроект: "+shortenLine(project.Title, 90))
}

func (ui *interaction) message(ctx context.Context, msg *telego.Message) error {
	var a action
	command := strings.Fields(msg.Text)
	if len(command) == 0 {
		return ui.receiveText(ctx, msg)
	}
	switch command[0] {
	case "/start", "/cancel":
		a.kind = menuAction
	case "/help":
		a.kind = helpAction
	case "/today":
		a = action{kind: listAction, view: service.Today}
	case "/upcoming":
		a = action{kind: listAction, view: service.Upcoming}
	case "/inbox":
		a = action{kind: listAction, view: service.Inbox}
	case "/projects":
		a.kind = projectsAction
	case "/add":
		a.kind = addAction
	default:
		if strings.HasPrefix(command[0], "/") {
			return ui.render(ctx, "Неизвестная команда. Доступные команды: /help.", ui.navigation(nil))
		}
		return ui.receiveText(ctx, msg)
	}
	if err := ui.bot.store.ClearDialog(ctx, ui.session.Key); err != nil {
		return dbError{err}
	}
	if _, err := ui.load(ctx); err != nil {
		return err
	}
	return ui.dispatch(ctx, a)
}
