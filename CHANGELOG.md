## Unreleased

- **健壮性加固（低风险）**：`vivat video`/MCP `vivat_video` 的 `--out`/`out` 文件复制由整文件读入内存改为流式 `io.Copy`（大视频不再有整文件 OOM 风险，失败时清理半成品）；`indexbg`（`embed.autoIndex` 后台触发）加单飞检查：已有 running 的 index 任务时不再重复 spawn helper，避免连续 gen/asset add 堆积多个等待锁的进程；`vivat video` 用法文案更新为 scratch/`--out`/`--save`。验证：`go test -race ./internal/vindex ./internal/jobs ./internal/indexbg` 通过（watcher/进度回调/缓存/锁无数据竞争），`go vet ./...` 与全量 `go test ./...` 通过。

- **索引任务取消体验小优化（保持协作式，不做侵入式抢占）**：`vindex.RunJob` 增加 500ms 轻量任务状态 watcher（`jobs.Load`），发现任务被 `vivat task cancel`/WebUI 标记 canceled 时立即 cancel Sync context —— 不再只等批间进度回调：进行中的 embedding 请求可随 ctx 取消返回，`--videos` 抽帧阶段（`recording.Frames`/`TimelineFrames` 的 capture 增加 ctx.Err 检查）也能及时停止，索引锁更快释放；取消时把已完成的 `stats` 以 `{status:"canceled", canceled:true, partial:true, ...}` 写入任务 Result（状态保持 canceled），`vivat task show` 能看到取消前已提交多少记录。仍是协作式：不 kill 进程、不回滚已落盘批次、渲染页内部当前调用可能自然收尾。测试：在途批次被 watcher 打断（<3s 返回 ErrJobCanceled）与 partial stats 断言；全量 test 绿。

- **agent 工具面断链审计修复**：① `vivat_task`（MCP）真正支持 export 任务：`action=list` 按 `kind` 合并 `exportjob.AsTasks()`（all/generate/index/export 正确过滤并按时间排序），`show`/`wait`/`cancel` 对 `exp-…` 任务回退 exportjob store，`resume` 对 export 任务给出明确不可恢复错误（此前只有 CLI 支持 export 任务）。② `vivat_video` MCP 补齐 `out` 参数（工具描述已宣称但 schema/handler 缺失）：单文件动作写文件并返回 `out`/`path`，split 把分段写到目录并返回 `outFiles`；toolbox video schema 加 `out`。③ `vivat_project` export schema 补 `save`（`out` 时默认只写文件，save=true 同时入资产库），与 handler/MCP 对齐。④ `vivat_asset` 新增 `action=delete`（MCP）与 CLI `vivat asset delete|rm <id>`：删除资产并 `vindex.PruneAsset` 同步裁剪向量记录，返回 `indexRecordsRemoved`；toolbox asset action enum/描述、policy（delete=write 需审批）、vivat_asset 描述中 autoIndex 表述与 kind 列表（含 video/audio）同步。⑤ `vivat_models` install/remove 在 toolbox policy 中标记为 write（需审批），避免只读分类绕过审批；CLI asset 用法文案补齐 search 新参数与 delete。测试：MCP task export（list/show/wait/resume）、CLI/MCP asset delete，全量 test 绿。

- **收尾轮：转写溯源、autoIndex 扩展、本地模型管理**：① **transcript 索引记录指向源媒体**：`protocol.MediaAssetIDKey`（`assetId`）由 `gen.ResolveMediaRef` 写入 asset 引用的 metadata，`jobs.Job.InputAssets` 记录请求中的库资产（图片/视频/音频/字幕），`vindex.Collect` 对转写作业优先用 `InputAssets[0]`（存在时）而不是 `job.Assets[0]`（文本/SRT 产物），回退保持兼容；WebUI 语义结果中 `transcript` 命中点击也会打开源音视频并把播放器 seek 到 `atSec`。② **autoIndex 覆盖**：新增 `internal/indexbg`（`Enabled`/`TriggerIfEnabled`，默认关；开启 `embed.autoIndex` 且模型+运行时已安装时以 detached `vivat embed index --json` 后台同步）；`gen.completeOutcome`/`runLocalTranscription`（`NoAssets`/失败/无产物不触发）与 CLI `vivat asset add` 接入，加上既有 HTTP 上传 hook；embed status/install 文案更新为 HTTP uploads + CLI gen + asset add。③ **本地模型管理**：MCP `vivat_models` 新增 `action=install|remove` + `target=asr|embed|cutout` + `id`（下载/移除本地模型；embed 安装提示索引仍需显式建立），默认 list 继续带 `localModels`；WebUI 设置新增「本地模型」分区（三目标模型列表、installed/bytes、安装/移除按钮，经 `/api/tool/vivat_models` 调用）。测试：vindex 转写 hit 指向 audio 资产、gen refs `assetId` metadata、indexbg 默认/缺模型 gating、MCP models actions；全量 test 绿。

