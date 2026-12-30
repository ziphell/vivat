package onboard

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
func builtinProviders() []Provider {
	const (
		portal = "https://vivat-ai.com"
		api    = "https://api.vivat-ai.com"
	)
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
				"登录 vivat 平台 https://vivat-ai.com",
				"打开「API Key」页面创建 Key（形如 sk-vm-…）",
				"把 Key 填入本渠道；模型按需勾选，或使用 OpenAI 兼容 Base URL https://api.vivat-ai.com",
			},
			KeyPattern: "^sk-vm-",
			Promo:      "余额以美元计价（1 余额 = $1）；模型与价格在 vivat connect 时从网关在线目录同步，本地快照后不随线上改价变化。",
		},
		Models: []Model{},
	}}
}
