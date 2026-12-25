# 火山 AI MediaKit 图像抠图（图像背景移除）接口字段

- Provider ID：`volcengine-mediakit-remove-image-background`，能力 `image`，`kind: processing`。
- 默认 Base URL：`https://mediakit.cn-beijing.volces.com`
- 鉴权：`Authorization: Bearer <MediaKit API Key>`（配置字段 `apiKey`，AI MediaKit 控制台 API Key 管理页面创建）。
- 上传：`upload.flow = mediakit-upload`、`kinds = [image]`、`ttl = 24h` —— 宿主先 `POST /api/v1/tools-sync/request-media-upload-url`（Bearer API Key，空 JSON `{}`）拿 `result.file_id` / `upload_url` / `method` / `upload_headers`，再按 `method`（PUT）把原始字节上传到 `upload_url`（附带全部 `upload_headers`），把 `mediakit://file_id` 写回 `media.uploadId` 供创建请求引用。
- 创建：`POST /api/v1/tools-sync/remove-image-background`（同步）。
- 响应：`success = true` 时图片地址在 `result.image_url`（有效期 24 小时）；失败时 `success = false` 且 `error.code` / `error.message` / `error.type` 给出原因。

## 统一字段映射

| 统一字段 | 类型 | 必填 | 上游映射 | 说明 |
| --- | --- | --- | --- | --- |
| `model` | string | 是 | 不发送（固定工具） | 固定值 `remove-image-background`（图像背景移除工具）。 |
| `images` | media[] | 是 | `image_url` | 源图片，仅取第 1 张：本地上传后为 `mediakit://file_id`，公网 URL 直接用；png/jpg/jpeg/webp/tiff/bmp/heic，≤10MB，长边 ≤7680、短边 ≤4320。 |
| `providerOptions` | object | 否 | 见下 | 扩展参数，命名空间 `providerOptions.volcengine-mediakit-remove-image-background.*`。 |

## 扩展参数（providerOptions.volcengine-mediakit-remove-image-background.*）

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `scene` | `general` | 抠图场景：`general` 通用 / `human` 人像 / `product` 商品。 |
| `output_format` | `png` | `png`（透明）/ `jpeg`（无透明，透明区填黑）/ `webp`（透明）。 |
| `need_contour` | `false` | 是否为主体加描边，仅 `human` / `product` 生效（`general` 忽略）。 |
| `contour_color` | `#FFFFFF` | 描边颜色（十六进制 RGB），仅 `need_contour=true` 时发送。 |
| `contour_size` | `10` | 描边宽度 px（1～100），仅 `need_contour=true` 时发送。 |
| `need_crop_background` | `false` | 是否把输出裁剪到刚好包裹主体（去掉多余透明边），仅 `human` / `product` 生效。 |
| `queue_id` | 不传 | 可选目标队列 ID（分账用），不传使用默认队列。 |

## 响应映射

- `status`：`success = false` 或 `error` 非空 → `failed`，否则 `succeeded`（同步直接返回结果）。
- `message`：`error.message` / `error.code` / `message`。
- `images`：`result.image_url`（24 小时临时链接，宿主下载并持久化为 image asset）。
- `resultEphemeral`：true；`errorPaths`：`error.code`；`messagePaths`：`error.message`。

## 限制

- 输入格式：`.png`、`.jpg`、`.jpeg`、`.webp`、`.tiff`、`.bmp`、`.heic`；单张 ≤10MB；human/product 输入分辨率长边 ≤7680px、短边 ≤4320px。
- 输出 PNG/WebP 支持透明通道；JPEG 不支持透明。
- 结果 URL 24 小时内有效（宿主会立即下载落库）。

## 用法

