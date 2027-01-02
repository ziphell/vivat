# Docker（WebUI 常驻模式）

`vivat serve` 是本地 daemon：HTTP API + 内嵌 WebUI（生成 / 对话 / 故事 / 资产 / 任务 / 项目 / 设置）。
仓库根目录的 `Dockerfile` 把它做成常驻服务镜像：容器主进程是 `vivat serve --addr 0.0.0.0:11616`，
带 **Chrome for Testing**（时间线渲染/快照、视频变换、OCR、ASR、嵌入；含 H.264/AAC 编解码）与中文字体，数据落在卷 `/data/vivat`。

## 快速开始

```bash
# 1) 可选：准备环境（密钥、token、端口）
cp .env.example .env   # 填 ARK_KEY / DASHSCOPE_API_KEY 等模型 Key；VIVAT_SERVE_TOKEN 留空则自动生成

# 2) 构建并启动（后台常驻，restart: unless-stopped）
docker compose up -d --build

# 3) 拿访问地址
docker compose logs vivat | grep -i webui
# 设置了 VIVAT_SERVE_TOKEN 时：http://<host>:11616/?token=<VIVAT_SERVE_TOKEN>
# 未设置时：docker compose exec vivat cat /data/vivat/serve-token
```

不用 compose 时：

```bash
docker build -t vivat-cli:latest .
docker run -d --name vivat --restart unless-stopped \
  -p 11616:11616 -v vivat-home:/data/vivat \
  -e VIVAT_SERVE_TOKEN=change-me  vivat-cli:latest
```

健康检查：`GET /api/health`（免鉴权）。

## 鉴权与 Host 白名单

- 除 `/api/health` 外所有 `/api/*` 需要 token（`?token=`、`Authorization: Bearer`、`X-Vivat-Token`、cookie）。
  WebUI 链接自带 `?token=`，点开即可设置 cookie。
- `vivat serve` 默认只应答 loopback Host（防 DNS rebinding）。容器里由 `VIVAT_SERVE_ALLOW_HOSTS=*` 放行，
  也可收紧为具体域名/IP：`VIVAT_SERVE_ALLOW_HOSTS=vivat.example.com,192.168.1.10,*.lan`。
  对应 CLI 参数：`vivat serve --allow-hosts ...`。
- 对公网开放时，请放在 HTTPS 反向代理后面（Caddy/Nginx），不要用 `--no-auth`。

## 本地常驻 / 状态 / 停止（非容器场景）

桌面或裸机 CLI 上想让 WebUI/API 常驻，用 `vivat serve` 的后台控制（容器内禁用，见下）：

```bash
vivat serve --background          # 后台 detached 启动，等到健康后打印 WebUI URL（已运行则报告现有实例）
vivat serve --status [--json]     # 是否在跑、端口、pid、URL
vivat serve --stop   [--json]     # 经 POST /api/shutdown 优雅停止（读 serve.json 的端口/pid）
```

- `--background` 会写 `$VIVAT_HOME/tmp/serve.log`、`$VIVAT_HOME/serve.json`；关掉终端窗口不会退出。
- 已有 `serve-password`（或 `VIVAT_SERVE_PASSWORD`）时，输出提示需要密码登录（不给 token URL）。
- 透传 `--addr/--port/--allow-hosts/--token/--no-auth` 给后台进程。
- **单实例**：同一个 `VIVAT_HOME` 只允许一个 `vivat serve`——已有健康 daemon 时 `vivat serve` 一律拒绝启动并打印现有实例的 pid/端口/URL（`vivat ui` 则直接打开现有 WebUI）；要另开实例用不同的 `VIVAT_HOME`。
- **容器内（Docker 镜像）`--background` 与 `--stop` 会直接报错**：容器里 `vivat serve` 是前台主进程，常驻/停止交给 `restart: unless-stopped`、`docker stop` / `docker compose down`；`--status` 在容器内仍可用（只读）。
- 没有空闲自动退出（`--idle-timeout` 暂未实现）；`timeline preview` / MCP preview 自动拉起的 daemon 同样是 detached 常驻，可随时 `vivat serve --stop`。

## 单用户密码登录（可选）

默认是 bearer token 认证（`?token=` 链接 / `Authorization: Bearer`）。需要"打开网页输密码"（局域网多设备）时，
可以设置一个单用户登录密码，WebUI 会显示登录页：

```bash
# 交互设置（写入 $VIVAT_HOME/serve-password，PBKDF2 哈希，不存明文）
docker compose exec vivat vivat serve --set-password

# 或容器环境变量（启动时哈希；compose 的 .env 里设 VIVAT_SERVE_PASSWORD=...）
```