- **搜索质量/帧检索/模型可视再补一轮**：① **搜索选项**：`SearchOptions` 新增 `MinScore`（过滤低分命中）与 `Hybrid`（融合 `assets.Store.Search` 关键词结果：命中关键词的向量 hit 加 0.15 分并标 `keyword`，仅关键词命中的资产以 `keyword:<assetId>` 追加并按其 kind 过滤）；CLI `vivat asset search --min-score 0-1 --hybrid`、HTTP `/api/assets/search?min_score=&hybrid=1`、MCP `vivat_asset action=search min_score/hybrid`；`Hit` 新增 `keyword` 字段。新增进程内索引缓存（`vindex/cache.go`，按文件 size+mtime 失效，供 Search/Inspect 复用，写入路径仍直接加载）→ 长驻服务/状态轮询不必每次重读整份向量文件。② **视频帧抽样控制**：`embed index --video <asset|name>`（可重复，隐含 `--videos` 且强制重采样指定视频）与 `--video-sampling timeline|changes|auto`（changes=按运动选帧）；MCP `vivat_asset action=index` 增 `video_refs`/`video_sampling`；toolbox/skill 同步。③ **WebUI**：语义搜索新增 kind 筛选 chips（全部/图像/视频帧/提示词/文本/转写 → 请求带 `kind=`），命中 `keyword` 标记显示「关键词」；帧命中 tile 显示真实帧缩略图，点击后打开视频资产抽屉并把播放器 seek 到 `atSec`（`MediaPreview` 新增 `startAt`）；`HIT_KIND` 补 video/audio/视频帧/提示词 i18n。④ **本地模型可见性**：MCP `vivat_models` 返回 `localModels`（asr/embed/cutout 各模型 id/installed/bytes），toolbox 描述同步。测试：vindex hybrid/min_score/缓存失效/采样参数更新、CLI 参数校验；全量 test 绿。

- **索引并发锁 / 可选自动索引 / 状态与预览补齐**：① **向量索引跨进程锁**：新增 `internal/vindex/lock.go`（`$VIVAT_HOME/vectors/.assets.idx.lock`，flock）；`Sync` 全程持锁（并发 `embed index` 排队而不是互相覆盖），`PruneAsset`/`PruneAll` 短暂等锁并在忙时返回 `ErrIndexBusy`（服务端 DELETE 响应带 `indexError`，资产删除仍成功）。② **可选自动索引（默认关）**：`config.embed.autoIndex`（`vivat config set embed.autoIndex true`）开启后 HTTP 服务在 `/api/assets` 上传成功后启动索引同步（`maybeAutoIndexOnUpload`）；默认仍完全显式；`vivat embed status`/`--json` 显示 `auto-index: on|off` 与 `autoIndex` 字段。③ **管理面**：`vivat status` 的 `resources.caches.index` 增加 `exists/records/pending/orphaned`，文本 resources 行附 `· index N records (pending P)`；`vivat doctor` 新增 `embedding` 检查（模型/运行时/索引状态与 pending/orphaned 提示，未安装不报错）；`vivat embed remove` 保留旧索引并提示需重装/`embed index --force` 重建（JSON `indexKept`/`note`）。④ **视频帧命中可视**：新增 `GET /api/assets/<id>/frame?at=<sec>&max_edge=<px>`（图片资产直接回图，视频资产经 `recording.Frames` 抽草稿帧回 JPEG/PNG，不落资产库；参数校验 400）；WebUI 语义搜索结果中 `kind=frame` 命中直接以该帧缩略图展示；skill 说明如何从 frame hit 取帧。测试：vindex 锁等待/PruneAsset busy、server frame endpoint（图片/非媒体/负 at）、全量 go test ./... 绿。

