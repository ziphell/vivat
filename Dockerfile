# vivat WebUI 常驻镜像：`vivat serve`（HTTP API + 内嵌 WebUI）+ Chrome for Testing（渲染/OCR/嵌入，含 H.264/AAC）。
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
#   CFT_VERSION=            Chrome for Testing 版本（默认 159.0.8154.112）
#   CFT_BASE_URL=           CfT 下载源（默认 https://storage.googleapis.com/chrome-for-testing-public；
#                           国内可用 https://cdn.npmmirror.com/binaries/chrome-for-testing）
#   VIVAT_VERSION/VIVAT_COMMIT/VIVAT_DATE  版本信息（写进 vivat --version）
#   VIVAT_EMBED=cpu|openvino|cuda          本地 embedding 原生运行时变体（默认 cpu）：
#       cpu       onnxruntime CPU（默认，通用；~34MB 库）
#       openvino  OpenVINO 插件 EP（onnxruntime-ep-openvino + ORT 1.32 核心 + OpenVINO 2026.5.1）：
#                 视觉塔走 OpenVINO（AUTO：有 Intel 核显用 iGPU，无则 CPU），文本塔走 ORT CPU；
#                 运行需 --device /dev/dri；~168MB 库 + intel-opencl-icd
#       cuda      onnxruntime-gpu（CUDA 13 + cuDNN 9；文本/视觉塔都走 CUDA；
#                 运行需 NVIDIA runtime：--gpus all 或 --device nvidia.com/gpu=all；~2.3GB 库）
#   PIP_INDEX_URL=         构建时下载 onnxruntime wheel 的 PyPI 源（默认 https://pypi.org/simple；
#                           国内可用 https://pypi.tuna.tsinghua.edu.cn/simple）

ARG REGISTRY=docker.io
ARG VIVAT_EMBED=cpu
ARG PIP_INDEX_URL=https://pypi.org/simple
FROM ${REGISTRY}/library/golang:1.25-bookworm AS build
ARG VIVAT_VERSION=dev
ARG VIVAT_COMMIT=
ARG VIVAT_DATE=
ARG SITE=global
ARG GOPROXY=https://proxy.golang.org,direct
ENV CGO_ENABLED=1 \
    GOPROXY=${GOPROXY}
WORKDIR /src
# 原生 embedding 引擎（internal/embed/ortc）用 cgo + dlopen；Debian 版 golang 镜像
# 通常自带 gcc，没有时补装。
RUN command -v gcc >/dev/null 2>&1 || (apt-get update && apt-get install -y --no-install-recommends gcc libc6-dev && rm -rf /var/lib/apt/lists/*)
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

# ORT 原生库：按变体从 PyPI 取（cpu / openvino 直接抽 wheel；cuda 装 onnxruntime-gpu[cuda,cudnn]
# 后抽 onnxruntime/capi 与 nvidia/*/lib），去重软链后输出到 /out/ort。
FROM ${REGISTRY}/library/python:3.12-slim-bookworm AS ortlibs
ARG VIVAT_EMBED=cpu
ARG PIP_INDEX_URL=https://pypi.org/simple
ARG ORT_VERSION=1.32.0
ARG ORT_EP_OPENVINO_VERSION=1.9.0
ENV PIP_DISABLE_PIP_VERSION_CHECK=1 \
    PIP_NO_CACHE_DIR=1
COPY scripts/docker/ort_libs.py /usr/local/bin/ort_libs.py
RUN set -eu; \
    case "${VIVAT_EMBED}" in \
      cpu) \
        mkdir -p /wheels && pip download --quiet --no-deps --only-binary=:all: \
          --platform manylinux_2_28_x86_64 --python-version 3.12 --implementation cp --abi cp312 \
          -d /wheels -i "${PIP_INDEX_URL}" "onnxruntime==${ORT_VERSION}" && \
        python /usr/local/bin/ort_libs.py cpu /wheels /out/ort ;; \
      openvino) \
        mkdir -p /wheels && pip download --quiet --no-deps --only-binary=:all: \
          --platform manylinux_2_28_x86_64 --python-version 3.12 --implementation cp --abi cp312 \
          -d /wheels -i "${PIP_INDEX_URL}" "onnxruntime==${ORT_VERSION}" "onnxruntime-ep-openvino==${ORT_EP_OPENVINO_VERSION}" && \
        python /usr/local/bin/ort_libs.py openvino /wheels /out/ort ;; \
      cuda) \
        pip install --quiet --target /ortpy -i "${PIP_INDEX_URL}" "onnxruntime-gpu[cuda,cudnn]==${ORT_VERSION}" && \
        python /usr/local/bin/ort_libs.py cuda /ortpy /out/ort ;; \
      *) echo "unknown VIVAT_EMBED=${VIVAT_EMBED} (use cpu|openvino|cuda)"; exit 1 ;; \
    esac; \
    du -sh /out/ort

