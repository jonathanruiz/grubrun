# syntax=docker/dockerfile:1

# ---- Build stage ----
FROM golang:1.25@sha256:699337d620559a59b4a2bb298ad59611e535d2ee755a34cf2d2a98f37578dc80 AS build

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

WORKDIR /app

COPY --from=build /out/grubrun /app/grubrun

USER 65532:65532

EXPOSE 8000

ENTRYPOINT ["/app/grubrun"]
