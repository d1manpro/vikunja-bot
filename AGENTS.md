# Repository instructions for vikunja-bot

## Project language

English is the primary language of the project. Use English for documentation, code identifiers, comments, configuration examples, and commit messages. English is also the default language of the Telegram bot. Russian is used only as a translation of the Telegram bot interface.

## Scope and Git

- Edit files only when the user explicitly asks for changes, and stay within the requested scope. Preserve the user's uncommitted changes and existing settings. For analysis or explanation requests, answer without editing files.
- Use Git only for read-only operations such as `git status`, `git diff`, `git log`, and `git show`. The user handles operations that change the index, branches, history, configuration, or a remote repository.
- Do all changes on a separate branch.
- When a commit is needed, prepare a short English commit message for the user. Follow the repository's format, such as `feat: add task filters` or `fix: preserve task due dates`.
- Check the working tree and read the relevant packages before editing. Keep changes focused and reuse existing interfaces and methods.

## Project structure

| Path | Responsibility |
| --- | --- |
| `cmd/bot` | Startup, dependency wiring, shutdown, and health checks |
| `internal/config` | Environment variable loading and validation |
| `internal/telegram` | Telego HTTP transport, SOCKS5, and long polling |
| `internal/bot` | Update authorization, handlers, navigation, dialogs, and translations |
| `internal/service` | Task operations, filters, and input validation |
| `internal/vikunja` | Vikunja REST API v2 client |
| `internal/storage` | MariaDB, user settings, and dialog state |
| `deployments/docker-compose.yml` | Bot and MariaDB deployment |

- Write idiomatic Go. Pass `context.Context` to network and SQL operations, handle errors explicitly, and format changed Go files with `gofmt`.
- Include the `// SPDX-License-Identifier: AGPL-3.0-only` header in new Go files. Follow the Go and dependency versions in `go.mod`.
- When changing integrations, verify methods and fields against the Vikunja v2 OpenAPI schema and the source of the Telego version pinned in `go.mod`.
- Vikunja stores tasks and projects. MariaDB stores bot settings and dialog state. Add schema changes as new numbered migrations in `internal/storage/migrations` and account for upgrades from an existing database.

## Access and security

- Verify the numeric Telegram user ID and private chat before accessing storage or Vikunja or sending a reply. Keep each of the two Telegram IDs bound to its own Vikunja account. The order of the IDs in the environment determines their token assignments.
- Keep callback actions bound to the user, chat, and message. Consume callback actions and validated dialog replies before writing to Vikunja to prevent duplicate operations on replay.
- Route every Telegram Bot API call, including `getUpdates`, through the shared Telego HTTP client. When `TELEGRAM_PROXY` is set, the transport uses SOCKS5 exclusively, including when the proxy fails.
- Use dummy credentials in tests and examples. Keep real tokens, passwords, message contents, and URLs containing credentials out of logs and artifacts. Configure local runs through `.env`.
- Keep the bot running as an unprivileged user and MariaDB accessible through the internal Compose network.

## Interface and configuration

- `BOT_LANGUAGE` selects one interface language for both users. `en` is the default and `ru` selects Russian. Add both translations for new buttons, messages, prompts, and errors in `internal/bot/localization.go`. Preserve the number and types of format arguments.
- Keep error handling and error types in the service layer. Translate errors when rendering the Telegram response. Treat Vikunja titles and descriptions as user data and preserve the existing text handling.
- When changing environment variables, update validation, `.env.example`, README, and the Compose configuration wherever the variable is used.

## Verification

- After changing Go code, run `make check` to execute `go test ./...`, `go vet ./...`, and `go build ./...`. Also run `go test -race ./...` when changing polling, update handling, or concurrent access.
- Use local HTTP mocks and the test SOCKS5 server for automated tests. These tests require access to loopback sockets and run with test credentials.
- When changing Compose, run `make compose-config` or `docker compose --env-file .env -f deployments/docker-compose.yml config --quiet`. Test environment values are sufficient for this check.
- Run `git diff --check` and briefly report which checks passed and what prevented any remaining checks.
