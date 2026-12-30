# vivat WebUI 常驻镜像：`vivat serve`（HTTP API + 内嵌 WebUI）+ headless Chromium（渲染/OCR/嵌入）。
#
#   docker build -t vivat-cli:latest .
#   docker run -d --name vivat --restart unless-stopped \
#     -p 11616:11616 -v vivat-home:/data/vivat vivat-cli:latest
#
# 打开 http://<host>:11616/?token=<VIVAT_SERVE_TOKEN 或 卷里的 serve-token>。
#
# 构建参数：
#   REGISTRY=docker.io     基础镜像前缀（国内可传 docker.m.daocloud.io 等镜像源）
#   SITE=global|cn         区域预设：cn = 默认 vivat-ai.cn 网关 / CNY 定价 / cn 更新渠道
#   APT_MIRROR=            如 https://mirrors.tuna.tsinghua.edu.cn（构建时改写 Debian 源；https 源速度远快于 http）
#   VIVAT_VERSION/VIVAT_COMMIT/VIVAT_DATE  版本信息（写进 vivat --version）

ARG REGISTRY=docker.io
FROM ${REGISTRY}/library/golang:1.25-alpine AS build
ARG VIVAT_VERSION=dev
ARG VIVAT_COMMIT=
ARG VIVAT_DATE=
ARG SITE=global
ARG GOPROXY=https://proxy.golang.org,direct
ENV CGO_ENABLED=0 \
    GOPROXY=${GOPROXY}
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN set -eu; \
    LDFLAGS="-s -w \
      -X github.com/vivat-ai/vivat/internal/version.Version=${VIVAT_VERSION} \
      -X github.com/vivat-ai/vivat/internal/version.Commit=${VIVAT_COMMIT} \
      -X github.com/vivat-ai/vivat/internal/version.Date=${VIVAT_DATE}"; \
    if [ "${SITE}" = "cn" ]; then \
      LDFLAGS="${LDFLAGS} \
        -X github.com/vivat-ai/vivat/internal/onboard.DefaultSiteID=cn \
        -X github.com/vivat-ai/vivat/internal/onboard.DefaultPortalURL=https://vivat-ai.cn \
        -X github.com/vivat-ai/vivat/internal/onboard.DefaultAPIBaseURL=https://vivat-ai.cn \
        -X github.com/vivat-ai/vivat/internal/pricing.DefaultCurrency=CNY \
        -X github.com/vivat-ai/vivat/internal/update.DefaultChannelName=cn"; \
    fi; \
    go build -trimpath -ldflags "${LDFLAGS}" -o /out/vivat ./cmd/vivat

ARG REGISTRY=docker.io
FROM ${REGISTRY}/library/debian:bookworm-slim
ARG APT_MIRROR=
# 先装 ca-certificates（slim 镜像默认没有 CA，HTTPS 镜像源需要它），再按 APT_MIRROR 改写源。
RUN set -eu; \
    apt-get update; \
    apt-get install -y --no-install-recommends ca-certificates; \
    if [ -n "${APT_MIRROR}" ]; then \
      sed -i "s|http://deb.debian.org|${APT_MIRROR}|g; s|http://security.debian.org|${APT_MIRROR}|g" /etc/apt/sources.list.d/debian.sources 2>/dev/null || true; \
    fi; \
    apt-get update; \
    apt-get install -y --no-install-recommends \
      tzdata curl \
      chromium \
      fonts-noto-cjk fonts-dejavu-core; \
    rm -rf /var/lib/apt/lists/*

ENV VIVAT_HOME=/data/vivat \
    VIVAT_BROWSER_BIN=/usr/bin/chromium \
    VIVAT_SERVE_ALLOW_HOSTS=* \
    TZ=Asia/Shanghai

COPY --from=build /out/vivat /usr/local/bin/vivat
VOLUME ["/data/vivat"]
EXPOSE 11616
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD curl -fsS http://127.0.0.1:11616/api/health || exit 1

ENTRYPOINT ["/usr/local/bin/vivat"]
CMD ["serve", "--addr", "0.0.0.0:11616"]
