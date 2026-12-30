package host

import (
	"testing"

	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestAPIURLJoining(t *testing.T) {
	cases := []struct {
		name string
		base string
		path string
		want string
	}{
		{"host root + v1 path", "https://api.vivat-ai.com", "/v1/images/generations", "https://api.vivat-ai.com/v1/images/generations"},
		{"host root + tools path", "https://api.vivat-ai.com", "/api/tools/volcengine/asr/tasks", "https://api.vivat-ai.com/api/tools/volcengine/asr/tasks"},
		{"host root + openai unversioned path", "https://api.openai.com", "/chat/completions", "https://api.openai.com/v1/chat/completions"},
		{"host root + api/minimax path", "https://metaso.cn", "/api/minimax/v2/video_generation", "https://metaso.cn/api/minimax/v2/video_generation"},
		{"host root + ollama api path", "http://127.0.0.1:11434", "/api/chat", "http://127.0.0.1:11434/api/chat"},
		{"host root + v4 path", "https://open.bigmodel.cn", "/v4/images/generations", "https://open.bigmodel.cn/v4/images/generations"},
		{"host root + luma path", "https://api.lumalabs.ai", "/dream-machine/v1/generations", "https://api.lumalabs.ai/dream-machine/v1/generations"},
		{"host root + fal model path", "https://queue.fal.run", "/fal-ai/flux", "https://queue.fal.run/fal-ai/flux"},
		{"host root + root path", "https://api.example.com", "/", "https://api.example.com/"},
		{"base v1 + v1 path", "https://api.openai.com/v1", "/v1/chat/completions", "https://api.openai.com/v1/chat/completions"},
		{"base v1 + tools path switches root", "https://api.vivat-ai.com/v1", "/api/tools/volcengine/asr/tasks/query", "https://api.vivat-ai.com/api/tools/volcengine/asr/tasks/query"},
		{"base v1 + v1beta path switches root", "https://api.vivat-ai.com/v1", "/v1beta/models/m:generateContent", "https://api.vivat-ai.com/v1beta/models/m:generateContent"},
		{"base v1 + h3 task path", "https://api.vivat-ai.com/v1", "/v1/h3/tasks/t1", "https://api.vivat-ai.com/v1/h3/tasks/t1"},
		{"base v1 + unversioned path", "https://api.openai.com/v1", "/chat/completions", "https://api.openai.com/v1/chat/completions"},
		{"base api/v1 + v1 path merges", "https://maas-api.zhangyu.com/api/v1", "/v1/chat/completions", "https://maas-api.zhangyu.com/api/v1/chat/completions"},
		{"base api/v1 + same full path", "https://maas-api.zhangyu.com/api/v1", "/api/v1/chat/completions", "https://maas-api.zhangyu.com/api/v1/chat/completions"},
		{"base api/v1 + api/v2 switches version", "https://host.example/api/v1", "/api/v2/query/video_generation/t1", "https://host.example/api/v2/query/video_generation/t1"},
		{"base api/v1 + api/minimax switches root", "https://host.example/api/v1", "/api/minimax/v2/video_generation", "https://host.example/api/minimax/v2/video_generation"},
		{"base v1 + api/v1 switches root", "https://host.example/v1", "/api/v1/chat/completions", "https://host.example/api/v1/chat/completions"},
		{"base custom prefix + v1 path", "https://open.bigmodel.cn/api/paas", "/v1/chat/completions", "https://open.bigmodel.cn/api/paas/v1/chat/completions"},
		{"base custom prefix + v4 path", "https://open.bigmodel.cn/api/paas", "/v4/videos/generations", "https://open.bigmodel.cn/api/paas/v4/videos/generations"},
		{"base custom prefix + version suffix", "https://open.bigmodel.cn/api/paas/v4", "/v4/async-result/t1", "https://open.bigmodel.cn/api/paas/v4/async-result/t1"},
		{"base custom prefix + switch version", "https://open.bigmodel.cn/api/paas/v4", "/v1/chat/completions", "https://open.bigmodel.cn/api/paas/v1/chat/completions"},
		{"base gateway + unversioned openai path", "https://tokendance.space/gateway", "/chat/completions", "https://tokendance.space/gateway/v1/chat/completions"},
		{"base api prefix + v1 path", "https://ark.cn-beijing.volces.com/api", "/v1/chat/completions", "https://ark.cn-beijing.volces.com/api/v1/chat/completions"},
		{"trailing slash base", "https://api.vivat-ai.com/", "/v1/videos", "https://api.vivat-ai.com/v1/videos"},
		{"absolute path returned", "https://api.vivat-ai.com", "https://cdn.example/x.mp4", "https://cdn.example/x.mp4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := apiURL(tc.base, tc.path); got != tc.want {
				t.Fatalf("apiURL(%q, %q) = %q, want %q", tc.base, tc.path, got, tc.want)
			}
		})
	}
}

func TestRequestURLPollAndResultShareBaseJoining(t *testing.T) {
	for _, specPath := range []string{"/v1/videos", "/v1/videos/t1", "/v1/h3/tasks/t1", "/api/tools/volcengine/asr/tasks/query"} {
		spec := protocol.RequestSpec{Method: "GET", Path: specPath}
		got, err := requestURL("https://api.vivat-ai.com/v1", spec)
		if err != nil {
			t.Fatalf("requestURL(%q): %v", specPath, err)
		}
		want := apiURL("https://api.vivat-ai.com/v1", specPath)
		if got != want {
			t.Fatalf("requestURL(%q) = %q, want %q", specPath, got, want)
		}
	}
	if got, err := requestURL("https://api.vivat-ai.com/v1", protocol.RequestSpec{Method: "GET", Path: "/v1/videos/t1", Query: map[string][]string{"a": {"1"}}}); err != nil || got != "https://api.vivat-ai.com/v1/videos/t1?a=1" {
		t.Fatalf("query requestURL = %q err=%v", got, err)
	}
}
