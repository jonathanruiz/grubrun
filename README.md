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

| What      | Where                                     |
| --------- | ----------------------------------------- |
| Web + API | <http://localhost:8080> (API under `/api`) |
| SSH       | `ssh localhost`                           |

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

The first time, `ssh` asks you to accept the server's host key. If you've
used `ssh localhost` for another server before, it warns that the host key
has changed instead; `ssh-keygen -R localhost` clears the old entry.

## Trying it out

With the stack running, open two terminals and a browser:

1. In the first terminal, `ssh ada@localhost` and start a run. Note its ID
   and the web link on the share screen.
2. In the second, `ssh bo@localhost` and join the run with its ID.
3. Add an order as `bo`. It appears on `ada`'s screen right away.
4. Open the web link in the browser and add an order there. It appears in
   both terminals.
5. Run `docker compose restart server`. The terminals show
   `○ reconnecting…`, then "This run no longer exists", because the restart
   cleared the server's memory.

## Developing

Each part runs on its own for development. Start the server first; both
clients expect it at `localhost:8000`. The Vite dev server proxies `/api`
and `/ws` to it (`client/vite.config.ts`), as nginx does in Docker.

| Part   | Requires   | Run                                 | Test                    |
| ------ | ---------- | ----------------------------------- | ----------------------- |
| Server | Go 1.25+   | `cd server && go run .`             | `cd server && go test ./...` |
| Web    | Node, pnpm | `cd client && pnpm install && pnpm dev` (<http://localhost:5173>) | `cd client && pnpm test` |
| SSH    | Go 1.26+   | `cd ssh && go run .`                | `cd ssh && go test ./...` |

See [`ssh/README.md`](ssh/README.md) for the SSH client's keys, tests and
code layout.

## Deploying

`docker-compose.yaml` runs on your own machine as is, and on a server for
other people with a few settings. It doesn't include a reverse proxy, so you
can use whichever you already run: Traefik, Caddy, nginx, Nginx Proxy
Manager, a Cloudflare Tunnel, and so on.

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

Run the same two commands to update. `GRUBRUN_TAG` picks the version:
`latest` (the default: the newest release), a release such as `1.2.0`, or
`sha-<commit>`. `docker compose up --build` still builds from source.

### Settings

Put deployment settings in a `.env` file next to `docker-compose.yaml`;
compose reads it automatically, and git ignores it. Start from
[`.env.example`](.env.example). For a site at `grubrun.example.com`:

```sh
ALLOWED_ORIGINS=https://grubrun.example.com
GRUBRUN_WEB_URL=https://grubrun.example.com
SSH_PUBLIC_ADDR=ssh.grubrun.example.com
WEB_PUBLISH=127.0.0.1:8080
```

The sections below explain each one.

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

Then set `ALLOWED_ORIGINS` (see [Server settings](#server-settings)) to the
public origin, or the server refuses the browser's requests.

**SSH can't go through an HTTP reverse proxy**, or through an HTTP-only CDN
proxy such as Cloudflare's: it's raw TCP. Publish it directly (see
[SSH port](#ssh-port)), on a hostname that resolves straight to the server.
With Cloudflare, that means a "DNS only" record (for example
`ssh.grubrun.example.com`) next to the proxied one for the web app.

### Customizing the compose file

Proxy-specific settings, such as Traefik labels or joining your proxy's
Docker network, go in a `docker-compose.override.yaml` next to
`docker-compose.yaml`. Compose merges it in automatically, git ignores it,
and `docker-compose.yaml` stays as published. For example, to put the client
on an existing `proxy` network instead of publishing its port (`!reset`
needs Docker Compose 2.24 or later):

```yaml
services:
  client:
    ports: !reset []
    networks:
      - frontend
      - backend
      - proxy
    # labels: ... (your proxy's routing)

networks:
  proxy:
    external: true
```

### SSH host key

The SSH client's host key is its identity: `ssh` remembers it, and if it
changes, returning users get a "REMOTE HOST IDENTIFICATION HAS CHANGED"
warning. The key is created on first start and kept in the `ssh-hostkey`
volume, so it survives rebuilds, restarts and `docker compose down`.

`docker compose down -v` deletes the volume, and with it the key. Avoid it
on a deployed server, or back the key up first:

```sh
docker compose cp ssh:/app/.ssh ./ssh-hostkey-backup
```

### SSH port

`docker-compose.yaml` publishes the SSH client on the host's port 22, so
people connect with just `ssh your-host`. Inside the container it listens on
23234, an unprivileged port, and needs no extra permissions. To publish it
on another port, set `SSH_PUBLISH_PORT` (the share hints follow it):

```sh
SSH_PUBLISH_PORT=2222 docker compose up -d
```

Before using port 22:

- **On a server (VPS),** port 22 is the machine's own SSH, which you log in
  with. Move that to another port first, open the new port in the firewall,
  and **check you can log in on it in a second session before switching**.
  Otherwise you lock yourself out.
- **At home,** forward the router's port 22 to the Docker host's published
  port. The host's own SSH can stay where it is: publish Grub Run on another
  port (`SSH_PUBLISH_PORT=2222`), forward the router's 22 to it, and set
  `SSH_PUBLIC_ADDR` to the public name alone (`grubrun.example.com`) so the
  share hints don't show the inside port.
- **Give Grub Run its own hostname,** like `grubrun.example.com`. Anyone who
  has used `ssh` with the machine's usual name before gets a "host key
  changed" warning, because Grub Run has a different host key.
- **Expect bots.** Port 22 gets constant automated connection attempts. The
  per-IP connection limits and timeouts (see the settings below) keep them
  cheap, but the `ssh` logs will be noisier than on 23234.

### SSH client settings

Set these on the `ssh` service. `SSH_PUBLIC_ADDR` and `GRUBRUN_WEB_URL` can go
in `.env`. Both are only shown to people, in the share hints after starting a
run, so they must be public addresses.

| Variable            | Default                 | Set it to                                                          |
| ------------------- | ----------------------- | ------------------------------------------------------------------ |
| `GRUBRUN_API_URL`   | `http://localhost:8000` | The server, as the SSH container reaches it (`http://server:8000`) |
| `SSH_HOST`          | `0.0.0.0`               | Leave as is                                                        |
| `SSH_PORT`          | `23234`                 | Leave as is; change the published port with `SSH_PUBLISH_PORT`     |
| `SSH_HOST_KEY_PATH` | `/app/.ssh/id_ed25519`  | Leave as is; it's inside the volume                                |
| `SSH_PUBLIC_ADDR`   | _(unset)_               | What people SSH to, e.g. `grubrun.example.com` on port 22, or `grubrun.example.com:2222`. `docker-compose.yaml` sets `localhost:${SSH_PUBLISH_PORT:-22}` |
| `GRUBRUN_WEB_URL`   | _(unset)_               | The web client's public URL, e.g. `https://grubrun.example.com`. `docker-compose.yaml` sets `http://localhost:8080` |
| `SSH_HANDSHAKE_TIMEOUT` | `30s`               | Leave as is: drops connections that never finish the SSH handshake |
| `SSH_IDLE_TIMEOUT`  | `30m`                   | How long a session with no traffic stays open                     |
| `SSH_MAX_TIMEOUT`   | `4h`                    | The longest any session stays open, busy or not                   |
| `SSH_CONN_RATE_PER_MINUTE` | `10`             | New connections one IP may open per minute, on average            |
| `SSH_CONN_BURST`    | `10`                    | New connections one IP may open at once before the rate applies   |
| `SSH_MAX_CONNS_PER_IP` | `20`                 | Connections one IP may have open together                         |

If `SSH_PUBLIC_ADDR` or `GRUBRUN_WEB_URL` is unset, that share hint is hidden
rather than shown wrong.

The timeouts are Go durations (`90s`, `15m`, `2h`); `0` turns one off, and an
invalid value is logged and replaced by the default. Keystrokes, live order
updates and the client's SSH keepalives (`ServerAliveInterval`) all count as
traffic, so a session kept busy by them only closes at `SSH_MAX_TIMEOUT`.

The connection limits are checked as each connection arrives, before the SSH
handshake, so floods cost almost nothing; a refused client just sees the
connection close. `0` turns a limit off. They go by the client IP the
container sees, which is only the real one when Docker forwards it:

- **Linux host, ports published directly:** real client IPs. The limits work
  as intended.
- **Docker Desktop (Mac, Windows):** every client appears as the Docker
  gateway (e.g. `192.168.65.1`), so all of them share one limit. Fine for
  local use.
- **Behind a TCP proxy or tunnel, or many people on one network (an office
  NAT):** they share the proxy's or network's IP. Raise the limits to fit.

### Server settings

Set this on the `server` service, or in `.env`.

| Variable          | Default                                       | Set it to                                                         |
| ----------------- | --------------------------------------------- | ----------------------------------------------------------------- |
| `ALLOWED_ORIGINS` | `http://localhost:8080,http://localhost:5173` | The web client's public origin(s), comma-separated, e.g. `https://grubrun.example.com` |

Browsers send an `Origin` header with API calls and WebSocket connections.
The server refuses (403) any origin not in this list, so other websites can't
use it through a visitor's browser. Clients that send no `Origin`, like the
SSH client and `curl`, aren't affected. An origin is scheme, host and port,
exactly as the browser's address bar shows it: `http://127.0.0.1:8080` is a
different origin from `http://localhost:8080`.

### Host

`docker-compose.yaml` already hardens the containers: they run as non-root
users with no Linux capabilities, read-only filesystems, and memory, CPU and
process limits. The rest is up to the machine they run on:

- **Keep the host patched.** Containers share the host's kernel, so a kernel
  bug can let one escape. Install OS and Docker Engine updates regularly, for
  example with unattended upgrades.
- **Consider rootless Docker.** It runs the Docker daemon itself as an
  ordinary user, so even an escape doesn't get root on the host. Rootless
  Docker can't publish ports below 1024, port 22 included. Either publish on
  a higher port (`SSH_PUBLISH_PORT=2222`, forwarding 22 to it at the router
  or firewall), or allow it with
  `sudo sysctl net.ipv4.ip_unprivileged_port_start=22` (persist it in
  `/etc/sysctl.d/`).
- **Don't expose the Docker socket.** Don't open the daemon to the network
  (`-H tcp://…`), and don't mount `/var/run/docker.sock` into any container.

### Known limits

- **Runs live in memory.** Restarting or redeploying the server clears every
  run. The SSH client reconnects and says the run no longer exists; the web
  client shows an empty page until reloaded.
- **There is no authentication.** Anyone who can reach the server can start
  or join a run, on the web or over SSH, under any name.