- **语义检索闭环补齐**：① **以图搜图**：`vindex.SearchByImage`（asset:<id> 或本地路径 → 与索引向量最近邻），CLI `vivat asset search --image <ref>` / `vivat embed search --image`，HTTP `GET /api/assets/search?image=<ref>`（坏引用/缺失资产 400 `ErrBadReference`），MCP `vivat_asset action=search image=<ref>`，WebUI 资产详情抽屉新增「找相似」按钮（进入语义模式显示 `相似：<id> ×`，输入文字自动切回文本搜索）。② **索引生命周期**：`vindex.Info` 新增 `pending`/`orphaned`（`Inspect` 对比当前库与索引；`embed status`/`GET /api/embed/index` 显示待索引/失效数量；WebUI 按钮显示 `（待 N）`/`（清理 N）`）；`vindex.PruneAsset(home, assetID)` 在 `DELETE /api/assets/<id>` 时同步删除指向/派生自该资产的向量记录（含视频帧记录），响应带 `indexRecordsRemoved`；`Search` 跳过底层资产已缺失的 ghost hits 并重排 rank；索引不再收录无资产的内部证据转写任务（understand 的 `NoAssets` 转写作业不进 transcript 记录）；普通 `embed index`（不带 `--videos`）不再误删已有视频帧记录（父视频资产仍存在时保留，父视频被删后随同步清理）。③ **索引任务可取消**：`vindex.RunJob` 在进度回调检测到任务记录已被 `vivat task cancel`/WebUI 标记 canceled 时取消 Sync context，并在批次之间检查 `ctx.Err()`，返回 `jobs.ErrJobCanceled`；`vivat task list --kind` 新增 `index`（`generate` 只列生成任务），MCP `vivat_task action=list` 支持 `kind`，进度百分比对 index 任务同样显示。测试：vindex（pending/orphaned、PruneAsset、ghost 过滤、SearchByImage、取消停批、证据转写跳过）、server（删除资产裁剪索引、坏 image 引用 400）、MCP/cli 更新；skill/README/toolbox 同步。

- **嵌入索引默认不自动建立（显式开启）**：`POST /api/assets` 上传（multipart 与 JSON path 两条路径）不再自动 `startEmbedIndexJob`；`vivat embed install` 只下载模型/运行时，不建索引；生成/asset add 同样不索引。索引只由用户/agent 显式触发：`vivat embed index [--videos]`、MCP `vivat_asset action=index`、`POST /api/embed/index`，以及 WebUI Library 工具栏新增的「建立嵌入索引 / 更新嵌入索引 (n) / 建立索引中…」按钮（`GET /api/embed/index` 显示 available/running/records，模型未安装时 409 提示 `vivat embed install`，建立中轮询任务状态）。`vivat embed install`/`embed --help` 明确说明默认不索引；toolbox `vivat_asset`、`vivat skill`（Semantic index is explicit）、ADR 0012 规则 6 同步。新增服务端测试：上传不产生 index 任务、`/api/embed/index` GET/POST 显式行为。

- **任务 / 资源 / 资产三维度模型（ADR 0013）**：显式区分三个维度，人和 agent 使用同一套词汇与管理入口：**任务 task** = 一次执行记录（`job_…`/`exp-…`，`vivat task list|show|wait|resume|cancel|prune`；只含状态/进度/费用/输入输出引用，**不拥有文件**，清理任务不影响资产）；**资源 resource** = 可复用的输入/环境/中间物（项目与时间线、draft.json 草稿、本地模型/运行时、provider/插件/配置、草稿 `$VIVAT_HOME/tmp`、缓存 prepared/vectors/threads、用户本地文件），由各自命令/路径管理，不进 Library；**资产 asset** = 明确保留的作品与引用（`asset_<id>`/`asset:<id>`，Library/语义索引/可上传，只能通过显式创作/导入/`--save` 进入）。`vivat status --json` 新增 `resources` 汇总（projects/timelines、本地模型安装数、scratch 运行数与大小、prepared/vectors 缓存）；`vivat storage status` 增加 `local.dimensions` 分组（assets/tasks/resources）并把文本输出按三维度分行；CLI 帮助新增 Dimensions 说明并修正 image/video/task/asset 描述；`vivat skill` 增加三维度规则；新增 `docs/decisions/0013-tasks-resources-assets.md`。

