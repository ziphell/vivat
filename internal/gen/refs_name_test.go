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
}