ARG REGISTRY=docker.io
ARG VIVAT_EMBED=cpu
FROM ${REGISTRY}/library/debian:bookworm-slim
ARG APT_MIRROR=
# Chrome for Testing（含 H.264/AAC 等专有编解码；Debian chromium 缺 AAC）。
# 国内构建可传 CFT_BASE_URL=https://cdn.npmmirror.com/binaries/chrome-for-testing
ARG CFT_VERSION=159.0.8154.112
ARG CFT_BASE_URL=https://storage.googleapis.com/chrome-for-testing-public
# 先装 ca-certificates（slim 镜像默认没有 CA，HTTPS 镜像源需要它），再按 APT_MIRROR 改写源。
RUN set -eu; \
    apt-get update; \
    apt-get install -y --no-install-recommends ca-certificates; \
    if [ -n "${APT_MIRROR}" ]; then \
      sed -i "s|http://deb.debian.org|${APT_MIRROR}|g; s|http://security.debian.org|${APT_MIRROR}|g" /etc/apt/sources.list.d/debian.sources 2>/dev/null || true; \
    fi; \
    apt-get update; \
    apt-get install -y --no-install-recommends \
      tzdata curl unzip \
      libnss3 libnspr4 libatk1.0-0 libatk-bridge2.0-0 libcups2 libdrm2 \
      libxkbcommon0 libxcomposite1 libxdamage1 libxfixes3 libxrandr2 libgbm1 \
      libasound2 libpango-1.0-0 libcairo2 libatspi2.0-0 libx11-6 libxcb1 \
      libxext6 libxi6 libxtst6 libglib2.0-0 libdbus-1-3 libxshmfence1 libx11-xcb1 \
      libgtk-3-0 libexpat1 \
      fonts-noto-cjk fonts-dejavu-core; \
    rm -rf /var/lib/apt/lists/*
RUN set -eu; \
    mkdir -p /opt/chrome; \
    curl -fsSL "${CFT_BASE_URL}/${CFT_VERSION}/linux64/chrome-linux64.zip" -o /tmp/chrome.zip; \
    unzip -q /tmp/chrome.zip -d /opt/chrome; \
    rm /tmp/chrome.zip; \
    chmod 755 /opt/chrome/chrome-linux64/chrome; \
    /opt/chrome/chrome-linux64/chrome --version

ENV VIVAT_HOME=/data/vivat \
    VIVAT_BROWSER_BIN=/opt/chrome/chrome-linux64/chrome \
    VIVAT_SERVE_ALLOW_HOSTS=* \
    TZ=Asia/Shanghai \
    LD_LIBRARY_PATH=/opt/vivat/ort \
    VIVAT_ORT_LIB=/opt/vivat/ort/libonnxruntime.so

COPY --from=build /out/vivat /usr/local/bin/vivat
COPY --from=ortlibs /out/ort /opt/vivat/ort
# 变体配置写到 /opt/vivat/ort/embed.conf（vivat 的 embed 引擎会读取；容器 env 可覆盖）。
# openvino 变体顺带装 Intel OpenCL 运行库（GPU 插件用；无核显时 OpenVINO AUTO 回落 CPU）。
ARG VIVAT_EMBED=cpu
RUN set -eu; \
    case "${VIVAT_EMBED}" in \
      openvino) \
        printf 'VIVAT_EMBED_EP=OpenVINOPlugin\nVIVAT_EMBED_EP_OPTIONS=device=AUTO\n' > /opt/vivat/ort/embed.conf; \
        apt-get update && apt-get install -y --no-install-recommends intel-opencl-icd && rm -rf /var/lib/apt/lists/* ;; \
      cuda) \
        printf 'VIVAT_EMBED_EP=CUDAExecutionProvider\nVIVAT_EMBED_EP_OPTIONS=device_id=0\n' > /opt/vivat/ort/embed.conf ;; \
      *) : ;; \
    esac
VOLUME ["/data/vivat"]
EXPOSE 11616
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD curl -fsS http://127.0.0.1:11616/api/health || exit 1

ENTRYPOINT ["/usr/local/bin/vivat"]
CMD ["serve", "--addr", "0.0.0.0:11616"]
