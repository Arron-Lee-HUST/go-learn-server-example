# syntax=docker/dockerfile:1

# ---------- 构建阶段 ----------
FROM golang:1.24-alpine AS builder

WORKDIR /src

# git 用于拉取私有模块；ca-certificates/tzdata 供运行期复制
RUN apk add --no-cache git ca-certificates tzdata

# 先复制依赖清单，充分利用层缓存
COPY go.mod go.sum* ./
RUN go mod download

COPY . .

# 通过 -ldflags 注入版本信息，与 Makefile 的 build 目标保持一致
ARG VERSION=dev
ARG COMMIT=none
ARG DATE=unknown
ARG MODULE=example.com/server

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
      -trimpath \
      -ldflags "-s -w -buildid= \
        -X ${MODULE}/pkg/buildinfo.Version=${VERSION} \
        -X ${MODULE}/pkg/buildinfo.Commit=${COMMIT} \
        -X ${MODULE}/pkg/buildinfo.Date=${DATE}" \
      -o /out/server ./cmd/server

# ---------- 运行阶段 ----------
FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata curl \
    && addgroup -S -g 10001 app \
    && adduser -S -u 10001 -G app -H app

WORKDIR /app

COPY --from=builder /out/server /app/server
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

# 以非 root 用户运行，遵循最小权限原则
USER app

ENV APP_NAME=go-mvc-server \
    APP_ENV=production \
    SERVER_HOST=0.0.0.0 \
    SERVER_PORT=8080 \
    LOG_LEVEL=info \
    LOG_FORMAT=json

EXPOSE 8080

HEALTHCHECK --interval=15s --timeout=3s --start-period=5s --retries=3 \
  CMD curl -fsS http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/app/server"]
