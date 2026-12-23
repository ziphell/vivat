---
name: seedream
description: Seedream image generation/edit (Ark protocol volcengine-ark-seedream) — prompt, reference images, aspect ratio/size mapping, count, provider_options (seed, watermark, sequential generation, layer decomposition).
whenToUse: before vivat_generate capability=image with a Seedream model (protocol volcengine-ark-seedream)
appliesTo:
  protocols: volcengine-ark-seedream, volcengine-ark-image
  capabilities: image
---

# Seedream 图片生成 / 编辑

工具：`vivat_generate`（capability `image`）。文本生成图片，或带参考图编辑。

## 用法

- 文生图：`prompt` 必填；`aspect_ratio` 传比例（`1:1`、`4:3`、`3:4`、`16:9`、`9:16`、`3:2`、`2:3`、`21:9`）或显式尺寸（如 `2048x2048`），`auto` 由协议按默认 2k 处理。
- 参考图 / 编辑：`image_refs: ["asset:<id>"]`（可多张；单张作 `image`，多张作数组）。
- 输出数量：`count`（MCP）/ `--count`（CLI）。
- 分辨率/质量：`resolution`（如 `2K`/`1K`）、`quality`（协议支持时）。
- 模型特有选项走 `provider_options: {"volcengine-ark-image": {...}}`（CLI `--opt volcengine-ark-image.<key>=`）：
  - `seed`（可复现采样）、`watermark`（默认 false）、`response_format`；
  - 连续出图：`sequential_image_generation` + `sequential_image_generation_options`；
  - 图层拆分：`layer_decomposition: true` + `layer_size`（如 `2k`，也可用 `layer_size` 控制尺寸；`--opt volcengine-ark-image.layer_decomposition=true`）。

## 注意

- `prompt` 建议写清主体、风格、构图、光线与画幅；不要写字段名/模型名。
- 先 `vivat_models` 确认模型 id 与 `protocolParams`（具体 provider_options 键以目录/`vivat protocol show volcengine-ark-seedream` 为准）。
- 返回结果全部入库为 asset；后续引用用 `asset:<id>`。
