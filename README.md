# Grub Run

Organize a group food order. One person starts a run (where they're going and
how many orders they can carry), shares its ID, and everyone else adds their
order. Everyone watching the run sees new orders arrive live.

There are two ways in, and they share the same runs:

- **Web:** a React app in the browser.
- **SSH:** a terminal app, with nothing to install: `ssh -p 23234 localhost`.

## How it fits together

```mermaid
flowchart LR
    browser["Browser"]
    terminal["Terminal<br/><code>ssh -p 23234 host</code>"]
    web["Web client<br/>nginx :8080"]
    ssh["SSH client<br/>Wish + Bubble Tea :23234"]
    server["Server :8000<br/>runs kept in memory"]

    web -. "serves the React app" .-> browser
    browser -- "HTTP + WebSocket" --> server
    terminal -- "SSH" --> ssh
    ssh -- "HTTP + WebSocket" --> server
```

Both clients use the server's API, and nothing else:

| Endpoint                        | Used for                       |
| ------------------------------- | ------------------------------ |
| `POST /api/createOrder`         | Starting a run                 |
| `GET /api/getOrderRun?orderId=` | Loading a run, checking an ID  |
| `/ws`                           | Live updates and adding orders |

The server keeps runs in memory, so restarting it clears them.

| Folder              | What it is                                           | Built with                                |
| ------------------- | ---------------------------------------------------- | ----------------------------------------- |
| [`server/`](server) | HTTP and WebSocket backend                           | Go                                        |
| [`client/`](client) | Web client                                           | React, Vite, Tailwind; served by nginx    |
| [`ssh/`](ssh)       | SSH client ([README](ssh/README.md))                 | Go, Wish, Bubble Tea, Huh, Lip Gloss      |

## Running everything

With Docker, from the repository root:

```sh
docker compose up --build
```

| What | Where                    |
| ---- | ------------------------ |
| Web  | <http://localhost:8080>  |
| SSH  | `ssh -p 23234 localhost` |
| API  | <http://localhost:8000>  |

Stop it with `docker compose down`.

## Trying it out

With the stack running, open two terminals and a browser:

1. In the first terminal, `ssh -p 23234 ada@localhost` and start a run. Note
   its ID and the web link on the share screen.
2. In the second, `ssh -p 23234 bo@localhost` and join the run with its ID.
3. Add an order as `bo`. It appears on `ada`'s screen right away.
4. Open the web link in the browser and add an order there. It appears in
   both terminals.
5. Run `docker compose restart server`. The terminals show
   `○ reconnecting…`, then "This run no longer exists", because the restart
   cleared the server's memory.

## Developing

Each part runs on its own for development. Start the server first; both
clients expect it at `localhost:8000`.

| Part   | Requires   | Run                                 | Test                    |
| ------ | ---------- | ----------------------------------- | ----------------------- |
| Server | Go 1.25+   | `cd server && go run .`             | `cd server && go test ./...` |
| Web    | Node, pnpm | `cd client && pnpm install && pnpm dev` (<http://localhost:5173>) | `cd client && pnpm test` |
| SSH    | Go 1.26+   | `cd ssh && go run .`                | `cd ssh && go test ./...` |

See [`ssh/README.md`](ssh/README.md) for the SSH client's keys, tests and
code layout.
