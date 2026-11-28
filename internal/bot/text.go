// SPDX-License-Identifier: AGPL-3.0-only

package bot

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/d1manpro/vikunja-bot/internal/vikunja"
	"golang.org/x/net/html"
)

func (ui *interaction) priorityName(priority int) string {
	if priority < 0 || priority >= len(priorityNames) {
		return fmt.Sprintf("%d", priority)
	}
	return ui.tr(priorityNames[priority])
}

func textPrefix(s string, limit int) int {
	// Use UTF-16 units to keep within Telegram's text limits even for emoji.
	for i, r := range s {
		limit--
		if r > 0xffff {
			limit--
		}
		if limit < 0 {
			return i
		}
	}
	return len(s)
}

func shorten(s string, limit int) string {
	if textPrefix(s, limit) == len(s) {
		return s
	}
	return strings.TrimRightFunc(s[:textPrefix(s, limit-1)], unicode.IsSpace) + "…"
}

func shortenLine(s string, limit int) string {
	return shorten(strings.Join(strings.Fields(s), " "), limit)
}

func plainDescription(rich string, limit int) string {
	tokenizer := html.NewTokenizer(strings.NewReader(rich))
	var text strings.Builder
	var hidden string
	for {
		token := tokenizer.Next()
		switch token {
		case html.ErrorToken:
			plain := strings.TrimSpace(text.String())
			if limit > 0 {
				plain = shorten(plain, limit)
			}
			return plain
		case html.StartTagToken:
			name, _ := tokenizer.TagName()
			switch string(name) {
			case "script", "style":
				hidden = string(name)
			case "br", "p", "div", "blockquote", "li", "pre", "tr":
				if hidden == "" {
					text.WriteByte('\n')
				}
			}
		case html.SelfClosingTagToken:
			name, _ := tokenizer.TagName()
			if string(name) == "br" && hidden == "" {
				text.WriteByte('\n')
			}
		case html.EndTagToken:
			name, _ := tokenizer.TagName()
			if string(name) == hidden {
				hidden = ""
			}
		case html.TextToken:
			if hidden == "" {
				text.Write(tokenizer.Text())
			}
		}
		if limit > 0 && text.Len() > 4*limit {
			return shorten(strings.TrimSpace(text.String()), limit)
		}
	}
}

const detailDescriptionLimit = 3150

func (ui *interaction) taskText(task vikunja.Task, project string, tz *time.Location, detail bool) string {
	titleLimit, descLimit := 96, 150
	if detail {
		titleLimit, descLimit = 360, detailDescriptionLimit
	}
	due := ui.tr(msgNoDueDate)
	if !task.DueDate.IsZero() {
		due = task.DueDate.In(tz).Format(ui.tr(msgDueDateLayout))
	}
	status := ui.tr(msgOpenStatus)
	if task.Done {
		status = ui.tr(msgCompletedStatus)
	}
	text := fmt.Sprintf(ui.tr(msgTaskCard),
		task.ID, shortenLine(task.Title, titleLimit), shortenLine(project, 90), ui.priorityName(task.Priority), due, status)
	if desc := plainDescription(task.Description, descLimit); desc != "" {
		text += "\n" + desc
	}
	return text
}
