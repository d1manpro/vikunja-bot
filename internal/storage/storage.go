// SPDX-License-Identifier: AGPL-3.0-only

package storage

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"time"

	"github.com/d1manpro/vikunja-bot/internal/config"
	"github.com/go-sql-driver/mysql"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Key struct {
	TelegramID int64
	Account    [32]byte
}

type Preferences struct {
	InboxID  int64
	Timezone string
}

type Dialog struct {
	Kind      string
	TaskID    int64
	ProjectID int64
	MessageID int
}

type Store struct {
	db *sql.DB
}

func Open(ctx context.Context, cfg config.Database) (*Store, error) {
	dsn := mysql.NewConfig()
	dsn.Net, dsn.Addr = "tcp", cfg.Address
	dsn.User, dsn.Passwd, dsn.DBName = cfg.User, cfg.Password, cfg.Name
	dsn.Timeout, dsn.ReadTimeout, dsn.WriteTimeout = 4*time.Second, 5*time.Second, 5*time.Second
	dsn.Logger = silentDriverLogger{}
	connector, err := mysql.NewConnector(dsn)
	if err != nil {
		return nil, fmt.Errorf("configure MariaDB: %w", err)
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(6)
	db.SetMaxIdleConns(3)
	db.SetConnMaxLifetime(3 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to MariaDB: %w", err)
	}
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate MariaDB: %w", err)
	}
	return &Store{db: db}, nil
}

type silentDriverLogger struct{}

func (silentDriverLogger) Print(...any) {}

func (s *Store) Close() error {
	return s.db.Close()
}

func migrate(ctx context.Context, db *sql.DB) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var locked sql.NullInt64
	const lockName = "vikunja-bot:database-migrations"
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 3)", lockName).Scan(&locked); err != nil {
		return err
	}
	if !locked.Valid || locked.Int64 != 1 {
		return errors.New("MariaDB migration lock unavailable")
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(releaseCtx, "DO RELEASE_LOCK(?)", lockName)
	}()

	if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		name VARCHAR(128) NOT NULL PRIMARY KEY
	) ENGINE=InnoDB`); err != nil {
		return err
	}
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, file := range files {
		var present bool
		err := conn.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE name = ?)", file.Name()).Scan(&present)
		if err != nil {
			return err
		}
		if present {
			continue
		}
		statement, err := migrations.ReadFile("migrations/" + file.Name())
		if err != nil {
			return err
		}
		if _, err = conn.ExecContext(ctx, string(statement)); err != nil {
			return err
		}
		if _, err = conn.ExecContext(ctx, "INSERT INTO schema_migrations (name) VALUES (?)", file.Name()); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) State(ctx context.Context, key Key) (Preferences, Dialog, error) {
	var prefs Preferences
	var dialog Dialog
	err := s.db.QueryRowContext(ctx, `SELECT inbox_project_id, timezone,
		IF(dialog_expires_at > UTC_TIMESTAMP(6), dialog_kind, ''), dialog_task_id, dialog_project_id, dialog_message_id
		FROM user_preferences WHERE telegram_id = ? AND account_key = ?`, key.TelegramID, key.Account[:]).
		Scan(&prefs.InboxID, &prefs.Timezone, &dialog.Kind, &dialog.TaskID, &dialog.ProjectID, &dialog.MessageID)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return prefs, dialog, err
}

func (s *Store) SetInbox(ctx context.Context, key Key, projectID int64) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO user_preferences (telegram_id, account_key, inbox_project_id)
		VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE inbox_project_id = VALUES(inbox_project_id)`,
		key.TelegramID, key.Account[:], projectID)
	return err
}

func (s *Store) SetTimezone(ctx context.Context, key Key, timezone string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO user_preferences (telegram_id, account_key, timezone)
		VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE timezone = VALUES(timezone)`,
		key.TelegramID, key.Account[:], timezone)
	return err
}

func (s *Store) SetDialog(ctx context.Context, key Key, dialog Dialog) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO user_preferences
		(telegram_id, account_key, dialog_kind, dialog_task_id, dialog_project_id, dialog_message_id, dialog_expires_at)
		VALUES (?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6) + INTERVAL 1 DAY)
		ON DUPLICATE KEY UPDATE dialog_kind = VALUES(dialog_kind), dialog_task_id = VALUES(dialog_task_id),
			dialog_project_id = VALUES(dialog_project_id), dialog_message_id = VALUES(dialog_message_id),
			dialog_expires_at = VALUES(dialog_expires_at)`,
		key.TelegramID, key.Account[:], dialog.Kind, dialog.TaskID, dialog.ProjectID, dialog.MessageID)
	return err
}

const clearDialog = `UPDATE user_preferences SET dialog_kind = '', dialog_task_id = 0,
	dialog_project_id = 0, dialog_message_id = 0, dialog_expires_at = NULL WHERE telegram_id = ? AND account_key = ?`

func (s *Store) ClearDialog(ctx context.Context, key Key) error {
	_, err := s.db.ExecContext(ctx, clearDialog, key.TelegramID, key.Account[:])
	return err
}

func (s *Store) ConsumeDialog(ctx context.Context, key Key, dialog Dialog) (bool, error) {
	result, err := s.db.ExecContext(ctx, clearDialog+` AND dialog_kind = ? AND dialog_message_id = ?
		AND dialog_expires_at > UTC_TIMESTAMP(6)`, key.TelegramID, key.Account[:], dialog.Kind, dialog.MessageID)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed == 1, err
}
