## 0.2.9 (2027-01-02)

- **移除本地抠图模型（BiRefNet-lite/WASM）**：本地抠图运行时内存占用高，删除 `internal/matting` 的本地模型下载/队列/ONNX 推理与 `vivat cutout install|models|remove` 本地模型管理，移除本地磁盘 `$VIVAT_HOME/models/matting` 相关状态展示和 WebUI 本地模型项。`vivat image cutout` / `vivat cutout` 保留为在线抠图入口，解析已配置的 `action=cutout` 处理 provider（如 `vivat-api-toolkit-cutout`）；纯色背景可使用时间线绿幕抠像（`set_effect key`）。同步移除暖渲染 daemon 的 `cutout_local` 操作与 MCP `vivat_models target=cutout` 本地模型管理。

## 0.2.8 (2027-01-02)

- **Toolkit 云端媒体工具重命名与估价/文件元数据完善**：`vivat-api-cloud-*` 统一改名为 `vivat-api-toolkit-*`，模型 ID 为 `vivat/toolkit-*`；支持 Toolkit 图像增强/抠图、视频增强/抠像/人声分离/视频深度。估价与 `--dry-run` 改为 best-effort：支持直接传 `vivat_file://<file_id>` 并从 Files API 读取服务端 probe 元数据（宽高/时长），服务端元数据优先于前端 hint；无法满足估价公式时不显示数值估价，不在代码层静默推断默认值（默认档必须在 `estimateTiers`/协议中显式声明）。`estimateTiers` 的 selector 支持输入分辨率/帧率等派生字段（如 `input_resolution`），并补齐 Toolkit 视频/音频工具的 estimate mode。

- **CLI 暖渲染守护进程全覆盖（ADR 0043）**：`browser shot`、`timeline analyze`、生成音频裁剪/参考视频静音、`vindex` 视频抽帧索引、`timeline.ApplyServices` 音频响度等项目先走暖渲染 daemon（`renderhost.Try*` / 包级 hook），daemon 不可用时才回退进程内 `render.New()`；新增跨进程 spawn lock 避免并发启动多个 daemon，`TryRecordingFrames` 将 `OutDir` 转为绝对路径，并加 `TestWarmRenderCoverage` 守卫防止新的直连渲染回退。

## 0.2.7 (2027-01-01)

- **第三方中转/聚合协议插件迁出 CLI**：38 个非原厂、非兼容类协议插件（a6api、agnes、atlascloud、autodl-comfyui、cangyuan/kacang Midjourney、cheaperinference、coolhs-wan3-relay、dola-pool、fal/pika-via-fal、fireworks/groq/together/siliconflow/nvidia-nim/openrouter/runcrate/uberllm chat、image-tools/wavespeed-image-edit、km-kemei、lxmone、maxforai、metaso-h3、muse2api、novita、qianwenai-maas、replicate、rolldek、runninghub、wenew-h3 等）及其测试从 CLI 内置清单和 `plugin-packages` 移除，源码迁入 vivat-maas 内部 `protocol/` 归档（不对外暴露，后续需要时通过 vivat-api 上游接入）；CLI 仅保留原厂协议、兼容类标准协议与本地自托管协议。同步移除内置 metaso-h3 skill 与旧示例。

## 0.2.6 (2027-01-01)

- **Toolkit 媒体工具统一中性命名并清理旧插件**：移除内置 `volcengine-mediakit-*` 插件包、旧 `mediakit-upload` 上传流程与相关测试；Toolkit 媒体处理统一通过 `vivat-api-toolkit-*` provider 接入（`vivat-api-toolkit-image-enhance` / `vivat-api-toolkit-cutout` / `vivat-api-toolkit-video-enhance` / `vivat-api-toolkit-video-matte` / `vivat-api-toolkit-separate-voice` / `vivat-api-toolkit-video-depth`），模型 ID 使用 `vivat/toolkit-*`，不再暴露第三方品牌；vivat-api 文档、skill 与 Settings 文案同步更新。

## 0.2.5 (2026-12-30)

- **vivat-api 图像工具：画质增强 / 背景移除**：`internal/manifests/vivat-api` 新增 provider `vivat-api-volcengine-mediakit-enhance-image`（`POST /api/tools/volc-enhance-image/invoke`）与 `vivat-api-volcengine-mediakit-remove-image-background`（`POST /api/tools/volc-remove-image-background/invoke`），经 vivat-api 调用 MediaKit 工具；`kind: processing`、`requiresPublicMediaUrls: true`（源图需公网 HTTP(S) URL），响应 `result.image_url` → `images`（ephemeral，落库为图片资产），错误 `success=false`/`error` → failed；支持 tool_version/multiple/target_width/target_height 与 scene/output_format/contour 等参数。新增协议测试。`/api/catalog` 会把这两项工具列为 `kind=tool` 模型条目（`apiModelId` 为 `volcengine/enhance-image` / `volcengine/remove-image-background`，`supportedProtocols` 为 `mediakit:image-enhance` / `mediakit:image-remove-background`），`vivat connect vivat-api` 据此自动映射到上述协议并写入价格快照（按次 0.002 / 0.0005 USD）。
- **视频尾帧图片结果（返回并保存为图片资产）**：
  - `metaso-h3`：`generate_tail_frame=true` 时由轮询响应 `task.content.url` 的同套 `expires`/`signature` 派生 `/last-frame?...` 作为 `images` 结果返回（`resultEphemeral`，宿主下载保存为图片资产；未开启不派生）。
  - `dashscope-happywan-video` / `vivat-api-dashscope-happywan-video`：新增显式参数 `returnLastFrame`（`providerOptions.<id>.return_last_frame`）与响应 `output.last_frame_url`/`last_frame_url` → `images` 映射（4K MOV/ProRes 规则不变）；`vivat-api-minimax-video-v2`：`generate_tail_frame=true` 时映射网关 `last_frame_url`（maas-h3-v2 代理 URL 或 metaso 签名 URL 派生 `/last-frame?...`）→ `images`；`vivat-api-seedance`：`return_last_frame` 响应 `content.last_frame_url` → `images`。
  - 宿主 `gen` 会把结果中的 `Images` 与视频一同下载入库，`outputs` 中分别列为 image（`main`/`variant`）与 video 资产；协议文档、manifest 契约、插件包与测试同步。

- **HappyWan 4K MOV 与水位说明**：`resolution=4K` 且 `output_format=mov` 且 `watermark=false`（协议层默认显式 false）时输出 12 bit 位深 ProRes 4444；设 `watermark=true` 会加水印并重新编码为 H.265（参数描述与协议文档已注明）。
- **WebUI 供应商/模型/工具启停**：`PATCH/PUT /api/providers` 支持 `disabled` 与 `disabledModels`，Settings 页新增供应商级与单个模型/工具级 Enable/Disable 开关（官方 MediaKit 工具协议与 vivat-api 工具协议可本地停用而不删除）；重建内嵌 WebUI。
- **豆包语音合成 3.0 水印映射**：`doubao-voice-tts-3-0`（官方）与 `vivat-api-ark-tts-3-0` 新增 `watermark` 参数 → `watermark.aigc_watermark`，协议层默认显式 `false`，`--watermark` / `request.watermark=true` 时开启；manifest 文档、插件包与测试同步。

## 0.2.4 (2026-12-30)

- **工具协议统一入口（不兼容旧路径）**：`vivat-api` 的 ASR 与 MediaKit 图像工具协议改为 `POST /v1/tools/invoke`（body `{model, input}`，`input` 透传协议字段）；ASR 查询改为 `GET /v1/tools/tasks/{{taskId}}`。旧的 `/api/tools/...` 按工具区分路径已全部移除；`/api/catalog` 中 MediaKit 工具条目 endpoint 同步为 `/v1/tools/invoke`、ASR model endpoint 为 `/v1/tools/invoke` + `GET /v1/tools/tasks/{taskId}`。manifest 文档仅描述 API 行为；CLI 内置 ASR 仍为本地 SenseVoice。
- **协议层默认值统一（提示词增强默认关、水印显式默认 false）**：
  - **提示词增强**：`minimax-image` / `vivat-api-minimax-image` 的 `disable_prompt_enhanced` 协议层默认 `true`（默认关增强，`--opt <id>.disable_prompt_enhanced=false` 开启；`minimax-image` 系关闭增强时必须给「宽x高」像素尺寸或具体 `X:Y` 比例，校验提示已同步）；`vivat-api-minimax-image-v2` / `metaso-h3-image` 的 `enhance_prompt` 协议层默认 `false`（传 `true` 开启）；`vivat-api-minimax-video-v2` / `metaso-h3` 的 `context_ir_enabled` 协议层默认 `false`（显式覆盖 metaso 控制台全局开关，传 `true` 开启；该字段为 metaso H3 扩展，非 MiniMax 官方视频接口字段）；`dashscope-qwen-image` / `qianwenai-maas-image` / `vivat-api-qwen-image` 的 `parameters.prompt_extend` 由写死 `true` 改为可覆盖（默认仍 `true`，`--opt <id>.prompt_extend=false` 开启关闭）。
  - **水印**：原先未显式下发或跟随上游默认的 `dashscope-happywan-video`、`vivat-api-dashscope-happywan-video`、`dashscope-qwen-image`、`qianwenai-maas-image`、`vivat-api-qwen-image`、`minimax-image`、`vivat-api-minimax-image`、`metaso-h3` / `metaso-h3-regeneration`、`vivat-api-minimax-regeneration-v2` 统一改为协议层显式 `false`；`dashscope-happyshrimp-music` 的 `enable_aigc_watermark` 默认由 `true` 改为 `false`（要带水印传 `--opt dashscope-happyshrimp-music.enable_aigc_watermark=true`）；其余支持水印的协议维持默认 `false`（`--watermark` 开启）。
  - 说明：`agnes-video`、`baidu-video`、`fal-queue-video`、`google-gemini-veo` / `vertex-veo`、`kling-video`、`luma-dream-machine`、`newapi-video-generations-v1`、`novita-video`、`openai-videos`、`pika-via-fal`、`pixverse-video`、`replicate-prediction-video`、`rolldek-wan-video`、`runninghub-workflow`、`runway-video`、`seedance-videos-compatible`、`tencent-hunyuan-video`、`vidu-video`、`volcengine-jimeng-video`、`xai-video`、`zhipu-cogvideox` 等 23 个协议参数表声明了 `watermark`，但请求体未映射该字段（`--watermark` 不生效，不发送水印字段），参数元数据与文档已标注 `unsupported`；需要时可通过自定义插件覆盖请求体或后续按上游文档逐个补齐。

- **CLI 不再内嵌 provider catalog.json 模型快照**：删除 `internal/providercatalog` 包、`scripts/provider-catalog/catalog.json` 与 `//go:embed catalog.json`；CLI 只保留一份代码定义的 `vivat-api` 服务商元数据模板（baseUrl / portalUrl / keyGuide），模型列表、协议标记、价格始终从网关 `/api/catalog` 在线获取（`vivat connect` / `vivat price refresh` / `GET /api/provider-catalog`）。同步移除 `vivat price` 的内置 catalog 价格 fallback（价格包来自 connect 快照、`price refresh` 或用户安装）；`vivat doctor` 的 catalog 检查改为报告内置 provider 模板状态。

- **内置插件优先与内置清单更新**：同 id 的本地运行期插件默认不再覆盖内置插件（升级 CLI 时内置清单始终生效；需覆盖时 `vivat plugin add --override-bundled` 写 `.override-bundled` 标记，`vivat plugin list` 显示 `bundledVersion` / `overridesBundled` / `shadowed`）；内置协议清单增至 135 个（`metaso-h3` 系列清单与 bundled skill、`volcengine-mediakit-audio` 等），并同步 `plugin-packages/` 夹具。

- **主机/探测与其它修复**：`internal/host` 请求 URL 规范化与轮询韧性（取消、重试）；`vivat asset add` 探测与 `internal/mediaprobe` 摘要补充；`vivat-api` onboarding 仅保留代码内置服务商元数据模板（模型/价格始终来自网关 `/api/catalog`）。

## 0.2.3 (2026-12-29)

- **新增 `vivat story plausibilityscan`（物理 / 时代 / 逻辑硬伤的 advisory LLM 扫描）**：按 scene 分 unit（上下文带 `expression`、全部场景标题 / `storyTime`、既定事实、场景卡、cast、beat 摘要与 blocks；`--scene <id|beat id>` 可限定单场），输出 finding（`issue: physics|anachronism|logic`，含 quote / reason / confidence），成为 warning issue `plausibility_llm`（独立于确定性 `story check` 运行）；prompt 明确排除类型片/幻想/科幻设定、隐喻与审美问题，不确定即省略；默认 `--min-confidence 0.7`、temperature 0，报告按内容+参数缓存到 `$VIVAT_HOME/cache/story-scan`（`--refresh` 重算）；支持 `--provider/--model/--temperature/--timeout/--json`。CLI 帮助、MCP `vivat_story action=plausibilityscan`（含 toolbox 工具描述）、主 SKILL 与 `story-writing` 技能同步；测试覆盖 story 单元（prompt 内容、过滤、缓存）、CLI 与 MCP 路径。

- **story 实战反馈：payoff 方向、语速默认值、expression meta 与剧作指引**：
  - **payoff 方向修正**：`payoff` 字段写在 setup/foreshadow 节拍上并向前指向 payoff 节拍（方向：setup → payoff）。修正 `story device foreshadow` 的 guidance 文案（原写「payoff 节拍引用 setup 节拍」与实现相反）；`check` 的 `foreshadow_unpaid` / `payoff_missing` / `payoff_before_setup` 报错直接给出正确写法与方向；`story schema` 的 payoff 字段说明与 `story-writing` 技能示例同步（附正反例）。
  - **时长估算默认语速**：`dialogueCps` 默认由 5 调为 4（中文短剧含停顿/反应的语速），`actionCps` 8 / `sceneBaseSeconds` 0 / `shotSeconds` 2 不变；`set_meta` 字段说明与 `story-writing` 技能注明「初稿常超 30%+，可再降到 3–3.5 或加 sceneBaseSeconds」。
  - **`expression` meta（表达确认）**：新增可选脚本字段 `expression`（XML `<script expression="...">`，`set_meta expression`，`vivat story create --expression "…"`），`story show --json` 回显，`story schema` 列出；用于记录「这个故事非讲不可的一句话」（表达 → 形式 → 材料）。
  - **`story-writing` 技能新增 Craft notes（AI 写作通病）**：表达先于形式与材料、人做表达/AI 做形式、场景俗套（便利店/深夜/牛奶/关东煮）、人物名字带时代/家庭质感、道具先服从物理常识、人物欲望独立于主题、形式选型（寓言/科幻/类型片 vs 现实主义）、多种起手式；`add_character.name` / `want` 字段说明同步。Craft notes 按作品契约组织（写实/寓言/类型/荒诞/实验），列出各契约下的合法选择（符号化名字、类型化人物、物理例外、形式/材料起手），`expression` 为可选入口，AI 形式选型作为风险判断，作者意图优先。

- **空文档 check 不再静默通过**：`vivat story check` 对没有任何场景的文档报 `story_empty`（error → `ok: false`、退出码 1），文本输出 `FAIL`，不再给出一份零 issue 的全绿报告；同类空状态一并堵上：`story kernel check` 对无 characters/facts/events 的内核报 `kernel_empty`，`story series check` 对无 episodes 的系列报 `series_empty`（均为 error）。带空场景（有 scene 但无 beats/blocks/summary）仍由原有的 `scene_empty` warning 提示；`story-writing` 技能与主 SKILL.md 同步列出新规则。

- **story 工具面可发现性：机读 op schema + 富帮助 + 错误引导**：
  - 新增 `vivat story schema [--set script|shots|kernel|series|all] [--op <name>] [--json]`（`story ops` 同义）：`script.xml`（`story apply`）、`shots.xml`（`story shots apply`）、`ip.xml`（`story kernel apply`）、`series.xml`（`story series apply`）四套文档的完整 op 词汇表——op 名、一句摘要、字段名/类型（`string|string[]|number|integer|boolean`）/是否必填/枚举/字段说明；`--op` 按单 op 逐行展示，`--json` 输出 `vivat.cli-story-schema@1`（`--set all` 为 `sets` 数组）。
  - `story apply --help`（以及 `story shots|kernel|series apply --help`）不再只列 flag：附带该文档全部 op 的字段摘要行（必填字段标 `*`，枚举写 `{a|b}`），`--help --json` 输出 `vivat.cli-story-apply-help@1`（usage + flags + ops）。
  - 未知 op 报错改为 `unknown op "…" (did you mean "…"?)` + 全部合法 op 列表 + 指引 `vivat story schema --set <set>` / `vivat skill show story-writing`（四套 apply 共用；剧本类 typo 如 `add_charcter` 会提示 `add_character`）。
  - `vivat skill --help` 不再报 `unknown skill subcommand "--help"`（输出完整用法）；新增 `skill ls` 别名；`vivat story --help` / 顶层 `vivat --help` / 主 SKILL.md 与 `story-writing` 技能开头都指向 `story schema`。

- **pricing 估算/成本轨道与媒体探测**：`internal/pricing` / `internal/gen` / CLI 的 estimate / cost 轨道与账单、用量计算更新（支持按价格档 tier 配置币种并参与报价）；`internal/onboard` / `internal/manifests/vivat-api` 及内置协议清单同步（vivat-api、volcengine-ark-audio、dashscope-happywan-video）；新增 `internal/mediaprobe`（图片 / 音频 / 视频扩展元数据探测）与 `internal/timefmt`（CLI 时长参数解析）；`docs/pricing-packs/README.md` 同步。

## 0.2.2 (2026-12-29)

- **默认画面适配改回 `contain`（标准 NLE 行为）**：clip `fit` 默认恢复为 `contain`（等比缩入画布，素材比例不符时留黑边，与 Premiere / Final Cut Pro / DaVinci Resolve / 剪映的 fit-to-frame 默认一致）；`cover`（等比铺满裁切溢出）与 `fill`（拉伸）仍可逐 clip 显式选择（TLML `<clip fit="cover|fill">`、`add_clip` / `set_transform` 的 `fit`、WebUI Inspector）。默认 `contain` 不写盘、不打印 `fit`，`RenderClips` 默认不带 `fit` 字段，只有 `cover` / `fill` 才输出；`timeline check` 的 `clip-letterbox` 警告改为对任何留黑边的 clip（默认或显式 `contain`）且素材与画布比例不符时提示（附黑边像素与改 `fit="cover"` 建议）。`timeline vocabulary` / `docs/tlml-reference.md` / commands.json 同步；合成器 `canvas-compositor.ts`、三个内嵌页面（`timeline-runtime.js` / `timeline-export-page.js` / `timeline-snapshot-page.js`）与 WebUI 预览/Inspector 默认值同步并重建。

## 0.2.1 (2026-12-29)

- **导出修复：随机坏帧 + 素材留黑边**：
  - **随机块状坏帧（P0）**：导出页编码器（`CanvasSource`）与 `getFirstEncodableVideoCodec` 探测都显式传 `hardwareAcceleration: "prefer-software"`（Craft `export-core.ts` 源头修改并重建 `timeline-export-page.js` / `timeline-snapshot-page.js` / `timeline-runtime.js`，保留 `/bundle/` 素材根标记）。根因：Windows headless Edge/Chromium 默认选择 Media Foundation 硬件 H.264 编码器，该编码器本身在本机偶发算错宏块（输入帧正确、码流合法、`ffmpeg` 无解码错误，画面左缘随机 8×8 黑色/垃圾块，每次导出位置不同）。已排除「canvas→VideoFrame 帧生命周期/复写竞态」：把每帧画布先拷贝到独立 `OffscreenCanvas` 再创建 `VideoFrame` 仍 3/3 复现，强制 `prefer-software` 后 3/3 零坏帧；15.5s 竖版短片软件出片约 16s，与硬件同量级。
  - **素材比例不一致留黑边（P1）**：新增 clip 级画面适配 `fit`（`cover` 默认 / `contain` / `fill`），替代原来固定的 contain 缩放：TLML `<clip fit="contain">`（`cover` 为默认、不写盘）、`add_clip` / `set_transform` 的 `fit` 字段、Go `Clip.Fit` 与 `RenderClips` 透传、TLML 解析/打印与 `timeline vocabulary`（`pictureFits` + `commandCatalog` 字段说明）；合成器 `drawPicture`（Craft/Vivat 同源 `canvas-compositor.ts`、三个内嵌页面与 WebUI 预览）按 `cover`（等比放大铺满、裁掉溢出，铺满画面不再有黑边）/ `contain`（等比缩入、黑边）/ `fill`（拉伸）绘制，裁剪窗口同样按 fit 适配；`timeline check` 对显式 `fit="contain"` 且与画布比例不匹配的素材新增 `clip-letterbox` 警告（附黑边像素与改 `cover` 建议）；WebUI NLE Inspector 的 Picture 区新增 `fit` 选择并重建 WebUI dist。

- **gen 任务模式与参考素材发现（CLI 工具面）**：
  - 新增统一 `--mode <auto|generate|reference|edit|extend ...>`（MCP `vivat_generate` 同名 `mode` 参数）：模式只保留一套词汇——manifest/发现面的 `modes` 同时承载请求派生模式（`when`/`estimate`，用于价格档匹配与预估）与用户可选任务模式（`selectable: true`，可带 `preset`/`constraints`；`defaultMode` 指定默认），不再区分 `modes`/`taskModes` 两个近似字段。`--mode` 只接受 `auto` 或 `selectable: true` 的模式；选中后自动填充该模式 `preset`（如 HappyWan `edit` → `reference_task_type=edit` + `duration=-1` + `ratio=adaptive`；`extend` / `reference` → 对应 `reference_task_type` 与 `ratio=adaptive`）；显式传入参数与 preset 冲突时在构建请求前直接报错（如 `--mode edit requires --aspect-ratio adaptive (got 16:9)`）；未知模式或协议无可选模式时报错并列出可用项。`--mode` 进入后台 helper spec、幂等指纹与 dry-run 计划（`plan.mode` + applied notes）。
  - 协议 manifest 扩展：`modes[]` 新增 `selectable` / `preset` / `constraints`（preset 支持 `duration` / `aspectRatio` / `resolution` / `quality` / `generateAudio` / `watermark` / 协议命名空间平铺 `providerOptions` / `extra`）与 `defaultMode`；参考元数据 `referenceLimits` 对齐统一能力契约词汇：`promptMaxChars`、`maxImages/maxVideos/maxAudios`、`maxImageBytes/maxVideoBytes/maxAudioBytes`、`maxVideoDurationSeconds/maxAudioDurationSeconds`、`roleLimits`；另有 `slotNaming`、`referenceRoles`。内置 HappyWan 协议用 `modes` 声明 `reference` / `edit` / `extend` / `generate`（全部 `selectable: true` 且带 `when` 供价格模式解析，`defaultMode=generate`）与参考上限/槽位命名（图{n}/视频{n}/音频{n}）；Seed Audio 等既有派生模式默认不可选（无 preset 且未声明 selectable）。
  - `vivat models list --json` 与 `vivat capabilities show <provider>://<model>` 暴露统一 `modes`（每项含有效 `selectable` 标记，capabilities 另有 `modeDetails` 与 `selectableModes`）与 `defaultMode`、`referenceInputs`（未声明时从 media[] 参数推断）、`referenceLimits`、`slotNaming`、`referenceRoles`；文本输出以 `modes=`（可选）/ `autoModes=`（派生）区分。
  - `gen --ref` 支持 kind 前缀 `image=` / `video=` / `audio=` / `srt=`（`reference_video=` / `reference_audio=` 角色前缀自动路由到对应 kind），继续兼容现有 `--ref` / `--first-frame` / `--last-frame` / `--video-ref` / `--audio-ref`；帮助与 `vivat-workflow` 技能更新。

- **understand 线程追问可以追加新媒体（跨轮前缀稳定）**：`vivat_understand` / `vivat understand` / `understand.Run` 允许 `thread` 同时带 media（及 `mode`/`sampling`/`fps`/`from`/`to`/`frames`/`audio` 媒体选项）：按本次指定的媒体（同一录制的另一个窗口、另一个文件或另一张图）重新准备证据，作为该线程的下一轮追加；线程的 provider/model/instructions 仍固定，旧节点与分支不变。线程节点 `data.source` 记录最近读取的媒体引用，只带媒体选项不带 media 时重读该源（无记录源的旧线程仍要求补 media，报 `no recorded source`）。每轮把实际发送的用户消息（prompt 文本 + 已解析的帧/音频/视频引用）冻结写到节点目录 `turn.json`，追问与追加时沿 `parentId` 链把之前各轮按真实消息（`user` 用冻结的原消息，`assistant` 用原回答）重放到 `gen.Request.History` → `protocol.GenerationRequest.History` → manifest `request.messages`/`textMessages`，因此新请求的前缀与上一轮逐字节一致、前缀缓存可跨轮命中，且不依赖 prepared 证据缓存（清掉 `threads/prepared` 仍可重放；无 `turn.json` 的旧线程回退为原来的文本化 `Earlier in this thread` 历史）。native-video 的 `fps` 是请求级参数（`request.videoFps` / `textInput.videoFps` / `textMessages[].parts[].fps` 取当前请求），线程内改 fps 与切换模型同类，不承诺与上一轮前缀一致。CLI 追加写法：`vivat understand --thread <handle> <media> --prompt "<question>" [--from --to --fps --frames]`、`vivat understand --thread <handle> --from … --to … --prompt "<question>"` 重读线程源；MCP 在 `thread` 外直接传 `media`/`timeline`。测试覆盖 understand 包（逐字节前缀比对、源重读、清理缓存后重放、无源拒绝）、protocol 历史消息重放、CLI、MCP 的追加与拒绝路径。

## 0.2.0 (2026-12-28)

- **CLI 反馈修复（全流程实测：gen image → gen video → gen audio → timeline → export）**：
  - 媒体引用相对路径：`gen` 的 `--first-frame` / `--last-frame` / `--ref` / `--video-ref` / `--audio-ref` / `--srt-ref` 在 CLI 边界统一解析为绝对路径（含写入后台 helper 的请求文件），`ResolveMediaRef` 同样以绝对路径读文件——修复相对路径被重复拼接（`work/img/work/img/00a.png`）。
  - TLML 语义参考：新增 `docs/tlml-reference.md`（并内嵌在 `timeline vocabulary --json` 的 `reference`）；`commandCatalog` 为 `set_transition` / `set_mask` / `set_effect`（chroma key）/ `set_keyframes` / `add_clip` / `add_overlay` / `update_overlay` 等补 `notes` 说明，补齐 `set_opacity` / `set_overlay_animation` / `set_overlay_keyframes` 目录项；`timeline-editing` 技能同步扩写（转场属于 incoming clip 且居中不改时长；色度键 BT.601 CbCr 距离 + 阴影比值规则；遮罩单 clip 原地更新与 combine 顺序；clip/overlay/mask 关键帧本地时间）。
  - `timeline state --json` 回显完整 clip/overlay：`transition`、`effect`、`audioEffect`、`masks`（顶层 `masks` 恒为数组，不再 `null`）、`keyframes`、`transform`、`crop`、`opacity`、`blendMode`、`speed`、`freeze`、`muted` 及 overlay 的 `box`/`style`/`opacity`/`preset`/`src`/`animation`/`keyframes`/`frame`/motion/shape 字段；文本 state 同步显示转场/特效/遮罩数。
  - `update_overlay` 真正合并 `change{...}` 补丁（同时支持顶层字段与 `start`/`duration` 别名）；未知字段报错；无实际改动的 `update_overlay` 或整批 op 返回 error（不再 `applied: 1` + 空 diff 却 revision+1）。
  - 帧对齐：`QuantizeDocument` 把相邻 clips 的共享切点作为同一条边对齐，消除取整导致的 1 帧 `clip-overlap`；`timeline check` 的 `clip-overlap` 信息给出重叠帧数与秒数；新增 `clip-upscale`（源分辨率低于画布）与 `clip-low-fps` 警告。
  - 寻址统一：`timeline components <project name>` 可用；`timeline analyze <媒体文件>` 提示改用 `vivat recording analyze`；`timeline create <name>` 的项目与初始时间线同名（`--name` 覆盖时间线名）。
  - `recording sheet --out x.png` 带图片扩展名时写出该文件（自动建父目录），不再当目录创建 `x.png/sheet.png`。
  - `gen` 结果新增 `outputs`（`main` / `variant` / `text` / `subtitles` 角色）并在文本输出标注 main/variant，说明多图和变体资产；`notes` 字段记录本地后处理。
  - 音乐时长：协议无 duration 字段（如 `minimax-music`）且传 `--duration` 时，生成后用本地时间线导出（mp3）裁到请求时长并写 note；dry-run 计划同步说明。`AnalyzeBeats` / `timeline beats`：`strength` 改为连续 0..1 能量显著度；confidence < 0.35 给低置信度 warning；新增粗粒度 `sections`（intro / build / drop / break / sustain / outro）与 `drops` 时间点；CLI 文本打印 warning / sections / drops。
  - 导出响度保护：导出后测量成品音频（integrated LUFS + true peak），true peak > −1 dBTP 时写入 `warnings` 并在文本输出报警（建议 `--loudness -14`）；`loudness` 增加 `truePeakDbtp`，未设目标也会回传测量值；JSON / 文本 / project export 均输出 warnings。
  - `vivat gen --help` 与 `gen <capability> --help` 输出用法与示例（不再报 `unknown generation capability`）；`models list --json` 默认紧凑（不含 `protocolParams` / `imageParameters` / description，JSON 标记 `compact: true`），`--full` 才带完整协议元数据，`--brief` 只保留 `provider://model` + capability。
- **CLI 反馈修复（vivat 侧）**：
  - `prompt_expansion_mode`：`vivat-api-minimax-video` 参数元数据 `mapping` 改为实际读取的 `providerOptions.vivat-api-minimax-video.prompt_expansion_mode`，同时兼容 `--extra prompt_expansion_mode=...`；修复命名空间模型（`minimax/MiniMax-H3-Max`）在 body 中的模型比较；`--opt` 缺少命名空间/格式错误时给出可操作报错，dry-run 对不匹配协议的 `providerOptions` 命名空间输出 `notes` 警告。
  - `task list` 新增 `--status`（逗号分隔）、`--provider`、`--model`、`--capability`、`--limit`；JSON 增加 `total`；`task show --json` 增加顶层 `id`/`status`/`provider`/`model`/`capability`（仍保留 `task` 对象和 `export`）。
  - `asset ls` 新增 `--sort newest|oldest|id`，文本输出附带创建时间；JSON 回显 `sort`。
  - `gen --background --quiet` 只输出一行 job id；`--quiet` 帮助说明同步。
  - `recording beats` 在 onset 稀疏/带词歌曲上增加 RMS 包络自相关 tempo 回退（近似 BPM + warning），完全无节拍时返回明确 warning 而非静默 `bpm: 0`；JSON 增加顶层 `bpm/confidence/warning`。`recording loudness --json` 在保留 `loudness` 子对象的同时展开顶层便捷字段。
  - `--trace`/`VIVAT_TRACE=1` 新增 `VIVAT_TRACE_MEDIA=full|summary|omit` 与 `--trace-media` 参数：summary 将 data URL/base64 替换为短摘要（mime/字符数/sha256 前缀），omit 替换为 `<media omitted>`，默认 full 保持原有可检查行为。
  - `vivat usage --json` 在存在 unpriced/unbilled 时返回 `hint`，提示内置 catalog 报价与自定义 provider 的 price pack 用法。

- **网关统一 API 设计（按模型 ID 路由）**：`https://api.vivat-ai.com` 不再使用 `/ark`、`/alibaba`、`/minimax`、`/kling`、`/deepseek`、`/yinchao` 等厂商路径前缀（旧路径返回 404 `path_prefix_removed`），统一走 `/v1/chat/completions`、`/v1/messages`、`/v1/responses`、`/v1/images/generations`、`/v1/videos`（提交；轮询 `GET /v1/videos/{taskId}`）、`/v1/audio/speech`、`/v1/audio/tts/{voice_id}/streaming`、`/v1beta/...`；请求体 `model` 使用带厂商前缀的 **API 模型 ID**（如 `dashscope/qwen3.8-flash`、`dashscope/happywan`、`volcengine/doubao-seedance-2-0-mini-260615`、`minimax/MiniMax-H3`，`GET /v1/models` 与 `/api/catalog` 的 `apiModelId` 同值；旧短 ID 仍作兼容别名）。`vivat-api` 插件（26 个 provider）与内置 provider catalog（20 个模型的 `modelKey`/`providerModelKey`、`vivat connect` 默认模型、dry-run 报价）同步为 namespaced 模型 ID 与统一端点；移除旧 `vivat-api-seed-audio-1-0`、`vivat-api-ark-tts-2-0` provider（**breaking**）。
- **`vivat-api` 内置网关接入与目录**：内置 provider catalog 仅保留 `vivat-api`（20 个模型：8 文本 / 2 图像 / 8 视频 / 2 音频；含缓存命中输入价与 TTS/ASR 折算价），新增 `internal/pricing/catalog.go` 把内置目录接入 dry-run 报价；新增内置协议清单 `vivat-api`（26 个 provider：`vivat-api-chat` / `-claude` / `-responses` / `-gemini` / `-image` / `-seedance` / `-minimax-video` / `-dashscope-video` / `-seed-audio-1-5` / `-ark-tts-3-0` 等）；协议前缀 `vivat-maas*` 更名为 `vivat-api*`（**breaking**）。
- **独立百炼 HappyWan 插件**：新增内置协议 `dashscope-happywan-video`（与 Wan 3.0 分开）：业务空间专属域名 `https://{WorkspaceId}.{region}.maas.aliyuncs.com`（provider 需 `--base-url`）、`X-DashScope-Async: enable`、模型 `happywan` / `happywan-prime` / `happywan-prime-us`；`input.prompt`+`input.media` 全能参考（首尾帧与参考类互斥、参考图 ≤50/视频 ≤10/音频 ≤10）、4K/HDR 仅 prime、edit/extend 约束；轮询 `GET /api/v1/tasks/{taskId}`；协议测试 `TestDashscopeHappyWanVideoCreateAndLifecycle`。
- **独立百炼 HappyShrimp 音乐插件**：新增内置协议 `dashscope-happyshrimp-music`（audio）：仅华北2（北京）业务空间专属域名 `https://{WorkspaceId}.cn-beijing.maas.aliyuncs.com`（provider `--base-url`）、`X-DashScope-Async: enable`、模型固定 `happyshrimp-2.0`；`input.prompt`（≤5000）、可选 `lyrics`/`title`/`ref_audios`（1–3 条，可来自 `audios` 参考音频）、`parameters.enable_aigc_watermark`；轮询 `GET /api/v1/tasks/{taskId}`，结果映射 MP3（`audio_url`）/ WAV（`raw_audio_url`）；协议测试 `TestDashscopeHappyShrimpMusicCreateAndLifecycle`。
- **独立百炼 Qwen-Audio TTS 插件**：新增内置协议 `dashscope-qwen-audio-tts`（audio）：业务空间专属域名 `https://{WorkspaceId}.{region}.maas.aliyuncs.com`（provider `--base-url`）、`POST /api/v1/services/audio/tts/SpeechSynthesizer`（同步返回 `output.audio.url`，24 小时有效）；模型 `qwen-audio-3.1-tts-flash` / `qwen-audio-3.1-tts-plus` / `qwen-audio-3.0-tts-plus` / `qwen-audio-3.0-tts-flash`；`input.text` + `input.voice`（`--extra audioVoice=` 或 `providerOptions.dashscope-qwen-audio-tts.voice`），支持 `format`（mp3/pcm/wav/opus）、`sample_rate`、`bit_rate`、`volume`、`rate`、`pitch`、`enable_ssml`、`seed`、`language_hints`、`instruction`、`enable_aigc_tag`、`hot_fix`、`enable_llm_tn`、`enable_markdown_filter`；协议测试 `TestDashscopeQwenAudioTTSCreateAndLifecycle`。
- **独立百炼 Qwen 音频生成插件**：新增内置协议 `dashscope-qwen-audio-generation`（audio）：同一 `POST /api/v1/services/audio/tts/SpeechSynthesizer` 端点，模型固定 `qwen-audio-3.1-tts-next`；`input.text_prompt`（≤10000 字符）+ 可选 `input.references`（最多 3 条参考音频 + 1 个参考视频，公网 URL 或 data URI；`audios[]`/`videos[]` 自动映射，完整数组可用 `providerOptions.dashscope-qwen-audio-generation.references` 覆盖）+ `additional_outputs: ["video"]`；支持 `format`（wav/mp3/pcm）、`sample_rate`、`channels`、`volume`、`enable_cbr`、`bit_rate`、`quality`、`rate`、`seed`、`enable_aigc_tag`；响应映射 `output.audio.url`（同步音频）与可选 `output.video.url`（配音后视频）；协议测试 `TestDashscopeQwenAudioGenerationCreateAndLifecycle`。
- **独立 MiniMax Music 插件**：新增内置协议 `minimax-music`（audio）：`https://api.minimax.cn` + `POST /v1/music_generation`（同步非流式，`stream: false`）；模型 `music-3.0` / `music-2.6`（文生音乐、纯音乐 `is_instrumental`、`lyrics_optimizer`）与 `music-cover`（参考音频翻唱，`audios[]` 自动映射 `audio_url` 或 `audio_base64`，也可用 `providerOptions.minimax-music.cover_feature_id`）；支持 `lyrics`、`aigc_watermark`、`output_format`（默认 `url`，24 小时有效；也支持 `hex` 自动转 data URL 音频资产）、`audio_setting`（format/sample_rate/bitrate，兼容 `--extra audioFormat`）；兼容 `--extra is_instrumental=true` / `--extra lyrics=...`；`base_resp.status_code` 非 0 映射失败；协议测试 `TestMiniMaxMusicCreateAndLifecycle`。仅历史付费用户可用该官方接口（新用户已停开，免费模型已下线）。
- **`vivat connect vivat-api` 一键接入**：读取内置服务商目录，浏览器设备授权（`https://vivat-ai.com/device?code=…`，账号密码不经过终端）自动创建 `sk-vm-` Key；用 `GET https://api.vivat-ai.com/v1/models` 校验后按协议写入 `providers.*` + `models.defaults`；支持 `--key` / `--capability` / `--model` / `--all` / `--no-browser` / `--no-verify` / `--base-url` / `--json`；WebUI 设置 → 供应商新增「从服务商目录接入」向导与 `/api/provider-catalog`、`/{id}/verify`、`/{id}/install` 接口。
- **官网与控制台统一到 `vivat-ai.com`**：apex 同时提供 landing（含登录态导航）、`/login`、`/signup`、`/account/*`（概览 / Playground / 充值 / API Key / 用量 / 流水 / 接入 / 管理）、`/docs`、`/models`、`/device`；模型与工具 API 独立到 `api.vivat-ai.com`（原 `maas` / `platform` 域名已下线，`www` 301 到 apex）（**breaking**）。

- **许可证调整（0.2.0 起）**：核心改为 `vivat Community License 1.0`（source-available：Apache 2.0 + 附加条件）——自用/内部/客户项目/单租户部署免费；对第三方托管、多租户 SaaS、商业产品嵌入/转售需要商业授权；不得移除品牌信息；用户生成内容归用户所有；商业授权联系 253475443@qq.com。0.1.x 及更早版本仍为 MIT。

- **公开标识符与文档小整理**：motion 全局挂载名 `window.VivatMotion`、字体别名 `VivatTimelineFont-<id>`、motion 默认标题 `VIVAT`；移除未使用的本地资源协议分支；测试辅助与 `internal/story` 写作测试文件更名；WebUI dist 重建。
- **文档与工具面整理（story / shots / 扫描 / 导航 / ADR / README）**：
  - toolbox `vivat_story` 描述从单段长文本重组为分节（授权与检查 / 领域 ops / 检查与扫描 / 大文档导航 / IP 内核 / 系列 / 装置 / 镜头账本 / story-writing 提示）；补齐参数描述（path、name、force、ops、expected_revision、dry_run、scene、block、provider、model 等覆盖全部 action）；`vivat_generate` 与 `vivat_task` 描述补 `meta` 说明。
  - 主 SKILL 的 story 段落由 11.7KB 单条 bullet 拆为 6 条主题 bullet（文档与形式 / 领域模型 / 检查与扫描 / 大文档导航 / 镜头账本 / 系列·内核·装置），示例区补 outline、series outline/grep 行并更新 check / to-timeline 注释；bundled `story-writing` 修正 pacing runtime（`runtime.scenes` 仅 `--runtime-scenes`）与 to-timeline 选片顺序（ledger selected → shot.ref → card）。
  - CLI usage：`storyUsage` 按组重排并补 `outline --seconds`、`pov --all-secrets`、`series … outline|grep`、`shots attach`、`devices remove|validate|dir` 等缺项；`storyNavUsage` / `storyShotsUsage` / `storySeriesUsage` 同步。
  - ADR：0042 决策段更新为最终语义（`<take asset|job requirement note/>`、`add_take`/`remove_take`、`CheckReport.ShotsCoverage`/`shotsCoverage`、完整 surfaces 列表），文末合并为三阶「Implementation record（v1 / v1.1 / v1.2）」；0019 与 0023 加 0042 修订注记（ledger selected 优先），0025 补后续 `/api/story/*` 路由，0028 补 0041 修订（temperature 0、缓存、默认 0.75），0038 补 0040 修订。
  - README：背景新增「Script → shots → edit」；状态行更新；「What is in the box」新增 Story & shots 行、Generate 行补 `--meta`、新增「Story → shots → edit」速览示例；WebUI 入口从 Six 改为 Seven 并新增「故事 (Story)」段（含镜头标签与 `/api/story/shots*` API）；仓库布局补 `internal/story/`；Design decisions 增加链路索引与「Amended by」说明。
  - 无行为变更；`go test ./...` / `go vet` 全绿。
- **镜头关系灵活建立（普通生成可事后挂接）**：
  - 账本 `<take>` 扩展为 `asset` / `job` / `requirement` / `note` 四属性（Validate 要求 asset 或 job 恰一）；`add_take` 支持 `job=<作业 id>`（可带 `requirement`，缺省记录挂接时该块当前需求指纹）与 `asset=<ref>`，条目不存在时自动新建（新条目必须是剧本镜头块）；`remove_take` 可按 `asset` 或 `job` 摘除。
  - 看板派生合并挂接作业：从作业记录取 assets/provider/model/prompt/createdAt，`requirement` 与当前指纹比较判 stale（与 meta 派生同语义）；已在 meta 派生出现的作业不重复；挂接的 running 计入 inflight、failed 计入 failed、作业记录缺失则 take 标 missing 并报 `shot_asset_missing`（含 job id）；`ShotTake.Linked` 标记事后挂接。
  - CLI `vivat story shots attach <dir> <block> --job <id> | --asset <ref> [--note] [--expected-revision N] [--json]`（单 op apply，带 diff 回执）；MCP `vivat_story action=shots_attach`（job?|asset?, note?, expected_revision?, dry_run?）；`shots show --block` 文本新增 `produce:` / `attach:` 命令提示，JSON 详情新增 `meta`（shot/script/requirement，CLI/MCP/HTTP 一致）。
  - 文档：ADR 0042「Flexible linking」小节（含对 agent 选择困难的说明：默认模型解析、produce 固定请求形态、模型 usage skill / protocol show，以及普通 gen + meta 或 attach 的逃生口）；toolbox enum/描述/`job`/`asset`/`note` 属性、CLI usage、主 SKILL、`story-writing` 技能、CHANGELOG 同步。
  - 测试：`TestShotsLinkedJobTake`（挂接作业/指纹/过期/去重/inflight/缺失/validate/XML 往返/按 job 摘除）、CLI `TestStoryShotsAttachCLI`、MCP `TestStoryShotsTool` 追加 shots_attach；`go test ./...` 全绿。
- **镜头制作闭环（ADR 0042 v1.1：produce + HTTP + WebUI 镜头页）**：
  - **一键生成 take**（`internal/story/shots_produce.go`）：`ShotRequirement.GenPrompt()` 生成确定性生成提示（块文本、条目 prompt、意图、景别/运镜/时长、场 context+cast、风格）；`BuildShotGenerationSpec` 给出 prompt、image refs（条目 refs + style refs 排序去重）、provider/model/duration 与作业 meta `{shot, script, requirement}`；`ShotDetail.GenPrompt` 随 `shots show --block` 返回。CLI `vivat story shots produce <dir> <block> [--capability video|image] [--provider p --model m] [--ref]... [--dry-run] [--background] [--json]` 走与 `vivat gen` 相同的生成管线（后台 helper 保留 `genbg.Spec.Meta`，生成的作业完成即成为该镜头 take）；MCP `vivat_story action=shots_produce` 复用 generate 处理（provider/model/refs/duration/count/meta/dry_run/background）。
  - **HTTP `/api/story/shots*`**：`GET /api/story/shots`（board / `block` 详情 / `from`/`limit` 分页）、`POST /api/story/shots/create`、`POST /api/story/shots/apply`（CAS 409、diff）、`GET /api/story/shots/check`（`require=approved` + `unmet`）、`POST /api/story/shots/produce`（按需求生成，`dry_run` 出计划，回显 prompt/fingerprint/meta）；`/api/generate` 新增 `meta` 写入 `jobs.Job.Meta`。
  - **WebUI 故事页「镜头」标签**（`web/src/pages/ShotsPanel.tsx` + `Story.tsx` 接入 + i18n）：看板计数与镜头列表（状态、选定、takes、stale/缺失、dangling）、详情面板（派生需求、生成提示词、takes 列表、选定下拉 + 批准复选框经 CAS apply 写回、生成能力 + “生成 take” 按钮调 produce 并刷新出新 take、检查按钮列 issues）、无账本时一键“创建镜头账本”；dist 重建。
  - 文档/表面：toolbox enum/描述/`capability`/`refs` 属性、CLI usage、主 SKILL 与 bundled `story-writing` 技能、ADR 0042「Closed-loop follow-up」小节、CHANGELOG；`startGenTask` 占位作业记录也带 `Meta`。
  - 测试：`TestShotGenerationSpecAndPrompt`、`TestStoryShotsCLI`（produce dry-run + genPrompt 断言）、`TestStoryShotsAPI`（HTTP 全链路 + story check coverage）、MCP `TestStoryShotsTool`（shots_produce dry-run）；`go test ./...` 全绿、`tsc --noEmit` + vite build 通过。
- **镜头制作账本 shots.xml（ADR 0042：剧本到剪辑之间的决策层）**：
  - 定位：`shots.xml`（`shots-source@1`）放在 `script.xml` 旁（同级自动发现），一集一份，自带 revision/CAS；条目主键 = 剧本镜头块 id，无自己的 id 空间，剧本不指向它、不进 projects/注册表。**只存决策**：每镜头 `selected`（选定 take）/`approved`/需求覆盖（`prompt`、`refs`、`provider`、`model`、`durationSec`、`note`）+ 显式 `<take asset=… note=…/>`（无作业的上传/素材）；头级风格锚点 `stylePrompt`/`styleRefs` 与默认 `provider`/`model`。
  - 读时派生（不落盘）：`ShotRequirement`（剧本块 text/intent/framing/movement/durationSec + 场 context/主演 ids + 头级风格/目标 + 条目覆盖）→ sha256 16 位**需求指纹**（改无关内容不变；`shot.ref` 是媒体指针不算需求）；候选 takes = 带 `meta.shot/meta.script/meta.requirement` 的已完成生成作业（+ 显式 take）；`stale` = 生成时指纹 ≠ 当前指纹；派生状态 `unproduced|available|selected|approved`；`BuildShotsBoard` 给出每镜头状态/takes/inflight/failed/过期/缺失/dangling + 覆盖计数（`WindowShotsBoard` 提供 `--from/--limit` 分页）。
  - 写路径：`ApplyShots`（`set_meta`、`add_shot`、`update_shot`、`remove_shot`、`add_take`、`remove_take`）原子批 + `MaxOpsPerApply` + CAS；`add_shot` 必须是当前剧本的镜头块，`update_shot` 容忍已消失的 dangling 条目；清空 `selected` 同时清 `approved`（除非同 op 显式设定）；严格 XML 解析/规范化输出与 clone 深拷贝。
  - 作业元数据通道：`gen.Request.Meta` → `jobs.Job.Meta`（`jobs.Job.Meta` 持久化）→ `genbg.Spec.Meta`（后台 helper 往返）；CLI `vivat gen --meta k=v`、MCP `vivat_generate` `meta`；`vivat task list --meta k=v` 过滤、`task list|show` 展示 `meta`。
  - 检查：`story shots check`（`shot_unproduced`、`shot_stale`、`shot_asset_missing`、`shot_block_missing`、`shot_not_shot_block`，均 warning；`--require approved` 门禁，`unmet` 列出未批准镜头）；存在同级 `shots.xml` 时 `story check` 并入（`CheckReport.ShotsCoverage` / JSON `shotsCoverage`，无效账本为 error `shots_invalid`）。
  - 投影：`to-timeline --refs auto` 选片优先级 ledger `selected` → `shot.ref` → 文字卡（ledger `durationSec` 覆盖时长）；结果 `fromLedger`/`fromRef`/`refSource`；`--refs off` 忽略账本；不同剪辑版本选片仍写在各自 TLML clip。
  - 表面：CLI `vivat story shots create|show|apply|check`（`show --block` 给需求字段 + `gen meta:` 提示，`--from/--limit` 分页）；MCP `vivat_story` 动作 `shots_create|shots_show|shots_apply|shots_check`；toolbox 描述/schema（含 gen/task 的 `meta` 属性）、CLI usage、主 SKILL、bundled `story-writing` 技能同步；ADR 0042 状态改为 implemented 并补实现说明；README 列表去掉 proposed。
  - 测试：`internal/story/shots_test.go`（XML 往返/严格解析/校验、ops/CAS/清空/dangling、指纹稳定性与变化点、看板派生（合成作业/过期/显式 take/dangling/缺失资产）、投影优先级与 `--refs off`、check 覆盖与 `shots_invalid`）、CLI `TestStoryShotsCLI`、MCP `TestStoryShotsTool`、`TestJobMetaPersists`；全量 `go test ./...` 绿。
- **可复现的 story 扫描（leakscan / personascan：temperature 0 + 内容指纹缓存）**：
  - 问题：同一 rev 的 leakscan 前后两轮 0 条 vs 4 条（模型采样随机），做硬门禁会一会儿 ok 一会儿 not ok。
  - `internal/ask`：`Options.Temperature *float64` 透传为 `gen.Request.Extra["temperature"]`（协议层 mergeExtra 已支持；nil=模型默认）；新增 `ask.ResolveTextTarget(provider, model)` 解析实际 provider/model（空 flag 落到 `models.defaults.text`）。
  - leakscan / personascan 默认 `temperature 0`（CLI `--temperature`，`-1` = 模型默认；MCP `temperature` 默认 0）。
  - 报告缓存 `internal/story/scan_cache.go`：按（扫描类型 + system prompt + 每个 unit prompt（即文档内容，含继承的内核事实/系列 carry、模板与 scene 过滤）+ provider/model/temperature/min-confidence/scene）做 sha256 指纹，存 `$VIVAT_HOME/cache/story-scan/<kind>-<hash>.json`（临时文件+rename，写失败不影响扫描）。命中时不调用模型（`Ask` 可为 nil），报告带 `cached: true` 与 `cacheKey`（16 位），并刷新 Name/Revision；损坏条目忽略重算。`--refresh`（MCP `refresh: true`）忽略缓存重算并覆盖。`LeakScanOptions`/`PersonaScanOptions` 新增 `Provider/Model/Temperature/CacheDir/Refresh`（CacheDir 为空 = 不缓存，单测/嵌入方不受影响）。
  - CLI/MCP 输出加 `cached` / `cacheKey`；CLI 文本在命中时附 `· cached (--refresh to rescan)`；toolbox schema（`temperature` / `refresh`）与描述、CLI usage、主 SKILL 与 bundled `story-writing` 技能同步说明。
  - 测试：`TestLeakScanCacheAndKey`（命中不再调用 Ask、无 Ask 命中、refresh、参数变体、scene 过滤、文档编辑失效、损坏缓存重算）、`TestPersonaScanCache`；CLI `TestStoryLeakscanCLI`/`TestStoryPersonascanCLI` 与 MCP `TestStoryLeakScanTool` 断言 temperature 透传、重复调用 `cached: true` 且不调模型、`--refresh` 重新调用；ADR `docs/decisions/0041-deterministic-story-scans.md`。
- **去掉 XML/TLML 时代残留的 JSON 往返克隆（Apply 一律结构体深拷贝）**：
  - `ApplyKernel`（`ip.xml`）与 `ApplySeries`（`series.xml`）不再 `json.Marshal`/`Unmarshal` 克隆，改用 `Kernel.clone()` / `Series.clone()`（`internal/story/clone.go`，逐切片深拷贝）；`ApplyKernel` 输入不变、克隆与原件不共享切片。
  - `timeline.Apply` / `ImportCues`（TLML）同样去掉 JSON 往返，新增 `internal/timeline/clone.go` `Document.clone()`（反射式深拷贝：指针/接口/切片/数组/map/结构体逐层复制，覆盖 `map[string]any` 嵌套参数），`ops.go`/`srt.go` 的 `var next Document; json.Unmarshal…` 改为 `next := doc.clone()`。
  - `Document.clone` 注释改为直述“结构体深拷贝、不序列化”（之前写成“与过去 JSON 往返等价”容易误解）。
  - 说明：结构体上的 `json:"…"` tag 仍然保留——那是 MCP payload / HTTP API / CLI `--json` / WebUI 的线格式，不是文件格式；源格式只有 `script.xml` / `ip.xml` / `series.xml` / `index.tlml.html`。
  - 测试：`TestKernelAndSeriesStructClone`（story：输入不被改、切片隔离、JSON 等价）、`TestDocumentCloneIsDeepAndJSONEquivalent` 与 `TestApplyAndImportCuesLeaveInputUntouched`（timeline：嵌套 map/指针/切片隔离、Apply/ImportCues 不改输入）。
- **故事 agent 上下文预算（五项：show 摘要 / POV 封顶 / check runtime 按需 / apply diff / 导航小项）**：
  - `story show` 默认摘要，`--full` 才给整份：默认返回 revision、counts 与场景窗口（`--depth scene|beat`、`--from`、`--limit`，与 `outline` 同一结构/文本打印），JSON 为 `{ok, path, revision, counts, outline}`；`--full` 保持旧输出（`document`）。MCP `vivat_story action=show` 同形（默认 `{path, counts, revision, outline}`，`full=true` 才带 `document`）。1200 场夹具 `show --json` 25.8 MB → ~57 KB。
  - POV 红线封顶：`POVOptions{SecretsLimit}`/`BuildPOVContextWithOptions`（`DefaultPOVSecretsLimit = 30`；`BuildPOVContext` 保持全量给 WebUI/测试）。截断时 `Secrets` 确定性排序——本场块 mentions/reveals 引用的事实 → 本场其他在场角色已知的事实 → 其余按事实序，并给出 `SecretsTotal`；CLI `--all-secrets`、MCP `all_secrets` 取全量。1200 场夹具 sc1 ch0 POV 55 KB → ~12 KB。
  - `check` 默认不吐 `runtime.scenes`：`CheckOptions{RuntimeScenes}`/`CheckWithOptions`/`CheckFileWithOptions`（`Runtime.Scenes` 加 `omitempty`）；CLI `--runtime-scenes`、MCP `runtime_scenes`、HTTP `?runtime_scenes=1`（WebUI 故事检查页带此参数保留逐场秒数）。MCP check 载荷补齐 `flags/memory/states/arcs/relations` 与 `runtime`。逐场秒数按需用 `story outline --seconds`（同一 `sceneEstimateSeconds`）。1200 场夹具 check --json 380 KB → 数 KB 级。
  - `apply` 回执带 diff：新增 `changed` 与 `diff`（`script.xml` 统一风格行级 diff，3 行上下文，`@@ -旧,数 +新,数 @@`；`dry_run` 同样给出；CLI 文本在 notes 后打印，MCP 返回字段）。新增 `internal/story/diff.go` `DiffLines`（线性：首尾公共行裁剪 + 小段 LCS + 大段唯一行锚点分段，无锚点回退替换 hunk；timeline 的二次方 LCS 表在 3 万行剧本上不可用）。
  - 导航小项：`story grep --what scene|beat|block|character|fact|flag|memory|state|relation|arc`（`GrepOptions.What`，MCP `what`、HTTP `what`）；`refs` 的 knowledge/memory/state/relation 条目按话语序（场、拍）排序而非账本列表序；系列级导航 `story series outline <dir|series.xml>`（每集一行：id/title/path、counts、角色/事实数、估算秒、缺失标记 + 合计）与 `story series grep <dir|series.xml> <pattern>`（跨集搜索、命中带集 id、缺失集进 `skipped`，支持 `--scene/--what/--case-sensitive/--limit`）；MCP `series_outline`/`series_grep`。
  - 文案：主 SKILL、bundled `story-writing` 技能、toolbox schema/描述、CLI usage、`story show`/`pov`/`check`/`apply` 帮助同步。
  - 测试：`TestPOVSecretsCapAndRanking`、`TestCheckRuntimeScenesOptionAndOutlineSeconds`、`TestDiffLinesRoundTrip`/`TestDiffLinesScale`、`TestBuildRefsDiscourseOrder`、`TestSeriesOutlineAndGrep`、扩展 `TestGrep`、CLI `TestStoryCLI`（show 摘要 vs `--full`、apply diff、series outline/grep）、MCP `TestStorySeriesTool`；WebUI dist 重建（`index-CEnXLdrc.js`）；ADR `docs/decisions/0040-story-agent-context-budgets.md`。
- **时间线导航与 state 过滤（剪辑侧 agent 工具面）**：
  - `timeline state` 过滤（`SummaryOptions`/`SummaryWithOptions`）：`--track <id|index>`、`--kind <video|audio|image|caption|text|graphics>`、`--from/--to`（区间重叠）、`--limit N`（clip/overlay 行数上限）、`--no-text`（去字幕正文）；`tracks` 索引保持完整，非默认选项回显 `filter` 并带 `clipsTotal/overlaysTotal` 与截断标记；CLI/MCP(`state` 参数 track/kind/from/to/limit/no_text)/HTTP(`/api/timeline/state` 查询参数) 同步；无选项时输出与原 `Summary()` 一致。
  - `timeline read <id>`（`ReadEntity`）：clip / overlay / track / marker 完整定义（含 state 摘要丢掉的 transform、crop、opacity、effect、keyframes、speed、transition、style、box、animation、component、shape…）+ 所在 track + 同轨 prev/next。
  - `timeline grep <pattern>`（`GrepTimeline`）：字面搜索 overlay text/src/componentId、clip src/takes/generation/clip-marker、track id、timeline marker；`--what clip|overlay|marker|track`、`--case-sensitive`、`--limit`（默认 50 上限 500）、snippet + locator。
  - `timeline at <seconds>`（`ItemsAt`）：t 时刻在播的 clip/overlay（offset/remaining、clip `sourceAt = in + offset × speed`、src/text）。
  - `timeline refs <target>`（`BuildTimelineRefs`）：实体 id → 位置（matched=entity）；其余按大小写不敏感子串匹配 clip/overlay 的 `Src`（matched=src，如 `asset:asset_ab12` / `intro.mp4`）。
  - 入口：CLI `vivat timeline read|grep|at|refs`（别名 cat/find/ref）+ `state` 过滤；MCP `vivat_timeline` 动作 `read|grep|at|refs` + `state` 过滤参数（toolbox schema/描述同步）；HTTP `GET /api/timeline/read|grep|at|refs` + state 查询参数；主 SKILL 的 timeline 编辑流程写入这些用法。
  - 测试：`internal/timeline/navigate_test.go`、CLI `TestTimelineNavCLI`、MCP `TestTimelineNavTool`；ADR `docs/decisions/0039-timeline-navigation-and-state-filters.md`；`go test ./...` 全绿。
- **故事文档导航层（面向 agent 的上下文管理：outline / read / grep / refs）**：
  - 问题视角：整份文档不是性能问题而是 agent 上下文预算问题——大剧本要像大型代码仓库一样“先索引、再定点读”，而不是 dump。
  - `internal/story/navigate.go`：`BuildOutline`（索引：counts、cast、场景窗口；`--depth scene|beat`、`--scene <id|beat>`、`--from/--limit` 分页 + `truncated/nextFrom`；场含 heading/POV/goal/valueShift/beats/blocks，beat 深度的 `beatList` 含 id/role/summary/块数）、`Read`（go-to-definition：scene 给整场含块；beat 给 beat+块+所在场 sceneCard+prev/next beat；block 给块+所在 beat 摘要+sceneCard+prev/next block；character/fact/flag/arc 给定义页）、`Grep`（字面搜索：场字段（location/storyTime/notes/goal/conflict/outcome/valueShift）、beat summary、block text/intent、character 字段、fact/flag/memory/state/relation/arc 文本；默认不区分大小写、`--scene` 限定单场、`--limit` 默认 50 上限 500、`--case-sensitive`，snippet 带上下文）、`BuildRefs`（find-references：character→cast/pov/beatCast/dialogue/knowledge/state/memory/relation/arc；fact→knowledge/mentions/reveals；flag→when/sets/clears；beat→payoffBy/arcTurn/锚定 knowledge/memory/state/relation；scene→锚定项；含 counts）。
  - 表面：CLI `vivat story outline|read|grep|refs`（`read` 别名 `cat`、`grep` 别名 `find`、`outline` 别名 `map`/`toc`、`refs` 别名 `ref`）；MCP `vivat_story` 动作 `outline/read/grep/refs`（参数 id、pattern、depth、from、limit、case_sensitive）；HTTP `GET /api/story/outline|read|grep|refs`；toolbox schema/描述、`story --help`、主 SKILL 与 bundled `story-writing` 技能都写明“大文档用 outline → read/grep/refs/pov，不要 dump show”。
  - 测试：`internal/story/navigate_test.go`（outline 分页/深度/筛选、read 各实体与上下文/prev-next、grep 字段/筛选/limit/case、refs 各类目标与 counts）、CLI `TestStoryNavCLI`、MCP `TestStoryNavTool`；ADR `docs/decisions/0038-story-navigation-layer.md`。
- **故事大文档后续修复（P5 虚拟滚动 / 快速 XML 解析 / 批内 id 缓存 / 人设边界）**：
  - **P5 WebUI 场树虚拟滚动**：`Story.tsx` 新增 `SceneTreeList`（固定行高 34/28px + 前缀偏移 + 二分找可视窗口 ±320px overscan；选中行滚动到可视区；`.story-tree` overflow hidden + 滚动 `.story-tree-list`，移动端 60vh 上限）；`IssueList` 只渲染前 200 条并给「显示全部」。5000 场夹具实测 ~625 DOM 节点（原 ~10.5 万）、树内 47 个按钮，滚到底渲染 sc4993–sc4999，选中正常出场景表单。
  - **快速 XML 扫描器** `internal/story/xmlfast.go`：字节级扫描规范形态（元素/双引号属性/文本/prolog/实体与 CRLF 归一），不认识的结构（注释/CDATA/单引号/命名空间/畸形）回退 encoding/xml（`parseXMLTreeSlow`）。18.5MB parse 386→210ms、61MB 1.83→1.08s。
  - **批内 id 缓存** `Document.idSet`：`allIDs` 在单批 Apply 内缓存；add_scene/beat/block 写入新 id、remove 清缓存（保持“删除后 id 可复用”语义）、clone 置 nil。30k 文档 Apply(100 ops) 3.44s→0.27s；CLI apply t3/t5/t7：1 op 0.15/0.35/1.65s、100 ops 0.25/0.63/2.46s。
  - **personascan 边界**：系统提示新增「不要仅因简短/戏剧化就标记金句、口头禅、玩笑、嘲讽、反问或宣言，只有内容与内核/当前状态矛盾才算；拿不准就不报（或置信度 < 0.6）」。三体 ep02 复跑：25 units / 0 findings（含 s9 史强「虫子」句）。
  - 测试：`xml_fast_test.go`（快速/慢速树等价+回退、TestBatchIDCache）；`verify_fix.py` 重跑通过；浏览器实测 5000 场渲染；ADR `docs/decisions/0037-story-large-doc-ui-xml-fast-persona-boundary.md`。
- **故事框架压测 / 三体改编 / DeepSeek 接入修复（性能、改编工作流、导出、配置）**：
  - **P1 to-timeline 去二次方**：`timeline.Build(doc, ops)`（`internal/timeline/build.go`）——就地批量构建、不克隆、单次 Validate/revision；`add_overlay`/`add_clip`/`add_marker` 走增量 id 索引（`buildIndex`，遇非 add op 懒重建；`add_marker` 末尾一次稳定排序），`story to-timeline` 一次 Build 完。实测 1200 场 41.5s→1.0s、5000 场 470s→1.26s、30000 场外推≈4.7h→4.3s。
  - **P2/P4 check 内存与 O(n²)**：`knownCache`（每 (角色,拍) 一张 map）改为成员索引 `knownAt`（最早锚点 + carry 已知 + public）；`fact_unestablished` 单遍集合、`memory_conflict` 单遍分组、states/relations `hasEarlier` 按分组排序、`characterCause` 改为 `causeIndex`（按场预置 flag 最小拍、按 (角色,场) 惰性求 turn/reveal 在场拍、knowledge/memory/arc turn 最早拍）。实测 t7 9.56s/1748MB→2.40s/443MB，t5 0.98s/200MB→0.51s/134MB，稠密账本 1.52s→0.27s。
  - **P3 apply 克隆**：`Document.clone()`（`clone.go`，与 JSON 往返等价：空 omitempty 切片归一为 nil、丢 Carry/SeriesScope，深拷贝所有切片与 Shot 指针）替代 `Apply` 的 JSON 深克隆；t5 文档 clone 309ms→3.6ms，进程内 Apply(1 op) 19ms（CLI 仍主要花在 XML 解析/打印）。
  - **A1 系列级内核覆盖**：`SeriesScope`（`series_scope.go`，LoadFile/CheckFile 对 series 成员自动挂上）：聚合全部剧集的 covers/omits，`kernel_uncovered` 只在全系列都没覆盖/省略时报告；`series check` 各集共用同一 scope。
  - **A2 内核事实与跨集事实继承**：`Document.KernelFacts`（LoadFile/CheckFile 从 ip 内核注入，随 Apply 克隆保留、不写进 script.xml）与 `SeriesCarry.Facts`/`CarriedKnowledge.FactText`；读路径统一用 `effectiveFacts()`（本地 ∪ 内核 ∪ 前集，按 id 本地优先）——Validate 接受内核事实，POV knows/secrets、audience/irony、leakscan 都不再因未重复声明而丢失（三体 ep02 汪淼 POV knows 恢复 f5/f6）。
  - **A3 导出显示名**：Fountain cue、novel 对白、storyboard 对白用 `Character.Name`（无 name 回退 id）。
  - **A4 节奏系数**：文档级 `dialogueCps`/`actionCps`/`sceneBaseSeconds`/`shotSeconds`（`set_meta` 与 XML 根属性；0=默认 5/8/0/2），`sceneEstimateSeconds` 按系数与每场基准时长计。
  - **A5 扫描调优**：leakscan 默认 `--min-confidence` 0.6→0.75（推断性告警默认收起，可显式降低）；personascan 只扫描「≥2 个内核字段或有 state」的角色（单 want 的 NPC 跳过）。
  - **C1/C2/C3**：`provider add --default cap=model` 同时写全局 `models.defaults.<cap>=<id>/<model>`（已带 `/` 的原样；文本输出提示）；`--ops` 帮助与 SKILL 提示大批次用 `@file`（Windows 内联 >~30KB 超命令行上限）；`/api/story/*` POST 统一 `decodeStoryBody`（`io.LimitReader` 16MB 上限）。
  - 顺手把 CI gofmt 报错的 5 个既有文件（ocr/ocr.go、ocr/registry.go、protocol/types.go、understand_test.go、vector/vector.go）格式化。
  - 测试：`story_fixes_test.go`（clone 等价、内核事实继承、系列内核覆盖聚合、carry facts、导出姓名、节奏系数、leakscan 默认阈值、personascan 薄人设跳过）＋ `internal/timeline/build_test.go`＋ CLI `TestProviderAddDefaultSetsGlobalDefault`；ADR `docs/decisions/0036-story-scale-and-adaptation-fixes.md`；`go test ./...` 全绿。
- **故事闭环补全：WebUI 表单与展示 + 系列层（series.xml 跨集继承）**：
  - WebUI 故事页（`Story.tsx` + i18n + 重建 dist）：场景表单新增场卡（goal/conflict/outcome/valueShift）与本场 `targetSeconds`；剧本页顶部行编辑整集 `targetSeconds`（`set_meta`）；场树标「场卡」并有场景上/下移；节拍卡编辑 `characters`（本拍在场）并有上/下移；块编辑器与新增块支持对白 `intent` 并有块上/下移（↑/↓ 走 `move_scene`/`move_beat`/`move_block` 的 `index`）；`ROLES` 加 obstacle/complication/decision/reversal；POV 面板渲染 `sceneCard`（场景头/脊柱/beats）、`cast`、`learns`、`secrets`（红线）、`audience`、`irony`、`arcs`；检查面板显示 `runtime`（`~Ns (N pages) / target` 与逐场秒数）；约 40 条 i18n 英译；`tsc --noEmit` + `vite build` 通过（新 `internal/webui/dist` bundle）。
  - 系列层 `series-source@1`（`internal/story/series.go`）：`series.xml` = 有序剧集清单（`episode id path title`，path 相对 series.xml 所在目录）；ops `set_meta name`、`add_episode`（id 自动 `ep1`…、path 必填、after|index）、`update_episode`、`move_episode`、`remove_episode`（同一原子批 + revision CAS）；`Validate` id/path 唯一；canonical XML + Load/Save。CLI `vivat story series create|show|apply|check`，MCP `vivat_story` 动作 `series_create|series_show|series_apply|series_check`，toolbox schema/描述与 `story --help` 同步。
  - 跨集继承（`internal/story/series_carry.go`）：`FindSeriesForFile` 在脚本同目录或父目录找列出它的 `series.xml`；`LoadFile`/`CheckFile` 自动挂到 `Document.Carry`（不序列化；坏系列不阻塞读取）。Carry = 前面各集结束时的账本：非公开知识（按 character+fact，含 belief/via/集标签）、每人最后 state、每对 (from,to) 最新 relation、每人的记忆流、已向观众揭示的非公开事实；`knownFactsAtPositionWith`（carry 锚在本集开始前，本集条目可覆盖）、`currentStateAt`、`currentRelationsAt`、`memoryStreamAt`（carry 记忆在前，`At` = `ep01/b1`，仍受 24 条上限）、`audienceFactsAt`（`At` = 揭示它的剧集）、`fact_unestablished` 都计入 carry；事实按 id 匹配（各集自行声明用到的事实）。`POVContext.Series{series, episode, prior}` + CLI `story pov` 打印 `series: 雨夜 · episode ep02 (carried from ep01)`，被继承知识显示 `learnedAt ep01`。
  - `CheckSeriesFile`（`series_check.go`）：按序对每集带着 carry 做 Check，issue 带 `CheckIssue.Episode`；`series_episode_missing`/`series_episode_invalid`（error）；逐集汇总（场/节拍/块/估算秒/错误警告）与全系列总时长。
  - 未做（有意）：系列层 WebUI 界面（清单用 CLI/MCP/ops 维护）；flags 不跨集继承；草稿/批注交给 git。ADR `docs/decisions/0035-story-webui-forms-and-series.md`。
  - 测试：`series_test.go`（清单 ops/XML、ep01→ep02 carry 的 POV/检查/泄露正反例、缺失剧集、未列入系列）＋ CLI `TestStorySeriesCLI` ＋ MCP `TestStorySeriesTool`；前端 typecheck/build；`go test ./...` 全绿。
- **故事写作闭环（场卡 / POV 简报 / 观众与反讽 / 节奏 / 台词意图）**：
  - 场卡（戏的脊柱）：`Scene` 新增 `goal`（此场 POV 想要什么）/`conflict`（什么阻挡）/`outcome`（此场转向什么）/`valueShift`（价值翻转，如「安全 → 危险」）/`targetSeconds`（本场时长目标）；ops `add_scene`/`update_scene` 支持，XML 场景属性 `goal conflict outcome valueShift targetSeconds`；`check` 新增 `scene_spine_missing`（warning：缺 goal/conflict/outcome 的场，不影响 OK）。`POVContext.SceneCard` 带上场景卡：场景头、notes、脊柱与 beats。
  - POV 包成为写作现场简报：新增 `sceneCard`、`cast`（在场者 id/name/voice）、`learns`（本场内赢下的知识条目，`learnedAt` 指向节拍）、`secrets`（本场结束仍未知的非公开事实——红线：角色绝不能提到/暗示/据此行动）、`audience`（观众已知：public + 此前场的 `reveals`，`at` 为揭示它的节拍）、`irony`（观众知而此角色开场尚不知——戏剧反讽/悬念）。`knows` 仍为「本场结束时已知」；既有不变量保持：未知事实绝不混入「已知」，只以显式标注的红线/反讽出现。CLI `story pov` 文本输出新增 scene / scene card / notes / beats / cast / learns here / secrets / audience knows / irony 段。
  - 观众账本为派生实现（`internal/story/audience.go`：`audienceFactsAt`、`audienceIronyAt`）——不需要额外记账，`reveals` 即记录。
  - 节拍角色扩充：新增 `obstacle`（受阻）/`complication`（节外生枝）/`decision`（抉择）/`reversal`（反转，计入场内 turn 功能）；未知角色提示列出完整词表（`KnownRoleList`）。
  - 台词意图：`Block.Intent`（dialogue 专用；说话人想用这句拿到什么——潜台词，不导出）；ops `add_block`/`update_block` 支持 `intent`（非对白报错；改 kind 会清空），XML `<dialogue intent=…>`，校验「intent 仅对白」。
  - 节奏：`Document.TargetSeconds`（`set_meta` / XML 根属性 `targetSeconds`）开启集级节奏规则，`Scene.TargetSeconds` 为本场目标；`EstimateRuntime(doc)` → `RuntimeReport{targetSeconds, totalSeconds, pages, scenes[{scene, seconds, pages, targetSeconds}], issues}`（只算已写 block；对白 ≈5 字/秒、正文 ≈8 字/秒、shot 取 durationSec 否则 2s；1 页 ≈ 60s）；设了集目标时：`episode_runtime`（估算偏离 >15%）、`opening_hook_missing` / `ending_hook_missing`（首/末场需 hook 或 cliffhanger 角色，或 hook / cold-open 装置）；设了场目标时：`scene_over_target`（超出 >25%）。`CheckReport.Runtime` 随 `story check`（JSON 与文本行 `~Ns (N.N pages) of Ns target`）返回并合并节奏问题（均 warning）。
  - 写作流程文档：bundled `story-writing` 技能按闭环重写（先写场卡 → 取 POV 简报含红线/反讽 → 按角色与 intent 写、标 mentions/reveals → check 消错与工艺警告 → 小批 CAS 修订，含 move ops）；主 SKILL、toolbox 描述、`story --help` 同步；ADR `docs/decisions/0034-story-writing-loop-closure.md`。
  - 测试：新增 `internal/story/story_writing_test.go`（场脊柱与节奏字段 + XML 往返 + intent 限制、新角色与 turn 功能、POV 场景卡/cast/learns/secrets/audience/irony、节奏估算与钩子/预算检查及 check 合并）；既有零 issue 基线改用 `dropCode(issues, "scene_spine_missing")`，POV 相关断言改为「secrets 含、knows 不含」（story/knowledge/cli/mcp）；`go test ./...` 全绿。WebUI 表单（场卡/节奏输入、POV 新段展示）未动。
- **故事模型语义修订（按拍知识 / 节拍在场 / 弧光继承 / 角色归因 / 挪动 ops）**：
  - 知识账本按拍求值且“最新优先”：`at` 为节拍则从该节拍起、为场则从该场起生效（含）；同一角色同一事实可在不同锚点有多条（信念可修正/变化），取不晚于该位置的最新一条；`Validate` 仅拒绝重复的 `(character, fact, at)`。ops：`add_knowledge`（重键含 at）、`update_knowledge`/`remove_knowledge` 以 character+fact+at 为键（该配对只有一条时可省略 at，多条须给 at；换锤 = 同一批 remove+add）。新增 `knownFactsAtPosition` / `knownFactSetAtPosition`（按 [场, 拍] 位置），`knownFactsAt` 为“该场尾声”（POV 包）；`check` 的 `knowledge_leak` 改为按块所在节拍判定，`reveal_not_recorded` 仍按场尾；`leakscan` 按（场,知情者）的知识集合分段扫描（后来才获得的事实对前面的块仍是秘密）。
  - 节拍级在场 `Beat.Characters`（XML `<beat … characters="a,b">`，ops `add_beat`/`update_beat` 支持，校验必须是已声明角色）；`beatHasCharacter`：有显式名单则以它为准，否则 = 场 POV / 该拍对白的说话人 / （在 casts 中且该拍有块 `reveals` 的目击者）。派生记忆、`memory_without_witness`（节拍锚点）与弧光转折的 flag/reveal 归因均改用它，场 cast 本身不等于每拍在场。
  - 弧光内核继承：`effectiveArcCore` 把弧光的 want/need/lie/truth 空字段继承自 `Character` 内核（非空覆盖）；覆盖值与角色非空内核不同的为 `arc_core_conflict` warning；`POVContext.Arcs` 输出弧光及其生效内核，CLI `story pov` 打印 `arcs (n):`。
  - 因果归因限定到角色：`characterCause` 取代场景级 `sceneCauses`（节拍 ≤ 锚点：有 flag 变化，或该角色在场且为 turn 功能/有 reveal；或该角色本场获得的知识/记忆/弧光转折），`state_without_cause`/`relation_without_cause` 改用；`arcTurnReasons` 的 flag/reveal 只在角色于该拍在场时计入。
  - 新增 `move_scene`（`scene`, `after`|`index`）、`move_beat`（`beat`, 可选 `scene` 目标, `after`|`index`）、`move_block`（`block`, 可选 `beat` 目标, `after`|`index`）：就地重排、ID 与锚点（payoff/knowledge/state/arc turns/relation……）不变；缺目的地报 `after or index is required`。
  - 文档：ADR `docs/decisions/0033-story-ledger-semantics-revision.md`；`story --help`、toolbox 描述、主 SKILL 与 bundled `story-writing` 技能同步；测试：新增 `internal/story/story_semantics_test.go`（按拍知识、信念演化、leakscan 分段、节拍在场与派生记忆、弧光内核继承、角色归因、弧光转折在场、move ops + XML 往返）并更新 `knowledge_test.go`/`memory_test.go` 夹具；`go test ./...` 全绿；WebUI 表单（节拍 characters 编辑/挪动按钮）未动。
- **关系账本 + 弧光重放 + 人设崩坏扫描 + WebUI 表单**：
  - 关系 `Relation{from, to, at?, kind?, stance?}`（空 at=开场起；同一对 (from,to) 取不晚于该场的最新条目）：ops `add_relation`/`update_relation`/`remove_relation`（禁止自指、至少 kind 或 stance）；XML `<relation from to at kind stance/>`；`currentRelationsAt` 并入 POV `relations`，CLI `story pov` 打印 `relations (n):`，`check` 新增 `relation_without_cause`（非首个关系变化所在场无 turn/flag/knowledge/memory/arc 原因）与 `relations` 计数。
  - `story simulate` 弧光重放：`SimulationReport.Arcs{id, character, changed, total, turns[{beat, changed, reasons}]}`；每个 turn 节拍检查对角色是否有变化（可达时 flag sets/clears、块 reveals、state/relation/knowledge/memory 锚定在该节拍或所在场），无变化报 `arc_turn_idle`（warning；并入 check）；CLI 文本输出 `arc <id> (<char>): n/m turns changed` 与 ✓/✗ 原因，JSON 带 `arcs`。
  - LLM 人设崩坏扫描 `vivat story personascan <dir> [--scene] [--provider --model] [--min-confidence 0.6] [--timeout] [--json]`（MCP `vivat_story action=personascan`）：按（场, 有内核或生效 state 的角色）发送 CORE / CURRENT STATE / 最近记忆 / PRESENT / 该角色 blocks，要求 JSON findings「out_of_character | unmotivated_shift | contradiction」；过滤非法块/低置信度/去重，finding → `persona_drift` warning（advisory，不并入 check）；经 internal/ask，可注入桩。
  - WebUI 表单（`StoryForms.tsx`，POV 面板）：动态状态表单（goal/mask/tension → add/update/remove_state）、关系表单（对象/类型/态度/从开场起 → add/update/remove_relation）、弧光区（列表删除 + 添加/更新 id/character/from/to/turns/want/need/lie/truth）；POV 面板显示生效 relations；检查页显示弧光重放（n/m + ✓/✗ 原因/idle）；i18n 追加 33 条；dist `index-DyccreP5.js`。
  - 测试：`internal/story/relations_test.go`（关系 ops/POV/检查/XML、TestSimulateArcTurns）+ `personascan_test.go` + CLI `TestStoryRelationsArcReplayCLI` / `TestStoryPersonascanCLI` + MCP `TestStoryPersonaScanTool`；WebUI typecheck/build 通过；ADR `docs/decisions/0032-relations-arc-replay-persona-scan.md`；`go test ./...` 全绿。
- **人物内核 / 动态状态 / 弧光（`state` · `arc`）**：
  - 角色内核：`Character` 新增 `want`（驱动欲望）/`need`（抗拒的需要）/`lie`（相信的谎言）/`truth`（必须接受的真相）/`wound`（伤口），可选；XML `<character … want need lie truth wound/>`；character ops 支持。
  - 动态状态 `State{character, at(场/节拍 id), goal?, mask?, tension?}`：ops `add_state`（至少一个字段）/`update_state`/`remove_state`（character+at 键）；`currentStateAt` 取“不晚于该场、话语位置最大”的条目（同场 beat 锚点胜于 scene 锚点）；POV 包新增 `state` 与内核字段，CLI `story pov` 打印 want/need/lie/truth/wound 与 `state @anchor: goal=… · mask=… · tension=…`，WebUI POV 面板显示内核行与「当前状态（目标/面具/矛盾）」。
  - 弧光 `Arc{id, character, from, to, want?, need?, lie?, truth?, turns[]}`：ops `add_arc`（自动 `arc1`…）/`update_arc`/`remove_arc`；`Validate`：id 唯一、角色存在、from/to 必填、turns 指向存在的 beat。XML `<state …/>` `<arc …/>` 解析/打印往返。
  - 检查：`arc_turn_missing`（warning：弧光未声明转折节拍）、`state_without_cause`（warning：非首个状态条目所在场没有 turn/reveal/payoff/resolve/cliffhanger 节拍、无 flag sets/clears、无 knowledge、无 memory、无 arc turn 作为原因）；`CheckReport.states/arcs` 与 `Counts.states/arcs`。
  - 测试：`internal/story/arc_test.go`（内核心/state/arc ops 与校验、currentStateAt 排序、POV 内核+状态、arc_turn_missing/state_without_cause、XML 往返）+ CLI `TestStoryStateArcCLI`；WebUI typecheck/build 与 dist 更新；toolbox/SKILL/story-writing 同步；ADR `docs/decisions/0031-character-state-and-arcs.md`；`go test ./...` 全绿。
- **人物情景记忆（`memory` 账本 + POV 记忆流）**：
  - 模型：`script-source@1` 新增 `Memory{character, at, text, feeling?, salience? (0–1 默认 0.5), distortion?, event?, via?}`（`at` 场/节拍 id；`distortion` 记为“实际是怎么样的”对照；`via` 如 `toldBy:mo` 表示非亲历）；XML `<memory character="…" at="…" feeling="…" salience="0.9" distortion="…" event="…" via="…">text</memory>`；ops `add_memory`/`update_memory`/`remove_memory`（character+at 为键）；`Validate` 校验角色/at/文本/salience/重复。
  - 派生与 POV 记忆流：`memoryStreamAt` 把“早于当前场、该角色在场（scene.characters）的节拍”派生为记忆（文本=节拍摘要或首块正文截断 80 字；同 beat 有手写记忆则以手写替换）；`BuildPOVContext` / `story pov` 新增 `memories`（按时间序；超过 24 条保留 salience 最高/最近的 24 条再按时间排序；不含当前场及之后的记忆）。
  - 检查：`memory_without_witness`（warning：记忆锚定在场里但角色不在 cast 且无 via）、`memory_conflict`（warning：同一内核 event 两个角色的手写记忆文本不同——不可靠叙述时属有意）；`CheckReport.memory` 与 `Counts.memory` 计数；`story check --json` 带 `memory`。
  - 表面：CLI `story pov` 文本输出 `memories (n):`（[at · scene] text（feeling）[derived / salience / via / event / remembers it as: …]）；WebUI POV 面板新增「情景记忆」列表（情绪、记成了、via、派生）；toolbox/SKILL（含 story-writing bundled skill）同步。ADR `docs/decisions/0030-character-episodic-memory.md`。
  - 测试：`internal/story/memory_test.go`（ops/校验表/XML 往返、POV 派生/替换/时序/当前场排除/24 条上限/摘要为空回退正文、memory_without_witness 与 via 消除、memory_conflict 与相同文本不报）+ CLI `TestStoryMemoryCLI`；WebUI typecheck/build；`go test ./...` 全绿。
- **WebUI 故事页（`#story`）**：
  - 新增 `web/src/pages/Story.tsx`，侧栏导航加入「故事」（聊天与资产之间，icon edit），路由 `#story`（别名 stories/script）；路径输入记住上次目录（localStorage `vivat.story.path`）并自动加载，支持「新建」创建 script.xml。
  - 布局：左场景/节拍树（场头 + POV 徽标、嵌套节拍、内联新增场景）；右标签页「剧本 / POV / 检查 / 导出/投影 / 装置 / IP 内核」。剧本页：场景表单 + 节拍卡（role/摘要保存、删除、device/payoff/tags/covers/when/sets/clears 只读行）+ 按类型的块编辑器（正文、mentions/reveals、dialogue 角色与括号、shot 景别/运镜/时长/ref）+ 新增块/节拍，全部走 `/api/story/apply` + expected_revision CAS（409 冲突提示并刷新）。
  - POV 标签：按场/角色取 POV 包并可「记录获知」；检查标签：运行检查（OK/FAIL、修订、错误/警告数、kernel、issues）与运行重放（可达/总数、initial→final flags、steps 表 ✓/✗、+flag/-flag）；导出/投影标签：script/novel/storyboard 预览、投影到 TLML（默认输出 `<故事目录>-timeline`，refs auto|off、覆盖、结果统计）；装置标签：内置+用户装置列表、说明/参数表单、实例化到场景（新 HTTP `POST /api/story/instantiate`）；IP 内核标签：加载同目录 ip.xml、事件列表与内核检查。
  - i18n 新增约 110 条英文词条；`app.css` 故事页样式（响应式单列）；重建 WebUI dist（`index-Cj83Zh2-.js` / `index-CtuONGLC.css`）。ADR `docs/decisions/0029-webui-story-page.md`；验证：`npm run typecheck` + `npm run build` 通过、`TestStoryAPI` 增补 instantiate 用例、实机浏览器走通加载/POV/检查/重放/装置实例化/块编辑保存/导出预览/投影/内核显示；`go test ./...` 全绿。
- **LLM 文本级泄露扫描（`vivat story leakscan`）**：
  - `internal/story/leakscan.go`：`LeakScan(ctx, doc, opts)` 按（场, 知情者）分组扫描——叙述块（prose/action/shot）归场 POV，dialogue 归说话人，note/transition 忽略；每组已知 = `knownFactsAt`（含误信展示），秘密 = 该角色此刻还不知道的非公开事实；无秘密或无块的单元跳过；`--scene`（场或节拍 id）限定单场。Prompt 列 KNOWN FACTS / SECRET FACTS / BLOCKS（16k 字符预算）要求严格 JSON findings（block/fact/quote/reason/confidence）。`ParseLeakFindings` 容忍代码块/前后散文（取首个 `{`…末 `}` 或 `[`…`]`），过滤非法 block/非秘密 fact、低于 `--min-confidence`（默认 0.6，缺省置信按 1.0）、按 scene+block+fact 去重并排序。
  - 报告 `LeakScanReport{ok,name,revision,scenes,units,findings,issues}`；每条 finding 生成 severity=warning、code=`knowledge_leak_llm` 的 issue（含 block/scene/quote/reason/confidence）；`ok`=无 finding；**不并入** `story check`/`simulate`（确定性检查仍是闸门）。
  - 表面：CLI `vivat story leakscan <dir|script.xml> [--scene <id>] [--provider --model] [--min-confidence 0.6] [--timeout 2m] [--json]`（经 `internal/ask` 调配置文本模型；JSON format `vivat.cli-story-leakscan@1`；有 finding 退出 1）；MCP `vivat_story action=leakscan`（scene/provider/model/min_confidence）；toolbox schema、`story --help`、SKILL 同步。ADR `docs/decisions/0028-llm-text-level-leak-scan.md`。
  - 测试：`internal/story/leakscan_test.go`（核心流程、prompt 已知/秘密切分、过滤与阈值、scene/beat 过滤、Ask 错误传播、ParseLeakFindings 多形态、无秘密零调用）+ CLI `TestStoryLeakscanCLI` + MCP `TestStoryLeakScanTool`（均用可注入的模型调用桩）；`go test ./...` 全绿。
- **叙事装置插件包（`$VIVAT_HOME/devices/*.json`，`vivat story devices add|remove|validate|dir`）**：
  - `internal/story/device_packs.go`：包格式 `{"name":"acme","devices":[Device…]}`；用户装置 id 必须为 `<namespace>/<name>`（小写两段，保留 `builtin/`）；`Device.Source` 标明 builtin/user。校验 `ValidateDevicePack`/`CheckDevicePackFile`：id 命名空间与 builtin/包内冲突、version≥1、category、label/guidance、params（唯一/类型 string|number|enum、enum 选项与默认值、number 默认值与 min–max）、beats（非空、key 唯一、role 合法、payoffKey 存在）；`InstallDevicePack` 校验并原样复制到 `$VIVAT_HOME/devices/<name>.json`（已存在需 force，跨包 id 冲突拒绝）、`RemoveDevicePack`、`InstalledDevicePacks`。
  - 目录加载：`Devices()/DeviceByID()` = 内置 + 有效用户包（损坏/冲突包跳过，每次调用新读，像插件工具）；`instantiate`（DeviceOps，节拍 id 前缀取装置短名）、`check`（beat_unknown_device 识别包内装置）、MCP `vivat_story devices/device/instantiate` 自动生效。
  - CLI：`vivat story devices [--category c] [--source builtin|user] [--json]`、`devices add <file.json> [--name <pack>] [--force]`、`devices remove <pack>`、`devices validate <file.json>`、`devices dir [--json]`；`story --help` 同步。ADR `docs/decisions/0027-device-plugin-packs.md`；SKILL/CHANGELOG/README 同步。
  - 测试：`internal/story/device_packs_test.go`（校验/安装/实例化 acme/price-tag、force/跨包冲突/卸载、非法 id/字段/params/beats 错误表、损坏包被忽略）+ CLI `TestStoryDevicesPackCLI`；`go test ./...` 全绿。
- **写作代理 bundled skill `story-writing`**：
  - 新增 `internal/skill/bundled/story-writing/SKILL.md`（随 skill catalog 自动发现并进入主 SKILL 索引）：给出「POV 包 → 写 → check → 修订」闭环——先 `vivat story show` 读状态，写某场前 `vivat story pov --scene <id>` 取该角色可知事实（绝不把其他角色秘密/全知真相带入），用 beat/block ops 写正文并标 `mentions`/`reveals` 与 knowledge 记账，`story check` 修掉 `knowledge_leak`/`reveal_not_recorded`/场功能/装置/内核锚定/重放问题，可选 `story leakscan`，小批 `expected_revision` CAS 修订；同时概述人物/事实/场构建、flags+模拟、装置实例化、export、`to-timeline` 与内核锚定。
  - 主 `SKILL.md` 在 story 规则处提示加载 `story-writing`；测试 `internal/skill/story_skill_test.go`（bundled 加载、关键指令齐全、索引含 `story-writing`）；ADR `docs/decisions/0026-story-writing-bundled-skill.md`；`go test ./internal/skill` 通过。
- **HTTP 故事 API `/api/story/*`（为 WebUI 故事页铺路）**：
  - `internal/server/story_api.go`（`storyRoutes` 注册）：`GET /api/story/doc?path=`（counts+document）、`GET /api/story/source?path=`（原始 XML+revision）、`POST /api/story/create`（name/form/force，已存在无 force 409）、`POST /api/story/apply`（ops 支持数组/`{ops:[…]}`/单 op/JSON 字符串；`expected_revision` 冲突 409 带 revision/expectedRevision；`dry_run`）、`GET /api/story/check`（始终 200，`ok` 为结论）、`GET /api/story/simulate`（initial/final、reachable/unreachable、issues、steps）、`GET /api/story/pov`、`GET /api/story/export`、`POST /api/story/to-timeline`（透传 BaseDir 与 refs；目标已存在无 force 409）、`GET /api/story/devices|device`（device 未知 404）、内核 `GET /api/story/kernel`、`GET /api/story/kernel/check`、`POST /api/story/kernel/create|apply`；方法不符 405、缺参 400、加载/ops 错误 400、保存错误 500。
  - 未做 WebUI 故事页（前端 dist 仍由并发会话改动；`/api/tool/vivat_story` 通用桥已可用）。测试：`internal/server/story_api_test.go`（`TestStoryAPI` 覆盖 create/apply+CAS/conflict/doc/source/check/pov 过滤/泄露/simulate 未满足/export/devices/device 404/to-timeline+409+force；`TestStoryKernelAPI` 覆盖内核 CRUD/冲突/show/check 与同目录锚定 check）；ADR `docs/decisions/0025-story-http-api.md`；`go test ./...` 全绿。
- **世界状态 flags + 重放验算（`vivat story simulate`）**：
  - 模型：文档级 `flags`（`Flag{id, desc, initial}`，初始为真）与 beat 级 `when`（前置）/`sets`/`clears`（效果，先 clears 后 sets）；XML 为 `<flag id="…" desc="…" initial="true"/>` 与 `<beat … when="a" sets="b" clears="c">`；ops 新增 `add_flag`（自动 `fl1`…）/`update_flag`/`remove_flag`（被 beat 引用拒绝），`add_beat`/`update_beat` 支持 when/sets/clears；`Validate` 校验 flag id 唯一与引用存在。
  - 重放 `story.Simulate(doc)`：按话语顺序遍历 beat，初始状态 = initial flags；前置全部满足才触发并应用效果（未触发 beat 的效果不应用）；报告 `precondition_unmet`（未满足，error）、`quest_chain_deadlock`（任务链结算拍前置未满足，error）、`flag_never_set`（非初始且无 beat 设置，warning），并输出 initial/final 集合、可达/不可达计数与逐拍 steps（met/unmet/applied `+f`/`-f`）。`story check` 汇总同一批模拟问题并新增 `flags` 计数。
  - 命令：CLI `vivat story simulate <dir|script.xml> [--json]`（文本输出摘要行、✓/✗ 逐拍步骤与问题；不 OK 退出 1）；MCP `vivat_story action=simulate`；toolbox/SKILL/`story --help` 同步。ADR `docs/decisions/0024-world-flags-and-replay-simulation.md`。
  - 测试：`internal/story/simulate_test.go`（基础重放、前置失败与效果跳过、任务链死锁、flag ops/校验、XML 往返）+ CLI `TestStorySimulateCLI` + MCP document flow 的 simulate 断言；`go test ./...` 全绿。
- **`shot.ref` → 真实 TLML clip 投影（`vivat story to-timeline --refs auto|off`）**：
  - `story.ToTimelineOptions` 新增 `BaseDir`（story 文件目录，用于解析相对 ref）与 `Refs`（`auto` 默认 | `off`）；`resolveShotRef` 解析 `asset:<id>`/`asset_<id>`（资产库查 MediaType，image/video 有效）与本地路径（相对 BaseDir、存在且非目录，按扩展名判 image/video，返回绝对路径）；缺失/不支持的类型退回文字卡。
  - `refs=auto`：可解析的 shot 生成 `add_clip`（id=块 id、src、at=游标、for=时长；TLML 自动落到视频轨），不再产出文字卡；时长优先 `shot.durationSec`，视频无时长时用 `timeline.ProbeResolved`+`SourceDuration` 探测（>0 取整到 0.01），否则默认 `--shot-seconds`（2s）；图片只认 durationSec/默认。`refs=off` 恢复全部文字卡。结果新增 `clips` 计数；CLI/MCP `to_timeline` 透传 `BaseDir`+`refs`（MCP/toolbox 增加 `refs` 参数），CLI 文本摘要显示 clips/cards/captions/markers。
  - 测试：`internal/story/timeline_project_test.go` 新增 `TestProjectToTimelineRefs`（相对路径/资产/图片/缺失回退/探测失败默认时长/8.5s 混排时长与 clip at·for·src/`timeline.CheckFile` 通过/refs off/非法 refs）与 CLI `TestStoryToTimelineRefsCLI`；ADR `docs/decisions/0023-shot-ref-clips-in-projection.md`；SKILL/toolbox 描述同步；`go test ./...` 全绿。
- **故事文档改用 XML 源格式（`script.xml` / `ip.xml`）**：
  - `internal/story/xml.go`：`script-source@1` 源文件改为 `script.xml`（根 `<script version="1" name form revision ip omits adds>`；子元素 `<character>`/`<fact>`/`<knowledge>`/`<scene>`；场下 `<beat … tags covers>`；块按类型为 `<prose|action|dialogue|shot|transition|note id mentions reveals …>`，文本作为元素内容，dialogue 带 character/parenthetical、shot 带 framing/movement/durationSec/ref）；`ip-source@1` 改为 `ip.xml`（根 `<kernel version name revision>`，`<character>`/`<fact>`/`<event id title storyTime characters requires variant>summary</event>`）。属性直接挂在层级元素上、闭合标签显式、逐行 diff 友好。
  - 序列化确定：固定属性顺序、2 空格缩进、首行 XML 声明、尾换行；列表用逗号属性（characters/tags/covers/omits/adds/mentions/reveals/requires）；布尔仅 true 时打印；空元素自闭合；多行文本原样保留（仅转义 & < >）；属性内 `& < > "` 转义且换行/制表符写成字符引用（属性保持单行、往返无损）。解析严格：根元素、未知元素/属性、容器杂文本、非法布尔/数字均报元素上下文错误。
  - 只认 XML：不保留旧 JSON 读取（无 JSON 回退解码、目录/内核不探测旧文件名）；JSON tag 仅保留给内存深拷贝与 MCP payload。CLI/MCP/toolbox/SKILL/ADR 0016–0021 引用全部改 .xml；新 ADR `0022-story-xml-source-format.md`。
  - 测试：新增 `internal/story/xml_test.go`（完整文档/内核往返、CSV 列表、belief/锚定字段、多行与特殊字符、属性换行转义、逐字节确定重打、解析错误表）；既有 story/cli/mcp 测试在 XML 源上全部通过；ADR `docs/decisions/0022-story-xml-source-format.md`；`go test ./...` 全绿。
- **表情包描边 + 透明导出**：
  - TLML `<effect>` 新增 `<outline color="#ffffff" width="4"/>`（`color` 可选默认 `#ffffff`，`width` 合成像素 0–200 默认 4）：`parseEffectNode` 严格校验（坏色值/越界/未知元素报错），`PrintTLML` 往返无损；`set_effect` 新增 `outline { color?, width? }`（缺省字段沿用既有 outline）与 `clearOutline`，并与调色/key/regions 合并保留；`commands.json` 与 skill 文档同步。
  - 描边渲染在 clip 图层上（`paint → key → outline → regions → masks`）：`web/src/nle/timeline/outline.ts`（与 NLE 内核同源）在 alpha 掩膜上做精确欧氏距离变换（Felzenszwalb 1D 下包络逐行逐列），`width + 0.5 - dist` 作为描边 alpha，原图按直通 alpha 叠在描边之上，柔边保留自身颜色；`effects.ts` 的 `ClipEffect.outline`、`canvas-compositor.ts` 同步，并新增透明底模式（`background: 'transparent'` 清屏而非铺黑）。
  - 透明 PNG/WebP 快照：`timeline snapshot --transparent`（MCP `transparent`、HTTP `/api/timeline/snapshot`、WebUI 高级工具）清空背景到 alpha 0 并保留 alpha；`--format jpeg|png|webp`（MCP/HTTP `format`、WebUI 下拉）选编码，缺省跟随 `--transparent`（PNG，否则 JPEG）；`--transparent --format webp` 输出 8-bit alpha 的紧凑静图，`--transparent --format jpeg` 报错；默认扩展名按格式 `.jpg/.png/.webp`。
  - 透明 GIF / WebP 动图：`timeline export --container gif|webp`（CLI/MCP/project export/HTTP/WebUI 均可；命名 `.gif`/`.webp` 自动识别容器）由导出页逐帧合成透明底画面：GIF 用纯 TS GIF89a 编码器（255 色 median-cut、1-bit alpha、disposal 2 循环、相同帧合并延迟）；WebP 每帧用画布原生 WebP 编码（VP8+ALPH），再由共享 `packages/shared/src/timeline/webp.ts` 组装动画容器（VP8X + ANIM + ANMF、全幅不混合、去掉逐帧 ICC 配置），保留 8-bit alpha、体积更小；新增预设 `sticker`（512×512 @15fps）与 `sticker-small`（240×240 @12fps）；`gif`/`webp` 与 `--audio-only` 互斥。
  - 透明 WebM 视频（视频抠像叠加素材）：`timeline export --container webm --transparent`（CLI/MCP/project export/HTTP/WebUI 透明复选框；`--transparent` 仅 WebM，MP4/MP3 报错）。导出页画布改 alpha 上下文、清空背景并用 MediaBunny `CanvasSource(..., alpha:'keep')`（双并行 VideoEncoder 编码 alpha 灰度 + WebM VP9/VP8 BlockAdditional side data，`AlphaMode=1`，不新增依赖）；音轨/位率/时长照旧；透明 WebM 可再作为上层 clip 叠加回时间线。实测 256×256 15fps 带音轨导出 20.3KB：`ffprobe` vp9 `alpha_mode=1` + opus，ffmpeg 解码 6 帧四角透明、半透明边缘 25580 像素，音轨 −13.0dB；叠回蓝底时间线快照四角透蓝 `(31,64,159)`、中心主体 25500+ 像素。
  - 页面与 WebUI：重建 `internal/timeline/pages/` 的 `timeline-snapshot-page.js`、`timeline-export-page.js`（保留 `/bundle/` 素材根标记；`timeline-runtime.js` 沿用上条同步结果）；WebUI NLE Inspector 新增「Outline」区块（启用/清除、白/黑/取色器、宽度），高级工具快照支持透明 + 格式选择、导出容器增加 gif/webp 与透明复选框；重建 WebUI dist（`index-CdNg8zDa.js`）。
  - 审查修复：合成器 layer 分支改为在合成 layer 时应用 clip 混合模式（修复 key/outline/mask 让 `blend` 失效）；`key + outline` 合并为单次 `getImageData/putImageData`；`keying.ts` 增加包围盒裁剪与平方色度距离提前裁切；GIF/WebP 导出加 600 帧 / 4000 万像素内存上限，WebP 去重只保留上一帧；`timeline snapshot` 未指定 `--format` 时按 `--out` 扩展名推断格式，显式格式与扩展名冲突报错；按标准 NLE 顺序改为 `paint(原色) → key → grade → outline → regions → masks`（调色/模糊在抠像之后、描边保持自身颜色）；`--container gif|webp --transparent` 明确报错；layer 降级时输出一次警告；预览端跨源媒体（`craft-local://media` / CORS 媒体）为 `<video>`/`<img>` 设置 `crossOrigin="anonymous"`（`web/src/nle/preview/frame-source.ts` 与同步的 runtime），修复 NLE 预览与 HTML 预览无法显示抠像/描边；合成器 `applyLayerLooks` 对 `getImageData` 失败兜底为原图并单次告警；motion 注册全局名统一为中性 `window.TimelineMotion.define`（`web/src/nle/timeline/{builtin-motion,motion-host}.ts`、`internal/timeline/data/motion-builtin.json`、Go 脚手架/校验、CLI/skill 文档与测试同步；worker 仍暴露 `CraftMotion`/`VivatMotion` 兼容别名，旧 `component.js` 两边都能直接运行），修复嵌入页面 `CraftMotion` 与模板 `VivatMotion` 不一致导致 `check --render`/motion 快照报 `reading 'define'` 的问题；字体别名也统一为中性 `TimelineFont-<id>`（`web/src/nle/timeline/{fonts,font-loader}.ts` 与 Craft 同步），嵌入页面 `internal/timeline/pages/{timeline-runtime,timeline-export-page,timeline-snapshot-page}.js` 从 Craft 重新同步（保留 `/bundle/` 标记，全局名随 Craft 重建为 `TimelineMotion`/`TimelineFont-`）；同步重建 WebUI dist（`index-CdNg8zDa.js`）。
  - 测试：`internal/timeline/outline_test.go`（TLML 往返/缺省/报错、`set_effect` outline/clearOutline/校验）；`export_presets_test.go` 预设数 5→7；`go test ./internal/timeline`、`go build ./...`、`cd web && npm run build` 通过。

- **MCP `vivat_story` 工具与 story pack**：
  - Toolbox：新增核心 pack `story` = `{vivat_story}`，并入 `core` / `video-editor` / `all` 组合（MCP 默认 core 13→14 工具，all 15→16）；`vivat_story` 策略默认 `KindWrite`，`show/check/pov/devices/device/kernel_show/kernel_check` 为 `KindRead`。
  - `internal/mcp/story.go`（payload format `vivat.mcp-story@1`）动作：文档 `create/show/apply/check/pov/export/to_timeline/instantiate`（`ops` 支持数组、`{ops:[…]}`、单个 op 对象或 JSON 字符串；`expected_revision` CAS、`dry_run`；`params` 为装置参数对象）；装置 `devices/device`；内核 `kernel_create/kernel_show/kernel_apply/kernel_check`。`check` 以 `ok:false` + `issues` 报告问题（不是传输错误），动作失败返回 `ok:false` + `isError:true`。
  - 测试：`internal/mcp/story_test.go`（注册/目录、创建-应用-检查-POV 过滤-泄露与修复-导出-实例化-投影全流程、内核创建/应用/检查/锚定）；同步 `internal/mcp/server_test.go`（core 14）、`internal/toolbox/toolbox_test.go`（core 14）、`internal/cli/cli_test.go`（tools 计数 13/15、14/16）、SKILL.md 提及 `vivat_story`。ADR `docs/decisions/0021-story-mcp-tool.md`；WebUI 故事页暂缓（前端 dist 正由并发会话改动）。
- **叙事装置目录与实例化（`vivat story devices|device|instantiate`）**：
  - 新增 `internal/story/devices.go` + 内嵌 `data/devices.json`（`embed`）：数据驱动的叙事装置目录（id/version/category/label/when/guidance/params/beats）；内置 9 个：`builtin/foreshadow`（伏笔，setup→payoff 自动串 payoff 引用）、`reveal`、`reversal`、`cliffhanger`、`hook`、`cold-open`、`red-herring`、`montage`、`quest-chain`（复合宏，按 `stages` 2–6 动态生成：接取 → 推进 → 结算）。支持裸名（`foreshadow`）或全 id；参数类型 string/number/enum（含 min/max、默认值）与 `{param}` 占位符替换。
  - 实例化 `DeviceOps(doc, scene, device, params)`：校验场景/装置/参数，生成不冲突的 `<short>-<n>` 节拍 id 与 `add_beat` ops（payoff 自动指向生成的回收节拍），走同一 ops/CAS 路径（支持 `--expected-revision` / `--dry-run`）。
  - CLI：`vivat story devices [--category structure|reveal|pacing|time|macro] [--json]`、`vivat story device <id> [--json]`、`vivat story instantiate <dir> --scene <id> --device <id> [--param k=v]... [--expected-revision N] [--dry-run] [--json]`；JSON format `vivat.cli-story-devices|device|instantiate@1`；`story --help` 同步。
  - check 新增：`beat_unknown_device`（未知装置 warning）、`device_reveal_unrecorded`（reveal 装置节拍没有带 `reveals` 的块）、按场 `quest_chain_incomplete`（只有 1 个任务链节拍）/ `quest_chain_unresolved`（无结算节拍）；伏笔规则同时识别 `foreshadow` 与 `builtin/foreshadow`。
  - 测试：`internal/story/devices_test.go`（目录不变量、伏笔/任务链实例化、ID 不冲突、参数/未知装置错误、装置检查）+ CLI `TestStoryDevicesCLI`（列表/筛选/查看/实例化/检查/错误）；ADR `docs/decisions/0020-narrative-device-catalog.md`；SKILL/CHANGELOG/README 同步；`go test ./...` 全绿。
- **剧本 → TLML 投影（`vivat story to-timeline`）**：
  - 新增 `story.ProjectToTimeline(doc, outDir, opts)`：把 `script-source@1` 确定性投影成时间线目录（`index.tlml.html` + `timeline-runtime.js`），走 `timeline.Apply` 分批 ops + `PrintTLML`。轨道：text 轨 `story-cards`（画面卡）+ caption 轨 `story-subs`（对白字幕），overlay 按 trackId 引用。
  - 映射规则：单游标顺序推进；每场/每节拍在起点加 marker（`sc1 · INT. 茶楼 - NIGHT`、`b1 [setup] 摘要`）。shot 块 → 文字卡（id=块 id；首行 `id · 景别 · 运镜`，正文=块文本或节拍摘要；时长=shot.durationSec，缺省 `--shot-seconds` 2s）；dialogue 块 → caption（`角色（括号）：台词`，preset subtitle，时长 `max(1.2, 字数/5)` 秒）；无镜头的节拍里 action/prose → 代理卡（时长 `max(1.5, 字数/8)`）；无任何内容的节拍退回摘要卡；走位/备注跳过。默认 1080×1920@30fps，可 `--width/--height/--fps`；已存在需 `--force`。
  - CLI：`vivat story to-timeline <dir|script.json> --out <timeline-dir> [--width --height --fps --shot-seconds --force --json]`（JSON format `vivat.cli-story-to-timeline@1`，返回 scenes/beats/shots/cards/captions/markers/duration/revision）；`story --help` 同步。ADR `docs/decisions/0019-story-to-timeline-projection.md`；SKILL/CHANGELOG/README 同步。
  - 测试：`internal/story/timeline_project_test.go`（游标/时长算术、卡片/字幕/代理卡/摘要卡文本、marker 顺序、`timeline.Load` 往返、`timeline.CheckFile` 通过、runtime 文件、覆盖保护与 `--force`、自定义尺寸/fps）+ CLI `TestStoryToTimelineCLI`（投影 JSON + `vivat timeline check` 通过 + 覆盖/强制）；`go test ./...` 全绿。
- **IP 内核 `ip-source@1` + 改编锚定（`vivat story kernel`）**：
  - 内核文档 `ip.json`（`internal/story/kernel.go`）：`{version,name,revision,characters,facts,events[]}`；`Event{id,title,summary,storyTime,characters(参与者),requires(前置事件),variant(支线)}`。ops/CAS 与剧本一致：`set_meta`、`add/update/remove_character|fact|event`、原子批 + revision CAS + 自动事件 id（`e1`…）+ after/index；`Validate` 校验唯一 id、requires 存在且不自指、声明角色时参与者必须在角色表；`story kernel check` 另报 `event_untitled` warning 与 `event_cycle` error。
  - 改编锚定（script-source）：文档 `ip`（内核路径，相对脚本目录；空 = 同目录 `ip.json` 自动探测）、`omits`（显式省略的内核事件）、`adds`（改编专属新增标签）；`beat.covers`（该节拍兑现的内核事件，多对多：一事件多 beat 扩写 / 一 beat 多事件合并）。`set_meta` 可设 ip/omits/adds，`add_beat`/`update_beat` 支持 covers。
  - `story check` 载入内核后新增：`kernel_missing`/`kernel_invalid`、`kernel_unknown_event`（covers/omits 引用不存在事件，error）；`kernel_uncovered`（非 variant 事件既未覆盖也未 omit）、`kernel_participant_missing`、`cast_unknown`（脚本未声明 characters 时以内核角色表为准）、`kernel_fact_unknown`（本地事实不在内核）、`kernel_no_anchor`（warning）；检查报告新增 `kernel` 字段（所用的内核文件）。
  - CLI：`vivat story kernel create|show|apply|check <dir|ip.json>`（`--expected-revision`/`--dry-run`/`--json`，JSON format `vivat.cli-story-kernel-*@1`）；`story --help` 同步。ADR `docs/decisions/0018-ip-kernel-and-adaptation-anchoring.md`；SKILL/CHANGELOG/README 同步。
  - 测试：`internal/story/kernel_test.go`（内核 ops/校验/检查、改编覆盖/省略/未知事件/参与者缺失/内核角色 cast_unknown/事实漂移/缺内核路径）与 CLI `TestStoryKernelCLI`（端到端）；`go test ./...` 全绿。
- **故事知识账本与 POV 上下文（`script-source@1` v1.1）**：
  - 模型：`script.json` 新增可选 `characters`（id/name/goal/voice/notes）、`facts`（id/text/public）、`knowledge`（character/fact/at/via/belief，`at` 为场或节拍 id，空 = 第 1 场前已知，`belief` 允许误信）；`block.mentions`/`block.reveals` 标注文本涉及/揭示的事实（仅元数据，不进导出）。获知按场粒度生效（节拍 id 解析到所在场、含当场的 knowledge 即视为已知）；公开事实人人从一开始知道。
  - Ops：`add/update/remove_character`、`add/update/remove_fact`、`add/update/remove_knowledge`（character+fact 为键），`add/update_block` 支持 `mentions`/`reveals`；被知识/场景/台词引用的角色、事实拒绝删除；`Validate` 校验 id 唯一、知识引用存在、`at` 为场/节拍、配对不重复、mentions/reveals 引用存在。
  - 新命令 `vivat story pov <dir|script.json> --scene <id> [--character <id>] [--json]`：输出该场该角色的 POV 上下文包（角色卡 + 在场者 + 已知事实及其 belief/via/learnedAt；**未知事实绝不出现**），默认取该场 `pov`。
  - `story check` 新增：`knowledge_leak`（error：台词按说话人、叙述/动作/镜头按场 POV，block `mentions` 了此处还不知道的事实；`dialogue` 自带说话人时按说话人）、`reveal_not_recorded`（warning：`reveals` 时在场角色无当刻或更早的 knowledge）、`fact_unestablished`（warning：非公开且无人知道的事实）、`cast_unknown`（warning：声明了 characters 时场 POV/在场者/说话人未在其中）；检查报告新增 characters/facts 计数。
  - 测试：`internal/story/knowledge_test.go`（POV 过滤、时序与误信、POV/说话人泄露、揭示记账、事实未建立、未声明角色、引用保护）与 `internal/cli/story_test.go` 的 `TestStoryKnowledgeCLI`（端到端）；ADR `docs/decisions/0017-story-knowledge-ledger.md`；技能说明与 shell 示例同步。
- **NLE 绿幕抠像（色键）同步**：
  - TLML `<effect>` 新增 `<key color="#00c040" similarity="0.25" softness="0.1" spill="0.5"/>`：`color` 必填（`#rrggbb`/`#rgb`，归一化小写），`similarity`/`softness`/`spill` 0–1（缺省 0.25/0.1/0.5）；解析严格校验（缺/坏色值、越界、未知子元素报错），`PrintTLML` 往返无损。`timeline apply` 的 `set_effect` 新增 `key { color, similarity?, softness?, spill? }`（缺省字段沿用既有 key）与 `clearKey`；`commands.json` 与 skill 工作流文档同步。
  - 渲染：`web/src/nle/timeline/keying.ts`（与 NLE 内核同源）在 clip 图层上做 YCbCr 色度距离抠像——带边缘解混（`C = αF + (1-α)B` 反解前景色，消除混色绿边）、定向 despill（只移除指向屏幕色方向的色度分量，其它色相不动）、色品（chromaticity）阴影判定（绿幕阴影/暗角按色彩比例直接抠掉，不留半透明黑灰影，任意亮度屏幕色都算背景）与透明像素 RGB 清零；`effects.ts` 的 `ClipEffect.key`、`canvas-compositor.ts` 图层分支（`paint → chromaKey → regions → masks`，layer context 用 `willReadFrequently`）同步；重建 `internal/timeline/pages/` 的 `timeline-runtime.js`、`timeline-snapshot-page.js`、`timeline-export-page.js`（保留 vivat `/bundle/` 素材根标记）；`system_fonts_test.go` 的 bundle 断言改为检查同步页面的 `timelineFontCss` 目录字体栈。
  - WebUI NLE Inspector 新增「Chroma key」区块（启用/清除、取色器、绿幕/蓝幕、相似度/边缘/溢色、预览画面吸管取色）；重建 WebUI dist（`index-fcz-aeGd.js`）。
  - 测试：`internal/timeline/keying_test.go`（TLML 往返/缺省/报错、`set_effect` key/clearKey/校验）；`go test ./internal/timeline` 通过；`cd web && npm run build` 通过。实测（临时 VIVAT_HOME，1080×1920 绿幕红圆叠蓝底）：`timeline apply set_effect key` 写出 `<key …/>`、`check` 通过；`timeline snapshot` 像素角落 `#1f409f`（下层蓝底透出）、中心 `#d02020`（主体保留）；runtime 页同像素（预热约 19.5ms/帧）；导出 0.3s webm 解码同像素。

- **故事/剧本文档 `script-source@1`（`vivat story`，以剧本/剧情为根的 unified story model；命令面用 story 避免与 shell script 混淆）**：
  - 新增 `internal/story`：一集一份 `script.json`，`scenes → beats → blocks` 全局唯一稳定 ID。块按形态分型：`prose`（小说）、`action/dialogue/transition`（剧本）、`shot`（分镜：framing/movement/durationSec/ref）、共享 `note`；文档 `form`（script|novel|storyboard）标明主形态，其余形态是同一批单元的导出/派生（`Export`：Fountain 剧本 / Markdown 小说 / Markdown 分镜）。故事时间只存符号值 `storyTime`（如“三年前”），不预先量化成秒——秒只在投影到 TLML 时才出现。
  - 工程外壳沿用 TLML 模式但字段不照搬：原子 ops 批（`MaxOpsPerApply` 100）+ `Validate` + `revision` CAS + `--dry-run` + notes/createdIds；ops v1：`set_meta`、`add/update/remove_scene`、`add/update/remove_beat`、`add/update/remove_block`，自动 ID（`sc1`/`b1`/`l1`/`s1`…），`after`/`index` 定位；update 显式 `""`/`[]` 清空；被 payoff 引用的 beat/scene 不可直接删。
  - 剧情校验 `check`（无需渲染宿主）：场头缺失（剧本/分镜 error，小说 warning）、缺 intExt warning；POV 不在场/台词说话人不在场 error；空场或没有转折类 beat（turn/reveal/payoff/hook/cliffhanger）warning；未知 beat role warning；伏笔 `foreshadow` 未回收 warning、payoff 不存在或位于 setup 之前 error；分镜形态下 beat 无镜头、镜头无时长 warning；空文本块 warning。
  - CLI：`vivat story create|show|apply|check|export`（`--form script|novel|storyboard`、`--out`、`--expected-revision`、`--dry-run`、`--json`）；`vivat story --help` 与主帮助同步；`SKILL.md` 增加 script-source 核心规则与 shell 示例。
  - 测试：`internal/story/story_test.go`（ops/CAS、自动 ID、非法批拒绝、全部 check 规则、三种导出、读写往返）与 `internal/cli/story_test.go`（`TestStoryCLI` 端到端）；`go test ./internal/story ./internal/cli` 通过。ADR `docs/decisions/0016-story-script-source.md`。
  - 明确不在 v1（后续梯队）：世界/人物/知识账本侧车与 POV 上下文过滤/泄露检查、叙事装置目录（伏笔/揭示/任务链宏）、`shot → TLML` 投影、小说↔剧本改写与 stale 指纹、短剧节奏规格、MCP/WebUI 表面。

- **本地 PP-OCRv6 视频字幕/画面文字 OCR + 时间轴索引共存**：
  - 新增 `internal/ocr`：本地 PP-OCRv6（det+rec ONNX，Apache-2.0）在系统 Chromium 渲染宿主内通过 onnxruntime-web WebGPU（WASM 回退）运行；`internal/ocr/pages` 为最小化直连 ORT 页面（无 OpenCV/大 JS bundle：DBNet 概率图连通域→框→unclip，轴对齐裁剪+CTC 贪心解码）。模型只内置 `pp-ocrv6-small`（~30 MiB，50 语种：简繁中/英/日+46 拉丁语系；tiny 因不含日语且性能只快 ~20–30% 未保留），运行时文件 `ort.webgpu.min.js` + asyncify wasm 对（~28 MiB）；`ocr.InstallModel/Status/Remove` 下载官方 tar 并校验 sha256/大小、解包为 `det.onnx/det.yml/rec.onnx/rec.yml`（含 `dl.vivat-ai.com` 回退）。
  - 引擎与后处理：`vivat ocr <video|image|asset>`（`--model`、`--mode subtitle|detailed`、`--fps`、`--from/--to`、`--max-frames`、`--min-score`、`--min-duration`、`--max-edge`、`--out`、`--format srt|json|text`、`--save`）；视频经 `recording.Frames` 抽帧（默认 2fps、字幕模式裁剪 y 56–88% 字幕带、960 最长边、上限 1200 帧），相邻同文合并为 cue、短于 `min-duration` 的转场噪声丢弃；`--out` 只写文件、默认 SRT 草稿在 `$VIVAT_HOME/tmp/ocr-*`、`--save` 才保存字幕资产（`Source.kind=ocr`, `Parent`=源视频资产）。OCR 作为 `capability=ocr` 的 generate 任务记录（job Result 带 cues/text/transcription segments/timings），`vivat ocr install|status|remove`、MCP `vivat_ocr`、WebUI 资产抽屉「识别字幕 (OCR)」均可触发；本地模型通过 `vivat_models` target=ocr / WebUI 设置本地模型安装/移除。
  - 语义索引：ASR 与 OCR 并列共存——`vindex.Collect` 扩展 `timedTextOf` 同时索引 `capability=transcription`（`engine=asr`）与 `capability=ocr`（`engine=ocr`）的 segments，记录 `assetId` 归属源视频资产 + `atSec`；`vector.Record` / `vindex.Hit` 新增 `engine`；OCR SRT 像转写输出一样跳过普通 `KindText` 分块避免重复；即使 OCR 未 `--save`，只要任务指向库内视频也会入索引；删除源视频由 `PruneAsset` 同时清理 ASR+OCR 记录。搜索 `--hybrid` 的关键词分支新增扫描索引记录 snippet（转写/OCR/文本），精确词可命中有时间戳的 OCR/ASR cue 并带 `keyword=true`；WebUI 语义结果按 `engine` 显示「ASR 转写 / OCR 字幕」。
  - 其他：`vivat status` resources.localModels 增加 `ocr` 计数；`doctor` 增加 `ocr` 检查；`vivat_ocr` 加入 toolbox `video` pack（core 工具数 12→13，测试期望同步）；WebUI 设置本地模型增加 PP-OCRv6 面板、i18n 同步；图片输入支持单帧 OCR，OCR 页面以 `createImageBitmap(..., { imageOrientation: 'from-image' })` 归一化 JPEG EXIF 方向（实测 orientation 6/8 均正确识别）；WebUI dist `index-JEKvCDzu.js` 重建。
  - 测试：`internal/ocr/ocr_test.go`（默认值/行合并/去噪/字符字典/模型解包校验）、`internal/vindex/ocr_test.go`（ASR+OCR 共存索引、SRT 不重复、hybrid 精确词命中带 engine=ocr+atSec）；实机（临时 VIVAT_HOME + 39s 竖屏硬字幕演示视频）：`ocr install` 下载校验通过；4fps 156 帧 small/WebGPU 识别 20 cues（19/19 参考台词，含首句拆两段）、无背景噪声，timing load 1.6s/infer 7.7s/total 9.4s；`--from 24 --to 31 --save` 保存 SRT 资产；`embed index --kinds transcript` 收录 24 条 OCR 记录；`asset search "叶姨娘" --hybrid` 命中 engine=ocr @25.25s（keyword=true）。

- **NLE 音频增强同步**：
  - **音色面板补全 + 预设**：WebUI NLE Inspector 新增「Sound」区块——低切/高切、三段 EQ（低/中/高音）、压缩（阈值/压缩比/起音/释放）、响度均衡、降噪，以及「人声增强 / 音乐 / 音效」一键预设与重置；`web/src/nle/timeline/audio-effects.ts` 同步 `AUDIO_EFFECT_PRESETS` / `audioEffectPresetOf`；Go `set_audio_effect` 允许 `highpass` / `lowpass` 传 0 关闭滤波器（其余字段仍校验范围）。
  - **导出响度标准化 + 峰值限幅**：`ExportSettings.LoudnessTarget`（LUFS，-40..-5，0 = 原样）经 `ResolveExportSettings` 钳制后写入导出页 job；导出页两遍渲染——第一遍流式 BS.1770 综合响度测量（`LoudnessMeter`），第二遍按目标增益重混并加 5ms 前瞻、-1 dBFS 峰值限幅（`PeakLimiter`），跨分块连续；新增 CLI `--loudness <LUFS>`（`timeline export` / `project export`，含 `--background` 透传）、MCP `vivat_timeline` / `vivat_project` export 的 `loudness` 参数、HTTP `POST /api/timeline/export` 的 `loudness_target`，以及 WebUI 导出面板（高级工具与项目导出弹窗）的响度选项；导出页补丁保留 vivat 既有的字体栈与素材根定制。
  - **响度分析闭环**：导出结果回传实测值 `loudness { target, integratedLufs, samplePeakDbfs }`（页内按最终混音统计，经 `/bridge/loudness` 回传），CLI（JSON / `--job-file` / 文本）、MCP、HTTP `/api/timeline/export`、WebUI 导出结果与项目导出弹窗均显示「目标 → 实际」；`vivat timeline loudness --target <LUFS>` 与 `--json` 返回 `target` / `deviationLu` / `withinTolerance`（±0.5 LU，与导出校正同一容差）；限幅介入的导出先试算、按偏差校正增益（最多两次）再终混，最终混音的实测值随结果回报。实测：带 2 ms 尖峰的素材限幅到 -1 dBFS 后导出实测 -14.04 LUFS，用 `timeline.AudioLoudness` 解码成片同样读到 -14.04 LUFS。
  - 测试：`internal/timeline` 导出设置/操作校验测试补充；`internal/cli` 补充 `timeline loudness --target`（达标/偏差/越界）；`go test ./internal/{timeline,toolbox,cli,mcp,server,skill,renderhost}` 通过；WebUI `npm run build`（tsc + vite）通过并重建 dist（index-Dbbin0sW.js）。


- **上游 HTTP Trace 可视化 + 请求级 trace 开关**：
  - `internal/gen`：`Request.Trace` / `jobs.Job.Trace`（`json:"trace"`）；`gen.Run` 在 `req.Trace || trace.Enabled()` 时写 trace，resume 在 `job.Trace || trace.Enabled()` 时继续 append；`genbg.Spec.Trace` 透传到后台 helper；CLI `--trace`、MCP `vivat_generate` 的 `trace`、HTTP `POST /api/generate` 的 `trace` 都生效。
  - 新增 `internal/server/trace_api.go`：`GET /api/traces`（trace 文件列表：jobId/size/modifiedAt/events/job 摘要）、`GET /api/traces/<jobId>`（解析 JSONL 返回 events）、`GET /api/traces/<jobId>/raw`（下载 JSONL）、`DELETE /api/traces/<jobId>`；id 校验防路径穿越。
  - WebUI：生成页「更多选项」新增「记录 Trace」；任务页有 trace 的任务显示 **Trace** 按钮，打开 Trace 抽屉（每个 HTTP 事件卡片：method/URL/状态/耗时/错误/时间戳；请求/响应 headers+body 折叠 JSON，媒体 data URL 在 JSON 文本中折叠为占位符；requestFiles/requestBody/responseBody 中的 base64 媒体内嵌渲染（缩略图/播放器）：带 MIME 的 data URL 直接使用；无 MIME 头的 `data:;base64,…` 或裸 base64 做前缀魔数嗅探（PNG/JPEG/GIF/WebP/BMP/WAV/MP3/OGG/FLAC/MP4/M4A/MOV/WebM，兼容音频常见无 MIME 头情况，上限 64 MiB）后再渲染；http(s) URL/URI 字段与请求 URL 列为链接点击新标签页打开；下载 JSONL/刷新/删除；隐私提示）。
  - 测试：`internal/gen` per-request trace 测试 + `internal/server/trace_api_test.go`；WebUI typecheck/build（新 dist `index-3lGGAkQD.js`）。

- **OSS 物化对象管理**：`internal/materialize` 新增 `Objects/Summary/Delete`；`GET /api/storage/objects?expired=1` 列出 `materialized.json` 里当前 profile 的对象（key/uploadedAt/expiresAt/expired/url），`DELETE /api/storage/objects?key=` 删除单个对象与索引条目（需 config write 策略；未跟踪 key 404；桶删除失败保留索引可重试）；`GET /api/storage` 增加 `object` 摘要（provider/bucket/region/endpoint/prefix/objectTtl/entries/expired，不暴露密钥）；Settings → 存储 新增「对象存储（OSS）文件」面板（摘要、对象表、复制 URL、单个删除、刷新，GC 仍同时清理过期对象）；Library 详情抽屉新增「复制 OSS URL」按钮（`POST /api/assets/<id>/url`）。

- **管理接口补齐 + WebUI 管理面板（方便人审查/管理）**：
  - 任务：`GET /api/tasks` 支持 `kind=all|generate|export|index&since=&limit=&offset=`；新增 `POST /api/tasks/prune {older_than,dry_run}`；MCP `vivat_task` 新增 `action=prune`；WebUI 任务页新增 kind 筛选与「清理 7 天前的已结束任务」。
  - 索引：`POST /api/embed/index` 接受 `force/kinds/dim/videos/video_refs/video_sampling/video_frames/video_max_edge`（校验错误 400）；WebUI 索引按钮新增「视频帧」「强制重建」选项。
  - 价格包：`POST /api/prices` 支持 `action=validate|add|remove|test`（path 或 data），`DELETE /api/prices/<file>`；Settings 新增「价格包」面板（列表/校验/安装/移除/条目查看）。
  - 插件：`POST /api/plugins` 支持 `{path, validate_only}` 或 multipart 上传安装；新增 `internal/pluginops`；DELETE 纳入 config write 策略；Settings 新增「插件」面板（列表/校验/安装/上传/移除）。
  - 表面：`PUT/POST /api/surfaces/<name>` 支持创建/更新（`definition` 或部分字段，`surface.Validate` 校验，config write 策略）；Settings 新增「表面」面板（列表/编辑 JSON/删除）。
  - 存储：`GET /api/storage`（`internal/storageops` 三维度统计）与 `POST /api/storage/gc`（草稿/导出记录/过期帧预览 + 对象存储 GC）；Settings 新增「存储」面板（统计/预演 GC/运行 GC）。
  - 测试：新增 `internal/server/manage_api_test.go`；WebUI `npm run typecheck` + `npm run build` 通过（新 dist `index-C-9Ks3Wr.js`）。

- **常驻暖嵌入页（5 分钟空闲 TTL）**：本地嵌入页改为 `/bootstrap` 加载一次模型后循环 `/job`→嵌入→`/result`；`embed.RunLocal` 每进程/每 render host 保留一个暖 Chromium page（`localWarmTTL = 5m`），同一 host 的连续嵌入 job（render daemon 中连续的语义搜索 query、索引多批、预览）复用已加载 WebGPU 模型，空闲超时后关闭 page/server，下次重新加载。E2E 实测：首个 job LoadMs≈3.0s / Total≈3.5s，紧接第二个 job ≈81ms（LoadMs=0），TTL 过期后重新加载 ≈3.1s，再下一个 ≈82ms。快照页仍按每个 `SnapshotTimes` 批次复用（页面 readCache 持有整段视频字节，不做跨 job 常驻以免内存累积）。

- **抽帧与快照批量优化**：新增 `timeline.SnapshotTimes(ctx, host, opts, ats)` 复用同一 Chromium page / 本地 page server / 页面 `readCache` 字节缓存；`recording.Frames`（timeline/显式 times/first-last）、`recording.TimelineFrames`、`timeline.Storyboard` 改走批量快照，不再每帧新建 page+导航。实测 5s 视频抽 24 帧：6.7s → 约 1.2–2.2s；默认索引（1 fps 6 帧）9.6s → 7.4s，24 帧索引 18.2s → 12.3s。
- **文本+图片合并嵌入批次**：`vindex.Sync` 把 text batch 与 image batch 合并进同一个 `embed.Job`（上限仍 256 texts / 32 images，本地嵌入页加载模型一次后文本分块、图片逐张），文本和图片并存的库一次同步只需一次 ~3s 模型加载。
- **帧预览缓存（TTL 7 天）**：`GET /api/assets/<id>/frame` 抽出的视频帧缓存到 `$VIVAT_HOME/threads/prepared/frame-preview-<assetId>-<ms>-<edge>.d/frame.jpg`（内容寻址资产不可变；原子 rename 写入，Cache-Control 86400）；读取时超过 `llmthread.FramePreviewCacheTTL`（7 天）视为过期并重新抽取，`vivat storage gc` 清理过期 `frame-preview-*.d` 目录并报告 `framePreviewsRemoved/FramePreviewsSkipped/FramePreviewsFreedBytes`。

- **索引批量提速**：`vindex.Sync` 默认批大小 32 texts / 16 images → **256 texts / 32 images**（本地嵌入页每次调用都要重新加载模型 ~3s，页内文本仍按 32 分块、图片逐张编码内存安全）；24 帧视频索引由 2 次模型加载降为 1 次，实测 5s 视频 24 帧总耗时 20.8s → 约 17s。

- **视频索引抽帧默认密度**：`embed index --videos` 默认每个视频 **1 fps + 尾帧**（`videoSampleTimes`：0s、1s、2s…及 `duration - 0.001s`），默认预算上限 **12 帧**——≤~12s 视频保持每秒 1 帧网格并补尾帧，更长视频保留首尾均匀抽稀到 12 帧，短视频至少首+尾；`--video-frames N` / MCP `video_frames` 仍可指定固定帧数（或 `--video-sampling changes` 选运动帧），帧最长边仍默认 768px；旧索引中已有帧记录的视频仍默认跳过，可用 `--video` 重采样或 `--force` 重建。

- **帧采样尾帧修正**：`recording.Frames` 的 `--first --last` 去重容差从 0.5s 收紧到 1ms（<0.5s 短视频不再丢尾帧），`IncludeEnds` 的首尾判定容差从 0.5s 收紧到 2ms（`changes`/`auto` 模式短片段也会补上真正的尾帧）；尾帧边界从 `duration - 0.05s` 改为 `duration - 0.001s`（snapshot/MediaBunny 实测 1.9999s 仍返回真实尾帧，精确 duration 才黑帧）；`recording analyze` 同步改成 `duration - 1ms` seek 上限，并在采样网格与区间末尾有间隙（>1ms）时总是补 `rangeEnd` 尾样本（Go `planMotionSampleTimes` 与页面脚本一致），非整步长区间不再漏尾帧。

## 0.1.14 (2026-12-26)

- **本地 PP-OCRv6 字幕/画面文字识别**：新增 `internal/ocr`（PP-OCRv6 small 检测+识别 ONNX 模型 ~30 MiB、50 语言含日文；onnxruntime-web WebGPU，WASM 回退）与 `vivat ocr <video|image|asset>`（`--mode subtitle|detailed`、`--fps`、`--from/--to`、`--max-frames`、`--min-score`、`--min-duration`、`--out`、`--save`）；默认输出草稿 SRT 到 `$VIVAT_HOME/tmp`，`--save` 存为字幕资产（`Source.kind=ocr`），任务记录 `capability=ocr`，时间化 cues 作为 `engine=ocr` transcript 与 ASR 共存并参与混合检索。CLI `ocr install/status/remove`、MCP `vivat_ocr` 与 `vivat_models target=ocr`。
- **时间线音频、响度与效果**：新增 `timeline loudness` / `recording loudness`（ITU-R BS.1770-4 / EBU R128：integrated LUFS、true peak dBTP、loudness range LU）与 `timeline export --loudness <LUFS>`（整轨测量、标准化并 -1 dBFS 峰值限幅的两遍渲染）；音频效果预设 `set_audio_effect`（highpass/bass/mid/treble/compress/normalize/denoise/clear）、响度分析与导出结果 metadata；CLI/MCP/HTTP/WebUI 同步。
- **抠像、描边与透明导出**：`set_effect` 支持 `key {color, similarity, softness, spill}` 色度键与 `outline {color, width}` 描边（TLML `<effect><key/><outline/></effect>` 往返）；`timeline snapshot --transparent [--format png|webp|jpeg]` 透明静帧；`timeline export --container gif|webp`（逐帧透明底，GIF 1-bit alpha / WebP 8-bit alpha，新增预设 `sticker` 512×512@15fps 与 `sticker-small` 240×240@12fps）与 `--container webm --transparent`（WebM VP9/VP8 alpha side data + 音轨）；CLI/MCP/project export/HTTP/WebUI 同步。
- **时间线导航与 state 过滤**：`timeline state` 支持 `--track/--kind/--from/--to/--limit/--no-text`（回显 filter 与 `clipsTotal/overlaysTotal`）；新增 `timeline read <id>`（完整实体定义 + 同轨 prev/next）、`timeline grep <pattern>`（`--what clip|overlay|marker|track`、`--case-sensitive`、`--limit`）、`timeline at <seconds>`（时刻在播 clip/overlay 与 clip sourceAt）、`timeline refs <target>`（实体/资源/路径引用）；MCP `vivat_timeline` 动作 `read/grep/at/refs` 与 state 过滤、HTTP `/api/timeline/read|grep|at|refs`、toolbox schema/SKILL 同步；ADR `docs/decisions/0039-timeline-navigation-and-state-filters.md`。
- **上游 HTTP Trace 记录与查询 API**：`vivat gen --trace` / `VIVAT_TRACE=1` 记录脱敏 JSONL（`$VIVAT_HOME/traces/<job>.jsonl`，媒体 data URL/base64 保留以便检视）；新增 `/api/traces`、`/api/traces/<jobId>`、`/api/traces/<jobId>/raw` 列表/详情/原文/删除接口，`/api/generate` 与 MCP `vivat_generate` 支持 `trace` 参数，任务记录保留 `trace` 路径与 `meta`；`recording analyze` 默认采样细化为 2 fps（`--max-samples` 可调）并保留媒体内容。
- **修复**：`vivat timeline <subcommand>` 缺少目标参数时返回用法与退出码 2，不再越界 panic（新增 `TestTimelineMissingTargetDoesNotPanic`）。


- **常驻暖嵌入页（5 分钟空闲 TTL）**：本地嵌入页改为 `/bootstrap` 加载一次模型后循环 `/job`→嵌入→`/result`；`embed.RunLocal` 每进程/每 render host 保留一个暖 Chromium page（`localWarmTTL = 5m`），同一 host 的连续嵌入 job（render daemon 中连续的语义搜索 query、索引多批、预览）复用已加载 WebGPU 模型，空闲超时后关闭 page/server，下次重新加载。E2E 实测：首个 job LoadMs≈3.0s / Total≈3.5s，紧接第二个 job ≈81ms（LoadMs=0），TTL 过期后重新加载 ≈3.1s，再下一个 ≈82ms。快照页仍按每个 `SnapshotTimes` 批次复用（页面 readCache 持有整段视频字节，不做跨 job 常驻以免内存累积）。

- **抽帧与快照批量优化**：新增 `timeline.SnapshotTimes(ctx, host, opts, ats)` 复用同一 Chromium page / 本地 page server / 页面 `readCache` 字节缓存；`recording.Frames`（timeline/显式 times/first-last）、`recording.TimelineFrames`、`timeline.Storyboard` 改走批量快照，不再每帧新建 page+导航。实测 5s 视频抽 24 帧：6.7s → 约 1.2–2.2s；默认索引（1 fps 6 帧）9.6s → 7.4s，24 帧索引 18.2s → 12.3s。
- **文本+图片合并嵌入批次**：`vindex.Sync` 把 text batch 与 image batch 合并进同一个 `embed.Job`（上限仍 256 texts / 32 images，本地嵌入页加载模型一次后文本分块、图片逐张），文本和图片并存的库一次同步只需一次 ~3s 模型加载。
- **帧预览缓存（TTL 7 天）**：`GET /api/assets/<id>/frame` 抽出的视频帧缓存到 `$VIVAT_HOME/threads/prepared/frame-preview-<assetId>-<ms>-<edge>.d/frame.jpg`（内容寻址资产不可变；原子 rename 写入，Cache-Control 86400）；读取时超过 `llmthread.FramePreviewCacheTTL`（7 天）视为过期并重新抽取，`vivat storage gc` 清理过期 `frame-preview-*.d` 目录并报告 `framePreviewsRemoved/FramePreviewsSkipped/FramePreviewsFreedBytes`。

- **索引批量提速**：`vindex.Sync` 默认批大小 32 texts / 16 images → **256 texts / 32 images**（本地嵌入页每次调用都要重新加载模型 ~3s，页内文本仍按 32 分块、图片逐张编码内存安全）；24 帧视频索引由 2 次模型加载降为 1 次，实测 5s 视频 24 帧总耗时 20.8s → 约 17s。

- **视频索引抽帧默认密度**：`embed index --videos` 默认每个视频 **1 fps + 尾帧**（`videoSampleTimes`：0s、1s、2s…及 `duration - 0.001s`），上限 24 帧——≤~24s 视频保持每秒 1 帧网格并补尾帧，更长视频保留首尾均匀抽稀到 24 帧，短视频至少首+尾；`--video-frames N` / MCP `video_frames` 仍可指定固定帧数（或 `--video-sampling changes` 选运动帧），帧最长边仍默认 768px；旧索引中已有帧记录的视频仍默认跳过，可用 `--video` 重采样或 `--force` 重建。

- **帧采样尾帧修正**：`recording.Frames` 的 `--first --last` 去重容差从 0.5s 收紧到 1ms（<0.5s 短视频不再丢尾帧），`IncludeEnds` 的首尾判定容差从 0.5s 收紧到 2ms（`changes`/`auto` 模式短片段也会补上真正的尾帧）；尾帧边界从 `duration - 0.05s` 改为 `duration - 0.001s`（snapshot/MediaBunny 实测 1.9999s 仍返回真实尾帧，精确 duration 才黑帧）；`recording analyze` 同步改成 `duration - 1ms` seek 上限，并在采样网格与区间末尾有间隙（>1ms）时总是补 `rangeEnd` 尾样本（Go `planMotionSampleTimes` 与页面脚本一致），非整步长区间不再漏尾帧。

## 0.1.13 (2026-12-25)

- **本地 EmbeddingGemma 2 与语义检索闭环（显式索引）**：内置本地嵌入模型 `embeddinggemma-2-q4`（q4 ONNX 文本+视觉，301 MiB，onnxruntime-web WebGPU 在系统 Chromium 里运行，无原生 ORT）与运行时安装 `vivat embed install|status|remove`（hf-mirror→dl 镜像回退，实际运行文件为 asyncify 版）。`vivat embed index [--force] [--kinds image|frame|prompt|text|transcript] [--videos] [--video <asset|name>] [--video-sampling timeline|changes|auto]` 构建/增量同步扁平向量索引 `$VIVAT_HOME/vectors/assets.idx`（VIVIDX1 格式，MRL dim 默认 256，L2 归一化）：收录图片、生成 prompt、文本分块（480 字/60 重叠）、转写分段（优先挂源音视频资产 `job.inputAssets`/`protocol.MediaAssetIDKey`，内部 `NoAssets` 证据转写不入索引）、`--save` 的帧以及 opt-in `--videos` 抽帧记录（草稿抽帧、嵌入后删除，不写入资产库；记录 `id=frame:<videoId>:<ms>`、`assetId/parent` 为视频、`atSec`、`text="名称 @Xs"`）。

- **语义搜索与闭环能力**：`vivat asset search` / HTTP `GET /api/assets/search` / MCP `vivat_asset action=search|index` / WebUI 语义模式：文本检索、`--image <asset|path>` 以图搜图（`SearchByImage`）、`--kind`、`--min-score 0-1`、`--hybrid`（融合库关键词搜索，命中标 `keyword`）、`--limit`；索引空时 409 提示 `vivat embed index`；`Search` 跳过资产已缺失的 ghost hits。索引可观测性：`vindex.Info` 的 `pending`/`orphaned` 显示在 `embed status`、`vivat status`（`resources.caches.index`）、`vivat doctor`（embedding 检查）、`GET /api/embed/index` 与 WebUI 索引按钮；`DELETE /api/assets/<id>` / `vivat asset delete` / MCP `action=delete` 会 `PruneAsset` 同步裁掉向量记录。索引并发与性能：跨进程 flock（`Sync` 全程持锁、`PruneAsset`/`PruneAll` 短暂等锁返回 `ErrIndexBusy`）、原子写盘、进程内索引缓存（size+mtime 失效）、普通同步保留 `--videos` 帧记录。索引任务可作为 task 跟踪（`kind=index`，`vivat task list --kind`、MCP `vivat_task` 含 export/index）：`RunJob` 500ms watcher 在 `vivat task cancel`/WebUI 取消时 cancel ctx（及时打断在途请求与 `recording.Frames` 抽帧），取消后 Result 保留 `canceled/partial` 部分统计。

- **索引默认显式，autoIndex 可选**：`vivat embed install` 只下载不入索引；HTTP 上传、`gen` 输出、`asset add` 默认不索引，仅由 `vivat embed index` / MCP `action=index` / `POST /api/embed/index` / WebUI 按钮显式触发。`vivat config set embed.autoIndex true` 可 opt-in 自动同步（HTTP 上传经单飞 `startEmbedIndexJob`；`gen` 完成与 CLI `asset add` 经 `internal/indexbg` spawn detached `embed index`，已有 running index 任务时不重复启动，`NoAssets` 不触发）。WebUI 资产页新增显式「建立/更新嵌入索引」按钮（显示记录/待索引/失效数）、语义 kind 筛选、关键词标记、帧命中真实缩略图与点击 seek 到 `atSec`（transcript 命中同样 seek 源音视频）、图片详情「找相似」；新增 `GET /api/assets/<id>/frame?at=&max_edge=` 帧预览接口（图片直出、视频经 `recording.Frames` 抽草稿帧，不写库）。本地模型可见/可管：MCP `vivat_models` 返回 `localModels` 并支持 `action=install|remove`（target asr|embed|cutout，policy 标记为 write），WebUI 设置新增「本地模型」分区（列表/安装/移除）；`vivat embed remove` 保留旧索引并提示需重装模型。完整设计见 [ADR 0014](docs/decisions/0014-local-embedding-and-semantic-search.md)。

- **任务 / 资源 / 资产三维度模型（ADR 0013）**：明确 task（`job_…`/`exp-…` 执行记录，不拥有文件）· resource（项目/时间线、draft.json、本地模型/运行时、provider/插件/配置、scratch、缓存、用户文件）· asset（`asset_<id>`/`asset:<id>`，只经显式创作/导入/`--save` 进入 Library）。`vivat status --json` 新增 `resources`（projects/timelines、localModels、scratch、caches.index）；`vivat storage status` 增加 `local.dimensions` 分组（assets/tasks/resources）与三维度文本；CLI 帮助新增 Dimensions 说明；`vivat skill` 增加三维度规则；WebUI 主导航新增顶层「任务」（原作品→资产，项目/设置标为资源）。

- **文件组织落地：资产库显式，草稿/缓存/用户文件分离（ADR 0012）**：新增 `internal/config/scratch.go`（`ScratchRoot`/`NewScratchDir`/`ScratchDir`，统一 `$VIVAT_TMP`/`$VIVAT_HOME/tmp`）。派生工具默认草稿/`--out`、`--save` 才入库：`recording frames|sheet|audio|mute`（`FramesOptions/SheetOptions/AudioOptions/RemuxOptions/TimelineFrames` 显式 `Save`；草稿 Frame/Sheet/Audio/Remux JSON 省略 `asset`；`--save` 帧带 `source.parent`+`source.atSec`）、`image` 变换/抠图（本地+在线；在线走 `gen.NoAssets`+`OutputDir` 草稿下载再落目的地）、`video` 变换（`videoops.Engine.Save`/`RenderOptions.Save`）、`timeline snapshot|storyboard`、`motion test`；`timeline/project export` 带 `--out` 只写文件（`--save` 同时入库；无 `--out` 仍入库）；`--out` 复制改流式 `io.Copy`。`understand` 证据（帧/音频/remux/转写文本）全部进 `$VIVAT_HOME/threads/prepared/<key>.d/` 缓存（`preparedFrame.file/mime`、`seedPreparedVersion=4`），内部转写用 `gen.Request.NoAssets`；`ask` 图片附件按路径引用；内部 ASR 抽音轨走草稿；HTTP `/api/timeline/snapshot|storyboard` 返回内联 `dataUrl` 不入库；MCP snapshot/storyboard 默认草稿文件 `resource_link`（`save` opt-in）；`recording frames` 与 vindex 抽帧不写资产库。

- **agent 工具面与任务闭环**：MCP `vivat_task` 真正支持 export（list 按 kind 合并、show/wait/cancel 回退 exportjob，resume 明确报错）；`vivat_video` 补齐 `out`（单文件/目录 split）；`vivat_project` export schema 补 `save`；`vivat_asset` 新增 `delete`（CLI/MCP，裁剪向量）；`vivat_models` localModels/install/remove；toolbox 描述/参数与 policy（install/remove/delete 标 write）同步。行为与健壮性：watcher 取消+partial stats、索引锁/缓存、流式复制、autoIndex 单飞；`go vet ./...`、全量 `go test ./...`、核心包 `-race` 均通过；`vivat status`/`doctor`/`storage status` 统一展示三维度与索引状态。



- **本地抠图新增描边与裁剪透明边（对齐 MediaKit 同款能力）**：`matting.Options` 新增 `Contour`/`ContourColor`/`ContourSize`/`CropBackground`；本地引擎 Go 后处理（`internal/matting/effects.go`）：按 alpha 轮廓做距离场描边（默认 `#FFFFFF`、10px，范围 1–100px）、`CropBackground` 按 alpha 包围盒紧裁；CLI `vivat image cutout --contour [--contour-color #FFFFFF] [--contour-size 10] --crop-background`，MCP `vivat_image action=cutout` 增加 `contour`/`contour_color`/`contour_size`/`crop_background`，renderhost `cutout_local` 请求透传；在线引擎不支持描边/裁剪时返回明确错误；`vivat skill`/toolbox 描述同步。测试：`effects_test.go`（默认值/颜色校验/描边/裁剪/组合/在线拒绝）+ renderhost 请求字段断言；实测对 product 抠图加描边+裁剪输出 625×634、白色描边干净。
- **恢复 AI MediaKit 图像抠图插件为可选项**：把 `volcengine-mediakit-image` 加回，但只保留抠图 provider `volcengine-mediakit-remove-image-background`（不恢复 erase/smart-crop/expand 三个重复图像工具），manifest 标记 `enabled: false` 并声明 `actions: ["cutout"]`，保留 `mediakit-upload` 本地两步上传、`scene`/`output_format`/`need_contour`/`need_crop_background` 等选项；重新生成 `plugin-packages/volcengine-mediakit-image.yingce-plugin`（含 README/docs/interface contract）。用户可按需切换：`vivat provider add mk-cutout --protocol volcengine-mediakit-remove-image-background --key-env MEDIAKIT_API_KEY --model remove-image-background`，再 `vivat image cutout <ref> --engine online --provider mk-cutout --model remove-image-background` 或 `vivat cutout config engine=online provider=mk-cutout model=remove-image-background`；默认本地 BiRefNet mix 路径不变。测试：`internal/gen/action_test.go` 更新（cutout action providers 含 MediaKit provider、显式配置可解析）；`protocol/manifests/gen/skill/toolbox/mcp` 测试通过；实测真实 API Key 在线抠图与 config 切换成功。

- **Seed Audio 1.5 水印接上**：`volcengine-ark-audio`、`volcengine-ark-audio-separate`、`volcengine-ark-video-dubbing` 三个协议 manifest 的请求体 `watermark` 不再写死 false，改为映射顶层 `request.watermark`：CLI `--watermark`（MCP `watermark: true`，默认关）现在对这些任务生效（音频结尾加节奏标识），manifest 文档/契约快照与 `seed-audio-1-5` / `seed-audio-separate` / `seed-audio-dubbing` 三个 skill 同步说明；新增 `internal/gen/seed_audio_watermark_test.go`（三个 provider × watermark false/true 请求体断言）。
- **音频提示词通用规范 skill `audio-prompt`（capability 级）**：新增内置 skill `internal/skill/bundled/audio-prompt`，`appliesTo.capabilities: [audio]`，对所有 capability=audio 模型（TTS、提示词驱动的音频生成、分轨、翻配）生效：先分任务类（朗读类 TTS / 声音设计生成 / 分轨 / 翻配），再给通用写法（台词逐字进 prompt、谁在说+怎么说、环境声/动作音效/配乐、纯音乐、多角色、时间码仅授权且在协议支持时使用、字符/时长/参考数量上限读 `limitations`、容量预算、分轨正向目标、常见错误、自检清单），模型方言（`@音频N`、`[起始s:结束s]`、音色参数等）仍由协议 skill 承担。`vivat models list --json` 的 `usageSkills` 现在对每个 audio 模型都包含 `audio-prompt` 加上其协议 skill（如 `[audio-prompt, seed-audio-1-5]`）；`seed-audio-1-5` 瘦身为方言/场景表并指向 `audio-prompt`，`seed-audio-separate` / `doubao-tts` 同样加指引；`volcengine-ark-audio` / `-separate` manifest 文档的提示词要点改为指向 `audio-prompt`；`vivat skill` 文档与生成索引说明补充能力级 skill。

## 0.1.12 (2026-12-24)

- **内置 motion 修复同步**：`builtin/quote-card` 光晕填充改为整块面板（修复左上 1/4 紫色硬边色块）；motion worker 内所有 2D `OffscreenCanvas` 强制 `willReadFrequently` 软件光栅，修复 `builtin/glass-card-three`、`builtin/kinetic-title`（stagger）在独立渲染间偶发 1–2 阶像素差导致 `check --render` 报 `render-nondeterministic`；播放时含 motion 的合成帧改为先在后台缓冲区画完再一次性 `drawImage` 到可见画布，修复预览播放时只看到背景、motion 元素消失的问题；同步 `web/src/nle/timeline/{builtin-motion,motion-host,canvas-compositor}.ts`、`motion-builtin.json`、WebUI dist 及 runtime/snapshot/export 页面（保留 WebUI `/bundle/` 资源根补丁）。

- **motion 分析精化与 understand 测量复用**：`vivat recording analyze` 改进 cut/transition 与 motion peak（fast_camera_move/flash）分类与阈值（motion-page 采样指标细化、分类结果带置信度/测量窗口）；`recording frames` 的 `sampling=changes` 现在会扫描完整区间再均匀抽稀保留首尾帧，避免开头密集运动占满帧数导致后半段漏检；`understand` 在 frames 路线会用本地测得的画面变化窗口规划抽帧时间，并把测量数值（而非 cut 标签）作为 motion facts 写入提示词与结果（无 Chromium 时静默降级）；prepared 缓存版本 2 区分新旧证据。

## 0.1.11 (2026-12-24)

- **understand-tool 与 recording-tool 解耦**：`vivat_recording`（CLI/MCP）的 `probe` 只返回媒体元数据，不再附带模型相关 understand 路由菜单（`routes` 字段/文本与对 understand 包的依赖移除）；程序化分析仅由 recording-tool 提供（probe / frames / analyze / sheet / beats），understand 只做云端理解编排与证据准备，不再嵌入 motion/镜头分析结果。




- **timeline check 重叠降级为 warning**：同一轨道上重叠的片段（`clip-overlap`）与重叠的 graphics/caption/text 元素（`item-overlap`）只作为 warning 提示，不再让 `check` 的 `ok` 变为 false；重叠内容按渲染/导出既有合成规则正常预览与导出。


- **模型引用支持无歧义写法 `<provider>://<model>`**：`maas-chat://dashscope/qwen3.8-flash` 这类模型 id 含斜杠时可直接传给 `vivat gen/understand/ask --model`，也支持 `models.defaults`、模型别名展开与 `models.capabilities` 覆盖键；旧 `<provider>/<model>` 继续兼容（`--provider` 与引用内 provider 不一致会明确报错）。`vivat models list --json` / MCP `vivat_models` / capabilities 模型描述符`id` 统一为无歧义的 `<provider>://<model>`（直接作为模型目标/唯一查找键，不再拆出 `uri` 字段），仍保留 `provider`/`model` 字段；文本列表以 `id` 为主列；`capabilities --for`、`price show` 同样接受新格式。


- **`vivat understand` 显式原生 `video` 路由 + 精细抽帧默认**：auto 路由保持 frames-audio > audio > transcript-frames > frames > transcript（不自动选原生 video——第三方 provider 常按固定低 fps 内部抽帧，不如本地抽帧可控）；`--mode native-video` 为显式 opt-in：模型声明支持 video 输入（manifest `referenceInputs` 或 `models.capabilities.<p>/<m>.inputs` 含 `video`）时直接发送视频文件，`--from/--to` 复用无损 remux 裁剪窗口、`--no-audio` 复用无损 remux 去除音轨，`--sampling/--fps/--frames` 仍明确拒绝；prepared 缓存与 thread 保存并校验视频引用（含窗口/静音状态）；镜头/运动测量由独立的 `vivat recording analyze` 提供（`understand` 不与 recording 分析耦合）；CLI/MCP/skill 文档同步。

- **原生视频分析的 fps 映射到协议**：显式 `--mode native-video --fps N`（0.1–10）不再作为本地抽帧参数，而是映射到 `gen.Request.VideoFPS` → `protocol.GenerationRequest.VideoFPS`（JSON `videoFps`），并出现在 manifest 模板视图 `request.videoFps` / `request.textInput.videoFps` 与每个视频 part 的 `part.fps`（插件可写 `{"fps":{"$omitEmpty":{"$ref":"request.videoFps"}}}` 等映射到各家字段）；prepared 缓存/thread 保存 `videoFps`、facts 标记 provider fps、请求幂等键包含 fps。frames 系路由的 `--fps` 仍是本地抽帧频率；`--sampling/--frames` 在原生 video 路由仍报错。
- **本地视觉运动/镜头切换分析**：新增 `vivat recording analyze <media>`（MCP `vivat_recording action=analyze`）：在 Chromium 中按采样帧比较画面变化，分类 `cut` / `motion-peak`（相机运动/快速变化，不误判为切镜）并给出时间、置信度与窗口；支持 `--from/--to`、`--fps`(0.1–10)、`--max-edge`、`--threshold`，CLI 优先走热 render daemon；该工具独立使用，`understand` 不自动调用或注入测量结果。

- **`timeline components --json --source`**：可选在组件列表中附带每个组件 `component.js` 源码（`code` 字段）；默认仍只返回 manifest 以控制 JSON 体积。另修正 MCP 任务分页测试的时间基准。





## 0.1.10 (2026-12-24)





- **timeline 使用体验修复（0.1.9 反馈）**：


  - **子命令帮助可用**：所有带 flag 的子命令（timeline snapshot/export/create/storyboard/check、motion list 等）支持 `-h/--help`，打印完整 flag 列表并以 0 退出（不再只输出 `flag: help requested`）；新增 `vivat timeline help [command]` 与 `<command> help`，简单命令也有 usage 说明。


  - **`check --render` 全片采样**：默认按片长均匀抽 6 帧（切片中心）并为每个 motion overlay 的窗口补一个中点探针，不再只覆盖开头几秒；新增 `--from/--to/--every/--at t1,t2,.../--samples N`（最多 64 帧），MCP `vivat_timeline action=check render=true` 支持 from/to/every/samples 与 at；首次冷启动 DevTools 端点超时自动重试一次。


  - **`storyboard` 采样与输出**：上限 36→100 帧；新增 `--at t1,t2,...`、`--offset`、`--from/--to` 别名（保留 `--start/--end`）；`--out` 为 `.jpg/.jpeg` 时编码真正的 JPEG（`--format png|jpeg` 可覆盖），JSON `mime` 与文件一致；`motion test` 同样按扩展名输出。


  - **`--no-save`**：`timeline snapshot` / `storyboard` / `export` 与 `motion test` 可跳过资产库入库（export 需要 `--out`，仍通过 `.part` + rename 原子交付）；JSON 返回 `saved:false`、`asset:null`。


  - **`timeline create` 自带运行时**：生成 `index.tlml.html` 时同时写入 `timeline-runtime.js`，目录可直接从磁盘打开预览；预览服务仍不向目录写文件。


  - **TLML 多行属性无损**：属性值中的换行写为 `&#10;`/`&#13;`，避免序列化缩进被插入多行参数内容；解析后与原值逐字节一致。


  - **npm 升级占用**：主包与平台包新增 `preinstall/postinstall` 脚本，安装时通过 `$VIVAT_HOME/render-host.json` 请求旧 render daemon 优雅退出，释放 Windows 上被占用的 `vivat.exe`。


  - **`vivat skill print` timeline 段落拆分**为多个小节，并补充 storyboard 上限/采样、check --render 采样与 --no-save 等说明。





- **抠图模型 / WASM 运行库下载支持镜像回退**：Hugging Face 链接自动展开直连 + `hf-mirror.com` + `aifasthub.com`（设置 `HF_ENDPOINT` 时优先尝试并能去重），按候选顺序在超时/HTTP 错误/校验失败时切换下一个；下载统一 `.part` 临时文件，全部失败时报 `all mirrors failed` 且不留下坏文件。





- **`index.tlml.html` 播放器优化**：固定 flex 布局（固定 44px 控制栏 + 居中 letterbox canvas），修复播放/暂停时高度抖动与滚动条跳动；时间读数固定宽度 + tabular-nums；字体回退提示改为绝对定位浮层；有音轨/视频轨/未静音画中画时显示音量滑块与静音按钮（WebAudio master gain 与 `file://` 元素音轨均生效），`window.__timeline.volume` / `setVolume` 可控制。

- **motion 新增 4 个 3D 粒子模板（内置 39→43）**：`builtin/particle-galaxy`（螺旋星系差速自转 + 亮核 + 推镜，title/accent/accent2；count 4000-60000, arms 2-8, tilt 0-90, duration）、`builtin/particle-morph`（knot/sphere/heart/helix 3D 形态，散布汇聚 + 持续旋转，spin/duration）、`builtin/particle-burst`（指数飞散 + 双扩散光环 + 中心 flare，rings/flare/duration）、`builtin/particle-text`（OffscreenCanvas 采样汇聚成字 + 呼吸摆动 + 末尾散开，支持 subline / count / fontFamily 项目字体 id / duration）。种子来自 `host.seed`（同 seed 逐帧一致、不同 seed 构图不同），粒子数 clamp 4000-60000，横竖屏按画幅自适应。


  - 同步：`web/src/nle/timeline/builtin-motion.ts`、`internal/timeline/data/motion-builtin.json`（43 项）、重建 `internal/timeline/pages/timeline-runtime.js` 与 WebUI dist；`skill` 示例与组件计数、`commands.json` add_overlay 字段说明同步。


- **motion 运行时与编辑体验跟进**：内置组件 `asset` 参数支持 timeline bundle 相对路径（`assets/photo.jpg`，headless snapshot/export 走 `/motion-files/<builtin>/...` 映射到 bundle 根目录）并在 `check` 校验存在性；`document.ts` 支持 `add_track.index`、无 video 轨时 `add_clip` 自动建轨；`motion-host.ts` 同步 videoFrame/loadImage/`asset:` 及 `params.fontFamily` 字体覆盖；Go `add_track` 支持 `index`（保留 `at` 别名）、允许删除只有空 clips 的最后 video 轨；`check --render` 默认抽样覆盖每个 motion overlay（不再只看前两个）；`projectFonts` 校验 motion `params.fontFamily` 并排除其参与字形覆盖采样。





## 0.1.9 (2026-12-24)





- **修复 motion 运行时与模板**：`builtin/screen-mockup` 的视频素材重新接通 `host.videoFrame`（视频优先于图片）；恢复 39 个内置 motion 模板的 `timeline-runtime.js`（避免被旧版 25 模板覆盖导致内置组件丢失）。


- **导出 `--out` 原子交付与临时文件清理**：`timeline.SaveExport` 的 `--out` 改为先写 `<outPath>.part`，完整拷贝后再 `rename` 到最终路径（失败/中断只删 `.part`，不再截断或破坏已有成品）；`timeline.Export` 的工作临时文件从系统 temp 挪到 `$VIVAT_HOME/tmp/vivat-export-*.bin`（由 `vivat storage gc` 清理），`storage gc` 同时清扫系统 temp 中旧的 `vivat-export-*.bin` 遗留（`osTempExportsRemoved` / `osTempExportsFreedBytes`）。测试：`SaveExport` `.part` 清理与失败保留旧成品、`gcLocal` 清扫 OS temp 导出文件。


- **`vivat serve` 默认端口改为 `11616`**（原 `11435`）：默认监听地址 `127.0.0.1:11616`，`--port` / `--addr` 仍可覆盖；Vite 开发代理（`web/vite.config.ts`）、README / web/README 的开发命令与 server 测试里的 Host 引用同步更新。


- **发布 BiRefNet-lite 512 mix 量化模型作为唯一本地抠图模型**：45.7 MB（47,956,127 B，sha256 `e16b1f06…547bf`，MatMul 4-bit + Conv int8，IoU 0.993 vs fp32，MIT）已发布到 HuggingFace `ziphell/birefnet-lite-512-mix`（`onnx/model_mix_matmul4_convint8.onnx`，附 LICENSE 与原版 model card 归属）；vivat 注册表只保留 `birefnet-lite` 指向该 mix 模型（本地文件 `birefnet-lite-512-mix.onnx`，`vivat cutout install` 默认安装），不再保留/注册原版 fp32（183 MB）逻辑；CLI help、`vivat skill`、`vivat_image` MCP 描述同步。


- **本地抠图（cutout）**：新增 `vivat image cutout <ref>`（`vivat cutout <ref>` 为别名；`vivat cutout install|models|remove|config` 管理本地模型与配置；MCP `vivat_image action=cutout`）。新包 `internal/matting`：本地模型只保留 BiRefNet-lite 512 mix 量化模型（45.7 MB，MIT，安装校验 sha256）+ 按需下载 onnxruntime-web 1.31.1 WASM 运行库（~15 MB）到 `$VIVAT_HOME/models/matting`；推理在系统 Chromium 的渲染页里跑（512px 输入，输出透明 PNG 资产，记录 infer/session/load/total/queued ms）；`config.CutoutConfig`（`cutout.engine=auto|local|online`、`localModel`、`provider/model`），`auto` 优先已安装本地模型、否则走配置的 `--action cutout` 在线 provider。本地推理单并发：进程内 FIFO 队列 + 跨进程 flock `$VIVAT_HOME/models/matting/.cutout.lock`（排队计入 `--timeout`，可取消/超时退出）；热渲染 daemon 新增 `cutout_local` op / `TryCutoutLocal`，CLI/MCP 统一先发 daemon（daemon 不可用回退进程内浏览器）。修复共享浏览器页面泄漏：`browser.Page.Close()` 通过 DevTools `/json/close/<targetId>` 关闭 target 并等待其从 `/json/list` 消失，释放约 2 GB 的 matting 渲染内存（`NewPage` 拨号失败也会清理 target）。测试：`internal/matting/queue_test.go`、`registry_test.go`、`internal/browser/browser_test.go`、`internal/mcp/cutout_test.go`、`internal/renderhost` 往返测试。


- **工具面收敛（下架重复插件 + `role`→`action` 改名）**：下架 `volcengine-image-seg`（CVProcess 分割）与 `volcengine-mediakit-image`（AI MediaKit 图像处理工具）；`volcengine-mediakit` 视频工具合并为 `volcengine-mediakit-enhance-video` 与 `volcengine-mediakit-matte-video`（单 provider 用 `model` 选 `matte-portrait-video` / `matte-greenscreen-video`，`POST /api/v1/tools/{{model}}`，保留 `mediakit-upload` 上传流），`volcengine-mediakit-depth`、`image-tools` 同步标 `kind: processing`。能力选择改名以区别于媒体引用角色/辅助模型角色：manifest `roles`/`modelRoles` → `actions`/`modelActions`，`modelview.Model.Roles` → `Actions`，`vivat gen --action`、`vivat models list --action`、`/api/models?action=`、MCP `vivat_generate action=` / `vivat_models action=`、`vivat protocol show` 输出 `actions:`/`actions[model]:`、`gen.ResolveAction`/`ActionProviders`、`surface.ResolveAction*`；默认 action 词汇保留 `cutout, layer-decomposition, video-matte, video-matte-portrait, video-matte-greenscreen, video-enhance, video-depth`（无内置 mask/多实体分割/擦除/智能裁剪/扩图工具，改用生成式编辑 provider 或第三方插件）。`vivat skill`、toolbox 描述、MCP schema、manifest 契约块与 fixture（125 包）同步；测试：`internal/gen/action_test.go`、`internal/surface/surface_action_test.go`、`internal/modelview/modelview_test.go`、`internal/protocol/volcengine_mediakit_matte_test.go` 等。


- **Agent 组合闭环（续）：provider 请求默认值 · 声明式插件工具 `contributes.tools` · WebUI Agent 选择器 · 更多 scoped skills**：


  - **Provider 级请求默认值**：`config.Provider.RequestDefaults`（JSON `providers.<id>.requestDefaults`：`aspectRatio/resolution/quality/duration/count/generateAudio(三态)/timeoutSeconds/providerOptions`（按命名空间）/`extra`（递归合并））；`gen.ApplyRequestDefaults` 只填未设置字段、深拷贝不污染 config，在 `gen.Run` 顶部与 MCP/CLI 生成路径的 `ReserveIdempotency` 之前应用 → dry-run 计划、幂等键、后台 helper 一致看到合并后的请求；显式参数永远优先。配置入口 `vivat config set providers.<id>.requestDefaults '{...}'`；`provider list/show` JSON 与 MCP provider 视图包含 requestDefaults。


  - **声明式插件工具 `contributes.tools`**：插件 manifest 声明 `{name, pack?, title?, description?, policy?, baseTool, fixed?, map?, inputSchema?}` —— 包装内置工具：`fixed` 深拷贝后叠加 `map` 映射的调用方参数（`map`: 调用方 key → base 工具参数的点路径如 `extra.audioVoice`；map 为空则透传）；校验（`plugin validate/pack/add`）：snake_case 唯一不撞内置、`baseTool` 必须为内置工具、`policy` 只能等于 base 默认策略（不允许放宽审批/预算）、点路径安全、`inputSchema.type` 为 object；允许只贡献 skills/tools 的无 provider 插件。库存与执行：`toolbox.Catalog()` 合并合法插件工具（`source: plugin`、虚拟 pack `plugin:<id>` 或声明 pack），`PolicyOf` 返回策略，`Resolve` 支持 `plugin:<id>` 与直接工具名（默认 packs/all 不包含，需 surface/agent spec 显式 include 启用）；`mcp.BuildHandlers`/`BuildContentHandlers` 为 base handler（含富内容块）套包装，CLI/MCP/`/api/tool`/内置 agent 走同一执行路径；预算注入与 dry-run 按 base 工具判定（`IsGenerateTool`），包装 `vivat_generate` 仍受 `max_cost`/审批约束；agent spec 未绑定 surface 时 `tools.include` 可显式加入库存插件工具，绑定 surface 仍以 surface 为天花板（被过滤并 warning）。


  - **WebUI Agent 选择器**：`web/src/pages/Agent.tsx` 选项面板与 `web/src/nle/AgentSidebar.tsx` 加载 `GET /api/agent/agents` 并在 `POST /api/agent/run` 发送 `agent`（localStorage 记忆；Agent 页默认“跟随会话/默认”，NLE 侧栏默认 `editor`）；i18n 文案与嵌入 dist 重建（index-CoXPB26l.js / index-BxpPWQEf.css）。


  - **更多 scoped skills**：新增 `seedream`（volcengine-ark-seedream / volcengine-ark-image：比例/尺寸映射、参考图、count、provider_options seed/watermark/sequential/layer_decomposition）与 `seedance`（volcengine-ark-seedance / -25：首尾帧与参考 role、比例/分辨率/时长/generate_audio、2.5 全模态参考与 omni_reference_task_type 等扩展）。


  - **测试**：`internal/toolbox/plugins_test.go`（加载/过滤/目录/策略/plugin pack/参数映射/固定参数不污染）、`internal/mcp/plugin_tools_test.go`（参数映射命中 vivat_models、fixed 生效、富内容包装）、`internal/cli/plugin_tools_test.go`（validate/add/capabilities/agent explain include/surface 天花板/策略放宽拒绝）、`internal/gen/provider_defaults_test.go`（合并/显式覆盖/深拷贝/dry-run 生效/JSON 往返）。





- **Agent 组合控制面：能力目录 · Agent 定义 · scoped skills · 管执分离（ADR 0011）**：


  - **能力目录 `internal/capability` + `vivat capabilities ls|show` + `GET /api/capabilities`**：统一 tool / skill / model 描述符（来源、policy、可用性、不可用原因、scope、model 的 capabilities/modes/limitations/协议）与环境事实（browser、object storage 就绪、provider/model/tool/skill 数量）；每次调用按当前 config/环境现算、不跨请求缓存，provider/模型/插件/OSS 变化下一次即生效。`--kind`、`--available`、`--for <provider/model>`（该模型适用的 scoped skills）；`show` 对 skill 附匹配的已配置模型、对 model 附 `usageSkills`。


  - **Agent 定义 `internal/agentspec` + `vivat agents ls|show|new|explain|rm`**：`$VIVAT_HOME/agents/<id>.json`（或 `--agent ./file.json`）声明 `extends`（单继承、深度≤8、环检测、未知字段拒绝）、`surface`、`model`、`tools{packs,include,exclude}`、`skills{include,exclude,preload}`、`instructions`、`limits{maxSteps,maxCost,contextBudgetTokens,toolTimeoutSec,stepTimeoutSec}`、`policy{spend,write: ask|deny}`；内置 `default`（全能兼容）、`editor`（timeline/project/asset/models/recording/video/image + preload `timeline-editing`，`spend: deny`）、`analyst`（understand/ask/recording/asset/models，`write: deny`）。解析层叠只收窄：inventory → `tools.disabled`+gate → 天花板（入口绑定 surface / spec.surface / 平台默认 packs）→ spec.tools（packs∩天花板 + include − exclude）→ 内建 agent 工具（`skill` 工具按选中 skill 收敛）→ 显式 flags 覆盖；未知名字硬错误，暂时不可用项过滤并给 warning/原因；绑定的 surface 不可被 spec 拓宽/替换。`policy deny` 在审批前直接拒绝且 `--yes` 不可越过。`explain` 输出组合、warnings、环境事实与 scoped skill→匹配模型。


  - **执行面瘦身 `internal/agent`**：新增不可变 `Definition`（`ToolBinding`、`Limits`、`Policy`、`PromptConfig`、`ModelFunc`、可选 `Scope(ctx)`、`Summary`），`Run(ctx, Options{Session, Definition, Approver, Emit}, prompt)` 不再读 config/surface/mcp handler/skill 列表；`agent` 包移除对 `config`/`mcp`/`surface`/`protocol`/`skill` 的依赖；内建工具构造改为 `agent.BuiltinTools(BuiltinOptions)`（注入 skill loader 与允许列表）；`prompt.go` 接受 `PromptConfig` + preloaded skills。


  - **会话组合记录**：session 新增 `type:"composition"`（spec/source/digest/surface/provider/model/tools/skills/preloaded/promptDigest/limits/policy）；首轮写入、digest 变化追加；`--resume`/`--session` 未显式给 `--agent/--surface/--provider/--model` 时沿用记录值按当前配置重新解析（记录缺失/模型被删明确报错，不静默切换）；REPL 新增 `/agent [id]` 查看/切换，`--agent <id|file.json>`；`vivat agent --json` 增 `composition` 事件，`POST /api/agent/run` 响应增 `agent`/`composition` 并接受 `agent` 字段。


  - **context 作用域 surface（去掉 run 期间全局绑定）**：`surface.WithContext/ActiveCtx/LoadCtx/ConfigWritesAllowedCtx`（ctx 作用域优先、不改进程绑定）；`internal/mcp` 全部 handler 读取切到 ctx 版；server `handleAgentRun`/`startAgentRun` 删除临时 `surface.Bind`+全局锁，改由 `Definition.Scope` 包住每次工具执行 ctx；不同 agent/surface 可并发互不串范围。`POST /api/agent/run` 用 `config.Load()` + 显式 `Surface: s.surface` 解析组合。


  - **模型/Provider 专用 skill 收束（scoped skills）**：skill frontmatter 新增 `appliesTo`（protocols/models/providers/capabilities/modes，大小写不敏感 glob，维度 AND）与 `requires`（object-storage/public-url/browser）；优先级 user > plugin > bundled；`skill.Summary` 与能力描述符带 scope。内置 scoped skill：`seed-audio-1-5`（T2A/TA2A/TI2A/video_ref + 提示词/限制/常见错误）、`seed-audio-dubbing`（requires public-url）、`seed-audio-separate`、`doubao-tts`（2.0/3.0）；外部 `skill.MarkdownFor(home)` 缩为通用规则 + 自动生成的模型 skill 索引，移除硬编码 Seed Audio/dubbing/TTS 大段。插件新增 `contributes.skills`（name/description/whenToUse/path/appliesTo/requires），`plugin validate/pack/add` 校验文件存在/≤16KB/安全路径/`appliesTo.protocols` 已声明，插件源目录允许 `skills/`。


  - **模型目录增强 `internal/modelview`**：`Model` 新增 `mediaTransports`（按 kind 解析 upload|url|inline，含 provider.transport 覆盖）、`publicUrlMaterialization`（`materialize.Status(cfg)`，不加载索引）、`limitations`（如本地/资产 video 参考需公网 URL 或 `storage.oss`）、`usageSkills`（匹配的 scoped skills）；`Options.Home`；`vivat models list` / `vivat_models` / `/api/models` 同步输出，CLI 文本追加 `usageSkills=` 与 `needsPublicUrl` 提示。`materialize.Status(cfg)` 轻量判定 + 校验逻辑复用。


  - **模型暴露与参数映射**：`protocol.Parameter` 新增可选 `arg`（工具层传参路径：顶层字段 / `provider_options` / `extra`），`ManifestMode` 新增可选 `label`/`description`；`volcengine-ark-audio` manifest 为 prompt/refs/model/providerOptions 标 `arg`，四个 mode 标 label/description；`vivat_generate` 描述瘦身（移除 Seed Audio/dubbing/TTS 等模型特有长文，指向 `vivat_models` 的 `usageSkills`/`limitations` 与 `skill` 工具）。驱动（text）模型每轮固定、仅控制面切换并写入 composition；工具模型由 agent 按调用自选（capability + provider/model/role）。


  - **行为修正**：`gen.ResolveTarget` 对显式 `--provider/--model` 也校验非空 `providers.<id>.models` 列表（空列表 = 不限；报错给出 `--add-model` 提示），并更新测试。


  - 新增测试：`internal/capability`、`internal/agentspec`、`internal/skill` scoped/plugin/索引、`internal/modelview` 传输/限制/usageSkills/arg/mode 标签、`internal/surface` 与 `internal/mcp` 的 context 作用域并发隔离、CLI agents/capabilities/组合审计、server agents/capabilities API、agent policy deny 测试。


  - **跟进优化**：`tools` 只写 `exclude` 时从天花板集合开始扣减（修正原先把 exclude-only 当空选择的语义）；新增 `agentllm.ChatTarget`，agent 模型调用不再经过进程级 `surface.Active()`（进程绑定其他 surface 也能用已解析目标）；`skill.MatchingScoped` 统一 scoped 匹配（modelview/agentspec/explain）；preload scoped skill 无匹配模型时给 warning；支持只贡献 skill 的插件（`plugin validate/pack/add` 不再强制 provider）；`vivat session show/tree` 人类可读显示 composition 行；`vivat skill list` 显示 scope/requires；`vivat_generate` schema 5931→5394B（总量约持平，新增的 `vivat_models` 字段说明抵消了节省；`models` pack 1492B）。新增对应测试（exclude-only、preload 警告、ChatTarget 忽略进程 surface、skills-only 插件、composition 显示）。


- **motion 新增 2 个模板（内置 37→39）：`builtin/timeline-events` 与 `builtin/interview-split`**：


  - `builtin/timeline-events` 时间轴/大事记：每行 `时间|标题|说明`（最多 6 条），`orientation=auto|horizontal|vertical`（横屏轴线横向生长、事件卡片上下交错；竖屏轴线向下生长、节点右侧展开）；`showDesc`、`showCards`、`duration`（展开时长，可设长让时间轴随播放逐步展开）；节点高亮当前事件。


  - `builtin/interview-split` 双人访谈/播客分屏：`leftVideo`/`rightVideo` 两路视频纹理（`host.videoFrame`），`leftImage`/`rightImage` 兜底图，无素材时首字占位；`layout=auto|horizontal|vertical` 自动横/竖分屏；`speakers` 时间表（如 `left:0-2.2,right:2.2-4.6`）或 `highlight=left|right|none` 控制发言方高亮（边框发光、发言中标签、声波条，非发言方压暗 `dimInactive`），面板滑入 + 姓名/身份条。


  - 同步：`motion-builtin.json` 39 项；skill/MCP 描述与示例；Craft runtime 与 WebUI dist 重建；Craft `builtin-motion.test.ts` 39 项。验证：timeline-events 横/竖版快照（含动画中途与完成态）；interview-split 横版（视频+兜底图）与竖版（两路视频）按 speakers 时间表切换高亮快照；Go/Craft 测试通过。


- **motion 新增 6 个高频场景模板（内置 31→37）**：


  - `builtin/cta-endcard` 片尾关注引导卡：头像/名称/@handle/主文案/关注按钮（点击后变“已关注”+波纹）/互动数据（点赞/评论/分享图标 + 数值），可选暗色底板。


  - `builtin/comment-card` 评论 / 作者回复卡片：头像、昵称、时间、评论正文（自动换行 + 超出省略号）、点赞心形弹跳、嵌套作者回复；`style=dark|light`。


  - `builtin/chapter-card` 章节标题 / 前情提要卡：可选背景图（压暗 + 慢推）、章节标签、大标题、副标题、要点列表；`align=left|center`、`dim`。


  - `builtin/spec-table` 参数对照表：表头 `columns` + `rows`（每行 `项目|值1|值2...`，最多 8 行 4 列），`highlightColumn` 高亮列、斑马纹、逐行入场。


  - `builtin/kpi-dashboard` 数据看板 / 年度总结：多指标卡片（`标签|数值|单位|变化`，最多 12 个，数字滚动、趋势涨跌箭头、进度线），`columns` 1-4、可选背景图/深色网格背景。


  - `builtin/compare-vs` 双方案 VS 对比：左右图片卡（或首字占位）、名称、VS 徽章、对比项表格、胜出方高亮/推荐徽章（`winner=none|left|right`）。


  - 同步：`internal/timeline/data/motion-builtin.json` 37 项；`vivat motion guide`/skill/MCP 描述与示例补全；Craft runtime 与 WebUI dist 重建；Craft `builtin-motion.test.ts` 37 项。验证：6 个模板隔离 VIVAT_HOME 快照目检、Craft 292+ 测试与 Go 测试通过。


- **motion 视频纹理（host.videoFrame）+ 视频模板 + 3D 导演预演 `builtin/previz-shot` + 插件示例（内置 31 个）**：


  - **视频纹理链路**：motion worker host 新增 `await host.videoFrame(ref, time)`：worker 向宿主页请求帧（`video-frame-request`），Craft MotionHost 主线程用 HTMLVideoElement 按时间 seek → drawImage 到 OffscreenCanvas → createImageBitmap 返回（每个 URL 一个 video 元素串行 seek，LRU 8 个，8s 加载/3s seek 超时，dispose 释放）；支持 `asset:<id>`、插件相对文件、http(s)/data URL。Craft `motion-host.ts` 同步并重建 runtime；vivat snapshot/export 页 bundle 注入同一协议与解码逻辑，预览服务器与渲染页原有 `/vivat-asset`、`/motion-files` 路由继续复用。


  - **模板视频支持**：`builtin/screen-mockup` 新增 `video` 素材（优先于 `image`），async renderFrame 每帧取视频帧重绘屏幕纹理；`builtin/image-parallax` 新增 `video` 主层（优先于 `image`）。


  - **`builtin/previz-shot`（Three.js 3D 导演预演分镜）**：`scene` JSON（background/ground{color,grid}/objects[{name,shape=box|sphere|cylinder|cone|capsule|actor,color,at,size,anim[[t,x,y,z]]}]/lights）、`camera` JSON 关键帧（t/pos/look/fov 线性插值）、`shot`/`notes` HUD（镜号、说明、PREVIZ 标签、时间码、进度条、FOV、安全框角标；params grid/hud/duration）；默认场景为行走演员（胶囊+头+鼻锥）与箱子、推近相机。


  - **插件示例**：`examples/motion-plugins/acme/video-card/`（Canvas2D，演示 `host.loadImage` + `host.videoFrame`、video/image/title/accent 参数、mode=float|zoom）与 `examples/motion-plugins/README.md`（validate/test/install/pack/remove 流程）；新增 `TestExampleMotionPluginsValidate`。


  - 验证：隔离 VIVAT_HOME 冒烟 t15（screen-mockup 视频 0.3s vs 1.4s 快照哈希不同、image-parallax 视频主层 2.3s/3.0s 不同）、WebM 导出成功；t16 previz-shot 0.4/2.0/3.6s 快照目检（场景/演员移动/相机推近/FOV 40→36/HUD 正确）；example validate + motion test 3 帧通过；Craft 测试全绿。


- **动态能力路由：manifest `roles` / `modelRoles` + `--role` 运行时解析（不再在 skill 写死 provider）**：`protocol.ManifestProvider`/`Metadata` 新增 `roles`（小写 kebab 能力角色，如 `cutout` / `cutout-mask` / `entity-segment` / `layer-decomposition` / `erase` / `smart-crop` / `expand` / `video-matte` / `video-matte-portrait` / `video-matte-greenscreen` / `video-enhance` / `video-depth`）与按模型覆盖的 `modelRoles`，带 token 校验；`modelview.Model` 输出 `roles` 与 manifest `description`，`vivat models list --role <r>`（MCP `vivat_models role=…`、`/api/models?role=…`）按角色过滤；`vivat gen --role <r>`（MCP `vivat_generate role=…`，不与 provider/model 同用）经 `gen.ResolveRole` / `surface.ResolveRole*` 在当前已配置且 surface 允许的候选中解析：唯一即运行、多个报歧义列出全部候选、零个报错并列出内置声明该角色的 provider 供配置（`RoleProviders`）；`vivat protocol show` 输出 roles/modelRoles；已为 `volcengine-image-seg`（saliency_seg=cutout/cutout-mask、entity_seg=entity-segment）、`volcengine-mediakit-image`（remove-image-background/erase-image/smart-crop-image/expand-image-canvas）、`volcengine-mediakit`（enhance-video、matte-portrait/greenscreen）、`volcengine-mediakit-depth`、`image-tools` 补齐 roles 并重建契约块与 fixture；`vivat skill` 路由表改写为角色/运行时发现驱动，移除写死的 provider 示例；`vivat_models`/`vivat_generate` MCP schema 增加 `role`。测试：`internal/gen/role_test.go`（唯一/歧义/未配置/视频角色/内置提示）、`internal/surface/surface_role_test.go`（surface allowlist）、`internal/modelview/modelview_test.go`（roles/description/角色过滤）。


- **工具面去重与路由收敛（processing 工具与生成模型分开标识 + 技能选型表 + smart-crop 必填目标尺寸）**：`modelview.Model` 新增 `kind`（处理类工具为 `processing`，生成模型缺省），CLI `vivat models list` 文本追加 `kind=processing`，MCP `vivat_models` / `/api/models` 同步输出；`vivat_image` 与 `vivat_models` 的 MCP 描述说明云端图像处理工具（抠图/擦除/智能裁剪/扩图/图层拆分）是 processing provider、走 `vivat_generate`，并在 `vivat skill` 新增「Image & video tool routing」选型决策表（单主体抠图优选 MediaKit remove-image-background，需 mask/多实体用 CVProcess saliency_seg/entity_seg，WaveSpeed image-tools-* 标 legacy；擦除/裁剪/扩图/视频抠像各自首选与本地免费操作对照）；`volcengine-mediakit-smart-crop-image` 的 `target_width`/`target_height` 改为本地必填且 ≥1（不再隐式使用 100×100 默认值），manifest 文档/契约与 fixture 重建。测试：`internal/modelview/modelview_test.go`（kind）、`internal/protocol/volcengine_mediakit_image_tools_test.go`（缺省/0 目标尺寸拒绝）。


- **asset+motion 第二组 5 个模板（内置 30 个）与局部渲染修正**：`builtin/product-stand`（产品展示台：聚光背景 + 椭圆展台 + 产品图悬浮/脉冲/摇摆 + 标题 + 价格胶囊）、`builtin/album-card`（专辑/音乐卡片：封面卡 + 旋转黑胶/均衡条 + 标题/歌手 + 循环波形与进度，`style=vinyl|bars|minimal`，横竖屏自适应）、`builtin/screen-mockup`（Three.js 屏幕样机：浏览器/手机/平板外框 + 截图贴图 + 底部说明文字，`device=browser|phone|tablet`、`motion=float|sway|flip`）、`builtin/before-after`（Before/After 前后对比：wipe 擦除或 slider 滑块 + 标签，`mode`/`direction`/`duration`/`showLabels`）、`builtin/photo-wall`（Three.js 3D 照片墙：每行 `图片|说明` 最多 6 张，自动相机适配宽度/高度，`motion=orbit|pan|float`、`gap`）。


  - 目检修正：`screen-mockup` 屏幕面片 z 从 0.075 提到 0.1（原先在挤出机身内部被遮挡）、caption 平面缩小并下拉 + 相机按 caption 高度自适应避免裁切；`photo-wall` 相机距离公式去掉多余的 ×2、标题上移到卡片之上避免裁切。


  - 验证：隔离 VIVAT_HOME + 示例图片资产冒烟 t14 五段快照目检（产品/专辑/浏览器样机/前后对比/照片墙）；Craft 测试 292 项绿；runtime 重复使用预算 380000/92000（clean runtime 337927 bytes / gzip 83280）。


- **`volcengine-mediakit-image` 插件扩充为 MediaKit 图像工具集（新增擦除修复 / 智能裁剪 / 智能扩图，共 4 个 provider）**：`volcengine-mediakit-erase-image`（`POST /api/v1/tools-sync/erase-image`：`standard_scene`=full_screen_text_erase（默认）|full_screen_icon_erase|selected_area_erase、`standard_erase_text`、`selected_area` 归一化矩形、`--ref` 第 2 张作 `mask_url` 遮罩图（仅 selected_area_erase 发送，本地 mask 也走 mediakit-upload）、`output_format`=webp（默认）|png|jpeg，校验一/两张图与 selected_area_erase 必需范围）；`volcengine-mediakit-smart-crop-image`（`smart-crop-image`：`scene`=person_face（默认）|cartoon_face、`crop_strategy`=top_crop（默认）|center_crop|frosted_glass_fill、`frosted_glass_strength`（仅 frosted_glass_fill 发送）、`target_width`/`target_height`，校验 ≥1）；`volcengine-mediakit-expand-image-canvas`（`expand-image-canvas`：`expand_top/bottom/left/right` 0～0.4，未传方向显式发 0、至少一个方向 > 0，校验范围）；三者均 `kind: processing`、能力 `image`、同一 Bearer MediaKit API Key、`upload.flow = mediakit-upload`、同步响应 `result.image_url`（24h）下载落库、`success=false`/`error` 判失败。插件 name/description/README/interface/契约块与 fixture 重建为「火山 AI MediaKit 图像工具」v1.1.0；`vivat skill` 增加示例；测试：`internal/protocol/volcengine_mediakit_image_tools_test.go`（4 provider 列表+契约、三工具映射/守卫/校验/响应）、`internal/gen/volcengine_mediakit_image_tools_test.go`（源图+mask 两张本地图→两次 mediakit-upload→erase-image→资产落库）。


- **`volcengine-mediakit` 插件新增视频抠图（人像 / 绿幕）两个 provider**：`volcengine-mediakit-matte-portrait-video`（`POST /api/v1/tools/matte-portrait-video`）与 `volcengine-mediakit-matte-greenscreen-video`（`POST /api/v1/tools/matte-greenscreen-video`），同为 `kind: processing`、能力 `video`、Bearer MediaKit API Key；均声明 `upload.flow = mediakit-upload`（kinds `[video]`、ttl 24h）所以本地 `--video-ref` 直接可用；异步创建/轮询 `GET /api/v1/tasks/{{taskId}}`，完成后取 `result.video_url`（24h 临时链接）下载落库，`result.duration`/`result.resolution` 写入 usage。参数经 `--opt volcengine-mediakit-matte-{portrait,greenscreen}-video.*`：`format`=`WEBM`（默认，透明 Alpha）| `MOV`（透明 Alpha）| `MP4`（纯色底）、`background_color`=`black|white|green`（仅 MP4；人像默认 green，绿幕默认 black）、`queue_id`，本地校验单视频/枚举；未接入 `media_output_destination`（结果仍由宿主下载临时 URL）。插件 name/description/文档更新为「火山 MediaKit 视频工具（画质增强 / 视频抠图）」并重建契约块与 fixture；`vivat skill` 增加示例；测试：`internal/protocol/volcengine_mediakit_matte_test.go`（两 provider 创建/校验/轮询/包契约）、`internal/gen/volcengine_mediakit_video_test.go`（本地视频→mediakit-upload→异步抠图→资产落库）。


- **motion 组件支持素材纹理（asset 参数 / 插件相对文件）与 3 个素材组合模板（内置 25 个）**：


  - **纹理链路**：motion worker host 新增 `host.loadImage(ref)`（内部走 `resolveAsset` + fetch + createImageBitmap，返回 ImageBitmap|null）；`resolveAsset` 支持 `asset:asset_<id>`（映射到渲染页/预览的 `/vivat-asset/<id>`，含 WebUI token 前缀与预览 templates 路径）、插件相对路径（`assets/logo.png`）与 http(s)/data URL。snapshot/export/storyboard 的渲染页新增 `/motion-files/<token>/...`（按组件 id 读取时间线/项目 templates 与 `$VIVAT_HOME/motion` 内文件，限制在 roots 内）与 `/vivat-asset/<id>` 路由，并在 job 中为所有 motion 组件（含 builtin）附 `assetBase`；预览服务器继续用 `templates/<id>/...` 回退全局库；WebUI/CLI 预览的 `timeline-runtime.js` 同步重建。当前支持图片纹理，视频纹理未接。


  - **新模板**：`builtin/image-parallax`（2.5D 分层视差运镜：image/background/foreground 素材 + `move=push-in|pull-out|pan-left|pan-right|drift`、`strength`、`duration`、`dim`，Canvas2D 三层视差 + 暗角）、`builtin/logo-reveal-3d`（Three.js Logo 揭示：logo 图片或 name 文字贴图 + 深色 3D 铭牌 + 双层旋转光环 + 回弹/摆动，`duration`、`spin`）、`builtin/photo-card-3d`（Three.js 3D 照片卡：照片裁切 + 白边拍立得卡 + caption/强调色 + `motion=float|swing|flip`、`duration`）。


  - **`builtin/ranking-list` 升级**：items 支持 `图片|名称|数值`（图片为 `asset:<id>`/相对路径/URL），行内自动加圆角缩略图（mount 异步加载，dispose 释放）；旧 `名称|数值` 兼容。


  - 文档：`vivat motion guide` / skill / MCP 描述补充 `host.loadImage`、asset 参数用法与 3 个新模板示例。Craft 上游 `motion-host.ts`（resolveAsset asset: 分支 + loadImage）、`runtime/index.ts`（builtin assetBase）、`builtin-motion.ts`、测试与 runtime 预算（330000/88000）同步。测试：`internal/timeline/motion_assets_test.go` 验证 `asset:` 红图与插件相对绿图快照像素；隔离 CLI 冒烟四条模板（parallax/logo3d/photo3d/ranking 缩略图）与 WebM 导出成功。


- **新增内置协议 `volcengine-mediakit-image`（火山 AI MediaKit 图像背景移除 / 智能抠图）+ 宿主 `mediakit-upload` 上传流程**：provider `volcengine-mediakit-remove-image-background`（`kind: processing`，镜像 `volcengine-mediakit` 视频工具的 Bearer MediaKit API Key 鉴权），同步 `POST /api/v1/tools-sync/remove-image-background`；参数经 `--opt volcengine-mediakit-remove-image-background.*` 传 `scene`（general|human|product，默认 general）、`output_format`（png 默认 / webp / jpeg）、`need_contour` + `contour_color` + `contour_size`（人像/商品描边）、`need_crop_background`（裁透明边）、`queue_id`，本地校验枚举与 1～100 描边宽度；响应 `success=false` / `error` 判失败带 `error.message`，成功取 `result.image_url`（24h 临时链接）由宿主下载落库。宿主新增 `upload.flow = mediakit-upload`（`internal/host/mediakit_upload.go`）：`POST /api/v1/tools-sync/request-media-upload-url` 取 `file_id`/`upload_url`/`method`/`upload_headers` 后按返回方法 PUT 原始字节（附全部返回头），返回 `mediakit://file_id` 供创建请求 `image_url` 使用；本地 `--ref` 直接可用，不再需要公网 URL。文档/夹具：`internal/manifests/volcengine-mediakit-image/manifest.json` + `plugin-packages/volcengine-mediakit-image*`，`vivat skill` 示例；测试：`internal/protocol/volcengine_mediakit_image_test.go`、`internal/host/mediakit_upload_test.go`、`internal/gen/volcengine_mediakit_image_test.go`（本地上传→同步抠图→资产落库 + 业务失败）。


- **新增内置协议 `volcengine-image-seg`（火山视觉 CVProcess 图片抠图 / 分割）**：使用视觉 API Key 网关 `https://openapi.cv.volces.com/api/common/v3/process`（`Authorization: Bearer <API Key>`，无需 AK/SK 签名），一个 provider 支持 `saliency_seg`（主体分割抠图，默认 `only_mask=3` 原图尺寸 BGRA 透明前景 + `rgb=[-1,-1,-1]`，`refine_mask=0|1|2` 边缘增强，`only_mask=0` 裁切主体、`1` mask、`4` 前景+mask）与 `entity_seg`（智能分割，`max_entity` 1–100 默认 20，`return_format` 0 index_map / 1 实体图层 / 3 原图+图层）；本地图片内联 `binary_data_base64`，公网 URL 走 `image_urls`；响应 `binary_data_base64` 映射为图片资产（`b64_json` 数据 URL），业务码 `!=10000` / 算法 `status_code != 0` 判失败并带上游 message。用法：`vivat provider add volc-seg --protocol volcengine-image-seg --key-env VOLC_CV_API_KEY --model saliency_seg --model entity_seg` → `vivat gen image --provider volc-seg --model saliency_seg --ref ./photo.png --json`（`--opt volcengine-image-seg.refine_mask=2` 等）；`vivat skill` 增加示例；测试：`internal/protocol/volcengine_image_seg_test.go`（请求映射/校验/响应解析/包契约）与 `internal/gen/volcengine_image_seg_test.go`（httptest 端到端落库 + 业务失败）。


- **时间线编辑层优化同步（Craft 6 项）**：


  - **渲染缓存**：vendored `canvas-compositor.ts` / `timeline-runtime.js` 增加文本布局 LRU、静态文字/图形栅格缓存与静态蒙版 alpha matte 缓存；`clearCompositionCaches()` 同步清理 scratch canvas（WebUI 预览、浏览器 runtime 生效）。


  - **音频指纹缓存与 Worker/流式分析**：vendored `audio-mastering.ts` / `realtime-audio-graph.ts` / runtime 增加源指纹 LRU（32 项）、in-flight 去重、分块/Worker 测量与降级；预览只对 normalize/denoise 源测量，未完成前不调度该 clip。


  - **`set_clip_animation` 叠加保留已有 keyframes**：已有 placement keyframes 时预设叠加（位移/旋转相加、scale/opacity 相乘）而非整体覆盖；传 `replaceExisting:true` 才替换，`none` 清空。


  - **命令目录与创建回执**：`timeline vocabulary` / MCP `vocabulary` 增加 `commandCatalog`（内嵌 `data/commands.json`，63 个 apply op 的字段类型/范围/默认值/示例）；CLI / MCP / `/api/timeline/apply` 响应增加 `createdIds`（tracks/clips/overlays/markers/masks/clipMarkers），CLI 文本同时打印创建项。


  - **蒙版 combine 与音频效果参数化**：`<mask>` 支持 `combine="add|subtract|intersect"`（兼容旧 `inverted`，读取为 subtract）；`<audio-effect>` / `set_audio_effect` 新增 `lowpass`、`threshold`、`ratio`、`attack`、`release`，预览/导出/快照/导出页与 WebUI adapter 全链路同步。


  - **bake-to-clip 导出与黄金测试**：新增 `timeline.BakeToClip` / `BakeTargets`、fidelity 的 `bake` 提示与 `vivat timeline bake` / MCP `action=bake`（渲染整片或区间后写出单 clip 新时间线，时间线标记转 clip marker）；新增 Go 单测覆盖蒙版组合、音频参数、动画叠加与烘焙；Craft 侧新增预览/导出黄金测试并以同一渲染路径校验。


  - 测试：`go test ./internal/timeline ./internal/mcp ./internal/toolbox ./internal/cli ./internal/server`、`go vet ./...`、`web: tsc --noEmit && vite build` 通过。


- **渲染任务按需携带 motion 组件源码（Three.js 只在用到时加载）**：snapshot/export/storyboard 的 `motionComponents` 改为 `MotionSourcesForDocument`，只包含当前文档可见 overlay 实际引用的组件；没有 motion overlay 时为空，不再把 `builtin/glass-card-three` 的 ~750KB `threeCode` 塞进每次渲染 job JSON，只有引用 `three:true` 组件时才附 Three.js 源码。


- **motion 插件作者指引（面向第三方 agent）**：新增 `vivat motion guide` 输出完整组件开发契约（`component.json` 全字段与参数类型示例、Canvas2D/Three.js 的 `CraftMotion.define({mount,renderFrame,dispose})` 与 `host` 字段、时间语义、透明画布、defaultBox/box 映射、确定性禁用 API、性能与素材限制、validate/test/install 流程）；`vivat motion show <id> --source`（`--code` 别名，JSON 含 `code`）可查看 22 个内置组件源码作为参考实现；`scaffold` 的 next 提示指向 guide；`vivat skill` 同步作者契约摘要。


- **vivat motion 插件化脚手架（仅 vivat，Craft 不开放扩展）**：新增用户级 motion 插件库 `$VIVAT_HOME/motion/<namespace>/<name>/`（`component.json` + `component.js`，id 必须为 `namespace/name`，`builtin/` 保留）；解析优先级 builtin > 时间线 `templates/` > 项目 `templates/` > 全局插件，`timeline components`/`check`/snapshot/storyboard/export/WebUI 与 CLI 预览均可发现（预览服务器把 `templates/<id>/...` 回退到全局库）。


  - 新 CLI `vivat motion`：`list`/`show`/`scaffold <ns/name> [--three] [--out dir] [--force]`/`validate <dir|zip|id>`/`test <dir|id> [--out preview.png]`（默认参数渲染 storyboard）/`install <dir|zip> [--force]`/`remove <id>`/`pack <dir> [--out zip]`/`dir`，均支持 `--json`。`component.json` 增加 `id` 字段；Go 校验 manifest schema（version/three/fontFamily/defaultDuration/defaultBox/contentParams/params：类型/范围/枚举/默认值/重复 key）与 `component.js` 禁用 API（eval、new Function、fetch、XMLHttpRequest、WebSocket、EventSource、importScripts、Date、performance.now、requestAnimationFrame、setInterval/setTimeout、Math.random、localStorage/sessionStorage），代码 ≤512KB、包 ≤50MB/500 文件；安装采用临时目录+替换，已安装时提示用 `--force`。


  - 测试：`internal/timeline/motion_store_test.go`（id 校验、脚手架/校验/安装/全局发现/预览模板回退/移除、zip 打包解包、强制覆盖、禁用 API 与坏 manifest 报错、Three 脚手架）、`internal/cli/motion_test.go`（CLI 全流程）；`go test ./internal/timeline ./internal/cli` 绿。


- **第二梯队 motion 模板（内置组件 14 → 22）**：`builtin/checklist`（要点清单：标题 + 逐条滑入 + 逐笔打勾，`marker=check|number|dot`）、`builtin/quote-card`（金句卡片：保留硬换行的多行排版 + 逐行上浮 + 引号/渐变光 + 署名，`align=left|center`）、`builtin/annotation-callout`（圈注箭头：脉冲高亮圈 + 引导线 + 标签胶囊，`targetX/targetY/size`）、`builtin/waveform-visualizer`（音频可视化：确定性波形 `bars|mirror|circle`，`bars` 数量）、`builtin/donut-chart`（环形占比图：逐段扫出扇环 + 中心总计 + 自动图例，横屏左右排/竖屏上下排，`thickness`）、`builtin/vlog-stamp`（时间地点水印：录制红点脉冲 + 时间/日期/地点，`rec`）、`builtin/neon-flicker-title`（霓虹/故障标题：发光 + 偶发闪烁 + RGB 错位，`flicker`/`glitch`）、`builtin/score-stars`（评分星级：分数滚动 + 星星逐颗部分填充，`max`）。


  - 同步：`web/src/nle/timeline/builtin-motion.ts`、`internal/timeline/data/motion-builtin.json`、重建 `timeline-runtime.js` / WebUI dist、skill/toolbox 文档；Craft 上游 `builtin-motion.ts`/`timeline-runtime.js`、`builtin-motion.test.ts`（22 个 id）与 runtime 体积预算（290000/78000，当前 271566/gzip 72047）同步提交，Craft timeline 测试 275 项绿。


  - 实测：1280×720 八个模板逐帧 snapshot 目检（修复 quote-card 换行变宽间距的问题改为保留硬换行、donut 环厚/中心文字自适应内孔、waveform 渐变色改主色透明、circle 标题下移避免压射线）；720×1280 竖版抽查 donut/waveform-circle/quote/score 正常；`timeline check` ok。


- **高价值 motion 模板第二批（内置组件 8 → 14）**：`builtin/karaoke-caption`（逐字高亮字幕：按 `duration` 均匀分配字/词节奏，`mode=box|color|pop`，中文标点不落行首）、`builtin/bar-chart`（动态柱状图：每行 `标签|数值`，逐柱增长 + 数值滚动 + 网格/标题/单位）、`builtin/ranking-list`（排行榜：名次徽章 + 名称/数值 + 相对数值条，逐行滑入）、`builtin/line-chart`（折线趋势图：逐段绘制 + 面积渐变 + 数据点/数值标签/脉冲笔尖）、`builtin/chat-bubble`（AI 对话演示：用户气泡滑入 → 思考三点 → AI 气泡打字机 + 光标，`duration`/`typing`）、`builtin/kinetic-title`（逐词大标题：`mode=mask|slide|stagger`，`highlight` 片段强调色 + 下划线 + 副标题）。全部 Canvas2D 确定性渲染、默认满屏、横竖屏适配。


  - 同步：`web/src/nle/timeline/builtin-motion.ts`、`internal/timeline/data/motion-builtin.json`、重建 `timeline-runtime.js` / WebUI dist、skill/toolbox 文档（含示例与组件 id 列表）；Craft 上游 `packages/shared/src/timeline/{builtin-motion.ts,runtime/timeline-runtime.js}`、`builtin-motion.test.ts`（14 个 id）、runtime 预算（245000/70000）同步提交，Craft timeline 测试 275 项绿。


  - 实测：1280×720 全 6 个模板多时刻 snapshot 目检（含 karaoke 高亮、bar/line 动画中间态、ranking、chat 思考/打字/完成态、kinetic mask 中间/完成态）；720×1280 竖版抽查 karaoke/ranking/chat/kinetic 正常；`timeline check` ok。


- **内置 motion 组件扩充到 8 个（新增 6 个常用运营/口播组件）**：`builtin/lower-third`（下三分之一姓名条：强调色竖条 + 姓名/职位底板，分步入场，`width`、`position=left|center|right`）、`builtin/count-up`（数字滚动：千分位格式化 + 前后缀，`duration`、`decimals`）、`builtin/progress-bar`（进度条：标签 + 百分比增长 + 渐变填充，`duration`、`showPercent`）、`builtin/promo-badge`（促销角标：渐变圆角徽章 + 回弹入场 + 呼吸光环 + 闪点，`pulse`、`wobble`）、`builtin/countdown-ring`（环形倒计时：随时间消耗的发光进度环 + 剩余秒数 + 标题，`seconds`/`unit`）、`builtin/confetti-burst`（彩纸庆祝：确定性整数哈希粒子（无 Math.random）+ 标题回弹，`count`）；全部 Canvas2D、无新依赖、默认 `defaultBox` 满屏（内容自居中/安全区布局，横竖屏均适配）。


  - 同步位置：`web/src/nle/timeline/builtin-motion.ts`、`internal/timeline/data/motion-builtin.json`（Go 内嵌，快照/导出/check/components 读取）、重建 `internal/timeline/pages/timeline-runtime.js` 与 WebUI dist、`vivat skill` / `vivat_timeline` MCP 描述；**Craft 上游同步**：`packages/shared/src/timeline/builtin-motion.ts`、重建的 `runtime/timeline-runtime.js`、`builtin-motion.test.ts` 与 runtime 体积预算（200000/62000），Craft `bun test src/timeline/__tests__` 275 项全绿。


  - 实测：1280×720 与 720×1280 下 6 个新组件 snapshot 逐帧确认（含 confetti 0.6s/1.5s 物理调整），`timeline check` ok。


- **时间线 overlay 动画升级：所有 overlay 类型可动画 + 缓动/延迟/距离/循环 + overlay 关键帧时间轴**：


  - **动画不再只作用于文字/字幕**：shape、media（PiP）、motion 组件同样应用动画预设（fade / slide-left|right|up|down / scale / typewriter；typewriter 对非文字类型退化为淡入）；新增 `delay`（入场前等待，等待期间隐藏）、`easing`（`ease-out` 默认、`linear`、`ease-in`、`ease-in-out`、`back` 回弹）、`distance`（滑动距离占 box 比例，默认 0.2）、`loop`（`none|pulse|float|sway|spin` 持续强调）与 `loopPeriod`（循环周期秒，默认 2）。


  - **overlay 关键帧**：overlay 新增 `keyframes: [{at, x?, y?, scale?, rotate?, opacity?, easing?}]`（`at` 为相对 overlay 起点的秒数；`x/y` 为 box 宽高比例偏移、`rotate` 角度、`easing` 控制到下一关键帧的曲线，默认 linear；缺省字段沿用上一帧），与预设动画叠加组合（位移/旋转相加、scale/opacity 相乘）。ops：`add_overlay` / `update_overlay` 接受 `animation` 新字段与 `keyframes`（`clearKeyframes:true` 清除）；新增 `set_overlay_keyframes`（id, keyframes | clear:true）。


  - **TLML**：新增属性 `animation-delay` / `animation-distance` / `animation-easing` / `animation-loop` / `animation-loop-period`，`keyframes="[{…}]"`（JSON 属性）；motion / shape / cue / title / media 均可携带；Go 解析/打印往返一致；`check` 报 `bad-animation` / `bad-overlay-keyframe`，拼写或用错枚举在 parse/apply 时即报清晰错误；vocabulary 增加 `animationEasings` / `animationLoops` 与 `set_overlay_keyframes`。


  - **三套渲染器同步**：Go `RenderOverlays` 透传 `keyframes` 与全部动画字段；`web/src/nle/timeline/overlay.ts`、`canvas-compositor.ts`、`adapter.ts` 更新（WebUI 预览）；内嵌 `timeline-runtime.js` 从 Craft 源码用 esbuild 重建（含新 `builtin/glass-card-three`）；`timeline-snapshot-page.js` / `timeline-export-page.js` 同步替换动画求值、shape / picture / text 绘制与调用点；Craft 上游 `packages/shared/src/timeline/{overlay,canvas-compositor,builtin-motion,source}.ts` 同步（含 TLML 编译器解析/序列化新字段与预算调整），`bun test src/timeline/__tests__` 273 项全绿。


  - 测试：`internal/timeline/overlay_anim_test.go`（TLML 往返、非法值校验、ops 排序/清除/坏值、RenderOverlays 载荷）；实测快照/导出像素验证。





- **媒体工具面分层收口 + 视频原子层架构优化**：


  - **recording = 看，video = 改**：`vivat_recording` / MCP `vivat_recording` 文档收口为只读源媒体探查（`probe` / `frames` / `sheet` / `beats`）；`vivat recording audio|mute` 与 MCP `action=audio|mute` 仅保留为兼容别名（MCP 返回 `deprecated:true` + 指向 `vivat_video` 的 hint）；音轨抽取/去音轨的正式入口是 `vivat video extract-audio|mute`。


  - **无损 trim/split 快路径**：`internal/recording.Remux` 泛化 MediaBunny 无损重封装（`TrimStart/TrimEnd/DiscardAudio`），`video trim` / `video split` 默认走 packet-copy remux（不重编码、毫秒级、保留音轨），给定渲染选项或 `--reencode` / MCP `reencode=true` 时才走 WebCodecs 重编码。


  - **热渲染 daemon 覆盖 video**：`renderhost` 新增 `TryExportDoc`（把内存 `timeline.Document` 走现有 `export` op）与 `TryRecordingRemux`（`recording_remux` op，`recording_mute` 映射到其 DiscardAudio）；CLI `vivat video` 通过 `videoops.Engine{ExportFn,RemuxFn}` 优先走 daemon，不可用回退进程内。


  - **单 clip 渲染原语**：`timeline.BuildClipExport` / `timeline.ExportClip`（`internal/timeline/clip_export.go`）统一单媒体片段导出；`recording.AudioWithOptions` 与 `videoops` 的 trim/compress/crop 全部复用它，不再各自手搭 Document。


  - **统一模型目录**：新增 `internal/modelview.Describe(cfg, Options{Allow,Capability,Model})`，CLI `models list`、MCP `vivat_models`、HTTP `/api/models` 共用一份 `Model` 视图（含 inputCaps / referenceInputs / protocol metadata），避免字段漂移。


  - 测试修复/补充：`TestTimelineToolsCLI` 改为显式同轨验证 `item-overlap`（适配自动分轨语义）；新增 `internal/modelview/modelview_test.go`、`internal/renderhost` 的 `TryExportDoc`/`TryRecordingRemux` 用例、`recording` 的 remux trim 测试、`skill` 覆盖全部 catalog 工具名校验；`videoops` 测试验证无损 trim/split 的真实时长、音轨保留与 `lossless:true`。





- **新增内置转写协议 `dashscope-qwen-asr`（Qwen-Audio-ASR）并兼容影策式 `response.segments`**：


  - 内置 `internal/manifests/dashscope-qwen-asr/manifest.json`：`POST /api/v1/services/aigc/multimodal-generation/generation`（同步、`X-DashScope-SSE: disable`），默认 Base URL `https://dashscope.aliyuncs.com`、默认模型 `qwen-audio-3.1-asr-flash`；音频以 Base64 Data URI（或 URL）作为 `input_audio.data` 发送；`format` 按文件名/MIME 推断（可 `--extra audioFormat=` 覆盖），`sample_rate` 默认 `"16000"`，`speaker_diarization_enabled` 默认 `true`（只有开启才有 `output.sentences[]` 句级时间轴），均可经 `providerOptions.dashscope-qwen-asr.*` / `extra` 覆盖；响应 `output.sentences`（回退顶层 `sentences`、`output.sentence`）归一为毫秒分段，`output.text` / 顶层 `text` 作为全文。


  - 兼容影策主清单 `response.segments = {paths, startPaths, endPaths, textPaths, unit}`：`ManifestSegments` 取第一个非空数组路径，逐项按 `startPaths/endPaths/textPaths` 取值并按 `unit`（缺省 milliseconds，支持 seconds / centiseconds）换算为毫秒；影策 `plugin-packages/` 里使用该结构的插件包可直接 `vivat plugin add` 使用并产出分段与 SRT。


  - 转写同时返回全文与分段时只写一份 text + 一份 SRT（修复 `textPaths` + `transcription` 并存时重复写 text 资产、`--format srt` 仍留下 text 资产的问题）。


  - 测试：`internal/protocol/transcription_test.go`（请求体/默认与覆盖/格式推断/真实响应/错误路径/影策 segments 毫秒与秒换算）、`internal/gen/transcription_test.go`（端到端 text+SRT 资产与 `--format srt`）。


- **时间线 `add_overlay` 自动分轨与显式轨道生效**：省略 `track`/`trackId` 时，按 overlay 类型（graphics / text / caption）选第一条在该 `[at, at+for)` 区间没有重叠 item 的轨道；所有同类轨都忙时自动插入一条新的同类轨道（叠在已有同类轨之上），同一批 `apply` 里同时加多个重叠的 motion / shape / media / 文字不再全挤在 `graphics-1` 导致 `check` 报 `item-overlap`。显式传入 `trackId` 或 0 基 `track` 时落到指定轨道（校验范围和轨道 kind，例如 graphics overlay 不能放到 caption 轨）。测试：`internal/timeline/overlay_track_test.go`。


- **内置 motion 组件 `builtin/glass-card-three` 重做**：圆角挤出卡片 + 半透明毛玻璃感 body（随强调色发光、边缘高光），正面 Canvas 贴图带渐变、斜向 sheen、发光描边、居中的自适应标题、强调色下划线与三个圆点；入场缩放入场 + 柔和 3D 摆动，背面也有贴图；相机距离按画面宽高比自适应（竖版 9:16 不再裁切）。同步 `web/src/nle/timeline/builtin-motion.ts`、`internal/timeline/pages/timeline-runtime.js` 与快照/导出使用的 `internal/timeline/data/motion-builtin.json`。


- **skill / MCP 说明补充 motion 与 shape 用法**：`vivat skill` 常用示例新增 `add_overlay` kind=motion（`builtin/title-rise` / `builtin/glass-card-three`）、kind=shape、带 `animation` 的 text 示例与自动分轨规则；`vivat_timeline` MCP 描述同步。


- **新增「视频原子操作」工具面 `vivat video` / MCP `vivat_video`（不经过时间线）**：单文件确定性变换，全部产出存为本地资产并返回 asset id + blob path。动作：`probe`（元数据）、`trim --from/--to`、`split --at S[,S...]`、`compress`（`--width/--height` 自动保持比例、`--fps`、`--bitrate` kbps、`--quality`、`--container mp4|webm`）、`crop --x/--y/--w/--h`（源像素矩形，可再指定输出 `--width/--height`）、`mute`（复用 MediaBunny 无损去音轨）、`extract_audio`（MP3，可带 from/to）。CLI `--out` 可另存（split 为输出目录 `segment-01.mp4`…）；MCP 新增 core 工具 `vivat_video`（pack `video`，probe 只读、其余 local/无需审批），新包 `internal/videoops` 复用 `timeline.Export`（WebCodecs）与 `recording` 渲染管线，不新写编解码。测试：`internal/videoops/videoops_test.go`（真实 Chromium 生成源视频后验证 trim/split/compress/crop 尺寸与时长）、CLI/MCP 基础用例。


- **反馈修复（模型能力 / CLI 解析 / MCP schema / 默认模型 / 体验）**：


  - `vivat_models`（CLI `models list`、MCP、WebUI `/api/models`）的 `inputCaps` 现在优先采用协议插件清单的 `referenceInputs`（image/video/audio），`source` 标明 `manifest:<protocol>` / `config:<key>` / `protocol-default`；不再默认写死 `maxImages:20`（只有 `models.capabilities` 显式配置时才输出），`understand` / `ask` 的能力判断同步。


  - CLI 参数解析（`parseWithLeadingPositional`）支持 flag 与位置参数任意混排并正确识别布尔 flag、`--` 终止符与负数参数值；修复 `vivat understand <media> "<prompt>" --provider ... --model ... --json` 中 prompt 后面的 flags 被忽略的问题。


  - MCP `vivat_timeline` schema 只强制 `action`，`path` 由各 action 在 handler 校验（`templates` / `vocabulary` / `fonts` / `components` 可省略 path，时间线动作仍可用 project+timeline）。


  - `vivat_task action=list` 默认返回紧凑摘要（id / kind / capability / status / provider / model / stage / createdAt / assets / error），支持 `limit`（默认 20，最大 200）/`offset`/`since`（RFC3339、YYYY-MM-DD、时长）/`full=true`（完整记录），返回 `count/total/offset/limit/hasMore`。


  - 默认模型缺失时 `understand` / `ask` 自动选择唯一可用的同能力模型（provider 默认或唯一模型），否则错误列出候选并提示 `--provider/--model` 或 `models.defaults.<capability>`；`vivat_recording probe` 的 understand 路由菜单在缺默认文本模型时仍按路由给出缺失项（如 transcription 路由同时提示缺 ASR 默认模型）。


  - `vivat ask` 命中内容寻址去重、复用旧资产时返回 `reused:true` 与 `reusedAssets`（避免误读 `assets[0].source.jobId` 为本次 job）。


  - `vivat gen` / `vivat understand` / `vivat ask` 新增 `--quiet`：只输出答案文本（文本类）或每行一个资产 id（生成类），抑制进度/附加信息，便于脚本管道。


  - `vivat image resize` 等变换返回的 `info` 改为描述新资产（新尺寸/MIME/asset ref/路径），源图信息放到 `source`；`vivat_image` MCP 同口径。


  - `vivat asset show`（CLI 与 MCP `vivat_asset action=show`）返回本地 blob `path`。


  - 同步 `skill print` 说明与 Craft `sources/vivat/guide.md` 到 0.1.8 能力（插件导入、MCP 11 工具、timeline 无浏览器可用纯动作、renderhost 等）。





## 0.1.8 (2026-12-23)





- **时间线多视频轨合成**：预览、快照与导出按轨道顺序叠加绘制所有可见视频轨（不再只画最上层），下层画面可透过上层空档、透明区域或缩放后的留白显示；转场、关键帧、遮罩、混合模式与滤镜继续生效。


- **时间线音频交叉淡入淡出、轨道混音与整片淡入淡出**：两个相邻 clip 支持 `audio-transition="crossfade 0.4s"`（ops：`set_audio_transition` / `clear_audio_transition`）；轨道支持 `volume` / `fade-in` / `fade-out`（`set_track_audio`）；整条时间线支持 master fade（`set_master_fade`）；预览与导出混音使用同一套淡入淡出曲线，WebUI Inspector 提供对应控件。


- **文件路径统一兼容 cmd / PowerShell / Git Bash / WSL 写法**：新增 `internal/pathx`（`Normalize` / `Abs`）。Windows 上把 Git Bash/MSYS 的 `/c/...`、`/cygdrive/c/...` 和 WSL 的 `/mnt/c/...` 映射为 `C:\...`，并展开 `~`、`~/...`、`~\...`（非 Windows 平台只展开 `~`）；识别不了的（URL、`asset:`、普通相对路径）原样保留。


  - **CLI 参数**：入口统一预处理（含 `--flag=value` 的 value 与 `@file`；`--` 之后、纯 flag 与内联 JSON 不动），因此 `vivat timeline state /c/...`、`--out=/c/...`、PowerShell 下带引号的 `~/...` 等都能用。


  - **其余入口**：全部 `filepath.Abs` 调用改为 `pathx.Abs`（`mediaref`、gen 参考、MCP、HTTP server、renderhost、project、draft、recording、understand、plugins 等）；时间线 `ResolveSource`/`ResolveSrc`（目录/`index.tlml.html`/TLML 里的 `src`）先规范化；ops 的 `add_clip`/`add_overlay`/take 写入 `src` 时规范化为本机写法（JSON ops、MCP、WebUI 里的 `/c/...` 同样可用）；SRT 导入（CLI/MCP/ops `path`）与 `VIVAT_HOME` 同样支持。


  - 测试：`internal/pathx/pathx_test.go`、`internal/timeline/paths_test.go`、`internal/cli/paths_test.go`、`internal/gen/refs_path_test.go`；实测 `MSYS_NO_PATHCONV=1` 下的 `/c/...`、`/mnt/c/...`、引号 `~/...`（bash/PowerShell/cmd）、`--out=/c/...` 与 JSON ops 里的 `/c/...` src 均正常。


- **导出统一使用硬件视频编码**：移除「冷宿主 + 短/小导出切软件编码（`--disable-accelerated-video-encode`）」启发式，同时移除 `render.LaunchOptions`、`RequestLaunchOptions` 与 `browser.OpenWithArgs`。现在所有导出都默认硬件编码：热宿主（CLI 热渲染 daemon / `vivat serve` / MCP）每个生命周期只付一次约 1.3–1.5s 的编码器初始化，之后每帧约快 25%；也避开了「被短任务拉起的软件编码会话在空闲窗口（默认 10 分钟）内拖慢后续长导出」的粘滞问题。代价是冷进程（或 daemon 空闲退出后）的第一次导出无论长短多约 1.3s（实测 5s 合成：冷硬件 3.19s vs 冷软件 1.77s）；snapshot / storyboard / check 等不探测编码器的命令不受影响。





## 0.1.7 (2026-12-23)





- **时间线隐藏轨道语义统一，导出时长与播放头边界修复**：


  - `hidden` 只隐藏该轨道的画面，声音由 `muted` / `solo` / `volume` 控制：隐藏的视频轨道仍保留声音；隐藏的 overlay（graphics）轨道里带声的 `<media>` 仍会混入导出（导出任务新增 `audioOverlays` 列表，预览端与导出端一致地收集全部 overlay 声音）；旧版保存的隐藏音频轨道保持静音，WebUI/Inspector 的音频轨不再提供隐藏开关；隐藏轨道跳过字体策略检查、隐藏 overlay 不绘制选中框。


  - 导出任务携带文档自身时长（隐藏轨道仍占时间线，片尾按黑场/静音补足到时间线长度）；预览标尺与文档时长一致（去掉 5 秒下限）、seek 与播放头按文档时长钳制并在剪辑变短时收回。


  - 测试：`internal/timeline/hidden_test.go`（隐藏视频保留声音、隐藏音频轨静音、隐藏 overlay 的 `audioOverlays`）。


- **热渲染 daemon 收尾：覆盖面、doctor 与孤儿浏览器防护**：


  - **更多命令走热 daemon**：`timeline check --render`（新 op `check_render`）、`timeline beats`（`audio_levels`）、`project export` 前台循环、`recording frames/sheet/audio/mute/beats`（`recording_frames`/`recording_sheet`/`recording_audio`/`recording_beats`/`recording_mute`）：JSON 结果走响应的 `result` 字段，sheet 图像走二进制负载；任何 daemon 不可用仍静默回退进程内渲染；`asset:` 引用原样透传、本地相对路径在 CLI 侧转绝对路径。


  - **doctor**：新增 `render-host` 检查项——运行中显示 `pid/port/protocol/version`（构建不一致会注明）；不可达的陈旧 sidecar 自动删除并说明。


  - **孤儿浏览器防护**：Windows 上 daemon 把自己（及所有子进程）放进 kill-on-close Job Object（强杀 daemon 浏览器树一并终止）；同时每个 `browser.Session` 在 Windows 上把启动的浏览器加入自己的 kill-on-close Job（`Close()` 关闭 job 清理残留 helper 与 profile 锁）；Linux 给浏览器子进程设 `Pdeathsig=SIGKILL`。实测强杀 daemon 后 msedge 进程 15→0，正常进程内快照残留 0；另清理了此前测试强杀服务遗留的 orphan 浏览器进程。


  - 测试：`TestExtraOpsRoundTrip`（新 ops 往返、路径绝对化与 `asset:` 透传）、`TestInspectStates`（absent/running/stale+清理）、`TestPrepareDaemonProcessAssignsJob`（Windows Job 分配）；CLI 冒烟：`timeline check --render` 首跑 1.44s（拉起 daemon+冷浏览器）→ 热 0.25s；`recording frames/sheet/audio/mute/beats`、`timeline beats`、`doctor` 输出正常；三平台 `go build` 通过。


- **CLI 热渲染 daemon（`internal/renderhost`，借鉴 agent-browser 的 client/daemon 模型）**：`vivat timeline export` / `snapshot` / `storyboard` 默认先试常驻热渲染宿主，多个 CLI 进程复用一个已启动的浏览器与已初始化的视频编码器。


  - sidecar：`$VIVAT_HOME/render-host.json`（protocol、port、token、pid、version、commit、exe 路径 + 大小 + mtime、startedAt），原子写入（0600）。CLI 侧 `ensureDaemon`：sidecar 身份与当前二进制一致 → 直接复用；不一致（升级/重建）→ `POST /shutdown` 旧 daemon 并等端口关闭后重启；缺失 → 分离启动 `vivat __render-host`（Windows `HideWindow + CREATE_NO_WINDOW`，Unix `Setsid`），轮询 sidecar 就绪（最多 8s）。进程内渲染仍作为兜底：daemon 不可达 / 传输失败 → 清 stale sidecar、重启再试一次，仍失败则**静默回退到进程内路径**（结果不变）；daemon 上报的渲染错误按真实错误返回，不会回退重跑；测试二进制不会 spawn daemon。


  - daemon：本进程持有 `render.Shared()` 热浏览器；loopback HTTP + Bearer token；`/render/snapshot|export|storyboard`（8 字节大端元数据长度 + JSON 元数据 + 原始二进制体）；`/health`、`/shutdown`；后写 sidecar 的 daemon 获胜、另一个检测到 sidecar 不再属于自己即退出（解决并发拉起）；空闲退出（`VIVAT_RENDER_DAEMON_IDLE`，默认 `10m`，`0`/`off` 禁用；每秒检查一次归属与空闲）；`VIVAT_RENDER_DAEMON=0|off|false|no` 完全禁用。


  - 实测（1080×1920 合成 6s）：首次 export 2.14s（含拉起 daemon 与冷浏览器）→ 热 export 1.47s；snapshot 冷 ~1.1s → 热 0.25–0.28s；空闲 5s 后自动退出并删除 sidecar。


  - 测试：`internal/renderhost/renderhost_test.go`（真实 HTTP 协议往返 snapshot/export/storyboard 负载与字段、daemon 渲染错误语义、禁用开关、死 daemon 回退与清 sidecar、空闲退出清 sidecar、sidecar 被接管后退出且不误删别人的文件）。


- **低风险性能优化（续）**：


  - **编辑/撤销少一次往返与解析**：`POST /api/timeline/apply`（非 dry-run）与 `POST /api/timeline/restore` 的响应直接带上写入后的 `doc`，WebUI `useTimelineDoc` 优先采用（旧服务端无 `doc` 时仍回退 `GET /api/timeline/doc`）；每次拖动提交/属性修改/撤销/重做从「写请求 + 再拉整份文档并重新解析」变成单次请求。


  - **资产 blob 缓存头**：`/api/assets/<id>/blob` 增加 `Cache-Control: private, max-age=86400`（内容寻址 sha256 + ETag，可安全复用缓存）。


  - **隐藏标签页停止轮询**：项目页 3 秒轮询在 `document.visibilityState === 'hidden'` 时跳过。


  - **导出/快照合并就绪等待**：页面就绪由 `WaitReady` + `WaitFor` 两次轮询合并为一次 `document.readyState === "complete" && typeof window.__render/__snapshot === "function"` 轮询。


  - 测试：`TestApplyAndRestoreReturnDoc`（apply/restore 响应的 `doc` 与修订号）；既有 server/timeline/cli/mcp 测试与全量 `go test ./...`、`go vet`、`tsc` 通过；快照/导出耗时冒烟无明显回退。


- **WebUI 时间线（NLE）性能优化**：


  - **资产视频流式 + Range**：`/api/assets/<id>/blob` 改为 `http.ServeContent` 流式输出（支持 `Range`/206、`Content-Range`、`ETag`），不再整文件 `Read` 进内存；WebUI 预览里 `asset:` 引用的视频拖动/seek/播放不再整段重下。


  - **`/api/media` 引用集合缓存**：按时间线文件 mtime+size 缓存「该时间线引用的本地媒体」集合（上限 64 条，文件变更自动失效），视频 seek 触发的多次 Range 请求不再各自解析整份 TLML；同时给 `/api/media` 的 blob 请求省掉重复 `Load`。


  - **快速 revision 轮询**：新增 `timeline.QuickRevision(file)` 只读文件头 32KB 里的 `<timeline revision="…">` 属性，`/api/timeline/revision`（NLE 每 2.5s 轮询）不再解析整份 TLML，读不到时回退 `Load`。


  - **字体校验不再抖动**：`usePreviewEngine` 的字体加载/字形覆盖校验改为只在渲染文字或字体族变化时触发（`fontKey`），且校验期间保持就绪状态，拖动/裁剪/改色等编辑不再触发字体重校验与回退字体闪帧；相应移除未使用的 `revision` 参数。


  - **项目页 3 秒轮询去抖**：`ProjectsPage.refreshProject` 仅在项目清单（名称/默认时间线/各时间线 id、title、path、revision）变化时才 `setProject`，避免每 3 秒无谓重渲染整棵 NLE 子树（编辑器、时间线视图、Agent 侧栏）。


  - 说明：预览每帧绘制路径与 Craft 同源（`preview/PreviewStage.tsx`、`frame-source.ts`、`master-clock.ts` 等与 Craft 上游一致），本次优化集中在 vivat 自己的服务端与外壳。


  - 测试：`internal/server/timeline_media_perf_test.go`（blob Range 206 / Content-Range / 尾部 Range、媒体引用缓存随文件编辑刷新、快速 revision）；浏览器实测 WebUI 时间线：`asset:` 视频 + 字幕正常载入、播放时间码实时推进（0→1.7s）、无报错。


- **时间线导出/快照提速（解决 export 比 Craft 慢约 2 倍）**：


  - **进程内共享热浏览器**：`render` 新增 `Shared()`（进程级宿主：互斥的 `ensure`、会话存活检测 `Session.Alive()`、浏览器崩溃/被杀后自动重启，`Close()` 对共享宿主无效）与 `CloseShared()`；`vivat serve` 的时间线 snapshot/export/storyboard、MCP server 的 `vivat_timeline`/`vivat_recording`/`vivat_project export` 改用共享宿主，多次请求复用同一浏览器与已初始化的编码器（退出时关闭）。实测 daemon 二次快照 0.92s→0.13s、二次导出 2.08s→0.77s；MCP 同理。


  - **冷启动避免硬件编码初始化**：新建无头浏览器首次初始化硬件编码器约 1.3–1.5s（`VideoEncoder.isConfigSupported`/首次 `configure` 均会触发）；`Export` 对短/小任务（估算像素帧 ≤ 3.0e9，约 1080p30 48s 或 4K30 12s）在冷宿主上以 `--disable-accelerated-video-encode` 启动（软件编码启动约 50ms），已热会话保持原设置；长/大导出仍用硬件编码。实测合成 5s 1080×1920 导出 3.19s→1.77s、30s 内容导出 5.11s→4.30s。


  - **导出桥**：页面 `progress` 上报节流（约 10 次/秒 + 最终 1）；`sendChunk` 把连续分块合并为 ≥2MB 的批量并按序逐个 POST（保留 moov 修正块覆盖顺序）；`/bridge/range` 缓存源文件句柄（导出结束统一关闭），不再每次 `Open`。


  - 测试：`internal/render/shared_test.go`（共享复用、共享 `Close` 不杀浏览器、浏览器死后自动重启）、`internal/timeline/export_perf_test.go`（软/硬编码阈值）；导出 MP4 经 `recording probe` 校验（30s/900 帧/1920）。


- **修复 text/caption overlay 的渐变背景导致 snapshot/export 崩溃**（GitHub #1）：Go 的 TLML 解析（`readStyleAttrs`）此前把 `gradient` / `background-gradient` 属性当成普通字符串放进 `style`，而渲染器（`timeline-snapshot-page.js` / `timeline-export-page.js` 的 `gradientFill`、WebUI 预览合成器）期望 `{angle?, colors[], stops?}` 对象，于是 `gradient.colors.length` 抛 `Cannot read properties of undefined (reading 'length')`。现在：


  - `readStyleAttrs` 用 `parseLinearGradient` 把 `gradient` / `background-gradient` 解析成对象（非法值保留原字符串）；


  - `PrintTLML` 写回时用 `formatLinearGradient` 输出合法的 `linear-gradient(...)`（此前还会把模板里的渐变对象打印成 `map[...]`）；


  - `ValidateTextStyle` 会把 ops 传入的 CSS 渐变字符串规范化为对象，非法渐变直接报错；`Document.Validate()` 校验/规范化 track 与 overlay 的 `style.gradient` / `style.backgroundGradient`；


  - `timeline check` 新增 `bad-gradient` 检查项（不再放过非法渐变）；


  - snapshot / export 页面的 `gradientFill` 对缺失/非数组 `colors` 做防御（返回 `#ffffff` 而不是崩溃）。


  - 测试：`internal/timeline/style_gradient_test.go`（解析为对象、渲染负载、TLML 往返、ops 规范化与非法报错、check 报 `bad-gradient`）；CLI 实测带 `background-gradient` 的 cue 与带 `gradient` 的 title 可以 `timeline snapshot` 与 `timeline export`（像素为渐变色），非法渐变 `check` 返回 `bad-gradient`、snapshot 报清晰错误。





## 0.1.6 (2026-12-23)





- **WebUI 侧栏左对齐修复**：`.side-nav button` 继承了通用 `button { justify-content: center }`，导致侧栏导航图标与文字整体居中、左侧留白过大；现改为 `justify-content: flex-start`，并把侧栏左右内边距收紧（10px）、按钮左右内边距 8px、图标与文字间距 9px，使品牌标志、导航图标、底部状态点在 18–19px 处对齐，文字从 44px 起（约原来 101px）。窄屏图标轨（≤900px）仍保持图标居中。


- **WebUI 多语言（跟随浏览器语言，默认英文，可切中文）**：新增 `web/src/ui/i18n.tsx`（轻量字典 + React 上下文，无第三方依赖）。首次打开时读取 `navigator.languages`：优先匹配 `zh*`（中文）或 `en*`（英文），**都不匹配时默认英文**；用户点侧栏底部的语言按钮（中文界面显示 `EN`，英文界面显示 `中文`）可随时切换，选择记在 `localStorage` 的 `vivat.lang` 并更新 `<html lang>`。整站文案接入 `t()`：导航、生成页、对话页（含活动摘要/审批/选项/示例提示词/相对时间）、作品与任务、设置全部分区、项目页与 NLE 顶栏/时间线工具栏/右键菜单/项目素材/Agent 侧栏、参考列表与工具表单占位文案；NLE Inspector 的预设名（混合模式、转场、效果、文字样式、字体）另用 `p()` 预设字典译成英文（如 Normal/Multiply、Cinematic、Warm sun…）。英文文案支持 `singular|plural` 形式按 `n` 选择单复数。英文模式整站扫描无中文残留（用户会话标题与工具结果内容除外）。


- **WebUI 重设计（安静的工作室）**：以「简约、克制、以人为本」重做整体布局、视觉与交互——暖纸色表面、发丝分隔线、单一品牌强调色、随系统自动的浅/深色主题（侧栏可切换 跟随系统→浅色→深色）、统一的 24px 线性图标、标题/正文/元信息三级字号，技术细节一律折叠到「更多选项 / 高级」。


  - 导航从 8 个入口收敛为 5 个：**生成 / 对话 / 作品 / 项目 / 设置**；移除 Overview 统计卡片墙与「Quick actions」；`#overview`/`#playground`→`#create`，`#assets`→`#library`，`#tasks`→`#library/tasks`，`#tools`→`#settings/tools`，`#ops`→`#settings` 旧链接仍然可用。


  - **生成**：以提示词为中心的大输入框 + 参考芯片（自动展开参考面板），按能力显示关键参数（比例芯片、尺寸、数量/时长/输出格式），其余（质量、生成音频、水印、预算、超时、幂等键、`provider_options`、`extra`、后台任务）收进「更多选项」；右侧是作品舞台（运行中滑条 → 结果大图/视频/音频/文本 + 打开/复制 ID/用作参考），本次会话结果以胶片条切换；空态给出一句衬线标题与示例提示词；「预估」保留 dry-run 报价。


  - **对话**：参照 Hermes calm-console —— 左侧轻量会话列表（悬浮删除），右侧对话流：用户消息为中性气泡、助手正文用轻量 Markdown 渲染、工具调用与思考折叠成一行「活动 · N 个工具 · 时长」（展开可见参数、思考、结果摘要与生成资产缩略图）；⌘/Ctrl+Enter 发送，选项（自动批准/步数/预算）折叠在输入框下方；审批卡片在输入框上方突出显示；助手消息可「分支」出新会话。


  - **作品**：统一作品库与任务 —— 画廊格子（4:3 媒体、来源与大小）+ 类型筛选与搜索，点击打开右侧详情抽屉（大预览、元数据、用作参考/打开/复制引用/删除）；支持拖拽文件到页面上传；「任务」视图显示运行状态、耗时、费用（已计价时）与产物缩略图。


  - **设置**：合并原 Tools 与 Ops —— 供应商（增删改测，默认字段精简、高级项折叠）、工具（schema 表单 + JSON 结果）、用量（衬线大数字总花费 + 按模型列表 + 月份切换）、服务（状态与 doctor 检查）、配置（浏览器/存储/工具/模型能力 + 脱敏后的生效配置）；插件、surfaces、价格包保留在 CLI 与 JSON API。


  - **项目 / NLE**：项目列表改为卡片 + 内联「新建项目」；NLE 全屏头部收敛为 返回 · 标志 · 项目名 | 时间线标签页 + ＋ | 导出 · ⋯（复制为/重命名/设为默认/删除），去掉根路径、项目徽章与散落按钮；三栏工作区（项目素材 / 编辑器 / Agent）在 1440 宽同屏显示；NLE 样式改用设计 token（取消渐变彩虹块改为同色系扁平块、去硬编码粉色底）、工具栏与右键菜单中文化、编辑器顶栏去掉与项目头重复的身份信息。


  - 其他：RefList / SchemaForm / MediaCard 占位文案中文化；`app.css` 重写为 token 化设计系统（`light-dark()`、圆角/阴影/字号变量），`nle.css` / `project.css` 同步；删除旧的 Overview / Playground / Tools / Assets / Tasks / Ops 页面。


- **WebUI 导航与 NLE 全屏二级页**：功能导航从顶部横栏改为左侧垂直菜单（Overview / Playground / Agent / Tools / Assets / Tasks / Projects / Ops，附中文提示与底部 surface/version）；点击项目进入 NLE 后隐藏全局侧边栏，切换为全屏全宽的二级子页面（项目/时间线/操作栏置顶，工作区占满视口，提供「← 项目列表」返回），普通页面仍保持 1320px 内容宽度；侧边栏使用修正后的整体 `logo-lockup.svg`（mark + `vivat` 字标，垂直居中、不再裁切/倾斜，移除额外 HTML 文字），全屏 NLE 头使用 `logo-mark.svg`，并设置 favicon。


- **项目库与项目点名**：新增 `$VIVAT_HOME/projects` 项目库；`vivat project create <name>` 按名称创建项目（显示名唯一，目录 slug 由名称生成），`vivat project list` 列出所有项目（JSON `vivat.cli-projects@1`），`vivat project show <name>` 查看单个项目；所有项目/时间线/导出命令与 MCP `vivat_project`/`vivat_timeline` 的 `project` 参数只按项目名或项目 id 解析（不再支持路径点名）：`vivat timeline --project <name>`、`vivat project timeline ... <name>`、`vivat project export <name> <timeline...>`。MCP `vivat_project` 提供 `list`/`create`/`state`/…/`export` 动作；HTTP 提供 `GET /api/projects`、`POST /api/project {name}`、`GET /api/project?name=|id=`，项目时间线接口使用 `project` 字段（项目名/id）。WebUI Projects 页为项目列表 + 按名称创建/打开。


- **点名导出（项目多时间线）**：`vivat project export <project> <timeline...> [--all]` 可按时间线 id 或精确标题（大小写不敏感）点名一条或多条导出；多个时间线/预设时 `--out` 为目录，文件名为 `<id>[-<preset>].<ext>`；支持 `--background`（每条时间线×预设一个后台 job，`vivat timeline export --status` 跟踪）、`--preset` 逗号列表、`--from/--to` 按各时间线时长取默认、`--json` 信封 `vivat.cli-project-export@1`。MCP `vivat_project` 新增 `export` 动作（`timelines` 数组或 `all:true`，可选 `out` 目录/`background`，写操作审批），toolbox schema/策略与 SKILL 文档同步。WebUI Projects 页新增「导出…」对话框：勾选任意时间线（按名称/id）、选择容器/预设/画质后逐条导出并展示资产预览。


- **Projects / 项目（多时间线）**：一个 vivat 项目是含 `vivat.project.json` 的文件夹，统一管理多条时间线（`<project>/<timeline-id>/index.tlml.html`）与共享 `media/`、`fonts/`、`templates/`、`notes/`。新增 `internal/project`（严格 manifest、原子写入、时间线创建/复制目录/重命名/删除/设默认、共享资源列举）、CLI `vivat project create/list/show/timeline list|create|duplicate|rename|remove|default/export`，所有 `vivat timeline …` 命令支持 `--project <name> --timeline <id>` 定位；HTTP `GET/POST /api/project`、`/api/project/timeline/*`、`PUT /api/project/default`、`GET /api/project/resources`，共享媒体通过 `/api/media` 相对引用 `../media/...`，共享模板/字体由项目根解析。MCP 新增 `vivat_project`（list/state/create/timeline_*/set_default/export），`vivat_timeline` 支持 `project`（项目名/id）+ `timeline`；内置 Agent 上下文注入命名空间字段 `vivat_project`、`vivat_timeline`、`vivat_timelines`（正向定义：项目是含 vivat.project.json 的文件夹，聚合时间线与共享素材），提示词同时说明项目用法。WebUI Timeline tab 改为 **Projects** 页：项目时间线 tabs（新建/复制/重命名/删除/设默认）、每个时间线的 undo/redo、播放头与选择在切换 tab 后保留（仅挂载当前编辑器）、项目媒体/字体/模板 bin 可一键加入当前时间线、Agent 侧栏发送项目上下文。


- WebUI NLE 撤销/重做对齐 Craft：轮询/Agent 工具发现的外部修改会作为一个撤销步采纳（把当前文档压入 undo、清空 redo、载入新文档，提示可撤销）；人按 Ctrl+Z 撤销 Agent 修改、Ctrl+Shift+Z 可重做。拖动/指针按下、输入框/文本域/下拉框聚焦或本地 apply 在途时延迟采纳（显示待同步提示，pointerup/focusout 后自动采纳），避免拉走用户正在编辑的草稿。`POST /api/timeline/restore` 的 undo/redo 不再带 `expected_revision`（Craft allowStale 语义），栈转移成对进行：Undo 可用则执行后 Redo 必然可用；本地 apply 409 时采纳外部版本为一个撤销步并提示重做刚才操作。


- NLE 拖动健壮性：时间线块拖动改为 window 级 pointermove/up（移除元素级 pointer capture 依赖，避免快速拖动/指针离开块时丢事件）、块禁止原生 dragstart；轨道头支持上下拖动排序（`move_track`）并高亮目标轨；点击锁定轨道的块会提示「轨道已锁定（点轨道头 L 解锁）」；`draggable=false`。


- WebUI NLE 继续优化：多选（时间线 Ctrl/Cmd/Shift 点击切换、画布 Ctrl/Cmd 点击切换、批量 Delete/切分/复制）；多选组拖动共享吸附偏移并批量写回（clip/overlay 混合组），多选画布 overlay 拖动批量提交 `update_overlay`；时间线右键菜单（Split at playhead / Trim start|end to playhead / Duplicate / Delete）；新增 Fit 缩放和 Home/End 快捷键；拖动/裁剪提交在 Go 写回完成前保持本地视觉不闪回；修复多选 overlay 画布拖拽只提交最后一个 box 的问题。


- WebUI NLE 手感对齐：画布拖拽/缩放 overlay 时实时预览（live box override，提交失败回退）；时间线拖动/trim 吸附到 0/播放头/相邻 clip/overlay 边缘（Alt 临时关闭吸附，显示吸附参考线），3px 拖动阈值、Esc 取消拖拽、实时时间标签；支持拖到兼容轨道（clip `video↔video` / `audio↔audio`，Go `move_clip` 新增 `trackId`；overlay 走 `move_overlay`+`update_overlay`）；播放头可直接拖动并吸附、`Ctrl/Cmd+滚轮` 以指针为锚点缩放、`Shift+滚轮` 横向滚动、播放时时间线自动跟随；固定预览/Inspector 区域高度并把提示条/Check 面板改为浮动层，消除选中、撤销、提示时时间线垂直跳动。浏览器回归覆盖画布实时拖拽、snap、跨轨、trim、Esc、播放头拖动、滚轮缩放及真实 Agent 侧栏 prompt→审批→自动刷新链路。


- WebUI NLE + 内置 Agent 协同剪辑：Timeline tab 直接变成页内 NLE（不是子应用、不用 iframe 预览）。页内 `<canvas>` 直接复用 Craft `canvas-compositor` 同源 TS 合成器（vendored 到 `web/src/nle/timeline/`，含 document/overlay/effects/fonts/motion/audio-graph/clocks），通过 `adapter.ts` 映射 Go `Document` 全字段；支持轨道/clip/overlay 渲染、标尺/播放头/缩放、拖动移动、两端 trim、`S` 切分、Delete/复制、画面内点击选择与拖动/缩放 overlay box、Inspector 全字段编辑（时间/transform/crop/opacity/audio/fade/effect/text/style/shape/motion params/media frame/track flags）、撤销/重做（Go Document 快照 restore）、导出/Check/旧 Raw ops Advanced 面板；播放时钟/音频图/项目字体/motion 组件 worker 均在页内运行。


- NLE 后端新端点：`GET /api/timeline/doc`（完整 Document JSON + dir/warnings/revision）、`GET /api/timeline/revision`（轻量轮询）、`POST /api/timeline/restore`（Validate + CAS + PrintTLML 写回撤销快照）、`GET /api/media?path=&timeline=`（按当前 timeline 引用路径 allowlist 的本地媒体代理，支持 Range，`asset:` 仍走 blob）；`POST /api/agent/run` 新增 `timeline_context`（path/revision/selection/playhead）自动注入内置 Agent prompt。


- WebUI Timeline 页右侧 Agent 侧栏：复用 background run / 审批（Approve once / Always / Reject）/ 取消 / 会话选择，自动带 `timeline_context`，`vivat_timeline` 写入完成后立即刷新时间线与 revision 轮询；人与 Agent 共用 revision CAS，409 自动刷新提示。


- 移除轨道自定义命名功能：`Track` 不再有 `Name`，`add_track` / `set_track` 不再接受或保存 `name`，`timeline state` 的轨道摘要不再输出 `name`，互操作保真报告去掉 `track names`；旧 TLML 文件里的 `<track name="…">` 仍可解析但会被忽略，写回/预览/导出不再输出轨道名（marker、clip marker、mask、document 的名称保留不变）。


- timeline 工具面审计对齐：Craft `timeline_tool` 的 60 个 ops 已全部移植（另多 `set_opacity`、`set_overlay_animation`）；MCP `vivat_timeline` 增加 Craft 动词别名 `component`→`components`、`poster`→`snapshot`、`subtitles`→`srt_export`、`help`→`vocabulary`；toolbox 描述更新为完整 ops 列表。仍未移植 `list`（Craft 按 workspace 列举时间线；vivat 时间线按显式 path 访问，无 workspace 注册表）。


- 上游请求/响应 trace：`vivat gen ... --trace` 或环境变量 `VIVAT_TRACE=1`（MCP/Agent 服务进程设置即可）会把每次第三方 HTTP 调用写成脱敏 JSONL 到 `$VIVAT_HOME/traces/<job>.jsonl`：包含 method/URL（敏感 query 掩码）、请求头（Authorization/API key/cookie 等替换为 `<redacted>`）、请求体与 multipart 文件摘要（data URL/base64 截断）、HTTP 状态/耗时/响应头/响应体（JSON 解析并截断长字符串与二进制，usage token 计数保留）、错误信息；CLI 结果/后台/错误输出与 MCP 结果返回 `trace` 路径，`vivat task resume` 会续写同一 trace 文件。


## 0.1.5 (2026-12-22)





- 内置 Seedream 5.5 协议（`volcengine-ark-image`）的 `size` 映射现在按 `--resolution` 选择 1K/1.5K/2K 像素表（各比例对应官方档位像素，如 3:4 → 1k `864x1152` / 1.5k `1344x1792` / 2k `1776x2368`）；仅当未传 resolution 时默认 2K；显式像素 `1024x1024` 仍然原样透传；空/auto 比例输出档位字符串（`1k`/`1.5k`/`2k`）。


- EXIF 方向：本地图片工具（`vivat image info|resize|thumbnail|crop|rotate|convert` / MCP `vivat_image`）现在解析 JPEG EXIF Orientation（1–8）：`info` 返回显示方向宽高与 `orientation` 字段；`Apply` 先按 EXIF 转正像素再做裁剪/缩放/旋转并重新编码（输出自动去掉旧 EXIF 方向）。


- HEIC/HEIF：`assets` 扩展名表识别 `.heic`/`.heif` 为 `image/heic`；本地图片工具遇到 HEIC/HEIF 会给明确报错「not supported by local image tools — convert to JPEG or PNG first」，不再只报 `image: unknown format`。


- 图片参数入口更清晰：`vivat gen image` 新增 `--size`（`--aspect-ratio` 的别名，接受比例 `3:4` 或像素 `1024x1024`；同时传两者报 usage 错）；`--aspect-ratio` / `--resolution` / `--quality` 帮助与 toolbox schema 明确「比例或像素尺寸 / 分辨率档位 / 画质档位（协议相关）」。


- 用户反馈修复：


  - `gen` 结果直接给出本地文件路径：CLI 文本输出每个资产后附绝对路径，`--json` 与 MCP `vivat_generate` 结果新增 `assetPaths: {assetId: path}`（不再必须再跑 `asset get`）。


  - `gen` 同步等待时在 stderr 打印 job 阶段变化（`[job_x] submitted` / 队列阶段等，非 `--json` 模式），不再长时间无输出。


  - manifest 请求路径出现空段（如 `text-to-speech//streaming`，voice_id 为空）时提前报错并提示补参数（如 `--extra audioVoice=<id>`），不再发出后拿到误导性 404。


  - `timeline state` 的 `capabilities.ops` 列表补齐实际支持的全部操作（set_keyframes/mask/effect/fade/ducking/add_subtitles/auto_edit/detach_audio 等）；`vivat timeline --help` 不再报 unknown subcommand。


  - `vivat status` 的 `browser` 字段改用与 `doctor` 相同的浏览器探测（返回实际路径/source/version，而非固定 `not-installed`），文本输出也显示 browser 行。


- `GenerateAudio` 改为三态（`*bool`）：CLI `--generate-audio` / `--generate-audio=false` / `--no-generate-audio`，MCP `generate_audio` 缺省即 nil；未传时 manifest 模板里的 `request.generateAudio` 为 nil，`{"$ref":"request.generateAudio"}` 字段会被自动省略（交给协议/上游默认，如 Seedance 默认有声），显式 `false` 才发送 `false`；本地幂等摘要区分未设置/false/true；内置适配器（newapi-channel-2、volcengine-ark-video、gemini-veo）同步为仅在设置时发送字段。


- SeedAudio TV2A/TAV2A 参考视频预静音：新增 CLI `--mute-video-ref` / MCP `mute_video_refs`（或 `--extra muteVideoRefs=true`）——请求前用 MediaBunny remux 无损去掉参考视频的全部音频轨，避免 SeedAudio 1.5 复现原视频里的说话（提示词压不住）；支持本地/`asset:` 等内联视频（URL 视频提示先用 `vivat recording mute` 本地处理），dry-run 不改动视频，标志不会泄漏到 provider `extra`；也可手动 `vivat recording mute ref.mp4 --out muted.mp4` 后传 `--video-ref muted.mp4`。





## 0.1.4 (2026-12-22)





- Seed Audio 1.5 视频输入默认强制公网 URL：无论清单是否声明 `mediaTransports.video=url`（含外部插件 `maas-seed-audio-1-5`），`DefaultMediaTransport(video)` 对 SeedAudio 家族（`*seed-audio*`、`*-video-dubbing`、`volcengine-ark-audio`）一律返回 `url`（显式 `providers.<id>.transport.video` 覆盖仍然尊重；内置 Ark 清单在协议校验阶段仍会拒绝 inline 视频）。本地/`asset:` 视频会走 `storage.oss` 物化，未配置 OSS 时给出「配置 OSS 或直接传 http(s) URL」的明确报错；音频/图片仍保持 inline。


- 协议 format/MIME 映射补齐：


  - `manifestTextMediaFormat` / `input_audio.format` 覆盖 `audio/mp3`、`audio/x-mp3`、`audio/opus`、`ogg_opus`、`audio/flac`、`audio/pcm`/`L16`、`audio/x-m4a`、`audio/aac`、`audio/webm` 等别名；`manifestInlineMediaMIME` 响应内联提示补 `ogg_opus`/`opus`/`pcm`/`l16`/`flac`/`m4a`/`aac`，不再把 pcm/flac 等二进制音频误标成 `audio/mpeg`。


  - `volcengine-transcription` 的 `audio.format` 不再默认写死 `wav`：按 `request.audios.0.mimeType` 推断 mp3 / ogg / pcm / wav（`--extra audioFormat=` 仍优先）。


  - `assets.ExtForMime`、`cli/gen.go` 与 `materialize` 的扩展名映射补 `audio/mp3`/`x-mp3`/`opus`/`flac`/`aac`；`assets` 扩展名表补 `.oga`/`.opus`/`.weba`。


- MP3 data URI 头兼容（仅 SeedAudio 系列）：manifest 请求投影（`request.audios` 的 `value`/`dataUrl`/`source.value` 以及自动合成的 `extra.audioSlots[].uri`）对 Seed Audio 协议（`*seed-audio*`、`volcengine-ark-audio` / `-audio-separate` / `-video-dubbing`）把 `data:audio/mpeg;...` 改写为 `data:audio/mp3;...`——Ark 实测 `audio/mp3` 通过、`audio/mpeg` 返回 400 `UnsupportedAudioFormat (supported audio subtypes: wav, mp3)`；其它协议仍用标准 `audio/mpeg`，内部资产 MIME 也保持 IANA `audio/mpeg`；`manifestTextMediaFormat` 兼容 `audio/mp3`。


- ASR multipart 跟随真实输入：`openai-transcription` / `minimax-transcription` / `whisper-cpp-transcription` 的文件名与 Content-Type 改取 `request.audios.0.name/mimeType`（缺失时回退 `audio.wav` / `audio/wav`），不再把 mp3 标成 `audio.wav`/`audio/wav`；URL 媒体引用（`--audio-ref https://…/x.mp3`）也会从路径扩展名推断 `Name`/`MIMEType`。


- 生成任务完成时把状态 succeeded 与 result 负载合并为同一次 job 落盘（之前分两次保存，等待者偶发看到 succeeded 但 result 为空，对应 `TestGenDefaultTaskizedWithHelper` 的 flaky）。


- `vivat gen --extra` 支持点号路径嵌套：`--extra dubbing.targetLanguage=en --extra dubbing.subtitleSrt=<url>` 自动建/合并嵌套对象（JSON 对象值与点号子键可混用；空路径段或覆盖非对象值报错），MCP `extra` 本就接受嵌套对象。


- MaaS 插件 `audioSlots` 兼容：manifest 请求投影在未显式提供 `extra.audioSlots` 时自动合成——`request.audios`（`--audio-ref`）→ `[{"kind":"audio","uri":<url|dataUrl>}]`，`extra.audioVoice` → `{"kind":"voice","uri":"speaker://<id>"}` 追加在后；显式 `audioSlots` 优先。`maas-seed-audio-1-5` 等按影策宿主口径写的插件因此可直接用 `--audio-ref` / `--extra audioVoice=`（分轨/翻配仍用 `--extra audioOperation=separate` / `--extra dubbing.targetLanguage=en`）。


- skill/toolbox 文档补充 maas-seed-audio-1-5 用法与翻配视频需公网 URL（`vivat config set providers.<id>.transport.video url` + OSS；音频/图片参考保持 inline）。


- 视频静音（无损去音轨）：新增 `vivat recording mute <video> [--out muted.mp4] [--container mp4|webm] [--json]` 与 MCP `vivat_recording action=mute`——在 Chromium 页面内用内嵌 mediabunny（1.65.2）remux，丢弃全部音频轨、视频编码包原样复制（不重编码、不走 timeline 渲染导出），输出无音轨 MP4/WebM 并入库为 video asset；源文件本身没有音轨时提示 already silent。


- 协议响应补齐两处（影策 MaaS 插件对齐）：


  - 媒体 metadata 白名单新增 `type` / `language`，分轨结果的 `speaker/sfx/bgm/composite` 类型不再丢失；`gen` 落音频资产时把 `metadata.type` 写入 `asset.source.name`（如 `speaker`）便于在 CLI/WebUI 识别。


  - `ManifestResponse` 新增 `subtitlesSource`（兼容 snake_case `subtitles_source`）→ `protocol.Result.SubtitlesSource`；`gen` 会把原文幕也下载为字幕资产（`source.name=subtitles_source`），支持翻配返回译文+原文双字幕。


- 首尾帧（image-to-video keyframes）CLI/MCP/Web 支持：引用可带角色前缀 `first_frame=` / `last_frame=` / `reference_image=` / `reference_video=` / `reference_audio=`（如 `--ref first_frame=./a.png`；旧式冒号写法 `first_frame:` 亦兼容），CLI 新增 `--first-frame` / `--last-frame` 标志，MCP `vivat_generate` 新增 `first_frame_ref` / `last_frame_ref` 参数，`/api/generate` 同步支持；修复此前只能按顺序传图、协议侧所有图片都落成 `reference_image` 导致首尾帧模式失效的问题。另修复 `vivat gen <capability> -h` 不输出帮助的问题，并纠正 skill 示例里不存在的 `--image-ref`（应为 `--ref`）。


- 本地幂等账本：`vivat gen --idempotency-key <key|auto>` / MCP `vivat_generate idempotency_key` 现在也在本地识别——


  相同 key + 相同请求且已有 job（running/succeeded）时直接复用该 job，不新建任务也不调用上游（CLI/MCP 输出 `replayed: true`）；


  相同 key + 不同请求报幂等冲突（`ErrIdempotencyConflict`）；失败/取消/中断的 job 允许用同 key 重试。


  账本在 `$VIVAT_HOME/idempotency/`（TTL 7 天），占位 job 先于账本写入以避免并发竞态。


- 幂等 create 自动重试：清单声明 `idempotentCreate` 的协议（`seedance-mini1`、`coolhs-wan3-relay`）在 create 携带幂等键时，


  对 429 / 5xx / 传输错误最多重试 3 次（优先遵循 `Retry-After`，其它 4xx 不重试）；未显式传 key 时自动派生 `vivat-<job id>` 作为该 job 的幂等键。


- 对象存储默认 `pathPrefix` 从遗留的 `open-ai-canvas` 改为 `vivat`，由 `storage.NormalizeSettings` 统一提供默认值。





## 0.1.3 (2026-12-22)





- 修复 WAV 素材 MIME 归一：Go `http.DetectContentType` 对 `RIFF/WAVE` 返回 `audio/wave`（WHATWG 嗅探表），此前被原样透传，


  导致 `input_audio.format` 被 omitEmpty、内联 Data URI 写成 `data:audio/wave`、扩展名映射落空/`.bin`。


  `assets.GuessMime`（声明值与嗅探结果）与 `ExtForMime` 现在把 `audio/wave`、`audio/vnd.wave`、`audio/x-wave`、`audio/x-pn-wav`


  归一为 `audio/wav`；`manifestTextMediaFormat`、内联媒体 MIME 白名单、CLI `gen` 与 `materialize` 扩展名映射兼容 `audio/wave`，


  兜底旧库中已存成 `audio/wave` 的素材。





## 0.1.2 (2026-12-22)





- timeline 字体解析支持系统已装字体：新增 `internal/timeline/system_fonts.go`（Windows 注册表 / macOS NSFontManager / Linux fc-list 探测），商用安全字体目录里的字体可从工程 `fonts/<id>.ttf|otf` 或本机已装同名字体解析；`fonts` 命令/动作（带 path）报告 `installed`/`systemInstalled`/`installedFamily`/`available`；缺工程字体文件但系统已装时 `check`/字体策略放行（工程字体文件缺字仍是错误）；`RenderOverlays` 输出 catalog family + aliases 的 CSS font-family 栈，timeline-runtime 同步；skill 与工具描述更新。


- timeline 默认轨道层级：`add_track` 不带 `at` 时按绘制顺序落在同 kind 已有轨道之上（video 在视频轨上、graphics 在视频与字幕之间、caption/text 在各自 kind 之上、audio 最后；显式 `at` 仍优先）；`add_clip`/`add_overlay`/`add_subtitles`/`detach_audio` 自动建轨走同一 `insertTrack`；timeline-editing skill 与 `vivat_timeline` 描述同步。


- WebUI Agent 交互式审批（后台 run 模型）：`POST /api/agent/run {background:true}` 返回 run id 并在后台执行；


  `GET /api/agent/runs/<id>[?after=]`（状态 running|waiting_approval|done|error|canceled、增量事件、result、pendingApproval）、


  `POST /api/agent/runs/<id>/cancel`、`POST /api/agent/runs/<id>/approvals/<approvalId>[/decision]`


  `{decision: approve|always|reject, reason?}`（409 已决定/过期，always 自动批准本 run 剩余 spend/write，


  reject 把 “approval denied” 回传模型）；事件新增 `approval_resolved`；`ApprovalRequest` 带 `CallID`；run 保留 1h 内存。


  WebUI Agent 页改为后台轮询：运行状态徽标/取消按钮、Approval needed 卡片（paid/write 标注、工具与 action、摘要、JSON 参数、


  可选理由输入、Approve once / Always allow (this run) / Reject）、approval_resolved 轨迹行；无 run 时保留同步 `yes` 行为。


  测试：`TestAgentBackgroundRunApprovalApprove` / `...Reject` / `...AlwaysAndCancel`；浏览器冒烟通过（卡片→Approve once→完成）。


- Agent 会话生命周期：服务端 `DELETE /api/agent/sessions/<id>`（同时清理 session 的 `.notes.md`）、


  `POST /api/agent/sessions/<id>/clone`、`POST /api/agent/sessions/<id>/fork {entry}`；WebUI Agent 页会话侧栏


  支持克隆/删除（带确认），transcript 每条条目可 fork 成新会话；`vivat session rm` 同步清理 notes。


- 内置 agent 常规使用硬化：


  - 模型调用重试：429 / 5xx / 传输错误自动重试一次（退避 `modelRetryDelay`，`retry` 事件）；4xx 不重试。


  - 上下文压缩：下一步请求估算超过 `--context-budget`（默认 60000 tokens）时用模型把当前会话压成 summary entry


    （在追加新 prompt 前或工具步之间触发；buildMessages 从最后一条 summary 起算窗口；摘要调用 usage 计入本轮），


    事件 `compaction`；避免长会话撞 context length。


  - 工具执行超时：`--tool-timeout`（默认 30m）包住 Execute，超时返回错误 tool_result 并继续循环。


  - 系统提示补充：长任务用 `vivat_generate background:true` + `vivat_task wait/show` 轮询。


  - CLI 参数解析重写（`parseAgentArgs`）：flag 可出现在 prompt 前后任意位置（修掉多词 prompt 后跟 flag 被吞的问题），


    支持 `--flag=value`、`--` 结束 flag（prompt 以 `-` 开头）、`--help/-h`、`-y/-q`、未知 flag 报 usage 错；


    引号内换行/引号/假 flag 原样保留；REPL 行尾 `\` 续行；`--tool-timeout`/`--context-budget` 新 flag。


  - WebUI Agent 页：tool_result 内联展示生成媒体预览（image/video/audio，解析 assets/asset）。


  - 测试：重试/不重试 400、工具超时、上下文压缩窗口、CLI 参数解析矩阵；全量绿。


- 内置 agent 优化（非流式）：


  - usage：`internal/agentllm` 从非流式响应体抽取 token 用量（chat-completion `usage` / claude `usage` /


    responses `usage` 映射 / gemini `usageMetadata`），写入 `agentllm.Result.Usage`；agent 每步记


    `usage` 事件 + assistant entry `usage/usageSource`，缺 usage 或中断/超时按文本估算（导出


    `gen.EstimateTextTokens`，CJK≈1/字、其它≈4 字符/token，输入含 system/messages/tools schema），


    `Result.Usage` 汇总 `{inputTokens, outputTokens, estimated}`，`--json` final 事件带 `totals`，


    CLI 人读尾巴显示 tokens；`session show/tree` 显示每步 token 与来源。


  - 中断/超时区分：`status` 新增 `timeout`（`--timeout`/`--step-timeout` 到期，CLI 退出码 5=ExitTimeout），


    用户取消仍为 `interrupted`（退出码 1）；两者都在 session 追写 `interrupted` 条目（原因 + 估算 input-only usage），


    REPL 分别提示 session 保留。


  - 修复：`report` 提前收尾时给同批剩余 tool_calls 补 `skipped` tool_result（避免悬空 tool_calls 让 resume 被拒），


    `Result.ReportStatus`/final 事件 `reportStatus` 透传 report 状态；`pruneToolResults` 硬预算时最近 8 条 tool result


    保持完整（之前被误剪到 300 字）；`--json` 模式下审批提示改输出到 stderr 不污染 NDJSON；WebUI Agent 页显示


    interrupted 条目、usage 事件与 totals/reportStatus，`/api/agent/run` 返回 reportStatus/usage。


- 内置媒体 Agent（CLI-first，ADR 0010）：新包 `internal/agent`（session/memory/skills/policy/tools/loop/approval/events）


  与 `internal/agentllm`（复用协议层 `AgentAdapter`：canonical 消息/工具展开为 chatCompletion / claude / responses /


  gemini 四种 wire，`host.DoSpec` 单次发送并解析 text + tool_calls）；`prefix` session JSONL


  （`$VIVAT_HOME/sessions/<id>.jsonl`，id/parentId 树）、`MEMORY.md`/`USER.md`（字符上限 + `memory` 工具）、


  skills（`$VIVAT_HOME/skills/<name>/SKILL.md` + 内嵌 `vivat-workflow`/`timeline-editing`，catalog 进 prompt、正文按需


  `skill` 工具加载）；内建工具 `memory`/`skill`/`note`/`session_search`/`report`；工具策略表 `toolbox.Policy`


  （read/local/write/spend，按 tool+action 分类，驱动审批与预算）；CLI `vivat agent`（one-shot + REPL：


  `/new /resume /session /tree /fork /clone /model /skills /skill:<name> /memory /reload`；`--max-steps`/`--max-cost`/


  `--yes`/`--json` NDJSON 事件 + `vivat.cli-agent@1` 信封）、`vivat session list|show|tree|resume|fork|clone|rm`、


  `vivat memory show|edit|append|clear`、`vivat skill list|show|new`（保留 print|install）；确定性上下文裁剪


  （旧工具结果在消息中裁剪，`session_search` 召回）。不做外部 MCP/CLI、不做 bash、不做 `vivat_agent` MCP 工具。


- WebUI 重做为 React Playground（`web/` Vite + React + TS，构建产物嵌入 `internal/webui/dist`）：


  `POST /api/tool/<name>` 通用工具分发复用 MCP handlers（与 `/api/tools` 同 enabled 集合、同 surface 拒绝文案、


  config 写同守卫；`/api/tools` 返回 `inputSchema`/description；修复 `vivat_ask` 未注册 handler）；


  `GET /api/models` 补充协议元数据（protocolName / protocolParams / imageParameters / modes / referenceInputs /


  audioOperations / inputCaps）；新增 `GET /api/voices`、`GET /api/usage`（与 `vivat usage` 共用 `internal/usage`）、


  `GET /api/prices`、`GET /api/plugins`、`DELETE /api/plugins/<id>`、`GET /api/surfaces`、`GET|DELETE /api/surfaces/<name>`、


  `DELETE /api/assets/<id>`、`POST /api/assets/<id>/url`、`POST /api/tasks/<id>`（cancel / resume / wait）；


  WebUI 分为 Overview / Playground（能力+模型选择、动态表单、dry-run 报价、后台任务轮询与成本对比）/ Tools


  （schema 表单运行所有 MCP 工具）/ Assets（预览/上传/删除/引用/URL）/ Tasks（详情/取消/恢复）/ Timeline


  （check/state/apply/snapshot/storyboard/export + 预览）/ Ops（providers/settings/plugins/surfaces/prices/usage/doctor）；


  旧单文件页面移除；`make web-install|web-build|web-dev` 与 CI web job（typecheck/build + dist 一致性检查）。


- Surfaces（命名暴露预设，ADR 0009）：`config.json` 新增 `surfaces`（tools.packs/include/exclude、


  models.providers/allow/defaults、policy.allowConfig/maxSchemaBytes），只收窄不放大、不存密钥。


  新包 `internal/surface`（Validate/Resolve/NarrowConfig/AllowModel/ResolveTarget/Load/Bind）；


  CLI `vivat surface list|show|resolve|set|rm`、全局 `--surface <name>` / `VIVAT_SURFACE`（任意位置，


  flag > env），`tools ls|size` 绑定面 + `source` + 预算；`vivat mcp --surface <name>`（工具表与面内取交集、


  面外 `tools/call` 拒绝、`--install/--print-config` 写入 `--surface`）；模型解析统一走 `surface.ResolveTarget`


  （CLI gen/ask/understand、MCP、后台 helper spec 携带 `surface`）；`vivat serve --surface` 收窄


  `/api/tools|models|providers|config` 并把 config 写接口按 `tools.allowConfig && surface.policy.allowConfig`


  返回 403；schema 投影把面内允许的 provider/model 与 defaults 追加到参数描述并计入 `maxSchemaBytes` 预算；


  `vivat status` 显示绑定。


- 本地成本审计（price packs + Job.Billing）：`internal/pricing`（价格包 schema v1、usage 归一、


  按模式/输入长度区间/时段选档算价，token 与按分钟/秒/件计量）；协议 manifest 新增可选


  `modes`（Seed Audio 1.5 声明 t2a/ta2a/ti2a/video_ref，分轨 separate，翻配 dubbing）；


  任务成功时写入 `Job.Billing`（status/costMicrocredits/cost/mode/tier/priceKey/pack/missing/usage）；


  CLI `vivat price list|show|validate|add|remove|dir|test`；`task show` 显示 billing、


  `task list` 追加 `cost=`；示例价格包 `docs/pricing-packs/volcengine-ark-seed-audio.json`，


  `docs/decisions/0008-pricing-and-cost-audit.md`。


- 事前报价与预算闸：`pricing.Quote`（从输入预测用量 → 同一套 tier 算价；状态 exact/estimated/partial/unknown，


  组件 basis input|estimated，分轨给 1..6 轨区间）；协议 manifest `modes[].estimate` 声明计量来源


  （Seed Audio 1.5：翻配/含视频参考 audio_out_seconds←video_in_seconds，分轨 track_seconds←audio_in_seconds）；


  `gen --dry-run` 输出 `plan.quote`，真实任务写 `job.quote`；`--max-cost <元>` 预算闸在发请求前拦截


  （estimated 按上界、partial/unknown 不放行）；`task show` 显示 quote 与 `variance: ±% vs quote`。


- 成本汇总与界面：`vivat usage [--month YYYY-MM] [--since|--until] [--provider|--model] [--json]`


  （从 `$VIVAT_HOME/jobs` 的 `billing` 汇总总花费、按 provider/model 分组、partial/unpriced/无记录计数）；


  MCP `vivat_generate` 新增 `max_cost` 参数（预算闸）且 `dry_run` 返回 `plan.quote`；WebUI Tasks 表增加 cost 列。





## 0.1.1 (2026-12-21)





- Runtime protocol plugins + CLI authoring:


  - `internal/manifests` now merges bundled manifests with `$VIVAT_HOME/plugins` on


    every lookup: `<id>/manifest.json` directories and loose `.yingce-plugin` packages /


    `.json` manifests are scanned; a runtime plugin with the same id overrides a bundled


    one, and unreadable entries report per-plugin errors in `protocol list` / `plugin list`


    / doctor. All consumers (provider add/test, gen, MCP, server protocol catalog,


    `DefaultBaseURL`) see runtime plugins automatically.


  - New `vivat plugin` CLI: `init` (scaffold text/image/video/audio declarative manifest +


    README + docs), `validate` (package / manifest / source dir; validates package structure,


    manifest schema and declarative provider loading; `--json`), `pack` (build


    `.yingce-plugin` zip), `add`/`import` (validate and install into `$VIVAT_HOME/plugins`,


    rejecting `host:`/non-declarative backends), `list`, `remove`, `dir`.


  - Manifest providers now decode host-side metadata fields `referenceInputs` and


    `audioOperations`; `vivat protocol show` surfaces them (alongside `source` on show/list).


  - `--provider <p> --model <vendor>/<model>` no longer splits `--model` on `/`; without


    `--provider`, a leading segment only names a provider when it is configured, otherwise


    the full string is matched against configured model lists (MaaS-style namespaced ids).


  - Verified `.yingce-plugin` compatibility with 影策/open-ai-canvas packages (same


    `yingce.plugin/v2` container and declarative provider shape; `$max` is supported by the


    expression evaluator).


- CLI distribution + self-update on vivat-ai.com (ADR 0007):


  - `internal/update`: channel manifests (`update/<channel>.json`), semver compare with


    prereleases, size + SHA-256 verified download, atomic in-place replace (Windows renames


    the running exe aside first); `internal/cli/update.go` adds `vivat update [--check]


    [--channel stable|next] [--base-url URL] [--json]` (format `vivat.cli-update@1`, exit 6


    when the channel manifest or platform build is missing).


  - `scripts/publish-cli.mjs`: cross-compile 6 targets, upload binaries to the R2 bucket


    `vivat-releases` behind `dl.vivat-ai.com` via `cf r2 objects put`, write + upload the


    channel manifest; GitHub Actions workflow `publish-cli.yml` (tag `v*` / manual).


  - `site/`: hypit-style landing page for `vivat-ai.com` (Worker `vivat-site` static


    assets, `cf deploy ./public`), self-hosted fonts, `/install.sh` + `/install.ps1`


    one-line installers.


  - First preview published: `0.1.0-dev.1` on the `next` channel (6 platforms).





- Remaining creative-tool gaps:


  - `vivat_asset` MCP gains `action=add` (import one or more local files, streamed and content-deduplicated).


  - `vivat_models` (CLI/MCP) exposes resolved `inputCaps` for text models; WebUI Config gains a


    `models.capabilities` JSON editor (merged with existing models aliases/defaults on save).


  - `vivat_understand` accepts multiple images (CLI repeatable `--image`, MCP `media` array /


    `images`), up to the model's `maxImages`; mixed media is refused; facts say `looked at N images`.


  - Shared `internal/llmthread` immutable thread store (Craft llm-thread style) used by understand and


    the new `vivat_ask` (CLI + MCP, call_llm equivalent): cloud subtask over text files (optional


    1-based line ranges) and images, attachments replayed in thread history, system prompt and


    provider/model fixed per thread, branching via parentId, `llm-…` handles.


  - Fix background generation helper race: the parent only stamps the PID on an untouched placeholder


    instead of overwriting a job already written by the helper.





- High-level creative tool surface (cloud-only, no local models, no masking):


  - `vivat_understand` (CLI/MCP): Craft-style route selection over facts + declared model


    capabilities (`models.capabilities.<provider>/<model>` inputs/maxImages/audioMaxBytes/audioMaxMs):


    auto order frames-audio > audio > transcript-frames > frames > transcript; explicit mode


    refused with missing reasons; sampling auto/timeline/changes, fps, from/to window, frames


    0-12|off, audio on/off; local frame/audio preparation, ASR only for transcript routes,


    stable instruction prefix + question last, prepared-evidence cache and immutable thread


    nodes (follow-up/branch, no media resent), facts line (`via …`, frames, model).


  - `vivat_recording` (CLI/MCP): probe (metadata + understand route menu), frames


    (timeline/changes/auto sampling, threshold, every/fps, first/last, include_ends, window,


    max_edge), sheet, audio (windowed MP3), beats — local Chromium/WebAudio primitives.


  - `vivat_image` (CLI/MCP): info/resize/thumbnail/crop/rotate/convert into stored assets.


  - `vivat_timeline` MCP gains action `create`; core pack now includes understand / recording /


    image so an agent can probe → understand → generate → create/apply timeline → render →


    export/handoff without shell access.





- WebUI config editing: `POST /api/providers`, `PUT/PATCH/DELETE /api/providers/<id>`,


  `POST /api/providers/<id>/test`, `GET /api/protocols`, and `PUT/PATCH /api/config`


  (partial merge for browser / storage.oss / tools / models / auxiliary; secrets are write-only and


  blank or `<redacted>` keeps the stored value). Config page now manages providers and settings.





- MCP: removed the unused resources surface — `initialize` now advertises only `tools`, and


  `resources/list` / `resources/read` (`vivat://assets/<id>`) are gone. Asset metadata/paths stay


  available through `vivat_asset` and `resource_link` (`file://`) content blocks in tool results.





- Timeline tool surface, second batch (completes the Craft timeline_tool ops):


  - `internal/timeline/probe.go`: Go container probe — mp4/mov (mvhd/tkhd/mdhd/hdlr/stsd/stts:


    duration, width, height, fps, frame count, codec, audio), webm/mkv (EBML Info/Tracks),


    wav, mp3 (Xing/Info or bitrate estimate). `vivat timeline probe <file> [--json]`, MCP `probe`.


  - `internal/timeline/audio_levels.go`: RMS envelope via headless Chromium WebAudio


    (`AudioLevels`, `ApplyServices` builds ApplyOptions with BaseDir/Probe/AudioLevels lazily).


  - `internal/timeline/beats.go`: `AnalyzeBeats` (onsets, tempo vote, beat grid, downbeats,


    confidence), `BeatTimes`, `CutPointsFromBeats` (beats|downbeats|segments), `ClipBeatsOf`


    (speed-aware mapping), `ArrangeOnCutPoints` (skip/shorten/walk|hold), `DuckingEnvelope` +


    `DuckingPresets`. CLI `vivat timeline beats --src <file> | <timeline> --clip <id> [--json]`,


    MCP `beats`.


  - ops: `auto_edit` (beats/downbeats/segments, sources as paths or {src,duration}, min/max


    clip, totalDuration, inPoint, replace), `cut_on_beats` (beats|downbeats|onsets),


    `apply_ducking` (preset/threshold/reduction/attack/release/holdTime), `detach_audio`,


    `set_clip_animation` (9 presets → keyframes), `set_overlay_frame` (media frame


    width/color/radius; TLML frame-*); `add_clip` may omit duration when a probe is available.


    `ApplyWithOptions(doc, ops, ApplyOptions{BaseDir, Probe, AudioLevels})`; CLI/MCP/server


    apply use `ApplyServices`.


  - `timeline vocabulary` moved these ops into `ops` and lists `notPorted` (motion/shape items,


    templates, fonts, voice, subtitles --auto, fcpxml, jianying/otio, motion components).


  - tests: probe_beats_test.go (synthetic wav/mp4, beat analysis, arrangement, ducking envelope,


    Chromium WebAudio decode), ops_batch2_test.go, CLI probe/beats test.





- Timeline agent tool surface ported from Craft's `timeline_tool` (frontend is preview-only):


  - TLML model/parser/printer now covers the Craft vocabulary: track id/lang/muted/solo/locked/


    hidden/style, clip volume/muted/fade/blend/crop/effect(+regions)/audio-effect/automation/


    ducking/takes/clip-markers/generation, `motion`/`shape` items are rejected as not ported;


    document `<title>`, `<marker>`, `<mask>` (+points, mask-keyframes) and the `timeline-runtime.js`


    script tag; auto ids for tracks/clips/items; PrintTLML is Craft-compatible.


  - New ops: cut_at, ripple_delete, close_gap, remove_gaps, freeze_frame, set_crop,


    set_blend_mode, set_effect, set_keyframes, clear_keyframes, set_mask, clear_mask, set_audio,


    set_fade, set_automation, clear_ducking, set_audio_effect, set_track_audio, set_track,


    rename, add_marker, rename_marker, remove_marker, move_overlay, add_subtitles,


    clear_subtitles, shift_subtitles, replace_subtitle_text, dedupe_subtitles, style_subtitles,


    add_clip_take, set_clip_take, remove_clip_take, set_generation, add_clip_marker,


    update_clip_marker, remove_clip_marker. Craft field names accepted (duration/start/trackId,


    trim head/tail, nested overlay{}, set_speed ripple default true).


  - Commands: `vivat timeline check [--json]`, `vivat timeline vocabulary [--json]`,


    `vivat timeline preview [--json]` (copies the Craft preview runtime bundles


    timeline-runtime.js + timeline-three.js beside the source; wrapper preview.html for


    sources without the script tag). MCP actions check / vocabulary / preview.


  - Snapshot/export bridge passes masks + overlay blend/volume/muted/animation + track style so


    the Craft compositor renders the new fields; storyboard/snapshot/export unchanged otherwise.


  - WebUI Timeline tab is preview-only: path → `/api/timeline/preview` (same-origin iframe);


    `/api/timeline/preview/<token>/<file>` serves the bundle (runtime injected, runtime/three


    embedded, Range via ServeFile) and `/api/timeline/check`.


  - Not ported yet: auto_edit / cut_on_beats / apply_ducking (need an audio decoder),


    detach_audio, set_clip_animation, set_overlay_frame, text templates, fonts catalog, beats,


    probe, voice, subtitles --auto, fcpxml, jianying/otio, motion components.


  - tests: internal/timeline/ops_extra_test.go, internal/cli/timeline_tools_test.go,


    internal/server/timeline_tools_test.go; NOTICE updated.





- Seed Audio 1.5 参考视频生音频 (multimodal reference with video) in `volcengine-ark-audio`:


  `--video-ref` → `content` entry `{type: video_url, role: reference_video}` (text + audio + video


  allowed; image refs are mutually exclusive with audio/video refs; max 1 video, HTTP(S)/TOS URL


  only). New manifest field `mediaTransports` (`{"video":"url"}`) pins per-kind transport defaults,


  so only the video is materialized to object storage while audio/images stay inline; with a


  reference video the default `include` becomes `["video_url","subtitles.srt"]` and


  `content.video_url` is stored as a video asset (input video with the generated audio) next to


  the audio and SRT assets. Validations: ≤1 video, URL scheme (dry-run aware), image exclusivity.


  Tests: `internal/gen/seed_audio_video_test.go`.


- ASR output formats: `gen.Request.TranscriptFormat` / CLI `--format both|text|srt` (alias


  `--transcript-format`) / MCP `transcript_format` / `/api/generate` `transcript_format`.


  `both` (default) stores a `text/plain; charset=utf-8` text asset **and** an


  `application/x-subrip` SRT asset; `text` only the text asset; `srt` only the SRT asset.


  Tests updated in `internal/gen/transcription_test.go`, `internal/cli/timeline_srt_test.go`.





- TTS / Seed Audio subtitle outputs stored as SRT assets:


  - Seed Audio 1.5 generate (`volcengine-ark-audio`): sends `include: ["subtitles.srt"]` by default


    (override/disable via `--opt volcengine-ark-audio.include=[…]` / `[]`) and maps


    `content.subtitles[]` to subtitle assets (`application/x-subrip`).


  - Doubao TTS 3.0 (`doubao-voice-tts-3-0`): `enable_subtitle` defaults to true (`--extra


    audioSubtitle=false` opts out); the streamed `alignment` events (text + word start/end


    seconds) become a sentence-level SRT asset next to the audio.


  - Doubao TTS 2.0 unidirectional (`doubao-voice-tts-2-0`): `enable_subtitle` defaults to true


    (same opt-out); `sentence` objects (text + word `startTime`/`endTime` seconds) become an


    SRT asset.


  - `internal/protocol/tts_subtitles.go`: `streamedSubtitles` collects cues from streamed JSON


    audio frames and renders one SRT data-URL MediaReference (`Result.Subtitles`), stored by


    gen.Run as `application/x-subrip`. Not wired yet: `doubao-voice-tts-2-0-async`


    `enable_timestamp` (needs the v3 query response shape confirmed) and `minimax-tts`


    `subtitle_enable`.


  - tests: `internal/gen/tts_subtitles_test.go`.





- Seed Audio 1.5 **video dubbing** on Volcengine Ark (`volcengine-ark-video-dubbing`, capability video):


  `POST /api/v3/contents/generations` with `content = [{type: video_url, role: dubbing_video,


  video_url: {url}}]` and `dubbing_config {target_language, custom_subtitle:{format:"srt", url},


  dialogue_enhancement, glossaries}`, `include` (default video_url + subtitles.srt +


  subtitles_source.srt), `output_format`; prompt / image / audio refs rejected, target_language


  (30 languages) validated locally, custom_subtitle and glossaries are mutually exclusive.


  `requiresPublicMediaUrls` — local videos and SRTs are materialized to object storage on demand


  (a custom subtitle is a URL for the API, never Base64). Response `content.video_url`,


  `content.audios[]`, `content.subtitles[]` and `content.subtitles_source[]` are stored as


  assets (dubbed video, dubbed audio, translated/source SRT as `application/x-subrip`; the


  protocol-declared MIME wins over the download Content-Type).


- Subtitle input pipeline: `GenerationRequest.Subtitles` / `Result.Subtitles` /


  `ManifestResponse.subtitles`; "subtitle" joins the media transport kinds (inline/url/upload,


  inline budget, dry-run notes); `vivat gen … --srt-ref <file|URL|asset:<id>>` (alias


  `--subtitle-ref`), MCP `vivat_generate` `srt_refs`, server `/api/generate` `srt_refs`;


  local `--srt-ref` files resolve to `application/x-subrip`; `request.dryRun` is exposed to


  manifest validations so `--dry-run` works with local refs that would be materialized


  (scheme checks accept them in planning only).


- Asset → object-storage URL on demand (`materialize.Uploader.PublicAssetURL`, `vivat asset url


  <asset_id> [--json]`, MCP `vivat_asset {action:"url", id}`): any stored asset blob — SRT


  (`application/x-subrip` → `.srt`), text (`.txt`), JSON, images/video/audio — is uploaded to the


  configured object storage and returned as a fetchable URL (public base URL or signed origin


  URL), reusing the content-addressed key + TTL index (`storage.oss.objectTtl`, re-upload after


  expiry, `vivat storage gc`). Covers handing an ASR SRT asset to a video dubbing / translation


  API that only accepts URLs. Not configured → exit code 6 with an actionable message (MCP tool


  error). Tests: `internal/materialize/asset_url_test.go`, `internal/cli/asset_url_test.go`,


  `internal/mcp/asset_url_test.go`.


- `assets.GuessMime`: when content sniffing reports plain text, a known text extension wins


  (`.srt` → `application/x-subrip`, `.json` → `application/json`, `.md` → `text/markdown`), so


  `vivat asset add subs.srt` keeps the SRT MIME and its materialized URL ends in `.srt`.





- Subtitles / SRT:


  - `internal/subtitles`: SubRip parser/formatter (BOM, CRLF, optional index, `.`/`,`


    milliseconds, MM:SS form, positioning suffixes; format normalizes negative starts,


    non-positive durations and blank lines; `PlainText` / `SingleLine` helpers).


  - `gen transcription` no longer drops its result: protocol transcription segments become


    `Result.Transcription` (JSON `transcription`), plain text (`text`), and an **SRT asset**


    (`application/x-subrip`, mediaType text) stored in the asset library; CLI


    `vivat gen transcription --srt subs.srt` also writes the SRT file; MCP `vivat_generate`


    returns `transcription`. Asset MIME tables know `.srt` / `ExtForMime`.


  - Timeline bridge (`internal/timeline/srt.go`): `ImportCues` (append caption overlays


    `cue_N` preset `subtitle` to the first caption track, creating one; offset in ms, replace,


    text flattened to one line, revision +1, input doc untouched) and `ExportCues`


    (caption overlays sorted by start → cues).


  - CLI: `vivat timeline srt import <dir> <file.srt|asset:<id>|-> [--offset s] [--replace]


    [--preset] [--expected-revision N] [--dry-run] [--json]` and `vivat timeline srt export


    <dir> [--out subs.srt] [--json]`.


  - MCP `vivat_timeline`: actions `srt_import` (`srt` text / `srt_path` / `asset`, `offset`,


    `replace`, `preset`, `expected_revision`, `dry_run`) and `srt_export` (stores the SRT as


    an asset, returns its id/path + file:// resource_link).


  - tests: `internal/subtitles`, `internal/timeline/srt_test.go`,


    `internal/gen/transcription_test.go`, `internal/cli/timeline_srt_test.go`,


    `internal/mcp/timeline_srt_test.go`.





- Doubao TTS preset voice catalogs embedded and browsable (`internal/voices`, `vivat voices`,


  MCP `vivat_voices`): **tts-2.0** — 466 voices (seed-tts-2.0; also the Seed Audio 1.5


  `speaker://<id>` presets; includes the `ICL_uranus_*_tob` set), **tts-3.0** — 69 voices


  (`multi_*_v3_uranus_bigtts`, with scene/language/capabilities/tags). `vivat voices [list]


  [--family tts-2.0|tts-3.0] [--search <text>] [--json]` (`families` for a summary; aliases


  2.0, 3.0, seed-tts-2.0, seed-tts-3.0, seed-audio-1.5), MCP tool `vivat_voices`


  {family, search} in the models pack. Protocols still accept any voice id


  (`--extra audioVoice=<id>`): cloned/custom voices are not in the tables.


- Inline media budget preflight (`internal/gen/preflight.go`): before any upload or send,


  references whose resolved transport is inline are summed (base64 data-URL length per kind);


  more than 16 MB fails locally with a breakdown and a hint (native-upload protocol or


  `providers.<id>.transport.<kind> url|upload`) instead of a provider 413/400. `--dry-run`


  reports it as a plan note; upload/url transports are not counted.


- Text protocols no longer rely on a catch-all fallback to label media parts: `minimax-text-native`


  and `dashscope-qwen-native` map parts with an explicit type switch (text/image, plus video for


  dashscope) and their validations reject unsupported kinds up front with a specific message


  (video/audio → `minimax-text-native` was silently sent as `image_url`; audio → `dashscope-qwen-native`


  as a `video` block). Regression tests: `internal/gen/media_preflight_test.go`.





- Seed Audio 1.5 on Volcengine Ark (`volcengine-ark-audio`, capability audio) — prompt-driven


  audio generation covering speech, dialogue, sound effects and **music**:


  `POST /api/v3/contents/generations` with model `doubao-seed-audio-1-5-261128`; content =


  `[text, (optional) audio_url role=reference_audio for a preset voice `speaker://<id>` or


  `voice_url` (e.g. `file://<FILE_ID>` from Ark Files purpose=voice), reference audios (data URL),


  one reference image role=reference_image (cannot mix with audio/voice)]`; `output_format`


  (mp3 default / wav) and `audio_config` {sample_rate, speech_rate, loudness_rate, pitch_rate}


  via `--opt volcengine-ark-audio.*`; `audios` → `response.content.audios[]` URLs (24 h)


  downloaded into the asset library. Validations: prompt ≤ 10000 chars, ≤ 1 image, ≤ 6 audios,


  image vs audio/voice exclusivity. Companion protocol `volcengine-ark-audio-separate` splits


  one recording (`--audio-ref`, 2–360 s, ≤ 90 MB) into up to 6 tracks (speaker/sfx/bgm/


  composite) — each returned track becomes an audio asset. e2e tests with a fake Ark server.





- `volcengine-ark-responses` image/video Files API details per the Ark image- and


  video-understanding docs: `input_image` accepts `file_id` (Responses) — already mapped;


  **video uploads now send `preprocess_configs[video][model]`** (required by Ark for video


  preprocessing; defaults to the request model, overridable with


  `--extra ark_preprocess_model=<model>`), while image/audio uploads omit it. Limits noted


  in the manifest documentation: Files upload ≤ 512 MB (video via TOS 2 GB), video Base64


  < 50 MB and request body ≤ 64 MB, public URL ≤ 50 MB, `fps` 0.2–5 (default 1),


  7-day default retention (1–30 days), `kimi-k3-1-pro-*` Base64-only. e2e test for the


  video path (upload carries the preprocess model → `input_video.file_id`), and the image


  test asserts the preprocess field is absent.





- `volcengine-ark-responses` (Doubao multimodal understanding) now uploads audio too:


  `upload.kinds = image/video/audio` → `POST /api/v3/files` (`purpose=user_data`) →


  Responses content `{"type":"input_audio","file_id":"…"}`; without an upload it falls back


  to `{"type":"input_audio","audio_url":…}` (data URL / public URL ≤ 25 MB). Per the Ark


  audio-understanding doc: upload ≤ 512 MB, ≤ 120 min audio per request, files kept 7 days


  by default (`expire_at` 1–30 days), account-level 20 GB free platform storage, Files API


  20 QPS; video with audio uses `input_video.file_id` (optionally with


  `preprocess_configs[video][model]` for an audio-capable model). e2e test with fake Ark.





- Reference images accept dashboard asset ids directly: `gen.ResolveMediaRef` takes either


  `asset:<id>` or the bare `asset_<hex>` id shown in the WebUI/`vivat asset list`


  (non-hex `asset_*` strings still fall through to a file path). The WebUI Generate form


  gains an asset picker (image assets from `/api/assets`) with "+ add as image ref", which


  appends `asset:<id>` to the image refs list — no need to type ids by hand.





- `vivat gen text` (atomic text/chat/understanding generation) + MCP/WebUI/API parity:


  `gen.Request.Instructions`, `gen.Result.Text`/`Reasoning` (populated from the protocol


  result), CLI `vivat gen text [--provider --model --prompt --prompt-file --system --ref


  --video-ref --audio-ref --dry-run --json]` — text mode prints the answer plus the stored


  text asset id; `--json` carries `text` and `reasoning`. MCP `vivat_generate` capability


  `text` (+ `instructions`) and `/api/generate` `text` return the same fields; WebUI


  Generate has a `text` option. Uses the existing transport machinery, so text protocols


  with native upload (Gemini Files, Ark Responses) work end-to-end.





- Understanding protocols at the protocol level (official vendors):


  - `gemini-generate-content` now declares `upload` → `flow: gemini-files`, kinds


    image/video/audio, `ttl: 48h`: the Gemini Files API resumable upload


    (POST /upload/v1beta/files `X-Goog-Upload-Protocol: resumable` start →


    PUT `upload, finalize` → `file.uri`, implemented in `host.geminiFilesUpload`,


    auth `x-goog-api-key`). Text templates now map media parts via


    `part.uploadId` → `fileData.fileUri` (falling back to `part.value`), and the


    Gemini validation that only accepts http/https/gs URIs lets uploaded parts through.


  - New `volcengine-ark-responses` (火山方舟 Responses API, capability `text`,


    base https://ark.cn-beijing.volces.com): Doubao multimodal understanding —


    POST /api/v3/responses mapping message parts to `input_text` / `input_image`


    (`image_url` or `file_id`) / `input_video` (`video_url` or `file_id`) /


    `input_audio` (`audio_url`); text parsed from `output[].content[].output_text`.


    Native upload declared: POST /api/v3/files multipart `purpose=user_data` + file


    → `response.id` (`file_id`), kinds image/video, ttl 7d (region docs: 512 MB


    hosted / 2 GB via TOS, 7-day default retention).


  - `manifest_text.go`: text-protocol media parts carry `mimeType` and `uploadId`


    (uploaded parts become non-inline, valid, and read `part.uploadId` in templates).


  - Verified e2e (fake servers, no object storage): Gemini text request with an


    image → resumable upload → `fileData.fileUri` in generateContent (no inlineData,


    no data URL), cached on the second run; Ark Responses request → `input_image.file_id`,


    text answer stored as a text asset, cached.


  - Note: `vivat gen` / MCP still expose only image|video|audio|transcription;


    the text call path (`vivat gen text` / `vivat understand` / `auxiliary.understand`)


    is the next step.





- MiniMax H3-Image (`minimax-image`) now declares `purpose=image_generation_input` uploads


  (`POST /v1/files/upload` → `mm_file://<file_id>` in `images[].image_url`, `ttl: 7d`),


  so edits (`/v1/images/edits`) no longer send inline images by default. Verified e2e.





- WaveSpeedAI native upload declared on `wavespeed-image-edit`, `image-tools-remove-background`


  and `image-tools-layer-decomposition`: `upload` for image → legacy one-step


  `POST /api/v3/media/upload/binary` (multipart `file`) → `data.download_url` (the same URL


  model inputs take; retained 7 days → `ttl: 7d`); create templates prefer `media.uploadId`


  over `media.value`. Newer two-step ticket API (`POST /api/v3/media/uploads` + PUT) exists


  for >100 MB uploads but is not needed for the one-step path. Verified e2e with a fake


  WaveSpeed server, no object storage configured.





- Remote upload cache (`internal/uploadcache`, wired into `host.uploadMedia`): a provider-side


  media id (MiniMax `mm_file://<file_id>`, uploaded file ids, `asset://` ids) is remembered


  per tenant scope so the same local asset is uploaded once per account instead of once per


  generation. Scope = `protocol + endpoint (base URL) + credential fingerprint`, where the


  fingerprint is HMAC-SHA256 of the provider credentials with a random per-home salt


  (`$VIVAT_HOME/remote-salt`, 0600) — raw keys are never written and provider names are not


  part of the identity (renaming/re-pointing a provider does not orphan ids; two provider


  entries sharing an account share the cache; rotating a key changes the fingerprint and


  uploads again, never reusing an id from a previous account). Entries live in


  `$VIVAT_HOME/remote/<scope>.json` as `sha256 → {remoteId, uploadedAt, expiresAt}`;


  `ManifestUpload.ttl` ("7d", "24h", empty = no declared expiry; `Metadata.UploadTTL()` /


  `ParseUploadTTL`) sets the expiry (`minimax-video` declares `7d`). `gen.ResolveMediaRef`


  annotates assets/local files with `Metadata["contentSha256"]` so the cache key is the


  content hash, not a path or data URL. Any cache failure degrades to a plain upload.


  Verified e2e: MiniMax H3 generation twice with one key uploads once and reuses


  `mm_file://…`; after rotating the key it uploads again; switching back hits the first


  scope. ADR 0004.





- MiniMax H3 (`minimax-video`) now declares its native Files API: `upload` for


  image/video/audio → `POST /v1/files/upload` (multipart, `purpose=video_generation_input`,


  `file`), id = `mm_file://<file.file_id>`; the create template's `content[].image_url.url`


  / `video_url.url` / `audio_url.url` prefer `media.uploadId` and fall back to


  `media.value`, so H3 references upload through MiniMax instead of needing a bucket.


  Uploaded files live 7 days (each generation uploads fresh); limits per MiniMax docs


  (image 30 MB, video 50 MB, audio 15 MB). `assets.ExtForMime` names `asset:<id>`


  references with an extension (`asset_x.png`) so extension-validating upload endpoints


  receive a proper filename. Verified e2e with a fake MiniMax server (purpose + multipart


  file + `mm_file://987654321` in the create body, no storage configured).





- Reference media transport, declared per protocol and overridable per provider


  (`internal/protocol/transport.go`, `gen.Run`, `host.uploadMedia`): each media kind


  travels `upload` (protocol declares a native upload — the manifest `upload` block, e.g.


  Files API / asset library — vivat posts the media and the create template references


  `media.uploadId`; no object storage), `url` (protocol `requiresPublicUrl`: inline refs are


  materialized to object storage on demand) or `inline` (data URL in the request).


  `Metadata.UploadKinds()/DefaultMediaTransport(kind)/DefaultMediaTransports()` and


  `ResolveMediaTransport(override, md, kind)`: a provider instance may pin a kind (or all


  via `transport.media`) to `protocol | inline | url | upload` in


  `providers.<id>.transport` — for third-party gateways that lack the upstream Files API;


  forcing `upload` without a declaration errors clearly. `gen.Run` annotates each reference


  with its resolved transport (`Metadata["mediaTransport"]`), materializes only `url`


  references, and `host.uploadMedia` only uploads `upload` references; `Plan` gains


  `mediaTransports` + native-upload notes; `vivat protocol show` lists `uploadKinds` and


  default transports; `vivat gen --dry-run` prints them. Verified end-to-end with


  `seedance-mini1` (image → POST /v1/uploads/images → create `reference_images` gets the


  upload id) without any object storage configured. ADR 0003.





- Object-storage TTL (`internal/materialize` + `vivat storage status|gc`): the local asset


  library is the authority; bucket objects are a disposable cache. New


  `storage.oss.objectTtl` ("24h", "7d", "0" = never; default 7d). The materialized index


  is now version 2 (`{key, uploadedAt}`; legacy timeless entries load and count as


  expired). A fresh entry is reused; an expired one is re-uploaded under the same


  content-addressed key on next use (PUT is idempotent and renews the object) before a


  URL is signed. `vivat storage status [--json]` shows provider/bucket, objectTtl,


  materialized objects with uploadedAt/expiresAt and expired count;


  `vivat storage gc [--dry-run] [--json]` deletes expired objects best-effort (delete


  seam per provider; failures reported and the index entry still dropped — next use


  re-uploads, bucket lifecycle rule on `<pathPrefix>/viv/` is the backstop) and removes


  their index entries. Signed URL TTL (4h, re-signed each call) is unchanged.





- Asset import (`asset add`): `POST /api/assets` accepts `multipart/form-data` (one or


  more file parts — the WebUI uploads browser-picked files this way, since a browser


  never reveals a local path) or JSON `{"path": "/local/file", "mime": "optional"}` for a


  file already on this machine; both stream through `assets.Store.PutReader` (content


  addressed: same bytes → same asset id), sniff MIME via `assets.GuessMime`


  (declared → sniffed → extension), record `source.kind=upload|file` + `source.name`,


  cap at 1 GiB. WebUI Assets page gained a file picker + Upload; CLI gained


  `vivat asset add <file> [--mime T] [--json]`. No direct browser → object storage


  upload: the local daemon is the only upload path.





- On-demand object-storage materialization (`internal/materialize`, wired into


  `gen.Run`): protocols declaring `requiresPublicMediaURLs` (e.g. `agnes-video`) cannot


  take inline data URLs. References that are inline data (local path / `asset:<id>`)


  are uploaded to the configured object storage **only for such requests**, keyed by


  sha256 (`<prefix>/viv/<sha[2]>/<sha><ext>`, immutable), remembered in


  `$VIVAT_HOME/storage/materialized.json` per storage profile (provider|bucket|endpoint)


  so the same bytes are uploaded once; the URL is `publicBaseUrl/<key>` when set,


  otherwise a freshly signed OSS URL. `http(s)` references pass through untouched, and a


  prompt-only request needs no storage. Without `storage.oss` the request fails before


  anything is sent ("protocol … requires public media URLs but object storage is not


  configured"); dry-run works and adds a plan note. Config lives in `config.storage`


  (`vivat config set storage.backend oss` + `storage.oss.{provider,bucket,endpoint,accessKeyId,accessKeySecret,publicBaseUrl,pathPrefix}`).





- MCP results hand the agent references, not bytes: `vivat_timeline` snapshot /


  storyboard / export text blocks now include `path` (absolute blob path), and every


  render result carries a `resource_link` whose `uri` is a `file://` URI to that blob


  (name with extension, mimeType, size, description naming `asset:<id>`). The


  `vivat://assets/<id>` resource is still readable, but `resources/read` now returns


  metadata + path + usage hint as JSON text — the base64 `blob` answer is gone.


  Snapshot/storyboard no longer return `image` blocks either: every tool result is


  text + `resource_link` only, enforced by a single choke point in the MCP server


  (`filterContentBlocks` drops any image/audio/base64 block).





- `vivat serve` auth (`internal/server/auth.go`): every `/api/*` route except


  `/api/health` now needs a bearer token (`Authorization: Bearer`, `X-Vivat-Token`,


  `?token=` or the `vivat_token` cookie the WebUI sets). `vivat serve` reads


  `$VIVAT_HOME/serve-token` (created with 32 random bytes, mode 0600, on first run),


  or `--token` / `VIVAT_SERVE_TOKEN`; `--no-auth` restores the old open behaviour.


  It prints the WebUI URL carrying `?token=…` (the page moves it into a SameSite=Strict


  cookie and cleans the address bar). Guarded separately: non-loopback `Host` headers


  are refused (DNS rebinding), and state-changing requests with a foreign `Origin`


  or `Sec-Fetch-Site` are refused (CSRF). `server.New()` stays unauthenticated for


  tests/embedders; `server.NewWithOptions(Options{Token})` enables the guard.





- WebUI Timeline tab (`/api/timeline/{state,apply,snapshot,storyboard,export}` in


  `internal/server/timeline_api.go` + `internal/webui/index.html`): load a timeline


  path, see the state (tracks / clips / overlays / revision), scrub a time slider and


  snapshot a frame, render a storyboard contact sheet, edit with an ops JSON box


  (`Dry run` shows the diff, `Apply` sends `expected_revision` and gets 409 on a stale


  revision), and export MP4/WebM/MP3 with an inline `<video>`/`<audio>` player. All


  results are stored as assets and served from `/api/assets/<id>/blob`.


  `timeline.Summary()` is now shared by the MCP tool, the CLI and the API.





- MCP export results now carry a `resource_link` block (`uri: vivat://assets/<id>`,


  name with extension, mimeType, size) next to the JSON text block; `initialize`


  advertises `resources`, and `resources/read` resolves `vivat://assets/<id>` to the


  file bytes (base64 blob, with mimeType). SKILL.md notes the resource URI.





- `vivat serve` / `/api/status` report the resolved browser path instead of a


  hard-coded `not-installed`.





- Timeline export (`vivat timeline export <dir> [--container mp4|webm|mp3] [--quality


  low|medium|high|very-high] [--video-bitrate N] [--audio-only] [--out film.mp4]


  [--timeout 10m] [--json]`): renders the whole cut with Craft's export page bundle


  (WebCodecs + muxer, embedded, Apache-2.0 — see NOTICE) in the system Chromium. The page


  talks to a loopback bridge (`/bridge/{job,file,size,range,chunk,progress,finish}`):


  it reads source byte ranges and POSTs muxed chunks at their offsets, which Go writes


  into a temp file with WriteAt; the finished file is stored as a video/audio asset.


  MCP `vivat_timeline` gained `action=export` (container / quality / video_bitrate /


  audio_only).





- Timeline storyboard (`vivat timeline storyboard <dir> [--every 1] [--start 0] [--end D]


  [--columns 4] [--tile-width 320] [--out sheet.png] [--json]`): renders one frame per


  interval through the snapshot compositor and tiles them into a grid PNG (≤36 frames)


  in Go (`image/draw`), stored as an asset.





- MCP tool `vivat_timeline` (core pack, `requires: browser`): actions `state`, `apply`


  (atomic ops batch, `expected_revision` guard, `dry_run` diff), `snapshot` and


  `storyboard`, answering with a JSON text block plus an `image` content block


  (base64). Tool results can now carry rich content (`mcp.ContentHandler`).


  Capability gating (`toolbox.Gate` / `ResolveAvailable`): tools with


  `requires: browser` are dropped from advertising and refused on call when no


  Chromium resolves (CLI `tools ls`, MCP `tools/list`, status, WebUI). New pack


  `timeline`; `core` = generate, tasks, assets, models, timeline; `video-editor` and


  `all` include it too. 





- Fix: `browser.Open` bound the Chromium process to the first caller's context


  (`exec.CommandContext`), so the browser was killed when that render call timed out


  — breaking any multi-frame job (storyboard, repeated snapshots). The process now


  lives until `Session.Close`; the context only bounds the startup wait.





- SKILL.md: timeline commands, the `vivat_timeline` MCP tool and an edit workflow.





- Timeline source is Go-owned TLML (`internal/timeline/tlml.go`): the single source of


  truth is Craft's `index.tlml.html` (`<script type="text/tlml" id="timeline-source">`,


  `timeline-source@1`) — `timeline.json` is gone. Parses `<timeline width height fps


  revision>` / `<track kind name hidden>` / `<clip id src at in for speed opacity freeze


  blend x y scale rotate border-radius flip-x transition crop-x/y/w/h>` with `<keyframe


  at easing x y scale rotate border-radius opacity>`, and `<cue|title|media>` overlays


  with style attributes (font-family, font-size, color, align, bold, stroke-*, …).


  Units: `4s`, `120f` (fps), `25%` ratios, `15deg` angles, `crossfade 0.4s` transitions;


  omitted `at` appends after the previous clip. Unknown elements/attributes are errors;


  known-but-unsupported Craft constructs (markers, masks, takes, audio effects, volume…)


  are reported as warnings. `PrintTLML` writes the document back (round-trips).


  `vivat timeline state|snapshot` accept a timeline directory (auto


  `index.tlml.html`) or the file itself; relative clip sources resolve against its directory.





- Timeline edit ops in Go (`internal/timeline/ops.go`) + `vivat timeline create <dir>` and


  `vivat timeline apply <dir|index.tlml.html> --ops <json|@file> [--expected-revision N]


  [--dry-run] [--json]`: `add_track/remove_track/move_track`, `add_clip/move_clip/


  trim_clip/split_clip/remove_clip/duplicate_clip`, `set_transform/set_opacity/set_speed/


  set_transition/clear_transition`, `add_overlay/update_overlay/remove_overlay`,


  `set_settings` — 1–50 ops per atomic batch (all-or-nothing), revision +1, revision


  conflict guard, unified line diff output, `--dry-run` leaves the file untouched.


  `timeline state` now lists every clip/overlay with its id (for ops), plus capabilities.





- Timeline snapshot (`vivat timeline snapshot <dir|index.tlml.html> --at <s> [--out


  frame.jpg] [--max-edge N] [--json]`): the document is projected to Craft Agents'


  render-clip / overlay format and drawn by Craft's canvas-compositor snapshot page


  bundle (embedded, Apache-2.0 — see NOTICE) running in the headless system Chromium


  through a loopback page server (`/page.html`, `/snapshot-page.js`, `/file`); returns/


  stores the JPEG asset and warnings for undecodable sources.





- Render host (`internal/render`) on top of the browser package: exported


  `browser.Open` / `Session.NewPage` / `Page` (Navigate, Eval, SetViewport,


  WaitReady, WaitFor, WaitFrames, Screenshot) — no Node/Playwright, plain Go +


  gorilla/websocket CDP. `render.Host.RenderHTML` renders a local HTML file or


  inline HTML to PNG/JPEG with viewport control and an optional WaitJS condition;


  CLI: `vivat browser shot <file.html> --out out.png [--width N --height N]


  [--format png|jpeg] [--wait-js EXPR] [--json]`. Tests render a canvas page and


  verify pixel colours + JPEG/WaitJS.





- Light browser pipeline (`internal/browser` + `vivat browser status|path|smoke|install`):


  resolves the **system Chromium** first (Edge on Windows, Chrome on macOS,


  chrome/chromium on Linux) via VIVAT_BROWSER_BIN / config browser.path, then a


  previously installed Chrome for Testing. `browser install` is an opt-in fallback


  (CfT index → download → extract to $VIVAT_HOME/browsers/chrome-<ver>,


  VIVAT_CFT_INDEX_URL / --index-url for mirrors). Headless launch


  (`--headless=new --remote-debugging-port=0`) + minimal Go CDP client


  (gorilla/websocket; no Node/Playwright); `browser smoke` probes WebCodecs on a


  file:// page (secure context) — videoEncoder / audioEncoder / H.264 / AAC /


  OffscreenCanvas. doctor now reports the resolved browser.





- Config & status: `vivat config get|set|path` (dotted keys, unknown keys rejected),


  `vivat status [--json]`, `vivat init [--non-interactive]` (interactive wizard when


  stdin is a TTY).


- Agent onboarding: `vivat skill print|install [--agent claude|codex|cursor|craft|all]`


  (official SKILL.md), `vivat mcp --install claude|cursor|codex` (writes ~/.claude.json,


  ~/.cursor/mcp.json, ~/.codex/config.toml; idempotent).


- Local daemon: `vivat serve [--addr] [--port]` and `vivat ui` (opens browser) serving


  the embedded WebUI (overview/generate/assets/tasks/config) and JSON API:


  /api/health, /api/status, /api/config, /api/providers, /api/models, /api/tools,


  /api/assets (+ /blob), /api/tasks, /api/generate, /api/doctor.





- Tool surface & MCP (P2a): `internal/toolbox` catalog (6 tools, each in one core pack:


  generate/tasks/assets/models/config/doctor), composite packs (`core`, `image-studio`,


  `video-editor`, `all`), `platformPacks` in config (cli/webui=all, mcp=core),


  `vivat tools ls|size|packs [--platform] [--json]` (schema byte budget),


  `vivat mcp [--pack|--toolsets|--tools]` stdio JSON-RPC server (initialize /


  tools/list / tools/call), `vivat mcp --print-config claude|codex|cursor|json`.


  MCP config writes (`vivat_config provider_add/remove`) are gated on


  `tools.allowConfig=true`; `internal/doctor` now shared by CLI and MCP.





- Provider config for agents: `provider add --key-env <VAR>` (key read from an env


  var, never echoed), `--add-model/--remove-model` without re-supplying the key,


  `vivat provider test <id> [--network] [--json]`, `vivat config show [--json]` (redacted).





### P1 — generation closed loop (local)





- Provider config: `vivat provider add|list|show|remove` (BYOK channel: protocol,


  apiKey, baseUrl, models, headers, transport, defaults) stored in `~/.vivat/config.json`.


- Protocol host (`internal/host`): create → poll (backoff) → result; upload step


  support (`MediaUploadAdapter`, `media.uploadId`), independent result endpoints,


  bearer/header/query/basic/anthropic/google-api-key auth; local/private endpoints allowed.


- Generation (`internal/gen`): `vivat gen image|video|audio|transcription` with


  `--ref/--video-ref/--audio-ref` (path | URL | asset:<id>), `--opt ns.key=v`,


  `--extra k=v`, `--dry-run` (plan, masked URL, summarized body), `--json`.


- Model identity: `<provider>/<model>`; bare model names resolve only with a


  capability default, alias, or a single provider; ambiguity is an error listing candidates.


- Local asset store (`internal/assets`): content-addressed blobs + metadata


  (`~/.vivat/assets`), dedupe, provenance (provider/protocol/model/jobId).


- Jobs (`internal/jobs`): JSON records under `~/.vivat/jobs`; `vivat task list|show`.


- Assets CLI: `vivat asset list|show|get <id> [--out]`.


- Tests: httptest end-to-end (`host`, `gen`, `cli`) plus batching for resolve-target.





## 0.1.0-dev (P0 scaffold)





- Repository scaffold: `cmd/vivat`, `internal/cli`, `internal/config`, `internal/version`.


- Vendored from open-ai-canvas (MIT): `internal/protocol` (+ tests, 23 doc embeds),


  `internal/storage` (+ kernel/outbound), `internal/providercatalog` (+ catalog.json),


  `internal/agent/tool`.


- 119 protocol manifests embedded under `internal/manifests/`; test fixtures


  (`plugin-packages/*.yingce-plugin`) generated by `scripts/gen-plugin-fixtures.py`.


- CLI: `vivat version`, `vivat doctor [--json]`, `vivat protocol list|show [--json]`.


- JSON output contract: `{"format":"vivat.cli-*@1", …}` + stable exit codes.


