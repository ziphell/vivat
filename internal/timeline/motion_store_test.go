package timeline

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeMotionID(t *testing.T) {
	good := []string{"acme/price-tag", "acme/chart/bar", "my.studio/card_1"}
	for _, id := range good {
		if got, err := NormalizeMotionID(id); err != nil || got != id {
			t.Fatalf("NormalizeMotionID(%q) = %q, %v", id, got, err)
		}
	}
	bad := []string{"", "single", "builtin/custom", "Builtin/x", "acme/..", "acme/Upper", "acme/", "/acme/x", "a/b/c/d/e"}
	for _, id := range bad {
		if _, err := NormalizeMotionID(id); err == nil {
			t.Fatalf("NormalizeMotionID(%q) should fail", id)
		}
	}
}

func TestMotionPluginScaffoldInstallDiscoveryAndPreview(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	id := "acme/price-tag"

	dir, err := ScaffoldMotionComponent(id, "", false, false)
	if err != nil {
		t.Fatalf("scaffold: %v", err)
	}
	check := ValidateMotionPackage(dir)
	if !check.OK || check.ID != id {
		t.Fatalf("scaffold validation = %+v", check.Issues)
	}
	if len(check.Files) < 2 || check.CodeBytes == 0 {
		t.Fatalf("scaffold files = %v bytes=%d", check.Files, check.CodeBytes)
	}
	// scaffolding the same place again is refused unless force
	if _, err := ScaffoldMotionComponent(id, "", false, false); err == nil {
		t.Fatal("second scaffold without force should fail")
	}
	if _, err := ScaffoldMotionComponent(id, "", false, true); err != nil {
		t.Fatalf("scaffold --force: %v", err)
	}

	// installed plugins are visible everywhere: ids, manifests, sources, render payload
	ids := strings.Join(MotionComponentIDs(""), ",")
	if !strings.Contains(ids, id) {
		t.Fatalf("MotionComponentIDs missing %s: %s", id, ids)
	}
	if _, ok := MotionManifestFor("", id); !ok {
		t.Fatalf("MotionManifestFor(%q) not found", id)
	}
	sources := MotionSourcesFor("")
	src, ok := sources[id].(map[string]any)
	if !ok || !strings.Contains(src["code"].(string), "TimelineMotion.define") {
		t.Fatalf("MotionSourcesFor missing code for %s: %+v", id, sources[id])
	}
	if _, ok := src["manifest"].(map[string]any)["contentParams"]; !ok {
		t.Fatalf("source manifest missing contentParams: %+v", src["manifest"])
	}
	// a timeline document referencing the global component passes validation
	doc, _, perr := ParseTLML(`<timeline width="640" height="360" fps="30"><track kind="graphics">` +
		`<motion id="m1" component="` + id + `" at="0s" for="2s"/></track></timeline>`)
	if perr != nil {
		t.Fatalf("parse: %v", perr)
	}
	if ok := CheckFile(writeTempTimeline(t, doc)).OK; !ok {
		t.Fatalf("check with global component failed")
	}

	// preview server serves templates/<id>/... from the global motion store
	cut := filepath.Join(t.TempDir(), "cut")
	if err := os.MkdirAll(cut, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cut, DefaultSourceFile), []byte(PrintTLML(doc)), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"component.js", "component.json"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/templates/"+id+"/"+file, nil)
		PreviewHandler(cut, DefaultSourceFile).ServeHTTP(rec, req)
		if rec.Code != 200 || rec.Body.Len() == 0 {
			t.Fatalf("preview %s = %d (%d bytes)", file, rec.Code, rec.Body.Len())
		}
		if file == "component.js" && !strings.Contains(rec.Body.String(), "TimelineMotion.define") {
			t.Fatalf("preview component.js body unexpected")
		}
	}

	// list + remove
	found := false
	for _, info := range ListGlobalMotions() {
		if info.ID == id && info.Valid {
			found = true
		}
	}
	if !found {
		t.Fatalf("ListGlobalMotions missing valid %s", id)
	}
	if err := RemoveGlobalMotion(id); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if strings.Contains(strings.Join(MotionComponentIDs(""), ","), id) {
		t.Fatalf("removed component still listed")
	}
	if err := RemoveGlobalMotion(id); err == nil {
		t.Fatal("removing a missing component should fail")
	}
}

