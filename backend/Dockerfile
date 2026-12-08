# 后端生产镜像。
#
# 两阶段：alpine 里编译（含 CGO_ENABLED=0，产物是静态二进制），再把二进制搬到干净的 alpine，
# 运行镜像里没有 Go 工具链、没有源码，也没有 config.local.yaml（见 .dockerignore）。
#
# 基础镜像走 build arg，方便换成镜像站（国内直连 docker.io 常被劫持或超时）：
#   docker compose build --build-arg GO_IMAGE=docker.m.daocloud.io/library/golang:1.26-alpine

ARG GO_IMAGE=golang:1.26-alpine
ARG RUNTIME_IMAGE=alpine:3.22

FROM ${GO_IMAGE} AS build

WORKDIR /src

# 先只拷贝依赖清单，改代码时不用重下依赖。
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# 版本号由 --build-arg 注入，与 ldflags 机制一致（Makefile 也是这么做）。
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath \
        -ldflags "-s -w -X github.com/ccnuzw/agrilysis/internal/pkg/version.Version=${VERSION}" \
        -o /out/server ./cmd/server \
 && CGO_ENABLED=0 go build -trimpath \
        -ldflags "-s -w -X github.com/ccnuzw/agrilysis/internal/pkg/version.Version=${VERSION}" \
        -o /out/migrate ./cmd/migrate

FROM ${RUNTIME_IMAGE}

# ca-certificates：将来调外部 HTTPS 接口要用；tzdata：DSN 里指定 TimeZone 时需要。
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -u 10001 app

WORKDIR /app
COPY --from=build /out/server /app/server
# migrate 一起带上：容器里可以直接跑迁移排查，不必再单独打镜像。
COPY --from=build /out/migrate /app/migrate
COPY configs/config.example.yaml /app/configs/config.example.yaml

# 不用 root 跑：容器被攻破时少一层。
USER app

EXPOSE 8080

# 配置全部由环境变量（APP_ 前缀）注入，见仓库根的 docker-compose.yml。
ENTRYPOINT ["/app/server", "-c", "/app/configs/config.example.yaml"]