- 设置后 WebUI 未登录时显示密码输入框；登录成功下发 `vivat_session`（HttpOnly、SameSite=Strict、30 天，可退出登录）。
- 同一 IP 5 分钟内输错 8 次会被限速（429）。
- **bearer token 仍然有效**（CLI/MCP/自动化继续用 `Authorization: Bearer`，`?token=` 链接也照旧自动登录）。
- 单用户模式：所有设备共享同一份资产/项目/会话；对公网暴露仍应放在 HTTPS 反代后面。

## 国内构建（CN 预设）

镜像支持构建参数 `SITE=cn`：内置 `vivat-api` 模板指向 `https://vivat-ai.cn`、默认 `pricing.currency=CNY`、
更新渠道 `cn`。国内网络可同时指定镜像源与 Debian 源：

```bash
SITE=cn DOCKER_REGISTRY=docker.m.daocloud.io APT_MIRROR=https://mirrors.tuna.tsinghua.edu.cn \
  GOPROXY=https://goproxy.cn,direct \
  CFT_BASE_URL=https://cdn.npmmirror.com/binaries/chrome-for-testing \
  docker compose up -d --build
```

## 数据卷 `/data/vivat`（= `VIVAT_HOME`）

| 内容 | 说明 |
|---|---|
| `config.json` | 供应商（Base URL、`--key-env` 引用环境变量）、默认模型、定价主币种、`serve-token` 等 |
| `serve-token` | 未设置 `VIVAT_SERVE_TOKEN` 时自动生成的 WebUI/API token（0600） |
| `assets/` `projects/` `sessions/` `tasks` | 资产库、项目/时间线、Agent 会话、任务记录 |
| `prices/` | 价格包快照（`vivat connect vivat-api` 写入） |
| `plugins/` `devices/` `agents/` | 运行期插件、故事设备包、Agent 定义 |
| `models/` `runtime/` | 本地模型（ASR/OCR/嵌入）与运行时，首次使用按需下载 |

模型 API Key 不要写进镜像：用 `--key-env` 引用容器环境变量（compose 的 `env_file: .env` 或 `environment:`）。

## 常见操作（exec 进容器）

```bash
# 检查环境（Chromium、目录、价格包等）
docker compose exec vivat vivat doctor

# 连接 vivat-api 网关（CN 预设默认 vivat-ai.cn / CNY；用 Key 跳过浏览器授权）
docker compose exec vivat vivat connect vivat-api --key sk-vm-…

# 查看模型/价格
docker compose exec vivat vivat models list

# 其他 CLI 子命令与宿主机一致（gen / understand / timeline / project / asset / agent ...）
```

> 说明：容器里浏览器授权（device flow）也会把确认链接打到 `docker compose logs vivat`，在宿主机浏览器打开即可；
> 也可以在宿主机登录网关门户创建 Key 后用 `--key`。

## 渲染 / 本地模型说明

- 镜像内置 Chrome for Testing（`CFT_VERSION` 可覆盖，默认 159.0.8154.112；不是 Debian chromium——后者缺 AAC）与 `fonts-noto-cjk`（中文渲染/字幕）；无 GPU，WebGL/WebGPU 走软件（SwiftShader）或降级 WASM，
  小体量时间线导出/截图、OCR 可用；本地 embedding 不再依赖浏览器 WebGPU——改走原生 ONNX Runtime（见下节），大批量视频导出请评估 CPU。
- 以 root 运行时 vivat 会自动给浏览器加 `--no-sandbox`（容器内必需）；`vivat browser smoke --json` 可验证 h264/aac/offscreenCanvas。
- 本地模型（OCR ~30MiB、ASR、嵌入 301MiB）首次安装/使用时下载到数据卷，需出网。
- 镜像默认 `TZ=Asia/Shanghai`，可用 `VIVAT_TZ` 覆盖。

## 本地嵌入后端（VIVAT_EMBED 变体）

镜像内置原生 ONNX Runtime 本地 embedding 引擎（`internal/embed/ortc` 以 `dlopen` 加载 `/opt/vivat/ort/libonnxruntime.so`，复用同一套 q4 模型文件），`vivat embed query|text|image`、`vivat embed index / search` 与 WebUI 语义搜索不再依赖 Chrome WebGPU。同一个 Dockerfile 按 `--build-arg VIVAT_EMBED=` 出三种变体：