```bash
vivat provider add mk-cutout --protocol volcengine-mediakit-image --key-env MEDIAKIT_API_KEY \
  --model remove-image-background
vivat gen image --provider mk-cutout --model remove-image-background --ref ./photo.png --json
vivat gen image --provider mk-cutout --model remove-image-background --ref ./portrait.png \
  --opt volcengine-mediakit-remove-image-background.scene=human --opt volcengine-mediakit-remove-image-background.need_contour=true \
  --opt volcengine-mediakit-remove-image-background.contour_color=#FFFFFF --opt volcengine-mediakit-remove-image-background.need_crop_background=true --json
```

## 兼容边界

- 只接入同步图像背景移除工具；同组的图像擦除修复、智能裁剪、智能扩图、图像基础编辑未接入。
- `image_url` 为 MediaKit 可读取的 `mediakit://` / http(s) URL / `vod://` / `tos://`；本地文件依赖宿主 `mediakit-upload` 上传流程。

<!-- YINGCE_MANIFEST_CONTRACT_START -->
## Manifest 完整接口定义

以下 JSON 与插件包内实际 `manifest.json` 逐字段一致，覆盖插件身份、权限、配置、鉴权、参数、校验、创建、查询、取消、结果下载、响应和 Agent 响应映射。`documentation` 字段的值就是当前完整文档；为避免文档在自身内部无限递归，JSON 中仅用等义占位文本表示正文。