- **派生工具的产物也不再自动进资产库：默认草稿 / `--out` 文件，`--save` 才入库**：在上一条基础上继续收紧入口。
  - `videoops`/`vivat video`（trim/split/compress/crop/mute/extract-audio）：新增 `Engine.Save`/`RenderOptions.Save`，默认把结果写到 `$VIVAT_HOME/tmp/video-*/` 草稿文件并返回 `path`（`scratch:true`、无 `asset`），`--out` 只写该文件，`--save`（MCP `save:true`）才存资产（`Result`/`RemuxResult` JSON 草稿时省略 `asset`）；`recording.Mute`/`MuteOptions`、`renderhost` mute/remux 同步透传 `Save`。
  - `imageops.Apply`（resize/thumbnail/crop/rotate/convert）与 `matting` 抠图（本地+在线，在线走 `gen.Request.NoAssets` + `OutputDir` 草稿下载再落最终目的地）：新增 `Save`/`OutPath`，默认草稿文件，`--out` 只写文件（CLI/MCP cutout 不再手动二次拷贝），`--save`/`save:true` 才入库；`vivat gen` 新增 `Result.Files`/`Request.OutputDir` 支持 `NoAssets` 时把下载媒体写入草稿目录。
  - `timeline export` / `project export`：`--out` 改为只写文件（不再同时入库），新增 `--save` 在 `--out` 时也存资产；无 `--out` 仍按导出产物入库；`--no-save` 保持兼容；MCP `vivat_project export` 加 `save`。
  - `vivat recording audio|mute` 旧别名与 MCP `vivat_recording` 的 audio/mute 同样默认草稿、`--save`/`save:true` 入库。`gen` 生成输出、`asset add`/上传、`draft add <file>` 仍为显式作品/导入入口。toolbox/skill/ADR 0012 与测试同步（新增草稿默认断言；videoops/imageops/mcp 测试改为显式 `Save`）。

- **文件组织原则落地：资产库只收明确保留的作品/引用，草稿、缓存与用户文件各归其位（ADR 0012）**：新增 `internal/config/scratch.go`（`ScratchRoot`/`NewScratchDir`/`ScratchDir`，统一 `$VIVAT_TMP`/`$VIVAT_HOME/tmp` 草稿根）与 ADR `docs/decisions/0012-file-organization-and-the-asset-library.md`。
  - `recording`：`FramesOptions`/`SheetOptions`/`AudioOptions`/`RemuxOptions` 改为显式 `Save` 开关（默认写草稿文件，`Frame`/`SheetResult`/`AudioResult`/`RemuxResult` JSON 草稿模式省略 `asset` 并带 `path`）；`recording frames`/`sheet` CLI 与 MCP 默认草稿（`--save`/`save:true` 才入库，sheet 文本与 JSON 标记 `scratch`/`saved`），`recording audio`/`mute` 与 `vivat video trim/split/compress/crop/mute/extract-audio` 等显式变换命令继续把产物存入资产库（`videoops`/`renderhost`/MCP 对应路径显式 `Save:true`）；`TimelineFrames` 同样默认草稿；`sampling=changes` 签名改读草稿帧文件（不再依赖资产库）。
  - `understand`：证据（抽帧、提取音频、原生视频 remux 裁剪、内部转写文本/SRT）全部写入 prepared 缓存 `$VIVAT_HOME/threads/prepared/<key>.d/`，`preparedFrame` 记 `file`/`mime`（兼容旧 `assetId`），`gen.Request.NoAssets` 让内部转写只把文本/转写结果留在 `Result` 与 job 记录而不写资产；`seedPreparedVersion` 升到 4；`Result.Frames`/`ExtractedAudio` 带缓存路径而非资产（资产型输入仍引用原资产）。`ask` 的本地图片附件改为按绝对路径引用，不再复制进资产库（`gen`/`understand` 的本地输入本来即按路径/数据 URL 处理，不写库）。
  - 预览类渲染默认不入库：`timeline snapshot`/`storyboard`/`motion test` 默认草稿文件并返回 `path`/`scratch:true`（`--save` 入库，保留 `--no-save` 兼容）；MCP `vivat_timeline` snapshot/storyboard 默认草稿 + `save` 参数，resource_link 指向草稿文件；WebUI/HTTP `/api/timeline/snapshot|storyboard` 改为内联 `dataUrl` 不再写 `render` 资产（WebUI 直接显示预览）；`asr` 内部抽音轨走草稿不写库。`timeline export`、`gen` 输出、`vivat asset add`/上传、视频/图像变换输出仍按“显式作品”入库（`--no-save`/`--out` 可只写文件）。
  - 同步更新 `vivat skill` 文件组织说明、toolbox 描述/参数（recording save、timeline save、understand 输出说明）、`vivat_tool` 描述与测试。

