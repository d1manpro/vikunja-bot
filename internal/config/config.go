// SPDX-License-Identifier: AGPL-3.0-only

package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
)

type User struct {
	TelegramID int64
	APIToken   string
}

type Database struct {
	Address  string
	User     string
	Password string
	Name     string
}

type Language string

const (
	English Language = "en"
	Russian Language = "ru"
)

type Config struct {
	BotToken      string
	Language      Language
	Users         [2]User
	TelegramProxy *url.URL
	VikunjaURL    *url.URL
	Database      Database
	LogLevel      slog.Level
}

var botTokenPattern = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]{35}$`)

func Load() (Config, error) {
	return load(os.Getenv)
}

func load(env func(string) string) (Config, error) {
	var cfg Config
	cfg.BotToken = env("BOT_TOKEN")
	if !botTokenPattern.MatchString(cfg.BotToken) {
		return cfg, errors.New("BOT_TOKEN must be a Telegram bot token")
	}
	switch Language(strings.ToLower(strings.TrimSpace(env("BOT_LANGUAGE")))) {
	case "", English:
		cfg.Language = English
	case Russian:
		cfg.Language = Russian
	default:
		return cfg, errors.New("BOT_LANGUAGE must be en or ru")
	}

	ids := strings.Split(env("ALLOWED_TELEGRAM_USER_IDS"), ",")
	if len(ids) != len(cfg.Users) {
		return cfg, errors.New("ALLOWED_TELEGRAM_USER_IDS must contain exactly two distinct positive IDs")
	}
	tokenKeys := [...]string{"VIKUNJA_API_TOKEN", "VIKUNJA_API_TOKEN_SECONDARY"}
	for i, raw := range ids {
		id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil || id <= 0 || id >= 1<<52 || (i == 1 && id == cfg.Users[0].TelegramID) {
			return cfg, errors.New("ALLOWED_TELEGRAM_USER_IDS must contain exactly two distinct positive Telegram IDs")
		}
		token := env(tokenKeys[i])
		if token == "" || strings.ContainsFunc(token, func(r rune) bool { return r <= ' ' || r >= 127 }) {
			return cfg, fmt.Errorf("%s must be a nonempty bearer token without spaces", tokenKeys[i])
		}
		cfg.Users[i] = User{TelegramID: id, APIToken: token}
	}
	if cfg.Users[0].APIToken == cfg.Users[1].APIToken {
		return cfg, errors.New("VIKUNJA_API_TOKEN and VIKUNJA_API_TOKEN_SECONDARY must be distinct")
	}

	var err error
	cfg.TelegramProxy, err = ParseProxy(env("TELEGRAM_PROXY"))
	if err != nil {
		return cfg, err
	}
	cfg.VikunjaURL, err = parseVikunjaURL(env("VIKUNJA_URL"))
	if err != nil {
		return cfg, err
	}

	host := env("DB_HOST")
	if host == "" {
		host = "mariadb"
	}
	host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	port := env("DB_PORT")
	if port == "" {
		port = "3306"
	}
	if !validPort(port) {
		return cfg, errors.New("DB_PORT must be a port between 1 and 65535")
	}
	if host == "" || strings.ContainsAny(host, "/@[]?# \t\r\n") || (strings.Contains(host, ":") && net.ParseIP(host) == nil) {
		return cfg, errors.New("DB_HOST must be a hostname or IP address")
	}
	cfg.Database = Database{
		Address:  net.JoinHostPort(host, port),
		User:     env("DB_USER"),
		Password: env("DB_PASSWORD"),
		Name:     env("DB_NAME"),
	}
	if cfg.Database.User == "" || cfg.Database.Password == "" || cfg.Database.Name == "" {
		return cfg, errors.New("DB_USER, DB_PASSWORD and DB_NAME must be set")
	}

	level := env("LOG_LEVEL")
	if level != "" && cfg.LogLevel.UnmarshalText([]byte(level)) != nil {
		return cfg, errors.New("LOG_LEVEL must be a valid slog level")
	}
	return cfg, nil
}

func ParseProxy(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "socks5" || !validProxyHost(u) ||
		u.Path != "" || u.ForceQuery || u.RawQuery != "" || strings.Contains(raw, "#") {
		return nil, errors.New("TELEGRAM_PROXY must be socks5://[user:password@]host:port")
	}
	if u.User != nil {
		password, ok := u.User.Password()
		if !ok || len(u.User.Username()) < 1 || len(u.User.Username()) > 255 || len(password) < 1 || len(password) > 255 {
			return nil, errors.New("TELEGRAM_PROXY credentials must contain a username and password of 1–255 bytes each")
		}
	}
	return u, nil
}

func validProxyHost(u *url.URL) bool {
	host, port, err := net.SplitHostPort(u.Host)
	return err == nil && host != "" && validPort(port)
}

func parseVikunjaURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" ||
		u.User != nil || u.ForceQuery || u.RawQuery != "" || strings.Contains(raw, "#") ||
		strings.HasSuffix(u.Host, ":") || (u.Port() != "" && !validPort(u.Port())) {
		return nil, errors.New("VIKUNJA_URL must be an HTTP(S) instance URL without credentials, query or fragment")
	}
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	if strings.HasSuffix(u.Path, "/api/v1") || strings.HasSuffix(u.Path, "/api/v2") {
		return nil, errors.New("VIKUNJA_URL must be the instance URL without the /api/v1 or /api/v2 suffix")
	}
	return u, nil
}

func validPort(s string) bool {
	port, err := strconv.ParseUint(s, 10, 16)
	return err == nil && port != 0
}
