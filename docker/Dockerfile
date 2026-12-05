# Web 阶段：构建前端静态产物。
FROM node:22.23.5-alpine@sha256:1314fb30ec37592d5845e5a160d522c0e680972aa534549940b8d73bde88481a AS web
ENV CI=true
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web ./
RUN npm run build

# 构建阶段：编译内嵌前端产物的单个可执行文件。
FROM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build
ARG GOPROXY=https://proxy.golang.org,direct
WORKDIR /src
RUN mkdir -p /rootfs/root/.WebTOTP \
    && chmod 0711 /rootfs/root \
    && chmod 0700 /rootfs/root/.WebTOTP \
    && chown 65532:65532 /rootfs/root/.WebTOTP
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
COPY --from=web /web/dist/ internal/webui/bundle/
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/webtotp ./cmd/webtotp

# 运行阶段：以 root 启动、由可执行文件自行降权到 65532 运行的最小镜像。
FROM gcr.io/distroless/static-debian12:latest@sha256:d75cdd72874d4790092fcb1b058493ecf6bb5bf2b2b897045b00ff01d91843f2
COPY --from=build /out/webtotp /usr/local/bin/webtotp
COPY --from=build /rootfs/ /
ENV HOME=/root
ENV DATABASE_URL=file:/root/.WebTOTP/data.db
ENV JWT_EXPIRES_IN=1800s
ENV WEBTOTP_RUN_AS=65532:65532
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/usr/local/bin/webtotp", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/webtotp"]
