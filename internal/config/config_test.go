// SPDX-License-Identifier: AGPL-3.0-only

package config

import (
	"log/slog"
	"slices"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	env := map[string]string{
		"BOT_TOKEN": "12345:01234567890123456789012345678901234", "ALLOWED_TELEGRAM_USER_IDS": " 12345, 67890, 99999 ",
		"VIKUNJA_URL": "https://Vikunja.example.test/prefix/", "VIKUNJA_API_TOKEN": "sample-one",
		"DB_USER": "bot", "DB_PASSWORD": "sample-password",
		"DB_NAME": "bot", "LOG_LEVEL": "debug",
	}
	read := func(k string) string { return env[k] }
	cfg, err := load(read)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cfg.AllowedTelegramUserIDs, []int64{12345, 67890, 99999}) || cfg.VikunjaAPIToken != "sample-one" {
		t.Fatal("unexpected allowlist or Vikunja token")
	}
	single, err := load(func(key string) string {
		if key == "ALLOWED_TELEGRAM_USER_IDS" {
			return "12345"
		}
		return read(key)
	})
	if err != nil || !slices.Equal(single.AllowedTelegramUserIDs, []int64{12345}) {
		t.Fatalf("single-user allowlist rejected: %v", err)
	}

	if cfg.Language != English || cfg.TelegramProxy != nil || cfg.Database.Address != "mariadb:3306" || cfg.LogLevel != slog.LevelDebug ||
		cfg.VikunjaURL.String() != "https://vikunja.example.test/prefix" {
		t.Fatal("defaults or normalized URL are incorrect")
	}

	for _, tc := range []struct {
		value string
		want  Language
	}{
		{"en", English},
		{"ru", Russian},
		{" RU ", Russian},
	} {
		t.Run("BOT_LANGUAGE/"+tc.value, func(t *testing.T) {
			cfg, err := load(func(key string) string {
				if key == "BOT_LANGUAGE" {
					return tc.value
				}
				return read(key)
			})
			if err != nil || cfg.Language != tc.want {
				t.Fatalf("language = %q, want %q (error: %v)", cfg.Language, tc.want, err)
			}
		})
	}

	for _, tc := range []struct{ key, value string }{
		{"BOT_TOKEN", "bad-secret"},
		{"BOT_LANGUAGE", "de"},
		{"ALLOWED_TELEGRAM_USER_IDS", ""},
		{"ALLOWED_TELEGRAM_USER_IDS", "12345,12345"},
		{"ALLOWED_TELEGRAM_USER_IDS", "12345,0"},
		{"ALLOWED_TELEGRAM_USER_IDS", "12345, 4503599627370496"},
		{"ALLOWED_TELEGRAM_USER_IDS", "1,2,2"},
		{"ALLOWED_TELEGRAM_USER_IDS", "1,,2"},
		{"VIKUNJA_API_TOKEN", ""},
		{"VIKUNJA_API_TOKEN", "bad-secret\n"},
		{"VIKUNJA_URL", "https://bad-secret@example.test"},
		{"VIKUNJA_URL", "https://example.test/api/v2"},
		{"DB_PORT", "65536"}, {"DB_HOST", "https://example.test"},
		{"DB_PASSWORD", ""}, {"LOG_LEVEL", "verbose"},
	} {
		t.Run(tc.key+"/"+tc.value, func(t *testing.T) {
			_, err := load(func(key string) string {
				if key == tc.key {
					return tc.value
				}
				return read(key)
			})
			if err == nil || strings.Contains(err.Error(), "bad-secret") || strings.Contains(err.Error(), "sample-one") {
				t.Fatalf("expected a redacted error, got %v", err)
			}
		})
	}
}

func TestParseProxy(t *testing.T) {
	u, err := ParseProxy("socks5://name%40host:p%40ss@[::1]:1080")
	if err != nil || u.Host != "[::1]:1080" || u.User.Username() != "name@host" {
		t.Fatal("valid authenticated IPv6 proxy rejected")
	}
	if password, ok := u.User.Password(); !ok || password != "p@ss" {
		t.Fatal("password was not URL decoded")
	}
	for _, raw := range []string{"http://proxy:1080", "socks5://proxy", "socks5://:1080", "socks5://proxy:0",
		"socks5://proxy:65536", "socks5://user@proxy:1080", "socks5://:secret@proxy:1080",
		"socks5://user:secret@proxy:1080/path", "socks5://user:secret@proxy:1080#",
		"socks5://user:secret@proxy:1080?debug=1", "socks5://user:%zz@proxy:1080"} {
		if _, err := ParseProxy(raw); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("proxy %q should produce a redacted error, got %v", raw, err)
		}
	}
}
