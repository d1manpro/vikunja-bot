// SPDX-License-Identifier: AGPL-3.0-only

package bot

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/d1manpro/vikunja-bot/internal/config"
	"github.com/d1manpro/vikunja-bot/internal/service"
	"github.com/d1manpro/vikunja-bot/internal/storage"
	"github.com/d1manpro/vikunja-bot/internal/vikunja"
	"github.com/mymmrac/telego"
)

func TestAuthorizedUpdates(t *testing.T) {
	allowed := func(id int64) bool { return id == 11 || id == 22 }
	for _, tc := range []struct {
		name string
		upd  telego.Update
		want bool
	}{
		{"private message", messageUpdate(11, 11, 42, "private", "/start"), true},
		{"second user", messageUpdate(22, 22, 42, "private", "/start"), true},
		{"unauthorized", messageUpdate(33, 33, 42, "private", "/start"), false},
		{"private wrong chat", messageUpdate(11, 22, 42, "private", "/start"), false},
		{"group", messageUpdate(11, -11, 42, "group", "/start"), false},
		{"channel", telego.Update{ChannelPost: &telego.Message{}}, false},
		{"inline", telego.Update{CallbackQuery: &telego.CallbackQuery{From: telego.User{ID: 11}, InlineMessageID: "old"}}, false},
		{"private callback", callbackUpdate(11, 11, 42, "token"), true},
		{"callback from other chat", callbackUpdate(11, 22, 42, "token"), false},
		{"callback from stranger", callbackUpdate(33, 33, 42, "token"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, got := authorizedUpdate(tc.upd, allowed); got != tc.want {
				t.Errorf("authorization = %t, expected %t", got, tc.want)
			}
		})
	}
}

func messageUpdate(from, chat int64, id int, kind, text string) telego.Update {
	return telego.Update{Message: &telego.Message{
		From: &telego.User{ID: from}, Chat: telego.Chat{ID: chat, Type: kind}, MessageID: id, Text: text,
	}}
}

func callbackUpdate(from, chat int64, msg int, code string) telego.Update {
	return telego.Update{CallbackQuery: &telego.CallbackQuery{
		ID: "test-callback", From: telego.User{ID: from}, Data: code,
		Message: &telego.Message{Chat: telego.Chat{ID: chat, Type: "private"}, MessageID: msg, Date: 1},
	}}
}

type fakeTelegram struct {
	Telegram
	nextMessage int
	lastAnswer  string
	lastText    string
	lastButtons *telego.InlineKeyboardMarkup
}

func (t *fakeTelegram) SendMessage(_ context.Context, p *telego.SendMessageParams) (*telego.Message, error) {
	t.nextMessage++
	t.lastText = p.Text
	t.lastButtons, _ = p.ReplyMarkup.(*telego.InlineKeyboardMarkup)
	return &telego.Message{MessageID: t.nextMessage, Text: p.Text}, nil
}

func (t *fakeTelegram) EditMessageText(_ context.Context, p *telego.EditMessageTextParams) (*telego.Message, error) {
	t.lastText = p.Text
	t.lastButtons = p.ReplyMarkup
	return &telego.Message{MessageID: p.MessageID, Text: p.Text}, nil
}

func (t *fakeTelegram) AnswerCallbackQuery(_ context.Context, p *telego.AnswerCallbackQueryParams) error {
	t.lastAnswer = p.Text
	return nil
}

type fakeStore struct {
	Store
	byUser map[storage.Key]storage.Dialog
}

func (s *fakeStore) State(_ context.Context, key storage.Key) (storage.Preferences, storage.Dialog, error) {
	return storage.Preferences{InboxID: 15}, s.byUser[key], nil
}

func (s *fakeStore) SetDialog(_ context.Context, key storage.Key, d storage.Dialog) error {
	s.byUser[key] = d
	return nil
}

func (s *fakeStore) ClearDialog(_ context.Context, key storage.Key) error {
	delete(s.byUser, key)
	return nil
}

func (s *fakeStore) ConsumeDialog(_ context.Context, key storage.Key, d storage.Dialog) (bool, error) {
	if s.byUser[key] != d {
		return false, nil
	}
	delete(s.byUser, key)
	return true, nil
}

type fakeTasks struct {
	service.TaskAPI
	updated, created int
	subtasks         []vikunja.Task
}

func (f *fakeTasks) Project(_ context.Context, id int64) (vikunja.Project, error) {
	return vikunja.Project{ID: id, Title: "Inbox", MaxPermission: new(2)}, nil
}

func (f *fakeTasks) Tasks(_ context.Context, project int64, filter string, page, _ int) (vikunja.Page[vikunja.Task], error) {
	result := vikunja.Page[vikunja.Task]{}
	if page == 1 && (f.updated == 0 || filter != "done = false") {
		result.Items = []vikunja.Task{{ID: 123, ProjectID: project, Title: "Inbox test task", Done: f.updated > 0}}
		result.TotalPages = 1
	}
	return result, nil
}

