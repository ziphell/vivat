package protocol

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const mediaKitMatteProvider = "volcengine-mediakit-matte-video"

func mediaKitMatteAdapter(t *testing.T) Adapter {
	t.Helper()
	return officialPackageAdapter(t, "volcengine-mediakit.yingce-plugin", mediaKitMatteProvider)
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
	adapter := mediaKitMatteAdapter(t)
	md := adapter.Metadata()
	if !md.Kind.IsProcessing() || md.RequiresPublicMediaURLs || md.UploadFlow() != "mediakit-upload" || md.Upload == nil || len(md.Upload.Kinds) != 1 || md.Upload.Kinds[0] != "video" {
		t.Fatalf("metadata = %#v", md)
	}
	if got := md.ModelActions["matte-portrait-video"]; len(got) != 2 || got[0] != "video-matte" || got[1] != "video-matte-portrait" {
		t.Fatalf("modelActions portrait = %#v", got)
	}
	if got := md.ModelActions["matte-greenscreen-video"]; len(got) != 2 || got[0] != "video-matte" || got[1] != "video-matte-greenscreen" {
		t.Fatalf("modelActions greenscreen = %#v", got)
	}

	uploaded := MediaReference{
		Kind: "video", MIMEType: "video/mp4", Name: "clip.mp4",
		DataURL:  "data:video/mp4;base64,AAAA",
		Metadata: map[string]any{MediaUploadIDKey: "mediakit://file-v1"},
	}
	for _, tool := range []string{"matte-portrait-video", "matte-greenscreen-video"} {
		t.Run(tool, func(t *testing.T) {
			spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
				Model:  tool,
				Videos: []MediaReference{uploaded},
				ProviderOptions: map[string]map[string]any{
					mediaKitMatteProvider: {"format": "MOV", "queue_id": "q-video"},
				},
				Extra: map[string]any{"idempotencyKey": "tok-1"},
			}})
			if err != nil {
				t.Fatal(err)
			}
			if spec.Method != "POST" || spec.Path != "/api/v1/tools/"+tool || spec.Auth.Type != "bearer" {
				t.Fatalf("spec = %#v", spec)
			}
			body := mediaKitMatteRequestBody(t, adapter, GenerationRequest{
				Model:  tool,
				Videos: []MediaReference{uploaded},
				ProviderOptions: map[string]map[string]any{
					mediaKitMatteProvider: {"format": "MOV", "queue_id": "q-video"},
				},
				Extra: map[string]any{"idempotencyKey": "tok-1"},
			})
			if body["video_url"] != "mediakit://file-v1" || body["format"] != "MOV" || body["queue_id"] != "q-video" || body["client_token"] != "tok-1" {
				t.Fatalf("body = %#v", body)
			}
			for _, key := range []string{"background_color", "media_output_destination", "resolution", "fps"} {
				if _, ok := body[key]; ok {
					t.Fatalf("body leaked %s: %#v", key, body)
				}
			}
		})
	}

	// Defaults + URL fallback + MP4 background color.
	remote := MediaReference{Kind: "video", URL: "https://cdn.example/clip.mp4"}
	defaults := mediaKitMatteRequestBody(t, adapter, GenerationRequest{Model: "matte-portrait-video", Videos: []MediaReference{remote}})
	if defaults["video_url"] != remote.URL || defaults["format"] != "WEBM" {
		t.Fatalf("defaults = %#v", defaults)
	}
	if _, ok := defaults["background_color"]; ok {
		t.Fatalf("default request must omit background_color: %#v", defaults)
	}
	mp4 := mediaKitMatteRequestBody(t, adapter, GenerationRequest{
		Model: "matte-portrait-video", Videos: []MediaReference{remote},
		ProviderOptions: map[string]map[string]any{mediaKitMatteProvider: {"format": "MP4", "background_color": "white"}},
	})
	if mp4["format"] != "MP4" || mp4["background_color"] != "white" {
		t.Fatalf("mp4 body = %#v", mp4)
	}
}

