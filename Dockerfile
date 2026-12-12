# mysearch 镜像
#
#   docker build -t mysearch:latest .
#   docker run -d --name mysearch -p 8788:8788 \
#     -v $(pwd)/config.json:/app/config.json \
#     -v $(pwd)/data:/app/data \
#     mysearch:latest
#
# 说明：moli（无头浏览器）与 echproxy（ECH 出口）未打进本镜像，
# 两者需宿主机自行安装（见 docs/部署指南.md）；容器内可用 extra 指向宿主地址。
FROM node:22-alpine AS web
WORKDIR /web
# 用 npm（Alpine 上 corepack/pnpm 可能因签名或网络问题失败，npm 更稳）
COPY web/package.json web/package-lock.json ./
# npm ci：严格按 package-lock.json 安装（不重新解析版本），保证镜像与本地/CI 一致
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS build
WORKDIR /src
# 默认走国内 Go module 镜像（proxy.golang.org 在国内常超时）；可用 --build-arg 覆盖
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY}
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /web/dist ./web/dist
RUN mkdir -p cmd/mysearch/web/dist && cp -r web/dist/. cmd/mysearch/web/dist/ \
    && CGO_ENABLED=0 go build -ldflags "-X main.version=docker" -o /out/mysearch ./cmd/mysearch

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /out/mysearch /app/mysearch
COPY config.example.json /app/config.example.json
VOLUME ["/app/data"]
EXPOSE 8788
# 健康检查：进程内置 /healthz（不查上游，只确认进程与配置可用）
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8788/healthz || exit 1
ENTRYPOINT ["/app/mysearch"]
CMD ["-config", "/app/config.json"]