func TestValidateMotionPackageAcceptsLegacyGlobals(t *testing.T) {
	manifest := `{"id":"acme/legacy","version":1,"three":false,"fontFamily":"noto-sans-sc","defaultDuration":3,"defaultBox":{"x":0,"y":0,"w":1,"h":1},"contentParams":[],"params":[]}`
	for _, global := range []string{"CraftMotion", "VivatMotion"} {
		dir := filepath.Join(t.TempDir(), global)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "component.json"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		code := "window." + global + ".define({ mount(){}, renderFrame(){}, dispose(){} })\n"
		if err := os.WriteFile(filepath.Join(dir, "component.js"), []byte(code), 0o644); err != nil {
			t.Fatal(err)
		}
		if check := ValidateMotionPackage(dir); !check.OK {
			t.Fatalf("%s component rejected: %+v", global, check.Issues)
		}
	}
}

func TestMotionPluginInstallPackForceAndLint(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	src := filepath.Join(t.TempDir(), "pkg")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"acme/card","version":1,"three":false,"fontFamily":"noto-sans-sc","defaultDuration":3,"defaultBox":{"x":0,"y":0,"w":1,"h":1},"contentParams":[{"key":"title","type":"string","default":"Hi"}],"params":[{"key":"speed","type":"number","min":0.1,"max":2,"default":1}]}`
	code := `window.TimelineMotion.define({ async mount(host, params){ this.ctx = host.canvas.getContext('2d'); this.params = params; this.width=host.width; this.height=host.height }, renderFrame(time){ this.ctx.clearRect(0,0,this.width,this.height) }, dispose(){} })`
	if err := os.WriteFile(filepath.Join(src, "component.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "component.js"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	if check := ValidateMotionPackage(src); !check.OK {
		t.Fatalf("valid package rejected: %+v", check.Issues)
	}
	id, dst, _, err := InstallMotionPackage(src, false)
	if err != nil || id != "acme/card" {
		t.Fatalf("install: id=%s dst=%s err=%v", id, dst, err)
	}
	if _, _, _, err := InstallMotionPackage(src, false); err == nil || !strings.Contains(err.Error(), "already installed") {
		t.Fatalf("duplicate install err = %v", err)
	}
	// force reinstall replaces content
	code2 := code + "\n// v2"
	if err := os.WriteFile(filepath.Join(src, "component.js"), []byte(code2), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := InstallMotionPackage(src, true); err != nil {
		t.Fatalf("force install: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(dst, "component.js"))
	if !strings.Contains(string(data), "v2") {
		t.Fatalf("force install did not update component.js")
	}

	// pack → extract → validate
	zipPath, err := PackMotionPackage(src, "")
	if err != nil {
		t.Fatalf("pack: %v", err)
	}
	defer os.Remove(zipPath)
	extracted, cleanup, err := ExtractMotionZip(zipPath)
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	defer cleanup()
	if check := ValidateMotionPackage(extracted); !check.OK || check.ID != "acme/card" {
		t.Fatalf("extracted validation = %+v", check.Issues)
	}

	// forbidden APIs and bad manifests are reported
	badDir := filepath.Join(t.TempDir(), "bad")
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatal(err)
	}
	badManifest := `{"id":"acme/bad","contentParams":[{"key":"a","type":"number","min":5,"max":1,"default":3},{"key":"mode","type":"enum","options":["a","b"],"default":"c"},{"key":"a","type":"string"}]}`
	badCode := "window.TimelineMotion.define({})\nconst n = Math.random()\nfetch('https://example.com')\nnew Date()\n"
	if err := os.WriteFile(filepath.Join(badDir, "component.json"), []byte(badManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, "component.js"), []byte(badCode), 0o644); err != nil {
		t.Fatal(err)
	}
	bad := ValidateMotionPackage(badDir)
	if bad.OK {
		t.Fatal("bad package should fail validation")
	}
	codes := map[string]int{}
	for _, issue := range bad.Issues {
		codes[issue.Code]++
	}
	for _, code := range []string{"motion-param-range", "motion-param-default", "motion-param-duplicate", "forbidden-api"} {
		if codes[code] == 0 {
			t.Fatalf("missing issue %s in %+v", code, bad.Issues)
		}
	}
	if codes["forbidden-api"] < 3 {
		t.Fatalf("expected Math.random/fetch/new Date forbidden issues, got %d", codes["forbidden-api"])
	}
}

func writeTempTimeline(t *testing.T, doc *Document) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "cut")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, DefaultSourceFile)
	if err := os.WriteFile(file, []byte(PrintTLML(doc)), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestMotionManifestJSONRoundtripScaffold(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir, err := ScaffoldMotionComponent("acme/three-card", "", true, false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "component.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m["three"] != true || m["id"] != "acme/three-card" {
		t.Fatalf("manifest = %+v", m)
	}
	check := ValidateMotionPackage(dir)
	if !check.OK {
		t.Fatalf("three scaffold issues = %+v", check.Issues)
	}
	code, _ := os.ReadFile(filepath.Join(dir, "component.js"))
	if !strings.Contains(string(code), "WebGLRenderer") || !strings.Contains(string(code), "TimelineMotion.define") {
		t.Fatalf("three scaffold code unexpected")
	}
}

func TestMotionSourcesForDocumentOnlyIncludesUsedComponents(t *testing.T) {
	doc, _, err := ParseTLML(`<timeline width="640" height="360" fps="30"><track kind="video"></track><track kind="graphics">` +
		`<motion id="m1" component="builtin/title-rise" at="0s" for="2s"/></track></timeline>`)
	if err != nil {
		t.Fatal(err)
	}
	sources := MotionSourcesForDocument(doc, "")
	if len(sources) != 1 {
		t.Fatalf("sources = %v, want only title-rise", sources)
	}
	tr, ok := sources["builtin/title-rise"].(map[string]any)
	if !ok || tr["threeCode"] != nil {
		t.Fatalf("title-rise source = %+v", sources["builtin/title-rise"])
	}
	if _, has := sources["builtin/glass-card-three"]; has {
		t.Fatal("unused glass-card-three (and its Three.js runtime) should not be in the job")
	}

	doc3, _, err := ParseTLML(`<timeline width="640" height="360" fps="30"><track kind="graphics">` +
		`<motion id="m1" component="builtin/glass-card-three" at="0s" for="2s"/></track></timeline>`)
	if err != nil {
		t.Fatal(err)
	}
	s3 := MotionSourcesForDocument(doc3, "")
	glass, ok := s3["builtin/glass-card-three"].(map[string]any)
	if !ok || len(fmt.Sprint(glass["threeCode"])) < 100000 {
		t.Fatalf("three component should carry threeCode: %+v", glass)
	}

	none, _, err := ParseTLML(`<timeline width="640" height="360" fps="30"><track kind="video"></track></timeline>`)
	if err != nil {
		t.Fatal(err)
	}
	if got := MotionSourcesForDocument(none, ""); len(got) != 0 {
		t.Fatalf("no motion overlays should carry no components, got %v", got)
	}
}

func TestExampleMotionPluginsValidate(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "motion-plugins")
	found := 0
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Name() != "component.json" {
			return nil
		}
		found++
		check := ValidateMotionPackage(filepath.Dir(path))
		if !check.OK {
			t.Fatalf("example %s invalid: %+v", filepath.Dir(path), check.Issues)
		}
		if check.ID == "" {
			t.Fatalf("example %s has no id", filepath.Dir(path))
		}
		return nil
	})
	if found == 0 {
		t.Fatalf("no motion plugin examples found under %s", root)
	}
}
