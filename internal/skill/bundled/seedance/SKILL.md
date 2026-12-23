---
name: seedance
description: Seedance video generation (Ark protocols volcengine-ark-seedance / volcengine-ark-seedance-25) — text/image/video/audio refs with roles (first_frame, last_frame, reference_*), aspect ratio, resolution, duration, generate_audio, Seedance 2.5 omni-reference options and limits.
whenToUse: before vivat_generate capability=video with a Seedance model (protocols volcengine-ark-seedance / volcengine-ark-seedance-25)
appliesTo:
  protocols: volcengine-ark-seedance, volcengine-ark-seedance-25, volcengine-ark-video
  capabilities: video
---

# Seedance 视频生成

工具：`vivat_generate`（capability `video`）。两套协议：`volcengine-ark-seedance`（通用 Seedance，provider `volcengine-ark-video`）与 `volcengine-ark-seedance-25`（Seedance 2.5，全模态输入）。

## 通用用法（两者都适用）

- **首/尾帧**：`first_frame_ref` / `last_frame_ref`（或 `image_refs` 加 role 前缀 `first_frame=asset:<id>`、`last_frame=asset:<id>`）。
- **参考图 / 视频 / 音频**：`image_refs`（`reference_image=`）、`video_refs`（`reference_video`）、`audio_refs`（`reference_audio` / `reference_voice`）。
- 输出控制：`aspect_ratio`（1.x 默认 16:9；2.5 默认 `adaptive`）、`resolution`（默认 `720p`；2.5 支持 480p/720p/1080p）、`duration`（秒；2.5 省略=由模型选，显式 4–30 秒；1.x <0 时默认 5 秒）、`generate_audio`（三态：省略交给上游默认=开；`false` 显式关）、`watermark`。
- 长任务：传 `background: true` 拿 job id，再用 `vivat_task` action `wait` / `show` 跟进；不要因客户端超时而重复提交（配 `idempotency_key`）。

## 协议特有

- `volcengine-ark-seedance`（通用）：`provider_options: {"volcengine-ark-video": {"seed": 42, "camera_fixed": true, ...}}`。
- `volcengine-ark-seedance-25`：全模态参考，**允许单独传参考音频**；扩展参数位于 `provider_options: {"volcengine-ark-seedance-25": {...}}`：
  - `omni_reference_task_type`: `auto` | `reference` | `edit` | `extend`
  - `output_format`: `mp4` | `mov`
  - `return_last_frame`: 返回尾帧
  - `draft` / `priority` / `execution_expires_after` / `safety_identifier`
  - **首尾帧与全模态参考互斥**；只接受文档声明的扩展字段（不提供任意请求体覆盖）。

## 注意

- 参考媒体传输（inline/url/upload）与是否需要公网 URL 以 `vivat_models` 的 `mediaTransports` / `limitations` 为准；缺对象存储时不要传本地参考视频。
- 先把每句要求写进 `prompt`（镜头、主体动作、运镜、光线、风格、时长节奏），不要写字段名/模型名。
- 输出视频/尾帧/音频都会入库为 asset，后续用 `asset:<id>` 引用。