- **`recording frames` 默认改写草稿/临时目录，不再自动进资产库**：`vivat recording frames` / MCP `vivat_recording action=frames` 默认把抽出的帧写成 `$VIVAT_HOME/tmp/frames-*/frame-*.jpg`（可 `--out <dir>` 指定目录）——只是草稿文件，不进资产库、不进 Library、也不被语义索引；需要入库时加 `--save`（MCP `save: true`），帧资产带来源信息 `source.parent`（源视频资产 id）与 `source.atSec`（时间点），可用 `vivat asset add <file>` 把单个草稿帧再提升为资产；`recording.Frames` 新增 `NoSave`/`OutDir`（`understand` 等内部调用方行为不变），`Frame` 在草稿模式下 JSON 省略 `asset`。
- **语义索引新增视频帧记录（`kind: frame`）+ `embed index --videos`**：抽帧走草稿目录（临时文件，嵌入后清理，**不写入资产库**），索引记录 `id=frame:<视频资产id>:<毫秒>`、`assetId/parent=视频资产id`、`atSec=时间点`、`text="<视频名> @12.5s"`；搜索命中直接指向视频资产 + 时间点（`vivat asset search <query> --kind frame`，WebUI 语义搜索显示「视频帧」）；`--save` 保存的帧资产被索引时也归为 `frame`（不再作为普通 image 记录）；`vivat embed index` 新增 `--videos [--video-frames N] [--video-max-edge N]`，MCP `vivat_asset action=index` 新增 `videos`；`vivat embed index --kinds`/搜索/`vivat_asset` 描述与 `vivat skill` 同步。

- **本地抠图新增描边与裁剪透明边（对齐 MediaKit 同款能力）**：`matting.Options` 新增 `Contour`/`ContourColor`/`ContourSize`/`CropBackground`；本地引擎 Go 后处理（`internal/matting/effects.go`）：按 alpha 轮廓做距离场描边（默认 `#FFFFFF`、10px，范围 1–100px）、`CropBackground` 按 alpha 包围盒紧裁；CLI `vivat image cutout --contour [--contour-color #FFFFFF] [--contour-size 10] --crop-background`，MCP `vivat_image action=cutout` 增加 `contour`/`contour_color`/`contour_size`/`crop_background`，renderhost `cutout_local` 请求透传；在线引擎不支持描边/裁剪时返回明确错误；`vivat skill`/toolbox 描述同步。测试：`effects_test.go`（默认值/颜色校验/描边/裁剪/组合/在线拒绝）+ renderhost 请求字段断言；实测对 product 抠图加描边+裁剪输出 625×634、白色描边干净。
- **恢复 AI MediaKit 图像抠图插件为可选项**：把 `volcengine-mediakit-image` 加回，但只保留抠图 provider `volcengine-mediakit-remove-image-background`（不恢复 erase/smart-crop/expand 三个重复图像工具），manifest 标记 `enabled: false` 并声明 `actions: ["cutout"]`，保留 `mediakit-upload` 本地两步上传、`scene`/`output_format`/`need_contour`/`need_crop_background` 等选项；重新生成 `plugin-packages/volcengine-mediakit-image.yingce-plugin`（含 README/docs/interface contract）。用户可按需切换：`vivat provider add mk-cutout --protocol volcengine-mediakit-remove-image-background --key-env MEDIAKIT_API_KEY --model remove-image-background`，再 `vivat image cutout <ref> --engine online --provider mk-cutout --model remove-image-background` 或 `vivat cutout config engine=online provider=mk-cutout model=remove-image-background`；默认本地 BiRefNet mix 路径不变。测试：`internal/gen/action_test.go` 更新（cutout action providers 含 MediaKit provider、显式配置可解析）；`protocol/manifests/gen/skill/toolbox/mcp` 测试通过；实测真实 API Key 在线抠图与 config 切换成功。

