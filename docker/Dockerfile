# Web 阶段：构建前端静态产物。
FROM node:22-alpine AS web
ENV CI=true
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web ./
RUN npm run build

# 构建阶段：编译内嵌前端产物的单个可执行文件。
FROM golang:1.27-alpine AS build
ARG GOPROXY=https://proxy.golang.org,direct
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
COPY --from=web /web/dist/ internal/webui/bundle/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/webtotp ./cmd/webtotp

# 运行阶段：以 root 运行可执行文件的最小镜像。
FROM gcr.io/distroless/static-debian12
COPY --from=build /out/webtotp /usr/local/bin/webtotp
ENV HOME=/root
ENV DATABASE_URL=file:/root/.otp/otp.db
ENV JWT_EXPIRES_IN=1800s
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/webtotp"]
