# 前端生产镜像：bun 构建出静态产物，再由 nginx 托管并把 /api 反代到后端。
#
# 基础镜像走 build arg，方便换成镜像站（国内直连 docker.io 常被劫持或超时）。

ARG BUN_IMAGE=oven/bun:1.4.3-alpine
ARG NGINX_IMAGE=nginx:1.29-alpine

FROM ${BUN_IMAGE} AS build

WORKDIR /app

# 同理先装依赖，代码改动不会打掉依赖层。
COPY package.json bun.lock ./
RUN bun install --frozen-lockfile

COPY . .

# 版本号：仓库根 VERSION 不在构建上下文里，由 compose 通过 build args 传进来。
ARG APP_VERSION=dev
ENV APP_VERSION=${APP_VERSION}
RUN bun run build

FROM ${NGINX_IMAGE}

COPY --from=build /app/dist /usr/share/nginx/html
COPY nginx.conf /etc/nginx/conf.d/default.conf

EXPOSE 80