func (f *fakeTasks) Task(_ context.Context, id int64) (vikunja.Task, error) {
	return vikunja.Task{
		ID: id, ProjectID: 15, Title: "Задача из Vikunja", Description: "Original description",
		MaxPermission: new(2), Done: f.updated > 0,
		Related: map[string][]vikunja.Task{"subtask": f.subtasks},
	}, nil
}

func (f *fakeTasks) UpdateTask(_ context.Context, id int64, change vikunja.TaskChanges) (vikunja.Task, error) {
	if change.Done != nil && *change.Done {
		f.updated++
	}
	return vikunja.Task{ID: id, ProjectID: 15, Done: f.updated > 0}, nil
}

func (f *fakeTasks) CreateTask(_ context.Context, project int64, title string) (vikunja.Task, error) {
	f.created++
	return vikunja.Task{ID: 123, ProjectID: project, Title: title}, nil
}

func newTestBot(language config.Language) (*Bot, *fakeTelegram, *fakeStore, *fakeTasks, *fakeTasks) {
	tg := &fakeTelegram{nextMessage: 50}
	db := &fakeStore{byUser: make(map[storage.Key]storage.Dialog)}
	first, second := &fakeTasks{}, &fakeTasks{}
	app := New(tg, db, slog.New(slog.DiscardHandler), []User{
		{storage.Key{TelegramID: 11}, service.New(first, vikunja.Account{})},
		{storage.Key{TelegramID: 22}, service.New(second, vikunja.Account{})},
		{storage.Key{TelegramID: 33}, service.New(first, vikunja.Account{})},
	}, language)
	return app, tg, db, first, second
}

func TestCallbackBindingAndReplay(t *testing.T) {
	app, tg, _, first, second := newTestBot(config.English)
	user := app.users[11]
	_, actions := makeKeyboard(keyboard{{{"Finish", action{kind: completeAction, task: 123}}}})
	user.screen = screen{chatID: 11, messageID: 41, actions: actions, expiresAt: time.Now().Add(time.Minute)}
	var token string
	for token = range actions {
	}
	if len(token) == 0 || len(token) > 64 {
		t.Fatal("invalid callback token size")
	}

	handle := func(update telego.Update) {
		app.HandleBatch(t.Context(), []telego.Update{update})
	}
	handle(callbackUpdate(44, 44, 41, token))
	if tg.lastAnswer != "" {
		t.Fatal("unauthorized sender received an answer")
	}
	handle(callbackUpdate(22, 22, 41, token))
	if tg.lastAnswer == "" || second.updated != 0 {
		t.Fatal("second authorized user was able to invoke another user's action")
	}
	handle(callbackUpdate(11, 11, 40, token))
	handle(callbackUpdate(11, 11, 41, token+"123"))
	if first.updated != 0 {
		t.Fatal("forged message ID or callback token was accepted")
	}
	handle(callbackUpdate(11, 11, 41, token))
	handle(callbackUpdate(11, 11, 41, token))
	if first.updated != 1 {
		t.Fatalf("expected one completion, got %d", first.updated)
	}
}

func TestCreationDialogConsumedOnce(t *testing.T) {
	app, tg, db, first, second := newTestBot(config.English)
	handle := func(update telego.Update) {
		app.HandleBatch(t.Context(), []telego.Update{update})
	}
	handle(messageUpdate(11, 11, 50, "private", "/add"))
	key := app.users[11].Key
	if got := db.byUser[key]; got.Kind != newTaskDialog || got.ProjectID != 15 || got.MessageID != tg.nextMessage {
		t.Fatalf("wrong dialog state: %+v", got)
	}
	handle(messageUpdate(11, 11, 50, "private", "Old update"))
	handle(messageUpdate(22, 22, 54, "private", "Other user's input"))
	if first.created != 0 || second.created != 0 {
		t.Fatal("old input or another user's input created a task")
	}

	// A new session after restart can resume a persisted prompt.
	user := app.users[11].User
	app.users[11] = &session{User: user}
	input := messageUpdate(11, 11, 55, "private", "New task")
	handle(input)
	handle(input)
	if first.created != 1 || db.byUser[key].Kind != "" {
		t.Fatal("the recovered dialog was not consumed exactly once")
	}
}

