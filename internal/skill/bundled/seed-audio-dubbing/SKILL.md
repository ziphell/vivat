---
name: seed-audio-dubbing
description: Seed Audio 1.5 video dubbing (Ark protocol volcengine-ark-video-dubbing, capability video) — target_language, custom SRT dubbing, glossaries, public-URL requirement and outputs.
whenToUse: before vivat_generate capability=video with a dubbing model (protocol volcengine-ark-video-dubbing)
requires: public-url
appliesTo:
  protocols: volcengine-ark-video-dubbing
  capabilities: video
---

# Seed Audio 1.5 视频翻配（video dubbing）

工具：`vivat_generate`（capability `video`）。输入 1 段视频，返回翻配后的视频、配音音频与字幕（同步任务，vivat 立即入库为资产）。

## 用法

- **自动翻译配音**（默认）：`video_refs: ["asset:<video>"]` + `provider_options: {"volcengine-ark-video-dubbing": {"target_language": "en"}}`。
- **按目标语言字幕配音**：再加 `srt_refs: ["asset:<srt>"]`（或本地 SRT / 公网 URL）；模型跳过翻译，严格按字幕文本与时间轴配音。字幕要求 UTF-8 SRT、时间轴递增不重叠、单句 ≤15 秒。
- `target_language` 必填：zh / en / ja / ko / de / fr / pt-BR / th / id / vi / ms / fil / it / ru / nl / pl / tr / sv / es-ES / es-MX / ar / pt-PT / fi / da / no / cs / hu / el / ro / hi。
- 可选 `provider_options.volcengine-ark-video-dubbing.*`：`dialogue_enhancement`（off|low|medium|high）、`glossaries`（≤20 条 `[{source,target}]`，与自定义字幕互斥）、`include`（默认 `["video_url","subtitles.srt","subtitles_source.srt"]`）、`output_format`。
- 水印：顶层 `--watermark`（MCP `watermark: true`）开启（音频结尾加节奏标识，默认关）。

## 前提与限制

- **公网 URL**：vivat 的 `mediaTransports.video/subtitle = url`。本地视频与本地 SRT 需要对象存储物化（`storage.oss`），否则会失败；也可以直接传 http(s) URL。缺对象存储时先执行 `vivat config set storage.oss...`，或改用 `vivat_asset` action `url` 拿到公网链接。
- 不接受 `prompt`、`image_refs`、`audio_refs`（传了会被拒绝）。
- 传了自定义字幕（`srt_refs`）后不再返回字幕文件；与 `glossaries` 互斥；`audio_config`（语速/音量/音高）不支持。
- 产出入库：翻配视频、配音音频、译文 SRT（及原文 SRT，若请求）。
