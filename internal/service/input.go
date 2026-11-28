// SPDX-License-Identifier: AGPL-3.0-only

package service

import (
	"html"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func Title(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > 250 || strings.ContainsFunc(text, unicode.IsControl) {
		return "", ValidationError("Введите название одной строкой, от 1 до 250 символов.")
	}
	return text, nil
}

func Description(text string) (string, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > 3500 || strings.ContainsFunc(text, func(r rune) bool {
		return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
	}) {
		return "", ValidationError("Введите описание длиной до 3500 символов.")
	}
	// Vikunja stores HTML. Escape the user's text and preserve line breaks.
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	return strings.ReplaceAll(html.EscapeString(text), "\n", "<br>"), nil
}

func ParseTimezone(text string) (*time.Location, error) {
	text = strings.TrimSpace(text)
	if len(text) == 0 || len(text) > 100 || text == "Local" || strings.ContainsAny(text, "\\ \t\r\n") {
		return nil, ValidationError("Введите часовой пояс IANA, например Europe/Samara или UTC.")
	}
	tz, err := time.LoadLocation(text)
	if err != nil {
		return nil, ValidationError("Введите часовой пояс IANA, например Europe/Samara или UTC.")
	}
	return tz, nil
}

func ParseDue(text string, tz *time.Location) (time.Time, error) {
	text = strings.TrimSpace(text)
	for _, layout := range []string{"2006-01-02 15:04", "2006-01-02"} {
		t, err := time.ParseInLocation(layout, text, tz)
		if err != nil || t.Format(layout) != text {
			continue
		}
		if layout == "2006-01-02" {
			t = time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 0, 0, tz)
		}
		t = t.UTC()
		if t.IsZero() || t.Year() < 1 || t.Year() > 9999 {
			continue
		}
		return t, nil
	}
	return time.Time{}, ValidationError("Введите дату в формате ГГГГ-ММ-ДД или ГГГГ-ММ-ДД ЧЧ:ММ.")
}
