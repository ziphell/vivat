package protocol

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	mediaKitMattePortrait = "volcengine-mediakit-matte-portrait-video"
	mediaKitMatteGreen    = "volcengine-mediakit-matte-greenscreen-video"
)

func mediaKitMatteAdapter(t *testing.T, providerID string) Adapter {
	t.Helper()
	return officialPackageAdapter(t, "volcengine-mediakit.yingce-plugin", providerID)
}

func mediaKitMatteRequestBody(t *testing.T, adapter Adapter, request GenerationRequest) map[string]any {
	t.Helper()
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request})
	if err != nil {
		t.Fatalf("BuildCreate: %v", err)
	}
	raw, err := json.Marshal(spec.Body)
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return body
}

func TestVolcengineMediaKitMatteVideoBuildCreate(t *testing.T) {
	for _, profile := range []struct{ provider, tool string }{
		{mediaKitMattePortrait, "matte-portrait-video"},
		{mediaKitMatteGreen, "matte-greenscreen-video"},
	} {
		t.Run(profile.tool, func(t *testing.T) {
			adapter := mediaKitMatteAdapter(t, profile.provider)
			md := adapter.Metadata()
			if !md.Kind.IsProcessing() || md.RequiresPublicMediaURLs || md.UploadFlow() != "mediakit-upload" || md.Upload == nil || len(md.Upload.Kinds) != 1 || md.Upload.Kinds[0] != "video" {
				t.Fatalf("metadata = %#v", md)
			}
			uploaded := MediaReference{
				Kind: "video", MIMEType: "video/mp4", Name: "clip.mp4",
				DataURL:  "data:video/mp4;base64,AAAA",
				Metadata: map[string]any{MediaUploadIDKey: "mediakit://file-v1"},
			}
			spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
				Model:  profile.tool,
				Videos: []MediaReference{uploaded},
				ProviderOptions: map[string]map[string]any{
					profile.provider: {"format": "MOV", "queue_id": "q-video"},
				},
				Extra: map[string]any{"idempotencyKey": "tok-1"},
			}})
			if err != nil {
				t.Fatal(err)
			}
			if spec.Method != "POST" || spec.Path != "/api/v1/tools/"+profile.tool || spec.Auth.Type != "bearer" {
				t.Fatalf("spec = %#v", spec)
			}
			body := mediaKitMatteRequestBody(t, adapter, GenerationRequest{
				Model:  profile.tool,
				Videos: []MediaReference{uploaded},
				ProviderOptions: map[string]map[string]any{
					profile.provider: {"format": "MOV", "queue_id": "q-video"},
				},
				Extra: map[string]any{"idempotencyKey": "tok-1"},
			})
			if body["video_url"] != "mediakit://file-v1" || body["format"] != "MOV" || body["queue_id"] != "q-video" || body["client_token"] != "tok-1" {
				t.Fatalf("body = %#v", body)
			}
			for _, key := range []string{"background_color", "media_output_destination"} {
				if _, ok := body[key]; ok {
					t.Fatalf("body leaked %s: %#v", key, body)
				}
			}

			// Defaults + URL fallback + MP4 background color.
			remote := MediaReference{Kind: "video", URL: "https://cdn.example/clip.mp4"}
			defaults := mediaKitMatteRequestBody(t, adapter, GenerationRequest{Model: profile.tool, Videos: []MediaReference{remote}})
			if defaults["video_url"] != remote.URL || defaults["format"] != "WEBM" {
				t.Fatalf("defaults = %#v", defaults)
			}
			if _, ok := defaults["background_color"]; ok {
				t.Fatalf("default request must omit background_color: %#v", defaults)
			}
			mp4 := mediaKitMatteRequestBody(t, adapter, GenerationRequest{
				Model:  profile.tool,
				Videos: []MediaReference{remote},
				ProviderOptions: map[string]map[string]any{
					profile.provider: {"format": "MP4", "background_color": "white"},
				},
			})
			if mp4["format"] != "MP4" || mp4["background_color"] != "white" {
				t.Fatalf("mp4 body = %#v", mp4)
			}
		})
	}
}

func TestVolcengineMediaKitMatteVideoValidations(t *testing.T) {
	adapter := mediaKitMatteAdapter(t, mediaKitMattePortrait)
	video := MediaReference{Kind: "video", URL: "https://cdn.example/a.mp4"}
	for _, tc := range []struct {
		name string
		req  GenerationRequest
		want string
	}{
		{"missing video", GenerationRequest{Model: "matte-portrait-video"}, "1 个源视频"},
		{"two videos", GenerationRequest{Model: "matte-portrait-video", Videos: []MediaReference{video, video}}, "1 个源视频"},
		{"bad format", GenerationRequest{Model: "matte-portrait-video", Videos: []MediaReference{video}, ProviderOptions: map[string]map[string]any{mediaKitMattePortrait: {"format": "AVI"}}}, "format 需为"},
		{"bad background", GenerationRequest{Model: "matte-portrait-video", Videos: []MediaReference{video}, ProviderOptions: map[string]map[string]any{mediaKitMattePortrait: {"background_color": "blue"}}}, "background_color 需为"},
	} {
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: tc.req}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s error = %v", tc.name, err)
		}
	}
}

