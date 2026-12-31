package ask

import (
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/modelcaps"
)

// A text file uploaded through a remote MCP upload_required hint comes back
// as asset:<id>; passing that handle back in `files` must resolve it.
func TestBuildAttachmentsResolvesAssetTextFile(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := assets.NewStore(config.Home())
	a, err := store.PutBytes([]byte("hello from asset\n"), "text/plain", assets.Source{Kind: "upload", Name: "note.txt"})
	if err != nil {
		t.Fatal(err)
	}
	atts, err := buildAttachments(Options{Files: []FileSpec{{Path: "asset:" + a.ID}}}, modelcaps.Caps{})
	if err != nil {
		t.Fatalf("buildAttachments: %v", err)
	}
	if len(atts) != 1 || atts[0].Kind != "text" || atts[0].Name != "note.txt" || !strings.Contains(atts[0].Text, "hello from asset") {
		t.Fatalf("attachments = %+v", atts)
	}
}
