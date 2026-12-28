# syntax=docker/dockerfile:1

# ---- Build stage ----
# The Charm v2 libraries need Go 1.26 (see go.mod), one ahead of the server.
FROM golang:1.26 AS build

WORKDIR /src

# Download dependencies first to leverage layer caching. The cache mount keeps
# the module cache warm across builds so deps aren't re-downloaded every time.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# Copy the source and build a statically linked binary. Both cache mounts (module
# cache + compiler build cache) persist between builds for fast incremental rebuilds.
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -o /out/grubrun-ssh .

# ---- Run stage ----
# Minimal base with a shell for debugging (docker exec ... sh).
FROM alpine:3.20 AS run

WORKDIR /app

# Run as a non-root user. The host key directory is created here, owned by
# that user, so Wish can write the key on first start. A named volume mounted
# at /app/.ssh copies this ownership when it is first created, which keeps the
# key (and so the server's fingerprint) across redeploys.
RUN adduser -D -H appuser \
    && mkdir -p /app/.ssh \
    && chown appuser:appuser /app/.ssh \
    && chmod 700 /app/.ssh
USER appuser

COPY --from=build /out/grubrun-ssh /app/grubrun-ssh

# Listen on all interfaces inside the container; everything else comes from
# the environment (see app/config.go), e.g. GRUBRUN_API_URL.
ENV SSH_HOST=0.0.0.0 \
    SSH_PORT=23234 \
    SSH_HOST_KEY_PATH=/app/.ssh/id_ed25519

EXPOSE 23234

ENTRYPOINT ["/app/grubrun-ssh"]
