package materialize

import (
	"context"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

func TestPublicAssetURLMaterializesSRTAndText(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	calls, count := stubPut(t)
	cfg := aliyunConfig("https://oss-cn-hangzhou.aliyuncs.com")
	cfg.Storage.OSS.PublicBaseURL = "https://cdn.example.com"
	cfg.Storage.OSS.ObjectTTL = "24h"
	up, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	store := assets.NewStore(config.Home())
	srt := []byte("1\n00:00:00,000 --> 00:00:01,000\nhola\n\n")
	srtAsset, err := store.PutBytes(srt, assets.MimeSRT, assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	sha := shaOf(srt)
	wantKey := "vivat/viv/" + sha[:2] + "/" + sha + ".srt"
	wantURL := "https://cdn.example.com/" + wantKey

	url1, uploaded, err := up.PublicAssetURL(context.Background(), store, srtAsset.ID)
	if err != nil || !uploaded || url1 != wantURL {
		t.Fatalf("first PublicAssetURL = %q uploaded=%v err=%v (want %q)", url1, uploaded, err, wantURL)
	}
	if len(*calls) != 1 || *count != 1 {
		t.Fatalf("put calls = %d", len(*calls))
	}
	c := (*calls)[0]
	if c.key != wantKey || c.mime != assets.MimeSRT || c.data != string(srt) || c.size != int64(len(srt)) {
		t.Fatalf("put call = %+v (want key %s)", c, wantKey)
	}

	// asset: prefix accepted; a fresh entry is reused without re-uploading
	url2, uploaded2, err := up.PublicAssetURL(context.Background(), store, "asset:"+srtAsset.ID)
	if err != nil || uploaded2 || url2 != wantURL || *count != 1 {
		t.Fatalf("second PublicAssetURL = %q uploaded=%v err=%v count=%d", url2, uploaded2, err, *count)
	}

	// plain text asset keeps the .txt extension
	text := []byte("hola mundo")
	textAsset, err := store.PutBytes(text, "text/plain; charset=utf-8", assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	url3, uploaded3, err := up.PublicAssetURL(context.Background(), store, textAsset.ID)
	if err != nil || !uploaded3 {
		t.Fatalf("text PublicAssetURL: %q uploaded=%v err=%v", url3, uploaded3, err)
	}
	tsha := shaOf(text)
	if want := "https://cdn.example.com/vivat/viv/" + tsha[:2] + "/" + tsha + ".txt"; url3 != want {
		t.Fatalf("text url = %q, want %q", url3, want)
	}
	if c := (*calls)[len(*calls)-1]; !strings.HasSuffix(c.key, ".txt") || c.mime != "text/plain; charset=utf-8" {
		t.Fatalf("text put call = %+v", c)
	}

	// unknown asset id
	if _, _, err := up.PublicAssetURL(context.Background(), store, "asset_missing"); err == nil {
		t.Fatal("expected error for missing asset")
	}
	if _, _, err := up.PublicAssetURL(context.Background(), nil, srtAsset.ID); err == nil {
		t.Fatal("expected error for nil store")
	}
}
