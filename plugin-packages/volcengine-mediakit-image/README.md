# 火山 AI MediaKit 图像抠图（图像背景移除）

火山引擎 AI MediaKit 的「图像背景移除（智能抠图）」工具，使用 MediaKit API Key（`Authorization: Bearer <API Key>`）同步调用：

- **端点**：`POST https://mediakit.cn-beijing.volces.com/api/v1/tools-sync/remove-image-background`
- **模型 / 工具**：固定为 `remove-image-background`
- **场景**：`general`（通用、动漫/二次元、Logo、非纯色背景物品）、`human`（真人人像）、`product`（商品），可在 human/product 效果不佳时改用 general
- **输出**：透明 PNG（默认）/ WebP；JPEG 无透明（透明区域填黑）；human/product 可加主体描边（`need_contour`）或裁掉多余透明区域（`need_crop_background`）
- **输入**：本地图片走 MediaKit 本地上传（先 `request-media-upload-url` 取 `file_id` 与预签名地址，再 PUT 上传，最终以 `mediakit://file_id` 传入）；公网 http(s) URL 直接使用

计费：AI MediaKit 图像智能编辑「图像背景移除」1.38 元/千次（约 0.00138 元/张，按成功次数计）。

抠出的透明 PNG 保存为 vivat asset 后，可直接作为 timeline 的 media overlay（`src` + `box` + `animation`/`keyframes`）或叠在 motion 组件之上使用。

> 可选插件：默认不启用（`enabled: false`），仅作为在线抠图候选；配置 MediaKit API Key 后可通过 `vivat cutout config engine=online provider=<实例> model=remove-image-background` 或 `vivat image cutout --engine online --provider <实例>` 切换到 MediaKit。

完整接口见 [docs/interface.md](docs/interface.md)。
