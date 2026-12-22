package gen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveMediaRefsRolePrefixes(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.png")
	if err := os.WriteFile(first, []byte("\x89PNG\r\n\x1a\nfake"), 0o644); err != nil {
		t.Fatal(err)
	}
	refs, err := ResolveMediaRefs([]string{
		"first_frame:" + first,
		"last_frame:https://example.test/last.png",
		"reference_image:https://example.test/ref.png",
		"https://example.test/plain.png",
	}, "image")
	if err != nil {
		t.Fatal(err)
	}
	wantRoles := []string{MediaRoleFirstFrame, MediaRoleLastFrame, MediaRoleReferenceImage, ""}
	for i, ref := range refs {
		if ref.Role != wantRoles[i] {
			t.Errorf("ref[%d].Role = %q, want %q", i, ref.Role, wantRoles[i])
		}
		if ref.Kind != "image" || ref.Order != i {
			t.Errorf("ref[%d] = %+v", i, ref)
		}
	}
	if !strings.HasPrefix(refs[0].DataURL, "data:image/png;base64,") || refs[0].Name != "first.png" {
		t.Fatalf("first frame ref = %+v", refs[0])
	}
	if refs[1].URL != "https://example.test/last.png" || refs[3].URL != "https://example.test/plain.png" {
		t.Fatalf("url refs = %+v", refs)
	}
	// A role prefix is only meaningful for image references.
	if _, err := ResolveMediaRef("first_frame:https://example.test/a.png", "video"); err == nil || !strings.Contains(err.Error(), "only supported for image") {
		t.Fatalf("video role prefix err = %v", err)
	}
	// Known-prefix-only parsing leaves drive-like paths and URLs alone.
	for _, raw := range []string{"C:/imgs/a.png", "https://example.test/a.png", "asset:asset_ab12"} {
		if role, value := splitMediaRefRole(raw); role != "" || value != raw {
			t.Errorf("splitMediaRefRole(%q) = %q, %q", raw, role, value)
		}
	}
}
