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
	return ui.render(ctx, ui.tr(msgMenuTitle), keyboard{
		{{ui.tr(msgToday), action{kind: listAction, view: service.Today}}, {ui.tr(msgUpcoming), action{kind: listAction, view: service.Upcoming}}},
		{{"Inbox", action{kind: listAction, view: service.Inbox}}, {ui.tr(msgProjects), action{kind: projectsAction}}},
		{{ui.tr(msgAddTask), action{kind: addAction}}},
		{{ui.tr(msgSettings), action{kind: settingsAction}}, {ui.tr(msgHelp), action{kind: helpAction}}},
	})
}

func (ui *interaction) help(ctx context.Context) error {
	return ui.render(ctx, ui.tr(msgHelpText), ui.navigation(nil))
}

func (ui *interaction) settings(ctx context.Context) error {
	current := ui.tr(msgNoInboxSelected)
	if id := ui.session.Tasks.InboxID(ui.prefs.InboxID); id > 0 {
		current = ui.projectName(ctx, id)
	}
	text := fmt.Sprintf(ui.tr(msgSettingsSummary), shortenLine(current, 100), ui.tz())
	rows := keyboard{
		{{ui.tr(msgPickInbox), action{kind: inboxPickerAction}}},
		{{ui.tr(msgTimezone), action{kind: timezoneAction}}},
	}
	if ui.prefs.InboxID != 0 {
		rows = append(rows, []button{{ui.tr(msgUseVikunjaInbox), action{kind: resetInboxAction}}})
	}
	if ui.prefs.Timezone != "" {
		rows = append(rows, []button{{ui.tr(msgUseVikunjaTimezone), action{kind: resetTimezoneAction}}})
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
	return ui.prompt(ctx, newTaskDialog, a, fmt.Sprintf(ui.tr(msgNewTaskPrompt), shortenLine(project.Title, 90)))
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
			return ui.render(ctx, ui.tr(msgUnknownCommand), ui.navigation(nil))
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
