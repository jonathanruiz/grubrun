# syntax=docker/dockerfile:1

# ---- Build stage ----
FROM node:26-slim@sha256:a74d637856659a6f5bb7e8e815a0c9c0be1901711ae0d0279c1e8a53e8d0c27e AS build

# pnpm via corepack. Node stopped bundling corepack in v25, so install it
# from npm, pinned. The pnpm version still comes from package.json's
# "packageManager" field, so it stays in sync with local dev.
ENV PNPM_HOME="/pnpm"
ENV PATH="$PNPM_HOME:$PATH"
RUN npm install --global corepack@0.37.0 && corepack enable

WORKDIR /app

# Install dependencies first for layer caching. The cache mount keeps the pnpm
# store warm across builds so packages aren't re-downloaded every time.
COPY package.json pnpm-lock.yaml ./
RUN --mount=type=cache,id=pnpm,target=/pnpm/store \
    pnpm install --frozen-lockfile

# Build the static assets into /app/dist.
COPY . .
RUN pnpm build

# ---- Run stage ----
# nginx-unprivileged runs the master process as the nginx user (uid 101), not
# root, so it listens on 8080 instead of 80. The -slim variant leaves out the
# extra modules (njs, xslt, image filter) and their libraries, which this
# static site doesn't use. Pinned by digest; Dependabot keeps it current.
FROM nginxinc/nginx-unprivileged:alpine-slim@sha256:a8cb0f33d51fa107c96fd2bd3a71aaf564ec131e9d2bdf8700944f0ed8b170d7 AS run

# OCI metadata, shown by `docker inspect` and registries. The base image sets
# its own licenses, version, revision, created and url, which describe nginx,
# not this image, so they are overridden or cleared.
LABEL org.opencontainers.image.title="grubrun-client" \
      org.opencontainers.image.description="Grub Run web client, served by nginx" \
      org.opencontainers.image.source="https://github.com/jonathanruiz/grubrun" \
      org.opencontainers.image.url="https://github.com/jonathanruiz/grubrun" \
      org.opencontainers.image.licenses="" \
      org.opencontainers.image.version="" \
      org.opencontainers.image.revision="" \
      org.opencontainers.image.created=""

# Upstream rebuilds this image only every few weeks, so pull in Alpine's
# security fixes released since. The only step that runs as root.
USER root
RUN apk upgrade --no-cache
USER 101

# SPA routing config (falls back to index.html for client-side routes).
COPY docker/nginx.conf /etc/nginx/conf.d/default.conf
# Security headers, included by each location in nginx.conf. Kept out of
# conf.d, which nginx loads at the http level.
COPY docker/security-headers.conf /etc/nginx/snippets/security-headers.conf

COPY --from=build /app/dist /usr/share/nginx/html

USER 101

EXPOSE 8080

# Asks nginx for /healthz (see nginx.conf) with busybox wget.
HEALTHCHECK --interval=30s --timeout=3s --retries=3 --start-period=5s --start-interval=1s \
    CMD ["wget", "-q", "-O", "/dev/null", "http://127.0.0.1:8080/healthz"]

CMD ["nginx", "-g", "daemon off;"]
