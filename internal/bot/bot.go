// SPDX-License-Identifier: AGPL-3.0-only

package bot

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/d1manpro/vikunja-bot/internal/service"
	"github.com/d1manpro/vikunja-bot/internal/storage"
	"github.com/d1manpro/vikunja-bot/internal/telegram"
	"github.com/d1manpro/vikunja-bot/internal/vikunja"
	"github.com/go-sql-driver/mysql"
	"github.com/mymmrac/telego"
	"github.com/mymmrac/telego/telegoapi"
)

type Telegram interface {
	SendMessage(context.Context, *telego.SendMessageParams) (*telego.Message, error)
	EditMessageText(context.Context, *telego.EditMessageTextParams) (*telego.Message, error)
	AnswerCallbackQuery(context.Context, *telego.AnswerCallbackQueryParams) error
}

type Store interface {
	State(context.Context, storage.Key) (storage.Preferences, storage.Dialog, error)
	SetInbox(context.Context, storage.Key, int64) error
	SetTimezone(context.Context, storage.Key, string) error
	SetDialog(context.Context, storage.Key, storage.Dialog) error
	ClearDialog(context.Context, storage.Key) error
	ConsumeDialog(context.Context, storage.Key, storage.Dialog) (bool, error)
}

type User struct {
	Key   storage.Key
	Tasks service.Tasks
}

type Bot struct {
	telegram Telegram
	store    Store
	log      *slog.Logger
	users    map[int64]*session
}

type session struct {
	User
	screen screen
}

func New(client Telegram, store Store, log *slog.Logger, users [2]User) *Bot {
	b := &Bot{telegram: client, store: store, log: log, users: make(map[int64]*session, len(users))}
	for _, user := range users {
		b.users[user.Key.TelegramID] = &session{User: user}
	}
	return b
}

type incoming struct {
	message  *telego.Message
	callback *telego.CallbackQuery
	chatID   int64
	userID   int64
}

func authorizedUpdate(update telego.Update, allowed func(int64) bool) (incoming, bool) {
	if cb := update.CallbackQuery; cb != nil {
		id := cb.From.ID
		if cb.From.IsBot || !allowed(id) || cb.Message == nil || !cb.Message.IsAccessible() || cb.InlineMessageID != "" {
			return incoming{}, false
		}
		chat := cb.Message.GetChat()
		if chat.Type == "private" && chat.ID == id {
			return incoming{callback: cb, chatID: chat.ID, userID: id}, true
		}
	}
	if msg := update.Message; msg != nil && msg.From != nil && !msg.From.IsBot {
		id := msg.From.ID
		if allowed(id) && msg.Chat.Type == "private" && msg.Chat.ID == id {
			return incoming{message: msg, chatID: msg.Chat.ID, userID: id}, true
		}
	}
	return incoming{}, false
}

// HandleBatch runs one ordered queue per user. Polling waits for both queues
// before acknowledging the batch, and no session is accessed by two workers.
func (b *Bot) HandleBatch(ctx context.Context, updates []telego.Update) {
	queues := make(map[int64][]incoming, len(b.users))
	for _, update := range updates {
		in, ok := authorizedUpdate(update, func(id int64) bool { return b.users[id] != nil })
		if ok {
			queues[in.userID] = append(queues[in.userID], in)
		}
	}
	var workers sync.WaitGroup
	for id, queue := range queues {
		worker := b.users[id]
		workers.Go(func() {
			for _, in := range queue {
				if ctx.Err() != nil {
					return
				}
				b.handle(ctx, worker, in)
			}
		})
	}
	workers.Wait()
}

type interaction struct {
	bot     *Bot
	session *session
	chat    int64
	edit    int
	prefs   storage.Preferences
	notice  string
}

func (b *Bot) handle(ctx context.Context, s *session, in incoming) {
	ctx, cancel := context.WithTimeout(ctx, 65*time.Second)
	defer cancel()
	ui := interaction{bot: b, session: s, chat: in.chatID}
	var err error
	if in.callback != nil {
		err = ui.callback(ctx, in.callback)
	} else if in.message.Text != "" {
		err = ui.message(ctx, in.message)
	}
	if err != nil && ctx.Err() == nil {
		ui.logError("handle update", err)
		if _, renderErr := ui.show(ctx, errorText(err), ui.navigation(nil)); renderErr != nil {
			ui.logError("show error", renderErr)
		}
	} else if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		ui.logError("update timed out", err)
	}
}

