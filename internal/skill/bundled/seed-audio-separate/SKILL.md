---
name: seed-audio-separate
description: Seed Audio 1.5 audio separation (Ark protocol volcengine-ark-audio-separate, capability audio) — split one recording into up to 6 tracks (speaker/sfx/bgm/composite) with a prompt describing each track.
whenToUse: before vivat_generate capability=audio with a separation model (protocol volcengine-ark-audio-separate)
appliesTo:
  protocols: volcengine-ark-audio-separate
  capabilities: audio
---

# Seed Audio 1.5 音频分轨（audio separation）

工具：`vivat_generate`（capability `audio`）。把一段已有录音拆成最多 6 条音轨（`speaker` / `sfx` / `bgm` / `composite`）；与音频生成是两个独立任务。

## 用法

- 输入恰好 1 段音频：`audio_refs: ["asset:<audio>"]`（wav/mp3，2–360 秒，≤90MB）。
- `prompt` 说明要拆成哪些轨（≤10000 字符），例如「从原音频分出两条音轨：①说过「…」的说话人的全部人声；②其他说话人的全部人声」。
- 可选 `provider_options.volcengine-ark-audio-separate.*`：`output_format`（mp3 默认 | wav）、`sample_rate`（8000–48000）。
- 返回按顺序下载为多个 audio 资产（`response.content.audios[]` 每条一个资产）。

## 提示词要点

- 每轨一个目标；先说保留什么，再说排除什么。
- 用人声可听特征（性别/年龄/音色/台词）而不是穿着位置描述说话人。
- 同一说话人的说话/喊叫/电话音放同一轨；纯器乐背景配乐不含演唱——要含演唱需写明。
