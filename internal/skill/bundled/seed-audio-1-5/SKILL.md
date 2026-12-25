---
name: seed-audio-1-5
description: Seed Audio 1.5 (Ark doubao-seed-audio-1-5) dialect by scenario — T2A music/voice/sfx, TA2A reference audio or preset voice, TI2A reference image, video_ref multimodal audio; @音频N references, time codes, voices, parameters and limits (prompt writing: see audio-prompt).
whenToUse: before vivat_generate capability=audio with a Seed Audio 1.5 model (protocol volcengine-ark-audio)
appliesTo:
  protocols: volcengine-ark-audio
  models: doubao-seed-audio-1-5*, volcengine/doubao-seed-audio-1-5*
  capabilities: audio
---

# Seed Audio 1.5 — 方言与场景用法

工具：`vivat_generate`（capability `audio`）。一句话 = 一段音频：每一句台词都要写进 `prompt`，同时写清说话人、语气、音乐、音效与环境声。

**提示词写法先读 `audio-prompt`（所有 audio 模型共用的通用规范）**；本 skill 只讲 Seed Audio 1.5 的方言（模式判定、`@音频N`、音色、时间码、参数、上限）。

## 方言

- **引用**：参考音频/预置音色在 prompt 里按传入顺序写作 `@音频1`…`@音频6`（预置音色 `speaker://<id>` 与自有音色 `file://<file>` 也算一段，占 `@音频N` 的位置）；多角色在 prompt 开头说明各角色用哪一段。
- **时间码**：prompt 里可用 `[起始秒:结束秒]`（如 `[2.7s:5.7s]`，紧邻对应台词/音效）编排人声、音效与配乐的时机；总时长可直接写在 prompt（如「时长约 20 秒」），单次上限 6 分钟（360s）。
- **声音层**：纯音乐写清乐器/风格/结构/时长；有对白时配乐写「低于人声 / 对白时减弱」，不写「无人声」（写「无歌词、无演唱的纯器乐配乐」）。

## 场景速查（按传入参数自动选择模式）

| 场景 | 传参 | 要点 |
|---|---|---|
| T2A 文生音频 | 只传 `prompt` | 旁白 / 对白 / 有声书 / 纯音乐 / 音效 / 混合混音 |
| TA2A 参考音频 / 预置音色 | `prompt` + `audio_refs`（或 `provider_options` 的 voice） | 参考音频 2–30s wav/mp3、≤15MB；最多 6 段且总时长 ≤180s，提示词里按顺序用 `@音频1`… 引用。预置音色：`provider_options: {"volcengine-ark-audio": {"voice": "<voice_id>"}}`（等价 `speaker://<voice_id>`，算 `@音频1`；voice id 来自 `vivat_voices --family tts-2.0`）。自定义音色：`voice_url: file://<FILE_ID>`（Files API purpose=voice）。 |
| TI2A 参考图 | `prompt` + `image_refs`（1 张 ≤10MB） | 按图里人物的音色说话；**不能与参考音频/预置音色混用**。 |
| video_ref 多模态参考生音频 | `prompt` + `video_refs`（可选音频） | 参考视频会带来视频产物：`include` 默认变成 `["video_url","subtitles.srt"]`，返回视频 + SRT 资产。参考视频必须是公网 URL（本地/资产视频需配置 `storage.oss` 物化，否则直接传 http(s) URL）。参考视频原声会被复现：先传 `mute_video_refs: true`（或 `vivat video mute` 预处理）。输入组合：文本 / 文本+音频 / 文本+图片 / 文本+视频 / 文本+音频+视频。 |

## 参数（`provider_options: {"volcengine-ark-audio": {...}}`，CLI 为 `--opt volcengine-ark-audio.<key>=`）

- `output_format`: `mp3`（默认）| `wav`
- `sample_rate`: 8000 / 16000 / 24000 / 32000 / 44100 / 48000
- `speech_rate`（语速）: -50…100；`loudness_rate`（音量）: -50…100；`pitch_rate`（音高，半音）: -12…12
- `include`: 默认 `["subtitles.srt"]`（会存句级 SRT 资产）；带参考视频时默认 `["video_url","subtitles.srt"]`；传 `[]` 关闭字幕请求。
- 水印：顶层 `--watermark`（MCP `watermark: true`）开启（音频结尾加节奏标识，默认关）；不是 `provider_options` 键。

## 限制与常见错误

- `prompt` ≤ 10000 字符；单条音频 ≤ 6 分钟；`watermark` 默认 false，`--watermark` 可开启。
- 本协议常见错误：参考图与参考音频/音色混用；本地视频未配置对象存储就做 video_ref；参考视频原声没 muted（先 `mute_video_refs: true` 或 `vivat video mute`）；以为 `audio_refs` 是“输入音频生成”，实际是**参考音色**（要按原录音分轨请用 `seed-audio-separate`）。通用写法与常见错误见 `audio-prompt`。
- 相关：分轨 → `seed-audio-separate`；视频翻配 → `seed-audio-dubbing`；纯 TTS → `doubao-tts`。协议完整参考：`vivat protocol show volcengine-ark-audio`。