func (ui *interaction) callback(ctx context.Context, callback *telego.CallbackQuery) error {
	msgID := callback.Message.GetMessageID()
	a, ok := ui.session.screen.take(ui.chat, msgID, callback.Data, time.Now())
	answer := &telego.AnswerCallbackQueryParams{CallbackQueryID: callback.ID}
	if !ok {
		answer.Text = "Кнопка устарела. Откройте меню командой /start."
	}
	ackCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	if err := ui.bot.telegram.AnswerCallbackQuery(ackCtx, answer); err != nil {
		ui.logError("answer callback", telegramError{err})
	}
	cancel()
	if !ok {
		return nil
	}
	ui.edit = msgID
	if err := ui.bot.store.ClearDialog(ctx, ui.session.Key); err != nil {
		return dbError{err}
	}
	if _, err := ui.load(ctx); err != nil {
		return err
	}
	return ui.dispatch(ctx, a)
}

func (ui *interaction) load(ctx context.Context) (storage.Dialog, error) {
	prefs, dialog, err := ui.bot.store.State(ctx, ui.session.Key)
	ui.prefs = prefs
	if err != nil {
		return storage.Dialog{}, dbError{err}
	}
	return dialog, nil
}

func (ui *interaction) tz() *time.Location {
	return ui.session.Tasks.Location(ui.prefs.Timezone)
}

type dbError struct{ error }
type telegramError struct{ error }

func (err dbError) Unwrap() error       { return err.error }
func (err telegramError) Unwrap() error { return err.error }

func (ui *interaction) logError(operation string, err error) {
	var validation service.ValidationError
	var apiErr *vikunja.APIError
	var database dbError
	var telegramCall telegramError
	var sqlErr *mysql.MySQLError
	level := slog.LevelWarn
	attrs := []any{"operation", operation}
	switch {
	case errors.As(err, &validation):
		level = slog.LevelDebug
		attrs = append(attrs, "kind", "validation")
	case errors.As(err, &database):
		attrs = append(attrs, "kind", "mariadb")
		if errors.As(err, &sqlErr) {
			attrs = append(attrs, "code", sqlErr.Number)
		}
	case errors.As(err, &telegramCall):
		attrs = append(attrs, "upstream", "telegram")
		attrs = append(attrs, telegram.ErrorAttrs(err)...)
	case errors.As(err, &apiErr):
		attrs = append(attrs, "kind", "vikunja_api", "status", apiErr.Status, "code", apiErr.Code)
	case errors.Is(err, context.DeadlineExceeded):
		attrs = append(attrs, "kind", "timeout")
	default:
		attrs = append(attrs, "kind", "transport_or_response")
	}
	ui.bot.log.Log(context.Background(), level, "bot operation failed", attrs...)
}

func errorText(err error) string {
	var validation service.ValidationError
	var apiErr *vikunja.APIError
	var database dbError
	var telegramCall telegramError
	switch {
	case errors.As(err, &validation):
		return validation.Error()
	case errors.As(err, &database):
		return "Хранилище настроек временно недоступно. Попробуйте позже."
	case errors.As(err, &telegramCall):
		return "Telegram временно недоступен. Откройте /start, чтобы проверить результат."
	case errors.As(err, &apiErr):
		switch apiErr.Status {
		case http.StatusUnauthorized, http.StatusForbidden:
			return "Vikunja отклонил запрос. Проверьте права проекта и API-токена."
		case http.StatusNotFound, http.StatusGone:
			return "Задача или проект больше не доступны."
		case http.StatusBadRequest, http.StatusConflict, http.StatusUnprocessableEntity:
			return "Vikunja не принял изменение. Проверьте данные и текущее состояние задачи."
		}
	}
	return "Не удалось подтвердить результат запроса. Проверьте состояние в Vikunja перед повтором."
}

func statusIs(err error, statuses ...int) bool {
	var apiErr *vikunja.APIError
	if errors.As(err, &apiErr) {
		for _, status := range statuses {
			if apiErr.Status == status {
				return true
			}
		}
	}
	return false
}

func canReplaceMessage(err error) bool {
	var apiErr *telegoapi.Error
	return errors.As(err, &apiErr) && apiErr.ErrorCode == http.StatusBadRequest
}
