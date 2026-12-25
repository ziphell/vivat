package gen

import (
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

func TestAssetMediaRefNameCarriesExtension(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := assets.NewStore(config.Home())
	asset, err := store.PutBytes(pngBytes, "image/png", assets.Source{Kind: "file", Name: "x.png"})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := ResolveMediaRef("asset:"+asset.ID, "image")
	if err != nil {
		t.Fatal(err)
	}
	if ref.Name != asset.ID+".png" {
		t.Fatalf("asset ref name = %q, want %s.png", ref.Name, asset.ID)
	}
	if !strings.HasPrefix(ref.DataURL, "data:image/png;base64,") {
		t.Fatalf("data URL = %q", ref.DataURL[:30])
	}
	if ref.Metadata["assetId"] != asset.ID {
		t.Fatalf("asset ref metadata assetId = %v, want %s", ref.Metadata["assetId"], asset.ID)
	}
	// the bare id shown in the dashboard / asset list is accepted too
	bare, err := ResolveMediaRef(asset.ID, "image")
	if err != nil || bare.Name != asset.ID+".png" || bare.DataURL != ref.DataURL || bare.Metadata["contentSha256"] != ref.Metadata["contentSha256"] || bare.Metadata["assetId"] != asset.ID {
		t.Fatalf("bare asset id ref = %+v (%v)", bare, err)
	}
	// something that merely starts with asset_ but is not a hex id falls through to a path
	if _, err := ResolveMediaRef("asset_not-an-id.png", "image"); err == nil {
		t.Fatal("non-hex asset_* string should be treated as a file path and fail")
	}
}
