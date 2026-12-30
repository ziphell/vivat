---
name: happywan
description: HappyWan 全能参考视频生成（DashScope 官方 dashscope-happywan-video 与 vivat 网关 vivat-api-dashscope-happywan-video）— 文生/首尾帧/参考/编辑/延长任务模式、参考素材槽位、限制与计费口径。
whenToUse: before vivat_generate capability=video with a HappyWan model (protocols dashscope-happywan-video / vivat-api-dashscope-happywan-video)
appliesTo:
  protocols: dashscope-happywan-video, vivat-api-dashscope-happywan-video
  capabilities: video
---

# HappyWan 视频生成

工具：`vivat_generate`（capability `video`）或 CLI `vivat gen video`。两套协议：

| 协议 | 适用 | 模型 |
|---|---|---|
| `dashscope-happywan-video` | 官方百炼业务空间专属域名（`https://{WorkspaceId}.{region}.maas.aliyuncs.com`） | `happywan`（标准版）、`happywan-prime` / `happywan-prime-us`（支持 4K / HDR） |
| `vivat-api-dashscope-happywan-video` | vivat 网关 `/v1/videos` | `dashscope/happywan`、`dashscope/happywan-prime`、`dashscope/happywan-prime-us` |

先看 `vivat_models` 中该模型的 `modes` / `defaultMode` / `referenceLimits` / `slotNaming` / `limitations`：任务模式的 preset、约束和可用模式以模型条目为准。

## 任务模式（`mode` / CLI `--mode`）

| 模式 | 用途 | preset / 约束 |
|---|---|---|
| `generate`（默认） | 文生视频；首帧 / 尾帧 / 首尾帧图生视频 | 不传 `reference_task_type`（上游默认 `auto`）；文生/图生任务的 `reference_task_type` 必须为 `auto` |
| `reference` | 参考图 / 视频 / 音频生成 | 设 `reference_task_type=reference`；提示词用 `图1` / `视频1` / `音频1` 指代槽位 |
| `edit` | 视频编辑 | 设 `reference_task_type=edit`、`duration=-1`、`aspectRatio=adaptive`；**必须提供 `reference_video`**；ratio 必须 `adaptive`、duration 必须 `-1` |
| `extend` | 视频延长 | 设 `reference_task_type=extend`、`aspectRatio=adaptive`；**仅接受 `reference_video`**（不能混入图片/音频），ratio 必须 `adaptive` |

```bash
# 参考生视频
vivat gen video --provider hw --model happywan --mode reference \
  --prompt "图1中的人物走进视频1的场景，音频1作为背景音乐" \
  --ref image=a.png --video-ref b.mp4 --audio-ref c.mp3 --json

# 视频编辑（ratio 自动 adaptive、duration 自动 -1）
vivat gen video --provider hw --model happywan --mode edit \
  --video-ref input.mp4 --prompt "把招牌文字改成 OPEN" --json

# 视频延长（duration 为延长片段时长）
vivat gen video --provider hw --model happywan --mode extend \
  --video-ref input.mp4 --prompt "镜头继续向前推进" --duration 5 --json
```

MCP 调用时传 `mode: "edit"` 等，媒体用 `image_refs` / `video_refs` / `audio_refs`（或 `first_frame_ref` / `last_frame_ref`）。

## 输入与输出约束

- **素材组合**：
  - 首帧/尾帧（`first_frame` / `last_frame`，各最多 1）与参考图/视频/音频互斥，不能同时出现。
  - 参考素材上限：50 张图片、10 段视频、10 段音频；参考视频/音频总时长各 ≤45 秒。
- **画面与时长**：`aspect_ratio` 支持 `adaptive / 21:9 / 16:9 / 4:3 / 1:1 / 3:4 / 9:16 / UHD / DCI`（默认 `adaptive`）；`resolution` 为 `480P / 720P / 1080P（默认）/ 4K`；`duration` 为 2–45 秒整数或 `-1`（智能时长，默认）；`edit` 必须 `-1`，`extend` 用具体秒数表示延长片段时长。
- **4K / HDR**：4K 仅 `happywan-prime` / `happywan-prime-us` 支持；`UHD` / `DCI` 仅 `resolution=4K` 可用；图生视频（首尾帧）不支持 `UHD` / `DCI`；`dynamic_range=hdr` 仅 4K。
- **格式与水印**：`output_format` 为 `mp4` / `mov`；4K + `mov` 且未开 `watermark` 时输出 12 bit ProRes 4444，`watermark=true` 会重新编码为 H.265；`audio` 默认 true（开关不影响价格）；`return_last_frame` 返回尾帧 JPEG（作为图片结果）。
- **扩展参数**：`provider_options` 的命名空间为当前协议的 provider id（`dashscope-happywan-video` 或 `vivat-api-dashscope-happywan-video`），支持 `reference_task_type`、`dynamic_range`、`output_format`、`return_last_frame`、`audio`、`watermark`、`media`。不要传未声明的任意请求体字段。
- **媒体传输**：HappyWan 协议要求公网可访问的媒体 URL（`vivat_models` 的 `mediaTransports` / `limitations` 为准）；本地参考视频需要先上传到对象存储或公网 URL。
- **长任务**：传 `background: true`（CLI `--background`）拿 job id，再用 `vivat_task` action `wait` / `show` 跟进；不要重复提交。

## 计费与 usage

- HappyWan 按秒计费，官方账单时长为**输入参考视频时长 + 输出视频时长**，任务响应 `usage.duration` 即该总时长；网关结算以 `usage.duration` 为准。
- 本地 `vivat gen` 估价：`edit` 模式在输入视频时长已知时按输入时长预测输出段（总时长约 2×输入）；其余模式按 `duration` + 参考视频时长估算。客户端 `reference_video_duration` 仅用于估价/预授权，不是结算依据。
