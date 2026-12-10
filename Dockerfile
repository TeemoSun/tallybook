# syntax=docker/dockerfile:1

ARG TARGETOS=${TARGETOS:-linux}
ARG TARGETARCH=${TARGETARCH:-amd64}

# ---- Stage 1: 前端构建（pnpm + Vite，产物供 go:embed）----
FROM --platform=$BUILDPLATFORM node:22-alpine AS frontend-builder
WORKDIR /app/frontend
RUN corepack enable
COPY frontend/package.json frontend/pnpm-lock.yaml ./
RUN --mount=type=cache,id=pnpm,target=/root/.local/share/pnpm/store \
    pnpm install --frozen-lockfile
COPY frontend/ ./
RUN pnpm build
# 产物默认输出到 ../backend/internal/web/dist（vite.config.ts outDir）

# ---- Stage 2: Go 静态编译（CGO=0，go:embed 已含前端产物）----
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS backend-builder
ARG TARGETOS
ARG TARGETARCH
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY} \
    CGO_ENABLED=0 \
    GOOS=${TARGETOS} \
    GOARCH=${TARGETARCH}
# go.mod 在仓库根（module github.com/TeemoSun/tallybook/backend）
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY backend/ ./backend/
# 前端产物只认 stage1 的构建输出（检出里的 dist 是 gitignore 占位，禁止渗入镜像）：
# 先断言产物存在，再整体覆盖到 embed 目录。缺这步曾发布出只嵌 .gitkeep 的空壳镜像。
COPY --from=frontend-builder /app/backend/internal/web/dist/ ./backend/internal/web/dist/
RUN test -f ./backend/internal/web/dist/index.html \
    || { echo "前端产物缺失：stage1 未输出 dist/index.html"; exit 1; }
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -buildvcs=false -trimpath -ldflags='-s -w' -o /build/tallybook ./backend/cmd/tallybook

# ---- Stage 3: 运行时（distroless static 非 root；tzdata/CA 已编入或自带）----
FROM gcr.io/distroless/static-debian12:nonroot AS runtime
ENV LISTEN_ADDR=:8080 \
    DATA_DIR=/data \
    TZ=Asia/Shanghai
WORKDIR /app
COPY --from=backend-builder --chown=nonroot:nonroot /build/tallybook /app/tallybook
# SQLite 数据目录
VOLUME ["/data"]
EXPOSE 8080
# distroless 无 shell/curl：用二进制自带的 -healthcheck 模式探测
HEALTHCHECK --interval=10s --timeout=5s --start-period=5s --retries=3 \
    CMD ["/app/tallybook", "-healthcheck", "http://127.0.0.1:8080/healthz"]
ENTRYPOINT ["/app/tallybook"]
