# syntax=docker/dockerfile:1
# Multi-stage build: Node and Go build the app, the runtime stage has Node only.
# Go routes compile for the build host's OS and CPU (no cross-compilation), so
# build the image on the machine that runs it, or in CI for linux/amd64.
# GO_IMAGE falls back to golang:1.26-bookworm if a 1.27 image is unavailable (docs/deployment.md);
# the default tag is pinned by digest, so an override must drop the digest too.
ARG GO_IMAGE=golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f
ARG NODE_IMAGE=node:26-bookworm-slim@sha256:4a5807762790d6e489c993634938788d597859e636be4c5219f4f3690119ba2f

# Modules download here: the Go image has CA certificates, the slim Node image doesn't.
FROM ${GO_IMAGE} AS go
ENV GOTOOLCHAIN=local GOMODCACHE=/go/pkg/mod
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

FROM ${NODE_IMAGE} AS build
WORKDIR /app
COPY --from=go /usr/local/go /usr/local/go
COPY --from=go /go/pkg/mod /go/pkg/mod
ENV PATH="/usr/local/go/bin:${PATH}" CGO_ENABLED=0 GOTOOLCHAIN=local GOFLAGS=-mod=readonly \
    GOMODCACHE=/go/pkg/mod GOPROXY=off NEXT_TELEMETRY_DISABLED=1
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY . .
RUN npm run build

FROM ${NODE_IMAGE}
ENV NODE_ENV=production PORT=3000 HOSTNAME=0.0.0.0 NEXT_TELEMETRY_DISABLED=1 \
    DATABASE_PATH=/app/data/releases.db OVERRIDES_PATH=/app/data/overrides.json
WORKDIR /app
# Debian security fixes newer than the pinned base, and no npm/corepack: the
# server never runs them and their bundled dependencies carry known CVEs.
# hadolint ignore=DL3005
RUN apt-get update \
 && apt-get upgrade -y --no-install-recommends \
 && rm -rf /var/lib/apt/lists/* \
 && rm -rf /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/corepack \
      /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack
# The image-optimizer and fetch cache lives on the data volume (read-only root).
RUN useradd --system --uid 10001 --no-create-home --shell /usr/sbin/nologin app \
 && mkdir -p /app/data /app/.next \
 && ln -s /app/data/cache /app/.next/cache \
 && chown app /app/data
COPY --from=build --chown=app /app/.next/standalone ./
COPY --from=build --chown=app /app/.next/static ./.next/static
COPY --from=build --chown=app /app/public ./public
COPY --from=build --chown=app /app/scripts/start.mjs /app/scripts/scheduler.mjs ./scripts/
# Go's HTTPS client (TMDB, Watchmode) reads the system CA roots, which the slim
# Node image lacks; Node bundles its own. Taken from the digest-pinned Go image.
COPY --from=go /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
USER 10001
EXPOSE 3000
VOLUME ["/app/data"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD ["node", "-e", "fetch('http://127.0.0.1:3000/api/health').then(r=>process.exit(r.ok?0:1)).catch(()=>process.exit(1))"]
CMD ["node", "scripts/start.mjs"]
