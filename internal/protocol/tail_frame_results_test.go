package protocol

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// 视频尾帧图返回：metaso-h3 的 generate_tail_frame、HappyWan 的 return_last_frame，
// 以及 vivat-api H3 v2（网关 last_frame_url 或 metaso 签名 URL 派生）。
func TestVideoTailFrameImageResults(t *testing.T) {
	loadVivat := func(t *testing.T) map[string]Adapter {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "manifests", "vivat-api", "manifest.json"))
		if err != nil {
			t.Fatal(err)
		}
		adapters, err := LoadInstalledProviders(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		byID := map[string]Adapter{}
		for _, a := range adapters {
			byID[a.Metadata().ID] = a
		}
		return byID
	}
	vivat := loadVivat(t)

	// HappyWan 百炼兼容：output.last_frame_url → images（临时图片资产）
	happyCases := []struct {
		name    string
		adapter Adapter
	}{
		{"dashscope-happywan-video", officialPackageAdapter(t, "dashscope-happywan-video.yingce-plugin", "dashscope-happywan-video")},
		{"vivat-api-dashscope-happywan-video", vivat["vivat-api-dashscope-happywan-video"]},
	}
	for _, c := range happyCases {
		t.Run(c.name, func(t *testing.T) {
			if c.adapter == nil {
				t.Fatal("adapter missing")
			}
			res, err := c.adapter.ParsePoll(context.Background(), PollContext{TaskID: "hw-1"}, []byte(`{"output":{"task_id":"hw-1","task_status":"SUCCEEDED","video_url":"https://cdn.example/hw.mp4","last_frame_url":"https://cdn.example/hw-last.jpg"},"usage":{"video_count":1}}`))
			if err != nil {
				t.Fatal(err)
			}
			if res.Status != StatusSucceeded || res.Result == nil || len(res.Result.Videos) != 1 || len(res.Result.Images) != 1 {
				t.Fatalf("res = %#v", res)
			}
			if res.Result.Videos[0].URL != "https://cdn.example/hw.mp4" || res.Result.Images[0].URL != "https://cdn.example/hw-last.jpg" {
				t.Fatalf("media = %#v", res.Result)
			}
			if !res.Result.Videos[0].Ephemeral || !res.Result.Images[0].Ephemeral {
				t.Fatalf("ephemeral flags = videos:%v images:%v", res.Result.Videos[0].Ephemeral, res.Result.Images[0].Ephemeral)
			}
			// 未请求尾帧时没有 last_frame_url，不应产生图片结果。
			noFrame, err := c.adapter.ParsePoll(context.Background(), PollContext{TaskID: "hw-2"}, []byte(`{"output":{"task_id":"hw-2","task_status":"SUCCEEDED","video_url":"https://cdn.example/hw2.mp4"}}`))
			if err != nil {
				t.Fatal(err)
			}
			if noFrame.Result == nil || len(noFrame.Result.Videos) != 1 || len(noFrame.Result.Images) != 0 {
				t.Fatalf("no frame result = %#v", noFrame.Result)
			}
		})
	}

	// metaso-h3：task.content.url 签名 URL 派生 /last-frame（仅 generate_tail_frame=true）
	metaso := officialPackageAdapter(t, "metaso-h3.yingce-plugin", "metaso-h3")
	t.Run("metaso-h3", func(t *testing.T) {
		const videoURL = "https://metaso.cn/api/minimax/v2/video_generation/mt-1/content?expires=123&signature=sig"
		const frameURL = "https://metaso.cn/api/minimax/v2/video_generation/mt-1/last-frame?expires=123&signature=sig"
		payload := []byte(`{"task":{"id":"mt-1","status":"succeeded","content":{"url":"` + videoURL + `"}}}`)
		ctx := PollContext{TaskID: "mt-1", Request: GenerationRequest{ProviderOptions: map[string]map[string]any{"metaso-h3": {"generate_tail_frame": true}}}}
		res, err := metaso.ParsePoll(context.Background(), ctx, payload)
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != StatusSucceeded || res.Result == nil || len(res.Result.Videos) != 1 || len(res.Result.Images) != 1 {
			t.Fatalf("metaso res = %#v", res)
		}
		if res.Result.Videos[0].URL != videoURL || res.Result.Images[0].URL != frameURL || !res.Result.Images[0].Ephemeral {
			t.Fatalf("metaso media = %#v", res.Result)
		}
		// 未开启 generate_tail_frame：不派生尾帧图片。
		res, err = metaso.ParsePoll(context.Background(), PollContext{TaskID: "mt-1"}, payload)
		if err != nil {
			t.Fatal(err)
		}
		if res.Result == nil || len(res.Result.Videos) != 1 || len(res.Result.Images) != 0 {
			t.Fatalf("metaso without tail frame = %#v", res.Result)
		}
	})

	// vivat-api H3 v2：网关 last_frame_url 优先；metaso 上游无 last_frame_url 时从 content.url 派生
	v2 := vivat["vivat-api-minimax-video-v2"]
	if v2 == nil {
		t.Fatal("vivat-api-minimax-video-v2 missing")
	}
	t.Run("vivat-api-minimax-video-v2-gateway-last-frame", func(t *testing.T) {
		ctx := PollContext{TaskID: "v2-1", Request: GenerationRequest{ProviderOptions: map[string]map[string]any{"vivat-api-minimax-video-v2": {"generate_tail_frame": true}}}}
		payload := []byte(`{"task":{"id":"v2-1","status":"succeeded","content":{"url":"https://api.vivat-ai.com/v1/videos/v2-1/content","last_frame_url":"https://api.vivat-ai.com/v1/videos/v2-1/last-frame"}}}`)
		res, err := v2.ParsePoll(context.Background(), ctx, payload)
		if err != nil {
			t.Fatal(err)
		}
		if res.Result == nil || len(res.Result.Videos) != 1 || len(res.Result.Images) != 1 {
			t.Fatalf("v2 res = %#v", res)
		}
		if res.Result.Images[0].URL != "https://api.vivat-ai.com/v1/videos/v2-1/last-frame" || !res.Result.Images[0].Ephemeral {
			t.Fatalf("v2 images = %#v", res.Result.Images)
		}
	})
	t.Run("vivat-api-minimax-video-v2-derived-last-frame", func(t *testing.T) {
		const videoURL = "https://metaso.cn/api/minimax/v2/video_generation/v2-2/content?expires=9&signature=s2"
		const frameURL = "https://metaso.cn/api/minimax/v2/video_generation/v2-2/last-frame?expires=9&signature=s2"
		ctx := PollContext{TaskID: "v2-2", Request: GenerationRequest{ProviderOptions: map[string]map[string]any{"vivat-api-minimax-video-v2": {"generate_tail_frame": true}}}}
		payload := []byte(`{"task":{"id":"v2-2","status":"succeeded","content":{"url":"` + videoURL + `"}}}`)
		res, err := v2.ParsePoll(context.Background(), ctx, payload)
		if err != nil {
			t.Fatal(err)
		}
		if res.Result == nil || len(res.Result.Videos) != 1 || len(res.Result.Images) != 1 || res.Result.Images[0].URL != frameURL {
			t.Fatalf("v2 derived media = %#v", res.Result)
		}
		// 未开启 generate_tail_frame：不派生尾帧图片。
		res, err = v2.ParsePoll(context.Background(), PollContext{TaskID: "v2-2"}, payload)
		if err != nil {
			t.Fatal(err)
		}
		if res.Result == nil || len(res.Result.Images) != 0 {
			t.Fatalf("v2 without tail frame = %#v", res.Result)
		}
	})
}

func TestVivatAPISeedanceReturnLastFrameImage(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "manifests", "vivat-api", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	adapters, err := LoadInstalledProviders(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	var adapter Adapter
	for _, a := range adapters {
		if a.Metadata().ID == "vivat-api-seedance" {
			adapter = a
			break
		}
	}
	if adapter == nil {
		t.Fatal("vivat-api-seedance missing")
	}
	res, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "sd-1"}, []byte(`{"id":"sd-1","status":"succeeded","content":{"video_url":"https://cdn.example/sd.mp4","last_frame_url":"https://cdn.example/sd-last.jpg"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusSucceeded || res.Result == nil || len(res.Result.Videos) != 1 || len(res.Result.Images) != 1 {
		t.Fatalf("seedance res = %#v", res)
	}
	if res.Result.Images[0].URL != "https://cdn.example/sd-last.jpg" || !res.Result.Images[0].Ephemeral {
		t.Fatalf("seedance images = %#v", res.Result.Images)
	}
}
