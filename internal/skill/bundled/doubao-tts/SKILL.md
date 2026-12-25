---
name: doubao-tts
description: Doubao TTS 2.0 / 3.0 (protocols doubao-voice-tts-2-0 / -2-0-async / -3-0, capability audio) — preset voices via extra.audioVoice, voices catalog families, subtitles output.
whenToUse: before vivat_generate capability=audio with a Doubao TTS model (protocols doubao-voice-tts-2-0 / -2-0-async / -3-0)
appliesTo:
  protocols: doubao-voice-tts-2-0, doubao-voice-tts-2-0-async, doubao-voice-tts-3-0
  capabilities: audio
---

# 豆包语音合成（Doubao TTS）

工具：`vivat_generate`（capability `audio`），纯文字转语音（TTS）。与 Seed Audio 1.5 的「提示词驱动音频生成」不同。

朗读类通用写法见 `audio-prompt`（prompt 只写要念的文稿，不写场景/情绪说明）；本 skill 只讲豆包方言（音色、资源、字幕）。

## 用法

- `prompt` 写要朗读的文本；音色通过 `extra: {"audioVoice": "<voice_id>"}` 指定（CLI `--extra audioVoice=...`）。
- 预置音色：`vivat_voices --family tts-2.0`（豆包 TTS 2.0，466 个，也包含 Seed Audio 1.5 的 `speaker://` 预置音色）或 `vivat_voices --family tts-3.0`（3.0，69 个 `multi_*_v3_uranus_bigtts`）；MCP 工具 `vivat_voices`（`family` / `search`）同源。克隆/自定义 voice id 也可用，不在目录里。
- 2.0 资源 `seed-tts-2.0`；3.0 模型 `doubao-seed-tts-3.0`，`audioVoice` 映射到路径 `{voice_id}`。
- 字幕：两个协议默认开启字幕（2.0 句子级 word timings；3.0 alignment events），生成时同时存一个句级 SRT 资产；传 `extra: {"audioSubtitle": false}`（CLI `--extra audioSubtitle=false`）关闭。已知未接：`doubao-voice-tts-2-0-async` 的时间戳与 `minimax-tts` 的 `subtitle_enable`。
- 模型 identity 用 `<provider>://<model>`（如 `dou2://seed-tts-2.0`、`dou3://doubao-seed-tts-3.0`），先用 `vivat_models` 确认已配置的 ref。

## 常见错误

- 把 voice 写进 `provider_options`（TTS 用 `extra.audioVoice`；Seed Audio 1.5 才用 `provider_options.volcengine-ark-audio.voice`）。
- 用了不存在的音色 id：先从 `vivat_voices` 查；自定义音色需对应账号已注册。
