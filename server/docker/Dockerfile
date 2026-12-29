# syntax=docker/dockerfile:1

# ---- Build stage ----
# Go 1.25 no longer gets security fixes, so build with a supported release.
# Same image as the SSH client's build stage.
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
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/grubrun .

# ---- Run stage ----
# Distroless static: no shell, no package manager, only CA certs and tzdata.
# The :nonroot variant runs as uid/gid 65532. Pinned by digest; Dependabot
# keeps it current. Debug with `docker debug <container>` (there is no sh).
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS run

# OCI metadata, shown by `docker inspect` and registries.
LABEL org.opencontainers.image.title="grubrun-server" \
      org.opencontainers.image.description="Grub Run HTTP/WebSocket API server" \
      org.opencontainers.image.source="https://github.com/jonathanruiz/grubrun"

WORKDIR /app

COPY --from=build /out/grubrun /app/grubrun

USER 65532:65532

EXPOSE 8000

# The image has no shell or curl, so the binary checks itself: it calls
# http://127.0.0.1:8000/healthz and exits 0 or 1. Checks every second while
# starting, so dependent services don't wait long.
HEALTHCHECK --interval=10s --timeout=3s --retries=3 --start-period=5s --start-interval=1s \
    CMD ["/app/grubrun", "healthcheck"]

ENTRYPOINT ["/app/grubrun"]
