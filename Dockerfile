# syntax=docker/dockerfile:1
# 个人笔记（StickyNote Personal）Docker 备用部署镜像。
# 基于上游 StickyNote（AGPL-3.0-or-later）修改，保留 LICENSE / NOTICE 与原作者署名。
# 多架构构建优化：web/server 构建阶段固定在 BUILDPLATFORM 执行，
# Go 通过 TARGETOS/TARGETARCH 交叉编译到目标架构。
# Stage 1: Build frontend
FROM --platform=$BUILDPLATFORM node:22.23.4-alpine AS web-build
WORKDIR /app/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stage 2: Build backend
FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine AS server-build
RUN apk add --no-cache git
WORKDIR /app/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
COPY --from=web-build /app/web/dist ./static/dist
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG BUILD_TIME=unknown
ARG GIT_COMMIT=unknown
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -ldflags "-s -w -X main.Version=${VERSION} -X main.BuildTime=${BUILD_TIME} -X main.GitCommit=${GIT_COMMIT}" -o /stickynote-personal ./main.go

# Stage 3: Runtime
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
RUN adduser -D -u 1000 stickynote-personal
WORKDIR /app
COPY --from=server-build /stickynote-personal /app/stickynote-personal
COPY LICENSE NOTICE /app/
# /app/data 必须先存在且归应用用户所有：VOLUME 挂载时卷初始化为镜像内目录属主。
RUN mkdir -p /app/data && chown -R stickynote-personal:stickynote-personal /app
ARG VERSION=dev
ARG BUILD_TIME=unknown
ARG GIT_COMMIT=unknown
LABEL org.opencontainers.image.title="StickyNote Personal (个人笔记)" \
      org.opencontainers.image.description="No-login personal rich-text notes with generic attachments and native MCP for fnOS NAS (trusted LAN/VPN only)" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.source="https://github.com/qmwxw/fnos-stickynote" \
      org.opencontainers.image.licenses="AGPL-3.0-or-later" \
      org.opencontainers.image.revision="${GIT_COMMIT}" \
      org.opencontainers.image.created="${BUILD_TIME}"
EXPOSE 13390
VOLUME ["/app/data"]
# 容器内无 TRIM_APPDEST → unix socket 监听禁用，纯 TCP 直连；个人版默认免登录模式。
# 安全边界：仅在可信局域网 / 受控网关 / VPN 内使用，禁止直接暴露公网。
ENV PERSONAL_MODE=1 PORT=13390 DATA_DIR=/app/data
HEALTHCHECK --interval=30s --timeout=3s CMD wget -q --spider http://127.0.0.1:13390/api/health || exit 1
USER stickynote-personal
ENTRYPOINT ["/app/stickynote-personal"]