```json
{
  "apiVersion": "yingce.plugin/v2",
  "id": "volcengine-mediakit-image",
  "name": "火山 AI MediaKit 图像抠图",
  "version": "1.0.0",
  "author": "Volcengine / 影策",
  "description": "火山 AI MediaKit 图像背景移除（智能抠图）：general/human/product 场景，输出透明 PNG/WebP，可选描边与裁剪透明背景；MediaKit API Key 鉴权，本地文件两步上传。",
  "enabled": false,
  "permissions": [
    "generation.run",
    "media.read"
  ],
  "configuration": {
    "fields": [
      {
        "name": "apiKey",
        "type": "secret",
        "label": "MediaKit API Key",
        "required": true
      }
    ]
  },
  "documentation": "<当前插件的完整 documentation，由 README.md 与 docs/interface.md 拼接而成；为避免 JSON 递归，此处不重复展开正文。>",
  "contributes": {
    "providers": [
      {
        "id": "volcengine-mediakit-remove-image-background",
        "label": "MediaKit 图像背景移除（智能抠图）",
        "kind": "processing",
        "capabilities": [
          "image"
        ],
        "scopes": [
          "admin.system-channel",
          "user.custom-channel",
          "canvas",
          "creation",
          "agent"
        ],
        "baseUrl": "https://mediakit.cn-beijing.volces.com",
        "requiresPublicMediaUrls": false,
        "referenceInputs": [
          "image"
        ],
        "upload": {
          "kinds": [
            "image"
          ],
          "flow": "mediakit-upload",
          "ttl": "24h"
        },
        "auth": {
          "type": "bearer",
          "field": "apiKey"
        },
        "parameters": [
          {
            "name": "model",
            "type": "string",
            "required": true,
            "values": [
              "remove-image-background"
            ],
            "mapping": "fixed tool (remove-image-background)",
            "description": "固定工具名 remove-image-background（图像背景移除/智能抠图）。"
          },
          {
            "name": "images",
            "type": "media[]",
            "required": true,
            "mapping": "image_url",
            "description": "源图片，仅取第 1 张；本地文件经 mediakit-upload 上传为 mediakit://file_id，公网 URL 直接传。"
          },
          {
            "name": "providerOptions",
            "type": "object",
            "required": false,
            "mapping": "scene / output_format / need_contour / contour_color / contour_size / need_crop_background / queue_id",
            "description": "命名空间 volcengine-mediakit-remove-image-background.*：scene=general|human|product（默认 general）、output_format=png|jpeg|webp（默认 png）、need_contour/contour_color/contour_size/need_crop_background（人像/商品描边与裁边）、queue_id。"
          }
        ],
        "validations": [
          {
            "assert": {
              "$eq": [
                {
                  "$len": {
                    "$ref": "request.images"
                  }
                },
                1
              ]
            },
            "message": "MediaKit 图像背景移除需要且仅需要 1 张源图片（--ref）"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.scene"
                  }
                },
                {
                  "$in": [
                    {
                      "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.scene"
                    },
                    [
                      "general",
                      "human",
                      "product"
                    ]
                  ]
                }
              ]
            },
            "message": "scene 需为 general | human | product"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.output_format"
                  }
                },
                {
                  "$in": [
                    {
                      "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.output_format"
                    },
                    [
                      "png",
                      "jpeg",
                      "webp"
                    ]
                  ]
                }
              ]
            },
            "message": "output_format 需为 png | jpeg | webp"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.contour_size"
                  }
                },
                {
                  "$and": [
                    {
                      "$gte": [
                        {
                          "$toInt": {
                            "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.contour_size"
                          }
                        },
                        1
                      ]
                    },
                    {
                      "$lte": [
                        {
                          "$toInt": {
                            "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.contour_size"
                          }
                        },
                        100
                      ]
                    }
                  ]
                }
              ]
            },
            "message": "contour_size 需为 1～100 的整数（px）"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/api/v1/tools-sync/remove-image-background",
          "contentType": "application/json",
          "body": {
            "image_url": {
              "$first": {
                "$map": {
                  "from": {
                    "$ref": "request.images"
                  },
                  "as": "media",
                  "in": {
                    "$coalesce": [
                      {
                        "$ref": "media.uploadId"
                      },
                      {
                        "$ref": "media.value"
                      }
                    ]
                  }
                }
              }
            },
            "scene": {
              "$coalesce": [
                {
                  "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.scene"
                },
                "general"
              ]
            },
            "output_format": {
              "$coalesce": [
                {
                  "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.output_format"
                },
                "png"
              ]
            },
            "need_contour": {
              "$coalesce": [
                {
                  "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.need_contour"
                },
                false
              ]
            },
            "contour_color": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$eq": [
                      {
                        "$coalesce": [
                          {
                            "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.need_contour"
                          },
                          false
                        ]
                      },
                      true
                    ]
                  },
                  "then": {
                    "$coalesce": [
                      {
                        "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.contour_color"
                      },
                      "#FFFFFF"
                    ]
                  },
                  "else": null
                }
              }
            },
            "contour_size": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$eq": [
                      {
                        "$coalesce": [
                          {
                            "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.need_contour"
                          },
                          false
                        ]
                      },
                      true
                    ]
                  },
                  "then": {
                    "$toInt": {
                      "$coalesce": [
                        {
                          "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.contour_size"
                        },
                        10
                      ]
                    }
                  },
                  "else": null
                }
              }
            },
            "need_crop_background": {
              "$coalesce": [
                {
                  "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.need_crop_background"
                },
                false
              ]
            },
            "queue_id": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.volcengine-mediakit-remove-image-background.queue_id"
              }
            }
          }
        },
        "response": {
          "status": {
            "$switch": {
              "cases": [
                {
                  "when": {
                    "$eq": [
                      {
                        "$ref": "response.success"
                      },
                      false
                    ]
                  },
                  "then": "failed"
                },
                {
                  "when": {
                    "$ref": "response.error"
                  },
                  "then": "failed"
                }
              ],
              "default": "succeeded"
            }
          },
          "message": {
            "$coalesce": [
              {
                "$ref": "response.error.message"
              },
              {
                "$ref": "response.error.code"
              },
              {
                "$ref": "response.message"
              }
            ]
          },
          "images": {
            "$ref": "response.result.image_url"
          },
          "resultEphemeral": true,
          "errorPaths": [
            "error.code"
          ],
          "messagePaths": [
            "error.message"
          ]
        },
        "actions": [
          "cutout"
        ]
      }
    ]
  }
}
```
<!-- YINGCE_MANIFEST_CONTRACT_END -->
