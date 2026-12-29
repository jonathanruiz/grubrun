# syntax=docker/dockerfile:1

# ---- Build stage ----
# The Charm v2 libraries need Go 1.26 (see go.mod), one ahead of the server.
FROM golang:1.27@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS build

WORKDIR /src

# Download dependencies first to leverage layer caching. The cache mount keeps
# the module cache warm across builds so deps aren't re-downloaded every time.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download && go mod verify

# Copy the source and build a statically linked binary. Both cache mounts (module
# cache + compiler build cache) persist between builds for fast incremental rebuilds.
# -trimpath drops local paths from the binary; -s -w strips debug symbols.
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/grubrun-ssh .

# The run stage has no shell to mkdir with, so the host key directory is made
# here and copied over with its ownership and mode set.
RUN mkdir -p /out/.ssh

# ---- Run stage ----
# Distroless static: no shell, no package manager, only CA certs and tzdata.
# The :nonroot variant runs as uid/gid 65532. Pinned by digest; Dependabot
# keeps it current. Debug with `docker debug <container>` (there is no sh).
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS run

# OCI metadata, shown by `docker inspect` and registries.
LABEL org.opencontainers.image.title="grubrun-ssh" \
      org.opencontainers.image.description="Grub Run SSH client (Wish + Bubble Tea)" \
      org.opencontainers.image.source="https://github.com/jonathanruiz/grubrun"

WORKDIR /app

# The host key directory, owned by the runtime user so Wish can write the key
# on first start. A named volume mounted at /app/.ssh copies this ownership
# when it is first created, which keeps the key (and so the server's
# fingerprint) across redeploys.
COPY --from=build --chown=65532:65532 --chmod=700 /out/.ssh /app/.ssh

COPY --from=build /out/grubrun-ssh /app/grubrun-ssh

USER 65532:65532

# Listen on all interfaces inside the container; everything else comes from
# the environment (see app/config.go), e.g. GRUBRUN_API_URL.
# SSH_HOST_KEY_PATH is where the key is kept, not the key: the key is created
# at runtime in the /app/.ssh volume and never enters the image. Trivy's
# DS-0031 flags the name because it contains "KEY".
# trivy:ignore:DS-0031
ENV SSH_HOST=0.0.0.0 \
    SSH_PORT=23234 \
    SSH_HOST_KEY_PATH=/app/.ssh/id_ed25519

EXPOSE 23234

# Connects to the SSH port and waits for the server's SSH version line. Each
# check counts against the per-IP connection limit for 127.0.0.1, so it runs
# only twice a minute once started.
HEALTHCHECK --interval=30s --timeout=3s --retries=3 --start-period=5s --start-interval=1s \
    CMD ["/app/grubrun-ssh", "healthcheck"]

ENTRYPOINT ["/app/grubrun-ssh"]
