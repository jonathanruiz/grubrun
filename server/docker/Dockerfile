# syntax=docker/dockerfile:1

# ---- Build stage ----
# Go 1.25 no longer gets security fixes, so build with a supported release.
# Same image as the SSH client's build stage.
FROM golang:1.26@sha256:32e4116251cf38ec753a68834050bf4c973d3fd6678ffc02a0d932d1bcd4b0f3 AS build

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
