package gen

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// HappyWan return_last_frame：轮询响应的 output.last_frame_url 会作为图片结果
// 被宿主下载并保存为图片资产（与视频资产一起进入 Result.Assets）。
func TestHappyWanReturnLastFrameSavesImageAsset(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	mp4 := []byte("\x00\x00\x00\x18ftypmp42happywan-out")
	// 生成一张真实可解码的 JPEG，验证尾帧落库时会被 probe 出宽高/格式。
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 120, B: 40, A: 255})
		}
	}
	var jpegBuf bytes.Buffer
	if err := jpeg.Encode(&jpegBuf, img, nil); err != nil {
		t.Fatal(err)
	}
	jpg := jpegBuf.Bytes()
	var mu sync.Mutex
	var createBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/services/aigc/video-generation/video-synthesis":
			_ = json.NewDecoder(r.Body).Decode(&createBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"output":{"task_id":"hw-tail-1","task_status":"PENDING"},"request_id":"req-1"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/tasks/hw-tail-1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"output":{"task_id":"hw-tail-1","task_status":"SUCCEEDED","video_url":"http://` + r.Host + `/files/out.mp4","last_frame_url":"http://` + r.Host + `/files/last.jpg"}}`))
		case r.URL.Path == "/files/out.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(mp4)
		case r.URL.Path == "/files/last.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpg)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"hw": {Protocol: "dashscope-happywan-video", APIKey: "k", BaseURL: srv.URL, Models: []string{"happywan"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	req := Request{
		Capability:   protocol.CapabilityVideo,
		ProviderID:   "hw",
		Model:        "happywan",
		Prompt:       "a cat on a rooftop",
		Duration:     5,
		AspectRatio:  "16:9",
		PollInterval: 10 * time.Millisecond,
		Timeout:      20 * time.Second,
		ProviderOptions: map[string]map[string]any{"dashscope-happywan-video": {
			"return_last_frame": true,
		}},
	}
	res, err := Run(context.Background(), cfg, req)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded {
		t.Fatalf("result = %+v", res)
	}
	mu.Lock()
	params, _ := createBody["parameters"].(map[string]any)
	mu.Unlock()
	if params["return_last_frame"] != true {
		t.Fatalf("create parameters = %#v, want return_last_frame=true", params)
	}

	kinds := map[string]int{}
	for _, a := range res.Assets {
		kinds[a.MediaType]++
	}
	if kinds["video"] != 1 || kinds["image"] != 1 || len(res.Assets) != 2 {
		t.Fatalf("assets = %#v (kinds=%v), want one video and one image", res.Assets, kinds)
	}
	roles := map[string]string{}
	for _, o := range res.Outputs {
		roles[o.MediaType] = o.Role
	}
	if roles["video"] != "main" || roles["image"] != "main" {
		t.Fatalf("outputs = %#v", res.Outputs)
	}
	// 尾帧图片资产落库时已 probe：64x48 jpeg。
	for _, a := range res.Assets {
		if a.MediaType != "image" {
			continue
		}
		if a.Media == nil || a.Media.Width != 64 || a.Media.Height != 48 || a.Media.Codec != "jpeg" || a.Media.Container != "jpeg" || a.Media.AspectRatio <= 1.33 || a.Media.AspectRatio >= 1.34 {
			t.Fatalf("tail frame asset media probe = %#v (asset=%#v)", a.Media, a)
		}
	}
}
