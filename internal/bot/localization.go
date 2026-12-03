// SPDX-License-Identifier: AGPL-3.0-only

package bot

import (
	"github.com/d1manpro/vikunja-bot/internal/config"
	"github.com/d1manpro/vikunja-bot/internal/service"
)

type phrase struct {
	en, ru string
}

func (ui *interaction) tr(p phrase) string {
	if ui.bot.language == config.Russian {
		return p.ru
	}
	return p.en
}

var (
	msgMenuTitle          = phrase{"Vikunja tasks", "Задачи Vikunja"}
	msgToday              = phrase{"Today", "Сегодня"}
	msgUpcoming           = phrase{"Upcoming", "Предстоящие"}
	msgProjects           = phrase{"Projects", "Проекты"}
	msgAddTask            = phrase{"Add task", "Добавить задачу"}
	msgSettings           = phrase{"Settings", "Настройки"}
	msgHelp               = phrase{"Help", "Помощь"}
	msgNoInboxSelected    = phrase{"not selected", "не выбран"}
	msgSettingsSummary    = phrase{"Settings\n\nInbox: %s\nTime zone: %s", "Настройки\n\nInbox: %s\nЧасовой пояс: %s"}
	msgPickInbox          = phrase{"Choose an Inbox project", "Выбрать проект Inbox"}
	msgTimezone           = phrase{"Time zone", "Часовой пояс"}
	msgUseVikunjaInbox    = phrase{"Use Vikunja's default project", "Inbox из Vikunja"}
	msgUseVikunjaTimezone = phrase{"Use Vikunja's time zone", "Часовой пояс из Vikunja"}
	msgNewTaskPrompt      = phrase{"Enter a title for the new task.\nProject: %s", "Введите название новой задачи.\nПроект: %s"}
	msgUnknownCommand     = phrase{"Unknown command. Use /help to see available commands.", "Неизвестная команда. Доступные команды: /help."}

	msgInboxPickerTitle   = phrase{"Choose a project for Inbox", "Выберите проект для Inbox"}
	msgMovePickerTitle    = phrase{"Choose a destination project", "Выберите проект для перемещения"}
	msgAddPickerTitle     = phrase{"Choose a project for the new task", "Выберите проект для новой задачи"}
	msgNoMatchingProjects = phrase{"No matching projects on this page.", "На этой странице нет подходящих проектов."}
	msgInboxUnavailable   = phrase{"Your Inbox project is unavailable. Choose another project.", "Проект Inbox недоступен. Выберите другой проект."}
	msgNoTasks            = phrase{"No active tasks.", "Нет активных задач."}

	msgMainMenu = phrase{"Main menu", "Главное меню"}
	msgBack     = phrase{"‹ Back", "‹ Назад"}
	msgPrevious = phrase{"‹ Previous", "‹ Предыдущая"}
	msgNext     = phrase{"Next ›", "Следующая ›"}

	msgSubtaskCount             = phrase{"Subtasks (%d)", "Подзадачи (%d)"}
	msgFullDescription          = phrase{"Full description", "Описание целиком"}
	msgTitle                    = phrase{"Title", "Название"}
	msgDescription              = phrase{"Description", "Описание"}
	msgDueDate                  = phrase{"Due date", "Срок"}
	msgPriority                 = phrase{"Priority", "Приоритет"}
	msgMove                     = phrase{"Move", "Переместить"}
	msgDelete                   = phrase{"Delete", "Удалить"}
	msgComplete                 = phrase{"Complete", "Завершить"}
	msgDescriptionTitle         = phrase{"Task #%d description%s", "Описание задачи #%d%s"}
	msgEmptyDescription         = phrase{"This task has no description.", "Описание пустое."}
	msgClearDueDate             = phrase{"Clear due date", "Удалить срок"}
	msgPriorityPickerTitle      = phrase{"Task priority", "Приоритет задачи"}
	msgRecurringTaskRescheduled = phrase{"Vikunja kept the recurring task open and updated its schedule.", "Vikunja оставил повторяющуюся задачу открытой и обновил расписание."}
	msgDeletePrompt             = phrase{"Delete task #%d “%s”?", "Удалить задачу #%d «%s»?"}
	msgConfirmDelete            = phrase{"Yes, delete", "Да, удалить"}
	msgTaskDeleted              = phrase{"Task deleted.", "Задача удалена."}
	msgSubtasksTitle            = phrase{"Subtasks for #%d %s%s", "Подзадачи #%d %s%s"}
	msgNoSubtasks               = phrase{"No active subtasks.", "Нет активных подзадач."}
	msgUnlink                   = phrase{"Unlink", "Отвязать"}
	msgNewSubtask               = phrase{"New subtask", "Новая подзадача"}
	msgLinkExisting             = phrase{"Link an existing task", "Привязать существующую"}
	msgConfirmUnlink            = phrase{"Yes, unlink", "Да, удалить связь"}
	msgUnlinkPrompt             = phrase{"Unlink subtask #%[2]d from task #%[1]d? The subtask will stay in its project.", "Удалить связь задачи #%d с подзадачей #%d? Подзадача останется в проекте."}

	msgEnterTimezone     = phrase{"Enter an IANA time zone, such as Europe/Samara or UTC.", "Введите часовой пояс IANA, например Europe/Samara или UTC."}
	msgEnterTitle        = phrase{"Enter a new title.", "Введите новое название."}
	msgEnterDescription  = phrase{"Enter a new description. Send “-” to clear it.", "Введите новое описание. Отправьте «-», чтобы очистить его."}
	msgDueDateCleared    = phrase{"Due date cleared.", "Срок удалён."}
	msgPriorityUpdated   = phrase{"Priority updated.", "Приоритет обновлён."}
	msgTaskMoved         = phrase{"Task moved.", "Задача перемещена."}
	msgTaskCompleted     = phrase{"Task completed.", "Задача завершена."}
	msgEnterSubtaskTitle = phrase{"Enter a title for the new subtask.", "Введите название новой подзадачи."}
	msgEnterLinkedTaskID = phrase{"Enter the number of an existing task. It follows # on the task card.", "Введите номер существующей задачи. Номер указан в её карточке после #."}
	msgSubtaskLinked     = phrase{"Subtask linked.", "Подзадача привязана."}
	msgSubtaskUnlinked   = phrase{"Subtask unlinked.", "Связь с подзадачей удалена."}

	msgCancelPrompt    = phrase{"/cancel — cancel", "/cancel — отмена"}
	msgNoActivePrompt  = phrase{"Use /start to open the menu or /add to create a task.", "Откройте меню командой /start или создайте задачу командой /add."}
	msgResetPrompt     = phrase{"Use /start to open the menu and begin again.", "Откройте меню командой /start и начните ввод заново."}
	msgExpiredPrompt   = phrase{"This prompt has expired. Use /start to open the menu.", "Срок ввода истёк. Откройте меню командой /start."}
	msgTaskCreated     = phrase{"Task created.", "Задача создана."}
	msgConfirm         = phrase{"Confirm", "Подтвердить"}
	msgLinkPrompt      = phrase{"Link #%d “%s” as a subtask of #%d?", "Привязать #%d «%s» как подзадачу к #%d?"}
	msgTaskUpdated     = phrase{"Task updated.", "Задача обновлена."}
	msgRetryLink       = phrase{"Retry linking", "Повторить привязку"}
	msgOpenCreatedTask = phrase{"Open created task", "Открыть созданную задачу"}
	msgLinkUnconfirmed = phrase{"Task #%d was created. Vikunja could not confirm the link to its parent task.", "Задача #%d создана. Vikunja не подтвердил привязку к родительской задаче."}
	msgSubtaskCreated  = phrase{"Subtask created.", "Подзадача создана."}

	msgNoDueDate       = phrase{"None", "Не задан"}
	msgOpenStatus      = phrase{"Open", "Открыта"}
	msgCompletedStatus = phrase{"Completed", "Завершена"}
	msgTaskCard        = phrase{"#%d %s\nProject: %s\nPriority: %s · Due: %s\nStatus: %s", "#%d %s\nПроект: %s\nПриоритет: %s · Срок: %s\nСтатус: %s"}

	msgExpiredButton       = phrase{"This button has expired. Use /start to open the menu.", "Кнопка устарела. Откройте меню командой /start."}
	msgStorageUnavailable  = phrase{"Settings storage is temporarily unavailable. Try again later.", "Хранилище настроек временно недоступно. Попробуйте позже."}
	msgTelegramUnavailable = phrase{"Telegram is temporarily unavailable. Use /start to check the result.", "Telegram временно недоступен. Откройте /start, чтобы проверить результат."}
	msgVikunjaForbidden    = phrase{"Vikunja rejected the request. Check the project and API token permissions.", "Vikunja отклонил запрос. Проверьте права проекта и API-токена."}
	msgResourceUnavailable = phrase{"This task or project is no longer available.", "Задача или проект больше не доступны."}
	msgChangeRejected      = phrase{"Vikunja rejected the change. Check the details and the task's current status.", "Vikunja не принял изменение. Проверьте данные и текущее состояние задачи."}
	msgRequestUnconfirmed  = phrase{"The result could not be confirmed. Check Vikunja before trying again.", "Не удалось подтвердить результат запроса. Проверьте состояние в Vikunja перед повтором."}

	msgHelpText = phrase{`/start — open the main menu
/today — open tasks due today
/upcoming — open tasks due tomorrow or later
/inbox — tasks in your Inbox project
/projects — browse projects and tasks
/add — add a task to Inbox or choose a project
/help — show help
/cancel — cancel the current prompt

Use Settings to choose your Inbox and time zone. Open a task to find its actions and subtasks. To link an existing task, enter the number shown after # on its card.`, `/start — главное меню
/today — открытые задачи со сроком сегодня
/upcoming — открытые задачи со сроком начиная с завтра
/inbox — задачи в проекте Inbox
/projects — проекты и их задачи
/add — добавить задачу в Inbox или выбрать проект
/help — помощь
/cancel — отменить ввод

Inbox и часовой пояс можно изменить в настройках. В карточке задачи доступны действия и подзадачи. Для связи с существующей задачей используйте её номер #ID из карточки.`}
	msgEnterDueDate  = phrase{"Enter a date as YYYY-MM-DD or YYYY-MM-DD HH:MM.", "Введите дату в формате ГГГГ-ММ-ДД или ГГГГ-ММ-ДД ЧЧ:ММ."}
	msgDueDateLayout = phrase{"2006-01-02 15:04 MST", "02.01.2006 15:04 MST"}
	msgInvalidInput  = phrase{"Check the input and try again.", "Проверьте введённые данные и попробуйте ещё раз."}
)