- **Seed Audio 1.5 水印接上**：`volcengine-ark-audio`、`volcengine-ark-audio-separate`、`volcengine-ark-video-dubbing` 与 TokenDance 网关的 `tokendance-seed-audio-1-5` / `tokendance-seed-audio-separate` / `tokendance-video-dubbing` 六个协议 manifest 的请求体 `watermark` 不再写死 false，改为映射顶层 `request.watermark`：CLI `--watermark`（MCP `watermark: true`，默认关）现在对这些任务生效（音频结尾加节奏标识），manifest 文档/契约快照与 `seed-audio-1-5` / `seed-audio-separate` / `seed-audio-dubbing` 三个 skill 同步说明；新增 `internal/gen/seed_audio_watermark_test.go`（六个 provider × watermark false/true 请求体断言）。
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





- 内置 Seedream 5.5 协议（`volcengine-ark-image` / `tokendance-ark-image`）的 `size` 映射现在按 `--resolution` 选择 1K/1.5K/2K 像素表（各比例对应官方档位像素，如 3:4 → 1k `864x1152` / 1.5k `1344x1792` / 2k `1776x2368`）；仅当未传 resolution 时默认 2K；显式像素 `1024x1024` 仍然原样透传；空/auto 比例输出档位字符串（`1k`/`1.5k`/`2k`）。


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


- MP3 data URI 头兼容（仅 SeedAudio 系列）：manifest 请求投影（`request.audios` 的 `value`/`dataUrl`/`source.value` 以及自动合成的 `extra.audioSlots[].uri`）对 Seed Audio 协议（`*seed-audio*`、`volcengine-ark-audio` / `-audio-separate` / `-video-dubbing`）把 `data:audio/mpeg;...` 改写为 `data:audio/mp3;...`——TokenDance/Ark 实测 `audio/mp3` 通过、`audio/mpeg` 返回 400 `UnsupportedAudioFormat (supported audio subtypes: wav, mp3)`；其它协议仍用标准 `audio/mpeg`，内部资产 MIME 也保持 IANA `audio/mpeg`；`manifestTextMediaFormat` 兼容 `audio/mp3`。


- ASR multipart 跟随真实输入：`openai-transcription` / `minimax-transcription` / `whisper-cpp-transcription` / `tokendance-deepseek-asr` 的文件名与 Content-Type 改取 `request.audios.0.name/mimeType`（缺失时回退 `audio.wav` / `audio/wav`），不再把 mp3 标成 `audio.wav`/`audio/wav`；URL 媒体引用（`--audio-ref https://…/x.mp3`）也会从路径扩展名推断 `Name`/`MIMEType`。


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


- TokenDance 词元跳动网关协议插件 `tokendance`（27 providers）：OpenAI Chat Completions /


  Responses、Anthropic Messages、Google GenerateContent、OpenAI Images、Ark Seedream、


  DashScope Qwen Image、Seedance 视频任务、MiniMax 视频 / TTS、Kling 文生/图生视频、Seed Audio


  1.0 / 1.5 / 音频分轨 / 视频翻配、Seed TTS 2.0/3.0、DeepSeek/Kling TTS、Qwen/Qwen3/DeepSeek


  ASR（仅 HTTP，不含 WebSocket）、音潮歌曲生成/扩写/纯音乐/歌词生成（`yinchao:song`、


  `yinchao:lyric-generate`）。统一网关 `https://tokendance.space/gateway`，各原生协议带对应


  路径前缀（`/ark`、`/minimax`、`/kling`、`/alibaba`、`/deepseek`）。同步更新 plugin-packages


  夹具；流式 JSON 音频解析把 `code=20000000` 视为正常结束帧。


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


