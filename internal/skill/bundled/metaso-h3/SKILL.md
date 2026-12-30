---
name: metaso-h3
description: METASO MiniMax-H3 协议族（视频生成、Context IR 提示词增强、768P→2K 再生成、H3-Image）— provider 配置、参数与 role/ratio/duration 约束、异步任务、usage 与计费口径。
whenToUse: before vivat_generate with a configured provider using protocol metaso-h3 / metaso-h3-context-ir / metaso-h3-regeneration / metaso-h3-image
appliesTo:
  protocols: metaso-h3, metaso-h3-context-ir, metaso-h3-regeneration, metaso-h3-image
  capabilities: video, text, image
---

# METASO MiniMax-H3（秘塔新版协议）

工具：`vivat_generate`（CLI `vivat gen`）。四个独立 provider 协议共用同一把 API Key，Base URL 为 `https://metaso.cn`：

| 能力 | 建议协议 | 模型 | 用途 |
|---|---|---|---|
| video | `metaso-h3` | `MiniMax-H3` | 文生视频 / 首尾帧图生 / 多模态参考 / 首尾帧+参考图混用 |
| text | `metaso-h3-context-ir` | `MiniMax-H3` | 异步提示词增强，结果在 `task.content.prompt` |
| video | `metaso-h3-regeneration` | `MiniMax-H3` | 768P→2K 超清再生成 |
| image | `metaso-h3-image` | `MiniMax-H3-Image` | 文生图 / 多图参考编辑 |

## 配置

```bash
vivat provider add metaso --protocol metaso-h3 --key-env METASO_API_KEY --model MiniMax-H3
# 其他能力单独配 provider（protocol 必须对应）：
vivat provider add metaso-ir --protocol metaso-h3-context-ir --key-env METASO_API_KEY --model MiniMax-H3
vivat provider add metaso-regen --protocol metaso-h3-regeneration --key-env METASO_API_KEY --model MiniMax-H3
vivat provider add metaso-img --protocol metaso-h3-image --key-env METASO_API_KEY --model MiniMax-H3-Image
```

先调用 `vivat models list --json` 确认 `<provider>://<model>`、`protocolParams`、`referenceLimits` 和 `usageSkills`；参数细节也可随时看 `vivat protocol show <protocol-id>`。

## 视频生成（`metaso-h3`）

```bash
vivat gen video --provider metaso --model MiniMax-H3 \
  --prompt "一只狐狸在雪夜森林里寻找发光的灯笼" \
  --duration 5 --resolution 1080p --aspect-ratio 16:9 --json
```

- 画面比例：`adaptive | 21:9 | 16:9 | 4:3 | 1:1 | 3:4 | 9:16`；纯文生视频不能用 `adaptive`。
- 首尾帧 / 参考素材：
  - 首帧/尾帧：`--first-frame asset:<id>` / `--last-frame asset:<id>`（或 `--ref first_frame=...` / `--ref last_frame=...`）
  - 参考图：`--ref asset:<id>`（默认 role `reference_image`），最多 9 张
  - 参考视频：`--video-ref asset:<id>`（默认 `reference_video`），最多 3 段且总时长 ≤15 秒
  - 参考音频：`--audio-ref asset:<id>`（默认 `reference_audio`），最多 3 段且总时长 ≤15 秒
  - 首尾帧可与参考图混用，但**首尾帧不可与参考视频/参考音频混用**；尾帧必须同时给首帧。
- 输出控制：
  - `--resolution`：`480p | 768P | 1080p | 2K`（大小写自动归一，默认 768P）；当前接入临时限制时长 4–15 秒（规避超过 15 秒的翻倍计费，2K 同样最长 15 秒）
  - `--generate-audio` 三态：省略用上游默认（true）；`--no-generate-audio` 交付无音轨 MP4，不影响计费
  - `--watermark` 映射 `aigc_watermark`（默认 false）
