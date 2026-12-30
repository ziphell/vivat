package onboard

import (
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/pricing"
)

// Build-time site preset (override with -ldflags -X for regional builds, e.g.
// the CN build preset to the vivat-ai.cn gateway with CNY pricing):
//
//	-X github.com/vivat-ai/vivat/internal/onboard.DefaultSiteID=cn
//	-X github.com/vivat-ai/vivat/internal/onboard.DefaultPortalURL=https://vivat-ai.cn
//	-X github.com/vivat-ai/vivat/internal/onboard.DefaultAPIBaseURL=https://vivat-ai.cn
var (
	DefaultSiteID     = "global"
	DefaultPortalURL  = "https://vivat-ai.com"
	DefaultAPIBaseURL = "https://vivat-ai.com" // same-origin: portal and API share one host
)

// KeyGuide is the provider-agnostic API key onboarding copy shown by connect
// and the local onboarding UI.
type KeyGuide struct {
	URL        string   `json:"url,omitempty"`
	Steps      []string `json:"steps,omitempty"`
	KeyPattern string   `json:"keyPattern,omitempty"`
	Promo      string   `json:"promo,omitempty"`
}

// builtinProviders returns the fixed provider metadata for the curated
// vivat-api gateway. Model lists and prices are deliberately not embedded:
// `vivat connect vivat-api` always fetches the live gateway catalog
// (GET /api/catalog), so a shipped CLI never carries a stale model snapshot.
func currencyLabel(code string) (name, symbol string) {
	if strings.EqualFold(strings.TrimSpace(code), "CNY") {
		return "人民币", "¥"
	}
	return "美元", "$"
}

func builtinProviders() []Provider {
	portal := strings.TrimRight(strings.TrimSpace(DefaultPortalURL), "/")
	api := strings.TrimRight(strings.TrimSpace(DefaultAPIBaseURL), "/")
	if portal == "" {
		portal = DefaultPortalURL
	}
	if api == "" {
		api = DefaultAPIBaseURL
	}
	curName, curSymbol := currencyLabel(pricing.DefaultCurrency)
	return []Provider{{
		ID:        "vivat-api",
		Name:      "vivat API 网关",
		Summary:   "vivat 私有模型网关：文本/图像/视频/语音统一 API Key 与用量账单。",
		Website:   portal,
		BaseURL:   api,
		PortalURL: portal,
		KeyGuide: KeyGuide{
			URL: portal,
			Steps: []string{
				"登录 vivat 平台 " + portal,
				"打开「API Key」页面创建 Key（形如 sk-vm-…）",
				"把 Key 填入本渠道；模型按需勾选，或使用 OpenAI 兼容 Base URL " + api,
			},
			KeyPattern: "^sk-vm-",
			Promo:      fmt.Sprintf("余额以%s计价（1 余额 = %s1）；模型与价格在 vivat connect 时从网关在线目录同步，本地快照后不随线上改价变化。", curName, curSymbol),
		},
		Models: []Model{},
	}}
}
