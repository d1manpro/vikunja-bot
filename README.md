# vikunja-bot

[![CI](https://github.com/d1manpro/vikunja-bot/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/d1manpro/vikunja-bot/actions/workflows/ci.yml)

A self-hosted Telegram bot for managing tasks in [Vikunja](https://vikunja.io/). The bot works in private chats with allowlisted Telegram accounts. Its interface is available in English and Russian, with English as the default. All allowlisted users share one scoped Vikunja API token.

## Features

- Browse Today, Upcoming, Inbox and projects through paginated inline menus. Task cards show the project, description, deadline, priority and status.
- Create tasks in an Inbox or directly in a project. Edit titles, descriptions, deadlines and priorities, move tasks between projects, complete them, or confirm deletion.
- Browse subtasks, create a subtask in the parent project, link an existing task by its numeric ID, or remove a link.
- Choose an Inbox project and an IANA time zone independently for each Telegram user.
- Run Telegram long polling directly or through an authenticated SOCKS5 proxy.

| Command | Action |
| --- | --- |
| `/start` | Open the main menu |
| `/today` | Show open tasks due during the current local calendar day |
| `/upcoming` | Show open tasks due from the next local calendar day onward |
| `/inbox` | Show tasks in the selected Inbox project |
| `/projects` | Browse projects and their tasks |
| `/add` | Start task creation |
| `/help` | Show commands and usage |
| `/cancel` | Cancel a text prompt and return to the main menu |

Vikunja stores every task in a project. Give each account a writable project to use as its Inbox. Select it in the bot settings or set the account's **Default project** in Vikunja. `/add` offers a project picker when a writable Inbox is unavailable. The time zone defaults to the Vikunja account's setting, with UTC as the fallback. Enter a due date as `YYYY-MM-DD` or `YYYY-MM-DD HH:MM`. A date without a time uses 23:59 in your configured zone. Send `-` to clear a description, or use **Clear due date** to clear a deadline.

## Requirements

- A Linux server with Docker Engine and the Docker Compose plugin.
- Vikunja 2.8.0 or newer with REST API v2, reachable from the bot container.
- A Telegram bot token and one or more numeric Telegram user IDs.
- Network access to Telegram, either directly or through a SOCKS5 proxy.
- Go 1.26.11 or newer for development outside Docker.

## Setup

### 1. Create the Telegram bot

Open [@BotFather](https://t.me/BotFather), send `/newbot`, and save the token securely. Send `/setjoingroups` and disable group invitations. Have each intended user open the bot and send `/start` before the service starts.

To find the numeric IDs, read the sender IDs from the pending Bot API updates before starting polling. This Bash example reads the token silently and passes it to curl through stdin. It requires curl and jq.

```bash
read -rs -p 'Bot token: ' setup_bot_token
printf '\n'
printf 'url = "https://api.telegram.org/bot%s/getUpdates"\n' "$setup_bot_token" |
  curl -fsS --config - |
  jq -r '.result[] | select(.message.chat.type == "private") | .message.from.id'
unset setup_bot_token
```

Compare each ID with the sender you expect. If an intended user is missing, ask them to send a message and repeat the command. Existing pollers and webhooks must be stopped before using `getUpdates`.

### 2. Create a Vikunja API token

In the Vikunja account you want the bot to use, open **Settings → API Tokens**, create a scoped token, and choose an expiry. Every allowlisted Telegram user can access the tasks and projects available to this account within the token’s scopes. Inbox preferences, time zones, and dialogs are stored separately per Telegram user.

Grant the following scopes for the token. The scope IDs can also be inspected through the instance's authenticated `GET /api/v2/routes` endpoint. [Vikunja API v2 documentation](https://vikunja.io/docs/api-v2/) · [API token settings](https://vikunja.io/help/settings#api-tokens)

| Group | Scopes | Used for |
| --- | --- | --- |
| `other` | `user` | Verify the token's account and load its default settings |
| `projects` | `read_all`, `read_one` | List and read projects and their permissions |
| `tasks` | `read_all`, `read_one`, `create`, `update`, `delete` | List and manage tasks, including via project task routes |
| `tasks_relations` | `create`, `delete` | Link and unlink subtasks |

Set `VIKUNJA_URL` to the instance's public base URL, including its path prefix if it has one. The client appends `/api/v2`. Use HTTPS for a remote instance. The instance's schema is available at `/api/v2/openapi.json`.

### 3. Configure the environment

Copy [.env.example](.env.example) from the repository root and keep `.env` private.

```bash
umask 077
cp .env.example .env
```

```dotenv
BOT_TOKEN=
BOT_IMAGE=
BOT_LANGUAGE=en
ALLOWED_TELEGRAM_USER_IDS=123456789,987654321
TELEGRAM_PROXY=
VIKUNJA_URL=https://vikunja.example.com
VIKUNJA_API_TOKEN=
DB_HOST=mariadb
DB_PORT=3306
DB_USER=vikunja_bot
DB_PASSWORD=
DB_NAME=vikunja_bot
DB_ROOT_PASSWORD=
LOG_LEVEL=info
```

- Set `VIKUNJA_API_TOKEN` and list the allowed numeric Telegram IDs in `ALLOWED_TELEGRAM_USER_IDS`, separated by commas.
- Set `TELEGRAM_PROXY=socks5://proxy.example.com:1080` for an open proxy or `socks5://user:password@proxy.example.com:1080` for username/password authentication. Percent-encode reserved characters in credentials, such as `@` as `%40`. Leave the variable empty for direct Telegram access.
- Choose separate strong values for `DB_PASSWORD`, which the bot uses, and `DB_ROOT_PASSWORD`, which Compose passes to MariaDB for initialization. Use single quotes around dotenv values that contain dollar signs. MariaDB initializes users and credentials on an empty volume.
- Use the Compose service name `mariadb` for `DB_HOST`. For Vikunja and SOCKS5, use addresses reachable from inside the bot container. A loopback address inside that container refers to the bot container itself.
- `BOT_IMAGE` optionally selects a published container image. Leave it empty for a local build.
- `BOT_LANGUAGE` sets the Telegram interface language for all users. Use `en` for English or `ru` for Russian. An omitted or empty value selects English. To apply a language change, update `.env` and use the deployment commands below to recreate the bot.
- `LOG_LEVEL` accepts standard Go slog levels including `debug`, `info`, `warn` and `error`. Compose sets `HEALTH_FILE` for the bot's internal health probe.

### 4. Deploy with Docker Compose

Run from the repository root and use the commands for your deployment mode.

#### Build from source

Leave `BOT_IMAGE` empty in `.env`. This mode also works for development and before the first image is published.

```bash
docker compose --env-file .env -f deployments/docker-compose.yml config --quiet
docker compose --env-file .env -f deployments/docker-compose.yml up -d --build
docker compose --env-file .env -f deployments/docker-compose.yml ps
docker compose --env-file .env -f deployments/docker-compose.yml logs -f bot
```

#### Deploy a published image

After the first successful publication to GitHub Container Registry (GHCR), set `BOT_IMAGE` in `.env` to an available version tag. The published images run on Linux AMD64.

```dotenv
BOT_IMAGE=ghcr.io/d1manpro/vikunja-bot:0.1.0
```

```bash
docker compose --env-file .env -f deployments/docker-compose.yml pull bot
docker compose --env-file .env -f deployments/docker-compose.yml up -d --no-build
```

Pin a version tag so that an update happens when you choose a new version. Compose uses the same MariaDB service and volume in both modes.

MariaDB uses the internal data network and a persistent named volume. The bot also joins an egress network for Vikunja and Telegram. Neither service publishes ports. The bot runs as a non-root user with a read-only root filesystem. Both containers use `unless-stopped` and Docker starts them after a host reboot when the Docker service is enabled. The bot health check measures recent successful Telegram polling.

### Update

Back up the database first. For a published-image deployment, update `BOT_IMAGE` and repeat the pull and startup commands. For a local build, obtain the new source, review changes to `.env.example`, and rebuild with Compose. The bot applies embedded SQL migrations at startup. Keep the same Compose project and named volume to retain settings. To rotate Vikunja or Telegram tokens, update `.env` and recreate the bot using the startup command for your deployment mode. Keep the same Vikunja account when rotating its token to retain saved preferences. When upgrading from a two-token deployment, only state associated with the chosen Vikunja account remains active.

### Backup and restore

Back up tasks and projects separately using your Vikunja instance's backup procedure. The bot database contains Inbox and time zone settings plus active text prompts. Store the database dump and a protected copy of `.env` in a secure location.

```bash
umask 077
docker compose --env-file .env -f deployments/docker-compose.yml exec -T mariadb sh -c \
  'MYSQL_PWD="$MARIADB_PASSWORD" exec mariadb-dump --single-transaction --quick -u "$MARIADB_USER" "$MARIADB_DATABASE"' \
  > vikunja-bot.sql
```

To restore, stop the bot and import the dump into the intended database. The dump replaces its included tables.

```bash
docker compose --env-file .env -f deployments/docker-compose.yml stop bot
docker compose --env-file .env -f deployments/docker-compose.yml exec -T mariadb sh -c \
  'MYSQL_PWD="$MARIADB_PASSWORD" exec mariadb -u "$MARIADB_USER" "$MARIADB_DATABASE"' \
  < vikunja-bot.sql
docker compose --env-file .env -f deployments/docker-compose.yml up -d
```

## Architecture and development

| Component | Responsibility |
| --- | --- |
| `cmd/bot` | Startup, account verification, dependency wiring, signals and health probe |
| `internal/config` | Environment validation |
| `internal/telegram` | Telego HTTP transport and cancelable long polling with backoff |
| `internal/bot` | Per-user dispatch, Telegram menus, expiring button actions and text prompts |
| `internal/service` | Task and subtask operations, input validation and local calendar filters |
| `internal/vikunja` | Context-aware v2 REST client, typed responses and redacted API errors |
| `internal/storage` | MariaDB pool, embedded migrations and per-user state |

Telego is the Telegram Bot API client. `golang.org/x/net` supplies the SOCKS5 dialer and an HTML tokenizer for rendering Vikunja descriptions as plain text. `go-sql-driver/mysql` connects the Go SQL pool to MariaDB. Go's standard library handles HTTP and structured logging.

All Telego calls, including `getUpdates`, use the same HTTP client and transport. With SOCKS5 enabled, the transport dials the proxy exclusively and passes the Telegram hostname to it. HTTPS is negotiated through the tunnel. Proxy failures do not trigger a direct connection. Vikunja uses its own HTTP client and account credentials.

Incoming messages and callbacks must match the numeric sender ID of an allowlisted private chat. Button actions are random, bound to the latest message and consumed on use. They expire after 12 hours and on process restart. Text prompts survive a restart for up to 24 hours and are consumed before a write to Vikunja. MariaDB stores preferences and prompt metadata under the Telegram bot, numeric Telegram user ID and Vikunja account identity. Vikunja is the system of record for all task and project data.

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
make build
```

The test suite uses local HTTP mocks and a loopback SOCKS5 server. It requires permission to bind local sockets and works with sample tokens. For a manual run, export the variables from `.env`, point `DB_HOST` to a reachable MariaDB server with an initialized user and database, and run `./bin/vikunja-bot`.

## Contributing and CI

Create a separate branch for every change, including documentation changes, and open a GitHub pull request targeting `main`. Merge through the pull request after review and a passing CI check.

The **CI** workflow runs on pull requests targeting `main`, pushes to `main`, and manual requests. Its single `ci` job checks Go formatting, dependency integrity, static analysis, race-enabled tests, the Go build, and the Compose configuration using dummy values. It cancels superseded runs for the same pull request or ref and uses the built-in Go cache. Docker image builds run in the release workflow.

For the `main` GitHub ruleset, require pull requests and linear history, restrict deletions, block force pushes, and require the `ci` status check from GitHub Actions. Confirm the exact check name after the first successful CI run. GitHub may display it under the **CI** workflow.

## Releasing

Use [Semantic Versioning](https://semver.org/). A stable Git tag such as `v1.2.3` publishes `ghcr.io/d1manpro/vikunja-bot:1.2.3` and updates `latest`. A prerelease such as `v1.2.3-rc.1` publishes only its version tag. SemVer build metadata is retained in the version label, with `+` represented as `_` in the Docker tag.

To publish the first release, merge the release changes through a pull request and wait for CI on `main` to pass. Then a maintainer can run the following commands.

```bash
git switch main
git pull --ff-only origin main
git tag -a v0.1.0 -m "Release v0.1.0"
git push origin refs/tags/v0.1.0
```

The **Release** workflow verifies that the tagged commit belongs to `main` and runs the race-enabled tests before publishing the Linux AMD64 image. It authenticates to GHCR with GitHub Actions' built-in token. Releases run sequentially. A retry reuses an existing version image when its source, version, and revision match, so it can finish updating `latest` after a partial publication. The workflow publishes images and leaves deployment to the operator.

Check the workflow result and the package's tags after publication. To make the image available for anonymous pulls, set the GHCR package visibility to **Public** after the first successful publication. Published images include the AGPL-3.0-only license and OCI labels linking the image to its source repository and exact revision. The corresponding source is available at the release's Git tag.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| The bot stays silent | Verify the numeric user IDs and send `/start` in a private chat. Check container logs for startup or polling errors. |
| Telegram reports 409 | Stop competing instances or remove any configured webhook before using long polling. |
| Telegram polling shows SOCKS5 errors | Check the hostname, port and URL-encoded credentials from the container's network. Check that the proxy allows `api.telegram.org:443`. |
| Vikunja returns 401 or 403 | Review token expiry and scopes, and the Vikunja account's project permissions. |
| Vikunja routes return 404 or HTML | Check the instance base URL and proxy routing to `/api/v2`. Upgrade to a supported Vikunja version. |
| Inbox is unavailable | Choose a writable project in the bot settings or set the default project in Vikunja. |
| MariaDB fails at startup | Verify the service name, port and credentials. An existing volume retains its original users and passwords. |
| A button has expired | Send `/start` to get a fresh menu. A pending text prompt can still accept input after a restart. |
| A write has an uncertain result | Check the task in Vikunja before repeating the action. For a created subtask, use **Retry linking** to retry only its relation. |

## License

[GNU Affero General Public License v3.0 only](LICENSE).
