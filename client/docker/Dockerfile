# syntax=docker/dockerfile:1

# ---- Build stage ----
FROM node:22-slim@sha256:c88745c2d38bc82ba20d2bdfdb18423b1d2b8968dbcfc6dbae140044ed14b31e AS build

# pnpm via corepack (bundled with Node). Version comes from package.json's
# "packageManager" field, so it stays in sync with local dev.
ENV PNPM_HOME="/pnpm"
ENV PATH="$PNPM_HOME:$PATH"
RUN corepack enable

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
# root, so it listens on 8080 instead of 80. Pinned by digest; Dependabot keeps
# it current.
FROM nginxinc/nginx-unprivileged:alpine@sha256:b5047b9b76845eac124358373c6852377c52e4b05834a47647e955dd91cb8f1e AS run

# SPA routing config (falls back to index.html for client-side routes).
COPY docker/nginx.conf /etc/nginx/conf.d/default.conf
# Security headers, included by each location in nginx.conf. Kept out of
# conf.d, which nginx loads at the http level.
COPY docker/security-headers.conf /etc/nginx/snippets/security-headers.conf

COPY --from=build /app/dist /usr/share/nginx/html

USER 101

EXPOSE 8080

CMD ["nginx", "-g", "daemon off;"]
