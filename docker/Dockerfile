# Web 阶段：构建前端静态产物。
FROM node:22-alpine AS web
ENV CI=true
WORKDIR /repo
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/api/package.json apps/api/package.json
COPY apps/web/package.json apps/web/package.json
COPY packages/shared/package.json packages/shared/package.json
RUN npm install -g "$(node -p "require('./package.json').packageManager")"
RUN pnpm install --frozen-lockfile
COPY packages/shared packages/shared
COPY apps/web apps/web
RUN pnpm -F @webtotp/web build

# 构建阶段：编译内嵌前端产物的单个可执行文件。
FROM golang:1.27-alpine AS build
ARG GOPROXY=https://proxy.golang.org,direct
WORKDIR /src
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download
COPY apps/api ./
COPY --from=web /repo/apps/web/dist/ internal/webui/bundle/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/webtotp ./cmd/webtotp

# 运行阶段：以 root 运行可执行文件的最小镜像。
FROM gcr.io/distroless/static-debian12
COPY --from=build /out/webtotp /usr/local/bin/webtotp
ENV HOME=/root
ENV DATABASE_URL=file:/root/.otp/otp.db
ENV JWT_EXPIRES_IN=1800s
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/webtotp"]
