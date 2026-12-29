# Grub Run

Organize a group food order. One person starts a run (where they're going and
how many orders they can carry), shares its ID, and everyone else adds their
order. Everyone watching the run sees new orders arrive live.

There are two ways in, and they share the same runs:

- **Web:** a React app in the browser.
- **SSH:** a terminal app, with nothing to install: `ssh localhost`.

## How it fits together

```mermaid
flowchart LR
    browser["Browser"]
    terminal["Terminal<br/><code>ssh host</code>"]
    web["Web client<br/>nginx :8080"]
    ssh["SSH client<br/>Wish + Bubble Tea :22"]
    server["Server :8000<br/>runs kept in memory"]

    browser -- "HTTP + WebSocket" --> web
    web -- "/api, /ws" --> server
    terminal -- "SSH" --> ssh
    ssh -- "HTTP + WebSocket" --> server
```

Both clients use the server's API, and nothing else. The web client's nginx
serves the React app and proxies the API, so the browser talks to a single
origin:

| Endpoint                        | Used for                       |
| ------------------------------- | ------------------------------ |
| `POST /api/createOrder`         | Starting a run                 |
| `GET /api/getOrderRun?orderId=` | Loading a run, checking an ID  |
| `/ws`                           | Live updates and adding orders |

The server keeps runs in memory, so restarting it clears them.

| Folder              | What it is                           | Built with                             |
| ------------------- | ------------------------------------ | -------------------------------------- |
| [`server/`](server) | HTTP and WebSocket backend           | Go                                     |
| [`client/`](client) | Web client                           | React, Vite, Tailwind; served by nginx |
| [`ssh/`](ssh)       | SSH client ([README](ssh/README.md)) | Go, Wish, Bubble Tea, Huh, Lip Gloss   |

## Running everything

With Docker, from the repository root:

```sh
docker compose up --build
```

| What      | Where                                      |
| --------- | ------------------------------------------ |
| Web + API | <http://localhost:8080> (API under `/api`) |
| SSH       | `ssh localhost`                            |

The server's own port (8000) isn't published; everything goes through the
web client's nginx.

Stop it with `docker compose down`.

SSH is published on port 22. If something on your machine already uses it
(on a Mac, System Settings → General → Sharing → Remote Login), pick another
port, and add `-p` to the commands below:

```sh
SSH_PUBLISH_PORT=2222 docker compose up --build
ssh -p 2222 localhost
```

If `ssh` warns that the host key has changed, `ssh-keygen -R localhost`
clears the old entry.

## Developing

Each part runs on its own for development. Start the server first; both
clients expect it at `localhost:8000`. The Vite dev server proxies `/api`
and `/ws` to it (`client/vite.config.ts`), as nginx does in Docker.

| Part   | Requires   | Run                                                               | Test                         |
| ------ | ---------- | ----------------------------------------------------------------- | ---------------------------- |
| Server | Go 1.25+   | `cd server && go run .`                                           | `cd server && go test ./...` |
| Web    | Node, pnpm | `cd client && pnpm install && pnpm dev` (<http://localhost:5173>) | `cd client && pnpm test`     |
| SSH    | Go 1.26+   | `cd ssh && go run .`                                              | `cd ssh && go test ./...`    |

## Deploying

`docker-compose.yaml` runs on your own machine as is, and on a server for
other people with a few settings.

### Images

Each release publishes the three images to GitHub Container Registry
(`.github/workflows/release.yml`), so a server doesn't need to build them. A
release is a version tag; the workflow runs every test first and publishes
nothing if one fails:

```sh
git tag v1.2.0
git push origin v1.2.0
```

Copy `docker-compose.yaml` (and your `.env`) to the server, then:

```sh
docker compose pull
docker compose up -d
```

### Settings

Copy [`.env.example`](.env.example) to `.env` next to `docker-compose.yaml`
and set your public addresses; compose reads it automatically, and git
ignores it. Each variable is explained there. For a site at
`grubrun.example.com`:

```sh
ALLOWED_ORIGINS=https://grubrun.example.com
GRUBRUN_WEB_URL=https://grubrun.example.com
SSH_PUBLIC_ADDR=ssh.grubrun.example.com
WEB_PUBLISH=127.0.0.1:8080
```

### Reverse proxy

The web client container is the only HTTP entry point: its nginx serves the
app and proxies `/api` and `/ws` to the server. Point your reverse proxy at
it, and have the proxy:

- **Terminate TLS.** Grub Run serves plain HTTP on port 8080. The web client
  switches to `wss://` on its own when the page is loaded over HTTPS.
- **Forward everything** for your hostname to the client: `127.0.0.1:8080`
  for a proxy on the host (with `WEB_PUBLISH=127.0.0.1:8080`, so the plain
  HTTP port isn't public), or `client:8080` for a proxy container on a shared
  Docker network.
- **Allow WebSocket upgrades** on `/ws`. Traefik and Caddy do this by
  default; with nginx, set the `Upgrade` and `Connection` headers.

Then set `ALLOWED_ORIGINS` to the public origin, exactly as the browser's
address bar shows it (scheme, host and port), or the server refuses the
browser's requests with a 403.

Put proxy-specific changes (networks, labels) in a
`docker-compose.override.yaml`: compose merges it in automatically, git
ignores it, and `docker-compose.yaml` stays as published.

### SSH host key

The SSH client's host key is its identity: `ssh` remembers it, and if it
changes, returning users get a "REMOTE HOST IDENTIFICATION HAS CHANGED"
warning. The key lives in the `ssh-hostkey` volume, so it survives rebuilds
and `docker compose down`, but `docker compose down -v` deletes it. Back it
up first:

```sh
docker compose cp ssh:/app/.ssh ./ssh-hostkey-backup
```
