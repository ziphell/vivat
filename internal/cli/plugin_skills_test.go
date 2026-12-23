package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPluginContributesSkillOnly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	dir := filepath.Join(home, "guide-plugin")
	if err := os.MkdirAll(filepath.Join(dir, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
  "apiVersion": "yingce.plugin/v2",
  "id": "guide-only",
  "name": "Guide only",
  "version": "1.0.0",
  "contributes": {
    "skills": [
      {"name": "guide-x", "description": "Guide X usage", "path": "skills/x.md", "appliesTo": {"protocols": ["volcengine-ark-audio"], "capabilities": ["audio"]}}
    ]
  }
}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "skills", "x.md"), []byte("---\nname: guide-x\ndescription: md desc\n---\n\nGuide X body.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLIBuf("plugin", "validate", dir, "--json")
	if code != ExitOK {
		t.Fatalf("plugin validate exit=%d err=%s out=%s", code, errOut, out)
	}
	code, out, errOut = runCLIBuf("plugin", "add", dir, "--json")
	if code != ExitOK {
		t.Fatalf("plugin add exit=%d err=%s out=%s", code, errOut, out)
	}
	code, out, errOut = runCLIBuf("skill", "list", "--json")
	if code != ExitOK || !strings.Contains(out, `"name": "guide-x"`) || !strings.Contains(out, `"source": "plugin"`) || !strings.Contains(out, `"plugin": "guide-only"`) {
		t.Fatalf("skill list missing plugin skill: exit=%d out=%s err=%s", code, out, errOut)
	}
	code, out, errOut = runCLIBuf("skill", "show", "guide-x", "--json")
	if code != ExitOK || !strings.Contains(out, "Guide X body") {
		t.Fatalf("skill show plugin skill: exit=%d out=%s err=%s", code, out, errOut)
	}
	// A plugin skill whose appliesTo.protocols is unknown is rejected.
	badDir := filepath.Join(home, "bad-guide")
	if err := os.MkdirAll(filepath.Join(badDir, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	badManifest := strings.Replace(manifest, `"guide-only"`, `"bad-guide"`, 1)
	badManifest = strings.Replace(badManifest, `"guide-x"`, `"guide-bad"`, 1)
	badManifest = strings.Replace(badManifest, `"volcengine-ark-audio"`, `"no-such-protocol"`, 1)
	if err := os.WriteFile(filepath.Join(badDir, "manifest.json"), []byte(badManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, "skills", "x.md"), []byte("---\nname: guide-bad\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut = runCLIBuf("plugin", "validate", badDir, "--json")
	if code == ExitOK || !strings.Contains(errOut, "no-such-protocol") {
		t.Fatalf("unknown appliesTo protocol should fail: exit=%d err=%s", code, errOut)
	}
}
