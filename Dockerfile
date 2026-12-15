#
# navi 离线导航站镜像：前端单文件打包 → Go 静态编译 → 极简运行镜像。
# 构建：docker build -t navi:latest .
# 运行：docker run -d -p 8080:8080 -v navi-data:/data navi:latest

ARG GO_VERSION=1.27
ARG NODE_VERSION=22
ARG ALPINE_VERSION=3.21

# ---- 1. 前端：Vite 打包成单个 index.html ----
FROM node:${NODE_VERSION}-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# ---- 2. 后端：把前端产物复制进 embed 目录并交叉编译静态二进制 ----
FROM golang:${GO_VERSION}-alpine AS build
ARG VERSION=dev
ARG COMMIT=unknown
# 可通过 --build-arg GOPROXY=https://goproxy.cn,direct 覆盖，以适配无法直连 proxy.golang.org 的网络。
ARG GOPROXY=https://proxy.golang.org,direct
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist/index.html ./web/dist/index.html
RUN mkdir -p internal/web/dist  && cp web/dist/index.html internal/web/dist/index.html  && gzip -9 -c internal/web/dist/index.html > internal/web/dist/index.html.gz
# modernc.org/sqlite 是纯 Go 实现，CGO_ENABLED=0 产物不依赖 libc。
RUN CGO_ENABLED=0 go build -trimpath       -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}"       -o /out/navi ./cmd/navi

# ---- 3. 运行：只保留可执行文件与数据目录 ----
FROM alpine:${ALPINE_VERSION}
RUN apk add --no-cache ca-certificates tzdata  && addgroup -g 10001 navi  && adduser -u 10001 -G navi -D -H navi  && mkdir -p /data  && chown navi:navi /data
COPY --from=build /out/navi /usr/local/bin/navi
USER navi
WORKDIR /data
ENV NAVI_DATA_DIR=/data     NAVI_PORT=8080     NAVI_REMOTE=true     NAVI_LOG_LEVEL=info
EXPOSE 8080
VOLUME ["/data"]
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3   CMD wget -q -O- "http://127.0.0.1:${NAVI_PORT}/healthz" >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/navi"]
