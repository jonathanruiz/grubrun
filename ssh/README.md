# Grub Run over SSH

A terminal client for Grub Run that anyone can use with nothing but `ssh`.
With the Docker stack running (see the [root README](../README.md)):

```sh
ssh localhost
```

It does everything the web client does: start a run, join one by its ID,
watch orders arrive live, and add your own. It is built with Charm's
[Wish](https://github.com/charmbracelet/wish) (SSH server),
[Bubble Tea](https://github.com/charmbracelet/bubbletea) (TUI),
[Huh](https://github.com/charmbracelet/huh) (forms) and
[Lip Gloss](https://github.com/charmbracelet/lipgloss) (styling).

The SSH client is a second client of the same backend, not part of it: it
uses the same HTTP and WebSocket API as the web client, so both see the same
runs live. See the [root README](../README.md) for how the pieces fit
together and how to run the whole stack.

## Running it locally

### With Go (for development)

Requires Go 1.26 or newer. Start the backend, then the SSH client:

```sh
# terminal 1
cd server && go run .

# terminal 2
cd ssh && go run .

# terminal 3
ssh -p 23234 localhost
```

`go run .` listens on port 23234 directly, hence the `-p`. The Docker stack
publishes it on port 22 instead, where plain `ssh localhost` works.

The first start generates an SSH host key in `ssh/.ssh/` (git ignores it).
To use the web client alongside it, run `pnpm dev` in `client/` as usual.

Any SSH username works (`ssh -p 23234 ada@localhost`); it is used as your
default name when starting a run or adding an order. There is no
authentication, the same as the web client.

### Using it

| Screen   | Keys                                                                  |
| -------- | --------------------------------------------------------------------- |
| Menu     | `↑`/`↓` or `j`/`k` move, `enter` select, `1`/`2` shortcuts, `q` quit  |
| Forms    | `enter` next field / submit, `shift+tab` previous field, `esc` cancel |
| Run view | Type into the add-order form; `esc` leaves the run                    |
| Anywhere | `ctrl+c` quits                                                        |

The run view shows `● live` while connected. If the connection drops, it
shows `○ reconnecting…` and retries on its own (1s, 2s, 4s, 8s, then every
10s), reloading the run when it is back so nothing is missed.

## Settings

Set by environment variable. `docker-compose.yaml` and
[`.env.example`](../.env.example) cover the ones a deployment needs to set
(`SSH_PUBLIC_ADDR`, `GRUBRUN_WEB_URL`, `SSH_PUBLISH_PORT`). The rest have
sensible defaults:

| Variable                   | Default | What it controls                                           |
| -------------------------- | ------- | ---------------------------------------------------------- |
| `SSH_IDLE_TIMEOUT`         | `30m`   | How long a session with no traffic stays open              |
| `SSH_MAX_TIMEOUT`          | `4h`    | The longest any session stays open, busy or not            |
| `SSH_HANDSHAKE_TIMEOUT`    | `30s`   | Drops connections that never finish the SSH handshake      |
| `SSH_CONN_RATE_PER_MINUTE` | `10`    | New connections one IP may open per minute, on average     |
| `SSH_CONN_BURST`           | `10`    | New connections one IP may open at once before rate limits |
| `SSH_MAX_CONNS_PER_IP`     | `20`    | Connections one IP may have open together                  |

## Testing

```sh
cd ssh
go test ./...
go test -race ./...   # also checks for data races
```

The tests need no running backend: `tests/helpers_test.go` starts an
in-process fake server that behaves like the real one, quirks included (it
broadcasts every run to every client, and drops the connection on an order
for an unknown run). It can also simulate trouble: HTTP errors, dropped
connections, and a restart that forgets every run.

| File                  | Covers                                                                   |
| --------------------- | ------------------------------------------------------------------------ |
| `config_test.go`      | Environment variables and defaults                                       |
| `api_test.go`         | The HTTP client: requests, errors, timeouts                              |
| `api_ws_test.go`      | Live updates: filtering, sending, closing, dropped connections           |
| `tui_create_test.go`  | Menu and starting a run, driven through a virtual terminal               |
| `tui_collect_test.go` | Joining, the run view, adding orders, full and closed runs, reconnecting |

## Code layout

| Path            | What's there                                                       |
| --------------- | ------------------------------------------------------------------ |
| `main.go`       | Connects the SSH server to the TUI                                 |
| `app/server.go` | Wish server: middleware, host key, graceful shutdown               |
| `app/config.go` | Settings from the environment                                      |
| `app/api.go`    | HTTP and WebSocket client for the backend                          |
| `app/models.go` | `OrderRun` and `Order`, matching the server's JSON                 |
| `app/tui/`      | Bubble Tea screens: `menu`, `create`, `join`, `collect` (run view) |
| `docker/`       | Dockerfile                                                         |

`app/models.go` copies the server's types rather than importing them, so this
module depends only on the API, the same as the web client. If the API's
JSON changes, update both.