- 扩展参数（CLI 用 `--opt metaso-h3.<key>=<value>`，MCP 用 `provider_options: {"metaso-h3": {...}}`）：
  - `fast_mode`: 优先通道（按优先通道单价计费）
  - `context_ir_enabled`: 是否启用 Context IR 提示词增强（协议层默认 false，覆盖控制台开关；传 true 开启）
  - `generate_tail_frame`: 完成后额外提取尾帧 JPEG（开启后轮询响应返回尾帧图并保存为图片资产）
  - `callback_url`: 仅当有能处理首次 `challenge` 握手的公网接收端时使用；否则让 CLI/MCP 正常轮询
- 异步/长任务：默认等待完成；用 `--background` 拿 job id 后 `vivat task wait job_<id>` / `vivat task resume`，不要重复提交。

## Context IR 提示词增强（`metaso-h3-context-ir`）

```bash
vivat gen text --provider metaso-ir --model MiniMax-H3 \
  --prompt "原始分镜提示词" --duration 5 --aspect-ratio 16:9 --json
```

- 支持与视频相同的 `images / videos / audios` 参考素材和 role；不要传 resolution / fast_mode；目标时长当前限制 4–15 秒。
- 返回增强后的文本；再生成视频时协议层默认 `context_ir_enabled=false`（不重复增强；需要生成侧再增强时传 `--opt metaso-h3.context_ir_enabled=true`）。

## 768P→2K 再生成（`metaso-h3-regeneration`）

```bash
# 方式一：按原任务 ID
vivat gen video --provider metaso-regen --model MiniMax-H3 \
  --opt metaso-h3-regeneration.source_task_id=<原768P任务ID> --json

# 方式二：源视频 + 原提示词/原素材（源视频 role=base_video，唯一）
vivat gen video --provider metaso-regen --model MiniMax-H3 \
  --prompt "<原任务最终提示词>" --video-ref asset:<源768P视频> --json
```

- 源视频必须为 768P、带音轨、24fps、宽高可被 32 整除、4–15 秒；无音轨视频不可再生成。
- `source_task_id` 与 `content` 二选一；使用 `source_task_id` 时不要同时传提示词/素材。
- 固定输出 2K；参考视频默认 role 为 `base_video`，原参考视频请显式指定 `reference_video`。

## H3-Image（`metaso-h3-image`）

```bash
vivat gen image --provider metaso-img --model MiniMax-H3-Image \
  --prompt "一只黄色纸船漂浮在湖面上" --ref asset:<参考图> \
  --opt metaso-h3-image.size=2720x1536 \
  --opt metaso-h3-image.output_format=png \
  --opt metaso-h3-image.output_compression=95 \
  --opt metaso-h3-image.enhance_prompt=true --json
```

- 最多 3 张参考图；`size` 为 `宽x高` 像素（总像素 655,360–20,000,000，比例 1:3–3:1，默认 2560x1440）；`output_format` 支持 jpeg/png/webp；`output_compression` 0–100；`enhance_prompt` 协议层默认 false（默认关闭提示词增强，传 true 开启；上游默认 true）。
- 生成结果 `file_id` 可作为 `mm_file://<file_id>` 直接复用，但通常直接传库内 `asset:<id>` 更简单。

## 计费与 usage 口径

- 轮询结果 `task.usage` 会原样记录：`total_seconds`、`input_seconds`、`output_seconds`、`input_image_count`、`input_audio_seconds`。
- 参考视频按 `input_seconds`、输出视频按 `output_seconds` 计费；输入图按 `input_image_count` 计费（前 5 张免费）。由于上游超过 15 秒的翻倍计费口径尚不明确，当前接入对输出时长与 Context IR 目标时长临时上限 15 秒（规避翻倍计算）。
- Context IR 按次计费；2K 再生成按秒计费。先用 `--dry-run` 看计划请求；本地成本/估价用 `vivat price` 价格包配置。