func TestVolcengineMediaKitMatteVideoValidations(t *testing.T) {
	adapter := mediaKitMatteAdapter(t)
	video := MediaReference{Kind: "video", URL: "https://cdn.example/a.mp4"}
	for _, tc := range []struct {
		name string
		req  GenerationRequest
		want string
	}{
		{"bad model", GenerationRequest{Model: "matte-unknown", Videos: []MediaReference{video}}, "model 需为"},
		{"missing video", GenerationRequest{Model: "matte-portrait-video"}, "1 个源视频"},
		{"two videos", GenerationRequest{Model: "matte-portrait-video", Videos: []MediaReference{video, video}}, "1 个源视频"},
		{"bad format", GenerationRequest{Model: "matte-portrait-video", Videos: []MediaReference{video}, ProviderOptions: map[string]map[string]any{mediaKitMatteProvider: {"format": "AVI"}}}, "format 需为"},
		{"bad background", GenerationRequest{Model: "matte-portrait-video", Videos: []MediaReference{video}, ProviderOptions: map[string]map[string]any{mediaKitMatteProvider: {"background_color": "blue"}}}, "background_color 需为"},
	} {
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: tc.req}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s error = %v", tc.name, err)
		}
	}
}

func TestVolcengineMediaKitMatteVideoPollLifecycle(t *testing.T) {
	adapter := mediaKitMatteAdapter(t)
	for _, tool := range []string{"matte-portrait-video", "matte-greenscreen-video"} {
		t.Run(tool, func(t *testing.T) {
			taskID := "amk-tool-" + tool + "-1"
			created, err := adapter.ParseCreate(context.Background(), []byte(`{"success":true,"task_id":"`+taskID+`","request_id":"r"}`))
			if err != nil || created.TaskID != taskID || created.Status == StatusFailed {
				t.Fatalf("created = %#v err = %v", created, err)
			}
			rejected, err := adapter.ParseCreate(context.Background(), []byte(`{"success":false,"task_id":"","error":{"code":"InvalidParameter","message":"The parameter 'format' must be one of [MOV, WEBM].","param":"format","type":"BadRequest"},"request_id":"r"}`))
			if err != nil || rejected.Status != StatusFailed || !strings.Contains(rejected.Message, "must be one of [MOV, WEBM]") {
				t.Fatalf("rejected = %#v err = %v", rejected, err)
			}
			poll := PollContext{TaskID: taskID}
			spec, err := adapter.BuildPoll(context.Background(), poll)
			if err != nil || spec.Method != "GET" || spec.Path != "/api/v1/tasks/"+taskID {
				t.Fatalf("poll spec = %#v err = %v", spec, err)
			}
			running, err := adapter.ParsePoll(context.Background(), poll, []byte(`{"success":true,"task_id":"`+taskID+`","task_type":"`+tool+`","status":"running"}`))
			if err != nil || running.Status != StatusProcessing {
				t.Fatalf("running = %#v err = %v", running, err)
			}
			done, err := adapter.ParsePoll(context.Background(), poll, []byte(`{"success":true,"task_id":"`+taskID+`","task_type":"`+tool+`","status":"completed","result":{"video_url":"https://output.volcvideo.com/matted_output.webm?auth_key=x","resolution":"1080p","duration":15.5}}`))
			if err != nil || done.Status != StatusSucceeded || done.Result == nil || len(done.Result.Videos) != 1 || !done.Result.Videos[0].Ephemeral {
				t.Fatalf("done = %#v err = %v", done, err)
			}
			if done.Result.Videos[0].URL != "https://output.volcvideo.com/matted_output.webm?auth_key=x" {
				t.Fatalf("video url = %q", done.Result.Videos[0].URL)
			}
			if done.Result.Usage["outputDurationSeconds"] != 15.5 || done.Result.Usage["outputResolution"] != "1080p" {
				t.Fatalf("usage = %#v", done.Result.Usage)
			}
			failed, err := adapter.ParsePoll(context.Background(), poll, []byte(`{"success":true,"task_id":"`+taskID+`","status":"failed","error":{"code":"DownloadFailed","message":"cannot download source video"}}`))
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
	if len(pkg.Manifest.Contributes.Providers) != 2 {
		t.Fatalf("providers = %d, want 2 (enhance + matte-video)", len(pkg.Manifest.Contributes.Providers))
	}
	ids := []string{pkg.Manifest.Contributes.Providers[0].ID, pkg.Manifest.Contributes.Providers[1].ID}
	if ids[0] != "volcengine-mediakit-enhance-video" || ids[1] != mediaKitMatteProvider {
		t.Fatalf("provider ids = %v", ids)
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
