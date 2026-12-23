# Build context is the repo root (see deploy/docker-compose.prod.yml).

# Stage 1: Build React SPAs (bun workspace: root manifest + apps/web + apps/guest)
FROM oven/bun:1-alpine AS web-builder
WORKDIR /build

COPY package.json bun.lock ./
COPY apps/web/package.json ./apps/web/
COPY apps/guest/package.json ./apps/guest/
RUN bun install --frozen-lockfile

COPY scripts/ ./scripts/
COPY brand.json ./
COPY resources/brand/ ./resources/brand/
COPY apps/web/ ./apps/web/
RUN bun run --cwd apps/web build

COPY apps/guest/ ./apps/guest/
RUN bun run --cwd apps/guest build

# Stage 2: Build Go binary embedding the SPA builds
FROM golang:alpine AS backend-builder
WORKDIR /build/apps/server
ENV CGO_ENABLED=0 GOOS=linux

RUN apk add --no-cache git ca-certificates

COPY apps/server/go.mod apps/server/go.sum ./
RUN go mod download

COPY apps/server/cmd/ ./cmd/
COPY apps/server/internal/ ./internal/
COPY apps/server/api/ ./api/
COPY --from=web-builder /build/apps/web/dist ./internal/webui/dist
COPY --from=web-builder /build/apps/guest/dist ./internal/guestui/dist

RUN go build -trimpath -ldflags="-s -w" -o /build/bin/open-pos ./cmd/api

# Stage 3: Minimal runtime
FROM alpine:3.21 AS runner

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -g 10001 -S nonroot \
    && adduser -u 10001 -S nonroot -G nonroot

WORKDIR /app

COPY --from=backend-builder /build/bin/open-pos /app/open-pos

RUN mkdir -p /app/data/media && chown -R nonroot:nonroot /app

USER nonroot:nonroot

# The server binds 127.0.0.1 unless told otherwise (ADR-076). Inside a
# container that would make the published port unreachable, so listen on all
# container interfaces; host exposure is still set by the port mapping.
ENV BIND_HOST=0.0.0.0

EXPOSE 8080

HEALTHCHECK --interval=10s --timeout=3s --retries=3 --start-period=5s \
  CMD wget -qO- http://localhost:8080/health || exit 1

ENTRYPOINT ["/app/open-pos"]