| 变体 | 适用 | 额外库体积 | 运行要求 | 行为 |
|---|---|---|---|---|
| `cpu`（默认） | 通用 / 飞牛 CPU | ~34MB | 无 | CPUExecutionProvider，线程数=容器可用 CPU（GOMAXPROCS） |
| `openvino` | Intel 核显（飞牛） | ~168MB + `intel-opencl-icd` | `--device /dev/dri` | 视觉塔走 OpenVINO 插件 EP（`onnxruntime-ep-openvino 1.9.0`，OpenVINO 2026.5.1；`AUTO`：有 Intel 核显走 iGPU，无则 CPU）；文本塔走 ORT CPU（OpenVINO 2026 跑 q4 文本塔数值有偏差，见下） |
| `cuda` | NVIDIA 显卡 | ~2.3GB（CUDA 13 + cuDNN 9） | NVIDIA runtime：`--gpus all`（或 CDI `--device nvidia.com/gpu=all`） | 文本/视觉塔都走 CUDA；无 GPU 时自动回落 CPU |

```bash
# 构建（国内可加 --build-arg PIP_INDEX_URL=https://pypi.tuna.tsinghua.edu.cn/simple）
docker build --build-arg VIVAT_EMBED=cpu      -t vivat-cli:latest .
docker build --build-arg VIVAT_EMBED=openvino -t vivat-cli:openvino .
docker build --build-arg VIVAT_EMBED=cuda     -t vivat-cli:gpu .

# 运行（openvino 透传 Intel 核显；cuda 需要宿主机 NVIDIA 驱动 + nvidia container runtime）
docker run -d --name vivat --device /dev/dri -p 11616:11616 -v vivat-home:/data/vivat vivat-cli:openvino
docker run -d --name vivat --gpus all        -p 11616:11616 -v vivat-home:/data/vivat vivat-cli:gpu
```

模型仍用 `vivat embed install`（约 301MiB，装到数据卷）；`docker compose exec vivat vivat embed status` 会显示当前 backend（native ONNX Runtime 版本 + EP/设备/线程数）或不可用原因。可覆盖的环境变量：
- （没有 runtime 切换开关：Docker 镜像内置原生 ONNX Runtime 就只走原生、模型下载也不再拉 onnxruntime-web；桌面 CLI 没有原生引擎，只走 Chrome WebGPU）
- `VIVAT_EMBED_EP` / `VIVAT_EMBED_EP_OPTIONS`（变体默认值写在 `/opt/vivat/ort/embed.conf`）：
  - `cuda` 变体：`CUDAExecutionProvider` + `device_id=0`
  - `openvino` 变体：`OpenVINOPlugin` + `device=AUTO`（可选 `GPU` / `CPU` / `GPU.0`；`load_config=...` 或 `VIVAT_EMBED_OV_LOAD_CONFIG` 传 OpenVINO 属性 JSON，如 `{"CPU":{"INFERENCE_PRECISION_HINT":"f32"}}`）
- `VIVAT_EMBED_VISION_EP` / `VIVAT_EMBED_TEXT_EP`（单独覆盖某一塔的 EP；例如 `VIVAT_EMBED_TEXT_EP=OpenVINOPlugin` 让文本塔也上 OpenVINO，但注意 OpenVINO 2026 的 q4 文本模型数值与 ORT 有偏差，不推荐）
- `VIVAT_EMBED_THREADS`、`VIVAT_ORT_LIB` / `VIVAT_ORT_LIB_DIR`、`VIVAT_EMBED_PLUGIN`

> OpenVINO 说明：旧的 built-in OpenVINO EP（`onnxruntime-openvino` 1.24.1）已被官方弃用且视觉塔输出形状错误；官方的独立插件 EP（`onnxruntime-ep-openvino` 1.9.0）视觉塔结果正确（cosine 1.0），但 OpenVINO 2026.x 跑本模型 q4 文本塔的数值与 ORT CPU 偏差较大（cosine ~0.83），所以 openvino 变体默认**视觉塔 OpenVINO、文本塔 CPU**；文本塔在 CPU 上本身只要 30–50ms/条，核显主要用来加速图片 embedding。

速度参考（容器 `--cpus=4`，i7-10700）：原生 CPU query ~27ms、文档 ~45ms/条；RTX 4090 的 CUDA 变体 query ~8ms、单图 ~60ms（warm，首次含 CUDA kernel 初始化约 0.5s）；CPU 单图 ~4–5s（视觉塔较重，建议让 `vivat embed index` 后台跑）。常驻 `vivat serve` 里模型/tokenizer 只加载一次。

## 升级

```bash
git pull && docker compose up -d --build
```

数据在命名卷 `vivat-home` 中，重建容器不丢；`vivat --version` 可用 `--build-arg VIVAT_VERSION=<semver>` 写入。