var priorityNames = [...]phrase{
	{"None", "Нет"},
	{"Low", "Низкий"},
	{"Medium", "Средний"},
	{"High", "Высокий"},
	{"Urgent", "Срочный"},
	{"Do now", "Сделать сейчас"},
}

var validationPhrases = map[service.ValidationError]phrase{
	service.ErrNoInbox:            {"Choose an Inbox project in Settings.", "Назначьте проект Inbox в настройках."},
	service.ErrInvalidProject:     {"Invalid project.", "Некорректный проект."},
	service.ErrInvalidView:        {"Unknown task view.", "Неизвестный раздел."},
	service.ErrInvalidTask:        {"Invalid task ID.", "Некорректный номер задачи."},
	service.ErrProjectReadOnly:    {"You need write access to this project.", "Для этого проекта нужны права на запись."},
	service.ErrInvalidPriority:    {"Choose a priority from 0 to 5.", "Выберите приоритет от 0 до 5."},
	service.ErrInvalidRelation:    {"Choose a different task to link.", "Выберите другую задачу для связи."},
	service.ErrInvalidTaskIDInput: {"Enter a positive task ID.", "Введите положительный номер задачи."},
	service.ErrParentReadOnly:     {"You need write access to the parent task.", "Для родительской задачи нужны права на запись."},
	service.ErrInvalidTitle:       {"Enter a single-line title between 1 and 250 characters.", "Введите название одной строкой, от 1 до 250 символов."},
	service.ErrInvalidDescription: {"Enter a description of up to 3500 characters.", "Введите описание длиной до 3500 символов."},
	service.ErrInvalidTimezone:    msgEnterTimezone,
	service.ErrInvalidDueDate:     msgEnterDueDate,
}