func TestTelegramLanguage(t *testing.T) {
	for _, tc := range []struct {
		language                           config.Language
		menu, today, help, prompt          string
		validation, complete, status, done string
		stale                              string
	}{
		{config.English, "Vikunja tasks", "Today", "/help — show help", "Enter a title for the new task.",
			"Enter a single-line title", "Complete", "Status: Open", "Task completed.", "This button has expired."},
		{config.Russian, "Задачи Vikunja", "Сегодня", "/help — помощь", "Введите название новой задачи.",
			"Введите название одной строкой", "Завершить", "Статус: Открыта", "Задача завершена.", "Кнопка устарела."},
	} {
		t.Run(string(tc.language), func(t *testing.T) {
			app, tg, _, _, _ := newTestBot(tc.language)
			handle := func(id int, text string) {
				app.HandleBatch(t.Context(), []telego.Update{messageUpdate(11, 11, id, "private", text)})
			}
			wantText := func(want string) {
				t.Helper()
				if !strings.Contains(tg.lastText, want) {
					t.Fatalf("message %q does not contain %q", tg.lastText, want)
				}
			}
			buttonData := func(want string) string {
				t.Helper()
				if tg.lastButtons != nil {
					for _, row := range tg.lastButtons.InlineKeyboard {
						for _, button := range row {
							if button.Text == want {
								return button.CallbackData
							}
						}
					}
				}
				t.Fatalf("button %q is missing", want)
				return ""
			}

			handle(80, "/start")
			wantText(tc.menu)
			buttonData(tc.today)
			handle(81, "/help")
			wantText(tc.help)
			handle(82, "/add")
			wantText(tc.prompt)
			handle(83, strings.Repeat("x", 251))
			wantText(tc.validation)
			handle(84, "New task")
			wantText(tc.status)
			wantText("Задача из Vikunja")
			wantText("Original description")

			callback := callbackUpdate(11, 11, tg.nextMessage, buttonData(tc.complete))
			app.HandleBatch(t.Context(), []telego.Update{callback})
			wantText(tc.done)
			app.HandleBatch(t.Context(), []telego.Update{callback})
			if !strings.Contains(tg.lastAnswer, tc.stale) {
				t.Fatalf("callback answer %q does not contain %q", tg.lastAnswer, tc.stale)
			}
		})
	}
}

func TestPlainTextAndTelegramLimit(t *testing.T) {
	got := plainDescription(`<p>A &amp; B</p><script>secret</script><br><b>&lt;c&gt;</b><style>hidden</style>`, 100)
	if got != "A & B\n<c>" {
		t.Errorf("unexpected displayed description: %q", got)
	}
	if got := shorten(strings.Repeat("🙂", 8), 5); got != "🙂🙂…" {
		t.Errorf("unexpected UTF-16 truncation: %q", got)
	}
}

func TestSubtasksPaginateOnlyActiveTasks(t *testing.T) {
	app, tg, _, api, _ := newTestBot(config.Russian)
	ui := interaction{bot: app, session: app.users[11], chat: 11}
	for id := int64(1); id <= 13; id++ {
		api.subtasks = append(api.subtasks, vikunja.Task{ID: id, Done: id <= 6})
	}
	checkPage := func(page int, label string, first, last int64) {
		t.Helper()
		if err := ui.subtasks(t.Context(), action{task: 20, page: page}, ""); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(tg.lastText, label) {
			t.Errorf("page %d: unexpected heading %q", page, tg.lastText)
		}
		count := 0
		for _, a := range ui.session.screen.actions {
			if a.kind != taskAction {
				continue
			}
			count++
			if a.task < first || a.task > last {
				t.Errorf("page %d: unexpected subtask %d", page, a.task)
			}
		}
		if count != int(last-first+1) {
			t.Errorf("page %d: got %d subtask buttons, want %d", page, count, last-first+1)
		}
	}

	checkPage(1, "1/2", 7, 12)
	checkPage(2, "2/2", 13, 13)
	api.subtasks[12].Done = true
	checkPage(2, "Подзадачи", 7, 12)
	api.subtasks = api.subtasks[:6]
	checkPage(2, "Нет активных подзадач.", 1, 0)
}

func TestInboxRefreshAfterCompletion(t *testing.T) {
	app, tg, _, api, _ := newTestBot(config.English)
	handle := func(update telego.Update) {
		app.HandleBatch(t.Context(), []telego.Update{update})
	}
	click := func(kind actionKind) {
		t.Helper()
		screen := app.users[11].screen
		for token, a := range screen.actions {
			if a.kind == kind {
				handle(callbackUpdate(11, 11, screen.messageID, token))
				return
			}
		}
		t.Fatalf("missing action %v in %q", kind, tg.lastText)
	}
	handle(messageUpdate(11, 11, 80, "private", "/inbox"))
	if !strings.Contains(tg.lastText, "Inbox test task") {
		t.Fatalf("active task is missing in %q", tg.lastText)
	}
	click(taskAction)
	click(completeAction)
	if api.updated != 1 {
		t.Fatalf("expected one completion, got %d", api.updated)
	}
	click(listAction)
	if !strings.Contains(tg.lastText, "No active tasks.") || strings.Contains(tg.lastText, "Inbox test task") {
		t.Fatalf("unexpected refreshed Inbox %q", tg.lastText)
	}
}
