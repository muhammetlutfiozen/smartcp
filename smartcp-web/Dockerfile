# ─── Arayüz derleme ──────────────────────────────────────────────────────────
FROM node:22-alpine AS web
WORKDIR /build

# Bağımlılıklar ayrı katmanda: kaynak değişince yeniden kurulmaz.
COPY web/package.json web/package-lock.json* ./
RUN npm ci --no-audit --no-fund

COPY web/ ./
RUN npm run build

# ─── Go derleme ──────────────────────────────────────────────────────────────
FROM golang:1.26-alpine AS api
WORKDIR /build

RUN apk add --no-cache git ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/

ARG VERSION=1.0.0
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
      -ldflags "-s -w -X main.version=${VERSION}" \
      -o /out/smartcpd ./cmd/smartcpd && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags "-s -w" \
      -o /out/smartcp ./cmd/smartcp && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags "-s -w" \
      -o /out/smartcp-cron ./cmd/smartcp-cron

# ─── Çalışma imajı ───────────────────────────────────────────────────────────
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata curl && \
    adduser -D -u 10001 -h /app smartcp

WORKDIR /app

COPY --from=api /out/smartcpd /out/smartcp /out/smartcp-cron /usr/local/bin/
COPY --from=web /build/dist ./web/dist

RUN mkdir -p /app/storage/uploads && chown -R smartcp:smartcp /app

USER smartcp

ENV HTTP_HOST=0.0.0.0 \
    HTTP_PORT=8080 \
    WEB_ROOT=/app/web/dist \
    APP_ENV=production \
    TZ=Europe/Istanbul

EXPOSE 8080

# The container is considered healthy only once the datastore answers too.
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD curl -fsS http://127.0.0.1:8080/api/v1/health || exit 1

ENTRYPOINT ["smartcpd"]
