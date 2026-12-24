ARG NODE_IMAGE=node:22-alpine
ARG GO_IMAGE=golang:1.26-alpine
ARG RUNTIME_IMAGE=alpine:3.21

# 1. 构建 Web 前端（不包含 @wailsio/runtime）
FROM ${NODE_IMAGE} AS frontend-builder
WORKDIR /app/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN VITE_TARGET=web npm run build:web

# 2. 静态编译独立 Go Web 服务端（无需 CGO / GTK / WebKit）
FROM ${GO_IMAGE} AS backend-builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /markgo-server ./cmd/markgo-server

# 3. 轻量运行镜像（如需 Pandoc 导出可在构建时传 --build-arg INSTALL_PANDOC=1）
FROM ${RUNTIME_IMAGE}
ARG INSTALL_PANDOC=0
RUN apk add --no-cache ca-certificates tzdata wget \
 && if [ "$INSTALL_PANDOC" = "1" ]; then apk add --no-cache pandoc; fi \
 && mkdir -p /workspace /data /app/frontend/dist

WORKDIR /app
COPY --from=backend-builder /markgo-server /usr/local/bin/markgo-server
COPY --from=frontend-builder /app/frontend/dist /app/frontend/dist

ENV MARKGO_ADDR=:8080 \
    MARKGO_WORKSPACE=/workspace \
    MARKGO_DATA=/data \
    MARKGO_STATIC=/app/frontend/dist

EXPOSE 8080
VOLUME ["/workspace", "/data"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/api/health >/dev/null 2>&1 || exit 1

ENTRYPOINT ["/usr/local/bin/markgo-server"]
