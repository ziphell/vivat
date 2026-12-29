package timeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tests must not depend on the fonts installed on the machine running them: the
// default probe reports none, and a test that simulates an installed catalog
// font overrides it with stubInstalledFonts. The parsers are tested directly.
func TestMain(m *testing.M) {
	installedFontProbe = func() []string { return nil }
	os.Exit(m.Run())
}

func stubInstalledFonts(t *testing.T, families []string) {
	t.Helper()
	previous := installedFontProbe
	installedFontProbe = func() []string { return families }
	t.Cleanup(func() { installedFontProbe = previous })
}

func TestParseWindowsFontRegistry(t *testing.T) {
	out := "HKEY_LOCAL_MACHINE\\SOFTWARE\\Microsoft\\Windows NT\\CurrentVersion\\Fonts\n" +
		"    Microsoft YaHei & Microsoft YaHei UI (TrueType)    REG_SZ    msyh.ttc\n" +
		"    Noto Sans SC (TrueType)    REG_SZ    NotoSansSC-VF.ttf\n" +
		"    Source Han Sans SC & Source Han Sans (OpenType)    REG_SZ    SourceHanSansSC.otf\n"
	got := map[string]bool{}
	for _, name := range parseWindowsFontRegistry(out) {
		got[name] = true
	}
	for _, want := range []string{"Microsoft YaHei", "Microsoft YaHei UI", "Noto Sans SC", "Source Han Sans SC", "Source Han Sans"} {
		if !got[want] {
			t.Fatalf("registry names = %v, missing %q", got, want)
		}
	}
	if len(got) != 5 {
		t.Fatalf("registry names = %v, want 5 entries", got)
	}
}

func TestInstalledFamilyAndCssStack(t *testing.T) {
	font := SafeFontOf("noto-sans-sc")
	if font == nil {
		t.Fatal("noto-sans-sc missing from catalog")
	}
	if got := installedFamilyOf(*font, []string{"Noto Sans SC", "Microsoft YaHei"}); got != "Noto Sans SC" {
		t.Fatalf("installed family = %q", got)
	}
	if got := installedFamilyOf(*font, []string{"Source Han Sans SC"}); got != "Source Han Sans SC" {
		t.Fatalf("alias installed family = %q", got)
	}
	if got := installedFamilyOf(*font, []string{"思源黑体"}); got != "思源黑体" {
		t.Fatalf("label installed family = %q", got)
	}
	if got := installedFamilyOf(*font, []string{"Microsoft YaHei"}); got != "" {
		t.Fatalf("restricted family must not satisfy a catalog font: %q", got)
	}
	stack := cssFontFamilyStack("noto-sans-sc")
	for _, want := range []string{`"Noto Sans SC"`, `"Source Han Sans SC"`, `"思源黑体"`} {
		if !strings.Contains(stack, want) {
			t.Fatalf("stack = %q, missing %s", stack, want)
		}
	}
	if got := cssFontFamilyStack("微软雅黑"); got != "微软雅黑" {
		t.Fatalf("non-catalog family must be left untouched: %q", got)
	}
}

func TestRenderOverlaysUsesCatalogFamilyStack(t *testing.T) {
	doc := &Document{Width: 320, Height: 180, FPS: 30, Tracks: []Track{{
		Kind:  "text",
		Style: map[string]any{"fontFamily": "noto-sans-sc"},
		Overlays: []Overlay{{
			ID:   "t1",
			Kind: "text",
			Text: "你好",
			At:   0,
			For:  1,
		}},
	}}}
	overlays := doc.RenderOverlays("")
	if len(overlays) != 1 {
		t.Fatalf("overlays = %+v", overlays)
	}
	style, _ := overlays[0]["style"].(map[string]any)
	family, _ := style["fontFamily"].(string)
	if !strings.Contains(family, `"Noto Sans SC"`) || !strings.Contains(family, `"Source Han Sans SC"`) {
		t.Fatalf("overlay fontFamily = %q", family)
	}
}

func TestFontCatalogStatusReportsSystemFont(t *testing.T) {
	stubInstalledFonts(t, []string{"Noto Sans SC"})
	rows := FontCatalogStatus(t.TempDir())
	found := map[string]FontStatus{}
	for _, row := range rows {
		found[row.ID] = row
	}
	noto, ok := found["noto-sans-sc"]
	if !ok || !noto.SystemInstalled || noto.InstalledFamily != "Noto Sans SC" || !noto.Available {
		t.Fatalf("noto status = %+v", noto)
	}
	if noto.Installed {
		t.Fatal("no project font file exists in the temp dir")
	}
	if other := found["smiley-sans"]; other.SystemInstalled || other.Available {
		t.Fatalf("smiley-sans status = %+v", other)
	}
}

func TestMotionSourcesCarryCatalogFontStack(t *testing.T) {
	dir := t.TempDir()
	templateDir := filepath.Join(dir, "templates", "brand", "lower-card")
	if err := os.MkdirAll(templateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"version":1,"fontFamily":"得意黑","contentParams":[{"key":"title","type":"string","default":"你好"}],"params":[]}`
	if err := os.WriteFile(filepath.Join(templateDir, "component.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(templateDir, "component.js"), []byte("TimelineMotion.define({});"), 0o644); err != nil {
		t.Fatal(err)
	}

	sources := MotionSourcesFor(dir)
	custom, ok := sources["brand/lower-card"].(map[string]any)
	if !ok {
		t.Fatalf("custom motion source missing: %v", sources)
	}
	got, _ := custom["manifest"].(map[string]any)
	if got["fontFamily"] != "smiley-sans" {
		t.Fatalf("custom manifest fontFamily = %v, want smiley-sans", got["fontFamily"])
	}
	stack, _ := got["fontFamilyStack"].(string)
	for _, want := range []string{`"Smiley Sans"`, `"得意黑"`} {
		if !strings.Contains(stack, want) {
			t.Fatalf("custom manifest fontFamilyStack = %q, missing %s", stack, want)
		}
	}

	builtin, ok := sources["builtin/title-rise"].(map[string]any)
	if !ok {
		t.Fatal("builtin motion source missing")
	}
	base, _ := builtin["manifest"].(map[string]any)
	if base["fontFamily"] != "noto-sans-sc" {
		t.Fatalf("builtin manifest fontFamily = %v", base["fontFamily"])
	}
	baseStack, _ := base["fontFamilyStack"].(string)
	if !strings.Contains(baseStack, `"Noto Sans SC"`) {
		t.Fatalf("builtin manifest fontFamilyStack = %q", baseStack)
	}
}

func TestRenderPageBundlesCarryCatalogFontStack(t *testing.T) {
	// The synced timeline pages resolve a motion manifest's catalog font id through timelineFontCss
	// (fallbackFamily = timelineFontCss(fontId)) instead of the old message.fontFamilyStack field.
	for name, bundle := range map[string][]byte{"snapshot": snapshotPageBundle, "export": exportPageBundle} {
		page := string(bundle)
		if !strings.Contains(page, `"Smiley Sans"`) || !strings.Contains(page, "timelineFontCss") {
			t.Fatalf("%s page does not carry the catalog family stack", name)
		}
		if strings.Contains(page, "PingFang") {
			t.Fatalf("%s page still names the restricted PingFang family", name)
		}
	}
}
