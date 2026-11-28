// SPDX-License-Identifier: AGPL-3.0-only

package bot

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/d1manpro/vikunja-bot/internal/service"
	"github.com/mymmrac/telego"
)

type actionKind int

const (
	menuAction actionKind = iota
	helpAction
	listAction
	projectsAction
	taskAction
	addAction
	addPickerAction
	settingsAction
	inboxPickerAction
	setInboxAction
	resetInboxAction
	timezoneAction
	resetTimezoneAction
	titleAction
	descriptionAction
	readDescriptionAction
	dueAction
	clearDueAction
	priorityPickerAction
	setPriorityAction
	movePickerAction
	moveAction
	completeAction
	deletePromptAction
	deleteAction
	subtasksAction
	addSubtaskAction
	linkPromptAction
	linkAction
	unlinkPromptAction
	unlinkAction
)

type action struct {
	kind     actionKind
	view     service.TaskView
	page     int
	task     int64
	project  int64
	target   int64
	priority int
	back     *action
}

type button struct {
	label  string
	action action
}

type keyboard [][]button

type screen struct {
	chatID    int64
	messageID int
	expiresAt time.Time
	actions   map[string]action
}

func (s *screen) take(chatID int64, messageID int, code string, now time.Time) (action, bool) {
	if chatID != s.chatID || messageID != s.messageID || !now.Before(s.expiresAt) {
		return action{}, false
	}
	a, ok := s.actions[code]
	if ok {
		*s = screen{}
	}
	return a, ok
}

func makeKeyboard(rows keyboard) (*telego.InlineKeyboardMarkup, map[string]action) {
	markup := &telego.InlineKeyboardMarkup{}
	actions := make(map[string]action)
	for _, row := range rows {
		if len(row) == 0 {
			continue
		}
		buttons := make([]telego.InlineKeyboardButton, 0, len(row))
		for _, b := range row {
			code := rand.Text()
			actions[code] = b.action
			buttons = append(buttons, telego.InlineKeyboardButton{Text: shortenLine(b.label, 60), CallbackData: code})
		}
		markup.InlineKeyboard = append(markup.InlineKeyboard, buttons)
	}
	return markup, actions
}

func (ui *interaction) show(ctx context.Context, text string, rows keyboard) (int, error) {
	markup, actions := makeKeyboard(rows)
	if ui.notice != "" {
		text = ui.notice + "\n\n" + text
	}
	text = shorten(text, 4096)
	preview := &telego.LinkPreviewOptions{IsDisabled: true}
	chat := telego.ChatID{ID: ui.chat}
	msgID := ui.edit
	if msgID != 0 {
		_, err := ui.bot.telegram.EditMessageText(ctx, &telego.EditMessageTextParams{
			ChatID: chat, MessageID: msgID, Text: text, ReplyMarkup: markup, LinkPreviewOptions: preview,
		})
		if err != nil && !canReplaceMessage(err) {
			return 0, telegramError{err}
		}
		if err != nil {
			msgID = 0
		}
	}
	if msgID == 0 {
		message, err := ui.bot.telegram.SendMessage(ctx, &telego.SendMessageParams{
			ChatID: chat, Text: text, ReplyMarkup: markup, LinkPreviewOptions: preview,
		})
		if err != nil {
			return 0, telegramError{err}
		}
		if message == nil || message.MessageID <= 0 {
			return 0, telegramError{errors.New("missing Telegram message ID")}
		}
		msgID = message.MessageID
	}
	ui.session.screen = screen{chatID: ui.chat, messageID: msgID, expiresAt: time.Now().Add(12 * time.Hour), actions: actions}
	return msgID, nil
}

func (ui *interaction) render(ctx context.Context, text string, rows keyboard) error {
	_, err := ui.show(ctx, text, rows)
	return err
}

func (ui *interaction) navigation(back *action) keyboard {
	menu := button{ui.tr(msgMainMenu), action{kind: menuAction}}
	if back == nil || back.kind == menuAction {
		return keyboard{{menu}}
	}
	return keyboard{{{ui.tr(msgBack), *back}, menu}}
}

func (ui *interaction) pages(a action, page, total int) []button {
	var row []button
	if page > 1 {
		prev := a
		prev.page = page - 1
		row = append(row, button{ui.tr(msgPrevious), prev})
	}
	if page < total {
		next := a
		next.page = page + 1
		row = append(row, button{ui.tr(msgNext), next})
	}
	return row
}
