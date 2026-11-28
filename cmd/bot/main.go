// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/d1manpro/vikunja-bot/internal/bot"
	"github.com/d1manpro/vikunja-bot/internal/config"
	"github.com/d1manpro/vikunja-bot/internal/service"
	"github.com/d1manpro/vikunja-bot/internal/storage"
	"github.com/d1manpro/vikunja-bot/internal/telegram"
	"github.com/d1manpro/vikunja-bot/internal/vikunja"
	"github.com/go-sql-driver/mysql"
	"github.com/mymmrac/telego"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		if !healthy(os.Getenv("HEALTH_FILE")) {
			os.Exit(1)
		}
		return
	}

	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "reason", err)
		os.Exit(1)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg, log); err != nil && ctx.Err() == nil {
		log.Error("bot stopped", "reason", err)
		stop()
		os.Exit(1)
	}
	log.Info("bot stopped")
}

func run(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	contact, err := startHeartbeat(os.Getenv("HEALTH_FILE"), log)
	if err != nil {
		return err
	}
	tgHTTP, err := telegram.HTTPClient(cfg.TelegramProxy)
	if err != nil {
		return err
	}
	defer tgHTTP.CloseIdleConnections()
	tg, err := telego.NewBot(cfg.BotToken, telego.WithHTTPClient(tgHTTP), telego.WithDiscardLogger())
	if err != nil {
		return errors.New("initialize Telegram bot")
	}

	startup, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	db, err := storage.Open(startup, cfg.Database)
	if err != nil {
		var sqlErr *mysql.MySQLError
		if errors.As(err, &sqlErr) {
			log.Error("MariaDB initialization failed", "code", sqlErr.Number)
		}
		return errors.New("initialize MariaDB; check connectivity, credentials and migration permissions")
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Warn("MariaDB shutdown failed")
		}
	}()

	vikHTTP := vikunja.HTTPClient()
	defer vikHTTP.CloseIdleConnections()
	botID, _, _ := strings.Cut(cfg.BotToken, ":")
	var users [2]bot.User
	var accountIDs [2]int64
	for i, user := range cfg.Users {
		client := vikunja.New(cfg.VikunjaURL, user.APIToken, vikHTTP)
		account, err := client.Account(startup)
		if err != nil {
			var apiErr *vikunja.APIError
			if errors.As(err, &apiErr) {
				log.Error("Vikunja account check failed", "account_slot", i+1, "status", apiErr.Status, "code", apiErr.Code)
			}
			return fmt.Errorf("verify Vikunja account %d; check VIKUNJA_URL and the token's GET /user permission", i+1)
		}
		accountIDs[i] = account.ID
		fingerprint := sha256.Sum256(fmt.Appendf(nil, "%s\x00%s\x00%d", botID, cfg.VikunjaURL, account.ID))
		users[i] = bot.User{Key: storage.Key{TelegramID: user.TelegramID, Account: fingerprint}, Tasks: service.New(client, account)}
	}
	if accountIDs[0] == accountIDs[1] {
		return errors.New("the two Vikunja API tokens must belong to different Vikunja accounts")
	}
	cancel()

	log.Info("starting Telegram long polling", "socks5_enabled", cfg.TelegramProxy != nil, "allowed_users", len(users))
	app := bot.New(tg, db, log, users, cfg.Language)
	return telegram.Poll(ctx, tg, app.HandleBatch, log, contact)
}
