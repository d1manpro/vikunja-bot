CREATE TABLE IF NOT EXISTS user_preferences (
    telegram_id BIGINT NOT NULL,
    account_key BINARY(32) NOT NULL,
    inbox_project_id BIGINT NOT NULL DEFAULT 0,
    timezone VARCHAR(100) NOT NULL DEFAULT '',
    dialog_kind VARCHAR(24) NOT NULL DEFAULT '',
    dialog_task_id BIGINT NOT NULL DEFAULT 0,
    dialog_project_id BIGINT NOT NULL DEFAULT 0,
    dialog_message_id BIGINT NOT NULL DEFAULT 0,
    dialog_expires_at DATETIME(6) NULL,
    PRIMARY KEY (telegram_id, account_key)
) ENGINE=InnoDB DEFAULT CHARACTER SET=utf8mb4
