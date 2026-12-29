FROM --platform=$BUILDPLATFORM oven/bun:1.5.0-alpine AS build
# 最終イメージの JavaScript は一つに束ねられ、元のパッケージを判別できない。node_modules のあるこの段も SBOM の走査に含める。
ARG BUILDKIT_SBOM_SCAN_STAGE=true
ARG VITE_DEMO_LOGIN_ENABLED=false
ENV VITE_DEMO_LOGIN_ENABLED=$VITE_DEMO_LOGIN_ENABLED
WORKDIR /src
COPY package.json bun.lock ./
RUN bun install --frozen-lockfile
COPY . .
RUN bun run build

FROM caddy:2.11.9-alpine
COPY Caddyfile /etc/caddy/Caddyfile
COPY --from=build /src/dist /srv
EXPOSE 8080