func TestVolcengineMediaKitMatteVideoPollLifecycle(t *testing.T) {
	for _, profile := range []struct{ provider, tool, taskID string }{
		{mediaKitMattePortrait, "matte-portrait-video", "amk-tool-matte-portrait-video-1"},
		{mediaKitMatteGreen, "matte-greenscreen-video", "amk-tool-matte-greenscreen-video-1"},
	} {
		t.Run(profile.tool, func(t *testing.T) {
			adapter := mediaKitMatteAdapter(t, profile.provider)
			created, err := adapter.ParseCreate(context.Background(), []byte(`{"success":true,"task_id":"`+profile.taskID+`","request_id":"r"}`))
			if err != nil || created.TaskID != profile.taskID || created.Status == StatusFailed {
				t.Fatalf("created = %#v err = %v", created, err)
			}
			rejected, err := adapter.ParseCreate(context.Background(), []byte(`{"success":false,"task_id":"","error":{"code":"InvalidParameter","message":"The parameter 'format' must be one of [MOV, WEBM].","param":"format","type":"BadRequest"},"request_id":"r"}`))
			if err != nil || rejected.Status != StatusFailed || !strings.Contains(rejected.Message, "must be one of [MOV, WEBM]") {
				t.Fatalf("rejected = %#v err = %v", rejected, err)
			}
			poll := PollContext{TaskID: profile.taskID}
			spec, err := adapter.BuildPoll(context.Background(), poll)
			if err != nil || spec.Method != "GET" || spec.Path != "/api/v1/tasks/"+profile.taskID {
				t.Fatalf("poll spec = %#v err = %v", spec, err)
			}
			running, err := adapter.ParsePoll(context.Background(), poll, []byte(`{"success":true,"task_id":"`+profile.taskID+`","task_type":"`+profile.tool+`","status":"running"}`))
			if err != nil || running.Status != StatusProcessing {
				t.Fatalf("running = %#v err = %v", running, err)
			}
			done, err := adapter.ParsePoll(context.Background(), poll, []byte(`{"success":true,"task_id":"`+profile.taskID+`","task_type":"`+profile.tool+`","status":"completed","result":{"video_url":"https://output.volcvideo.com/matted_output.webm?auth_key=x","resolution":"1080p","duration":15.5}}`))
			if err != nil || done.Status != StatusSucceeded || done.Result == nil || len(done.Result.Videos) != 1 || !done.Result.Videos[0].Ephemeral {
				t.Fatalf("done = %#v err = %v", done, err)
			}
			if done.Result.Videos[0].URL != "https://output.volcvideo.com/matted_output.webm?auth_key=x" {
				t.Fatalf("video url = %q", done.Result.Videos[0].URL)
			}
			if done.Result.Usage["outputDurationSeconds"] != 15.5 || done.Result.Usage["outputResolution"] != "1080p" {
				t.Fatalf("usage = %#v", done.Result.Usage)
			}
			failed, err := adapter.ParsePoll(context.Background(), poll, []byte(`{"success":true,"task_id":"`+profile.taskID+`","status":"failed","error":{"code":"DownloadFailed","message":"cannot download source video"}}`))
			if err != nil || failed.Status != StatusFailed || failed.Message != "cannot download source video" {
				t.Fatalf("failed = %#v err = %v", failed, err)
			}
		})
	}
}

func TestVolcengineMediaKitVideoPackageContract(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "plugin-packages", "volcengine-mediakit.yingce-plugin"))
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := ParsePluginPackage(data)
	if err != nil {
		t.Fatal(err)
	}
	iface := string(pkg.Files["docs/interface.md"])
	if !strings.Contains(iface, "响应") {
		t.Fatal("interface documentation must describe response mapping")
	}
	expected := strings.TrimSpace(string(pkg.Files["README.md"])) + "\n\n---\n\n" + strings.TrimSpace(iface)
	if strings.TrimSpace(pkg.Manifest.Metadata.Documentation) != expected {
		t.Fatal("manifest.documentation does not contain the packaged README and interface document")
	}
	assertManifestContractMatchesPackage(t, "volcengine-mediakit.yingce-plugin", pkg.ManifestRaw, iface)
	for _, field := range pkg.Manifest.Configuration.Fields {
		if !strings.Contains(iface, field.Name) {
			t.Fatalf("interface documentation is missing configuration field %q", field.Name)
		}
	}
	if len(pkg.Manifest.Contributes.Providers) != 3 {
		t.Fatalf("providers = %d, want 3 (enhance + portrait + greenscreen)", len(pkg.Manifest.Contributes.Providers))
	}
	for _, provider := range pkg.Manifest.Contributes.Providers {
		for _, parameter := range provider.Parameters {
			if strings.TrimSpace(parameter.Name) == "" || strings.TrimSpace(parameter.Type) == "" || strings.TrimSpace(parameter.Mapping) == "" || strings.TrimSpace(parameter.Description) == "" {
				t.Fatalf("%s incomplete parameter documentation: %#v", provider.ID, parameter)
			}
			if !strings.Contains(iface, parameter.Name) {
				t.Fatalf("%s interface documentation is missing provider parameter %q", provider.ID, parameter.Name)
			}
		}
	}
}
