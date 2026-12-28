package story

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const acmePackJSON = `{
  "name": "acme",
  "devices": [
    {
      "id": "acme/price-tag",
      "version": 1,
      "category": "structure",
      "label": "价格牌",
      "when": "需要亮出价格的瞬间",
      "guidance": "价格必须和前文铺垫的目标一致。",
      "params": [
        {"key": "price", "label": "价格", "type": "string", "default": "¥99"},
        {"key": "style", "label": "样式", "type": "enum", "options": ["tag", "banner"], "default": "tag"},
        {"key": "hold", "label": "停留秒数", "type": "number", "default": 2, "min": 1, "max": 5}
      ],
      "beats": [
        {"key": "offer", "role": "turn", "device": true, "summary": "亮出价格：{price}", "tags": ["promo"]},
        {"key": "close", "role": "payoff", "summary": "成交拍板"}
      ]
    }
  ]
}`

func packCodes(report *DevicePackReport) map[string]int {
	codes := map[string]int{}
	for _, issue := range report.Issues {
		codes[issue.Code]++
	}
	return codes
}

func TestDevicePackValidateInstallInstantiate(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	src := filepath.Join(t.TempDir(), "acme.json")
	if err := os.WriteFile(src, []byte(acmePackJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	report := CheckDevicePackFile(src)
	if !report.OK || report.Name != "acme" || report.Devices != 1 || len(report.Issues) != 0 {
		t.Fatalf("validate report = %+v", report)
	}
	// Builtin catalog still lists builtin devices only before install.
	if _, ok := DeviceByID("acme/price-tag"); ok {
		t.Fatal("user device visible before install")
	}

	dest, report, err := InstallDevicePack(src, "", false)
	if err != nil {
		t.Fatalf("install: %v (%+v)", err, report)
	}
	if filepath.Base(dest) != "acme.json" || filepath.Dir(dest) != DevicePacksDir() {
		t.Fatalf("dest = %s (dir %s)", dest, DevicePacksDir())
	}
	dev, ok := DeviceByID("acme/price-tag")
	if !ok || dev.Source != "user" || dev.Label != "价格牌" {
		t.Fatalf("installed device = %+v %v", dev, ok)
	}
	if b, ok := DeviceByID("foreshadow"); !ok || b.Source != "builtin" {
		t.Fatalf("builtin source = %+v %v", b, ok)
	}

	// Instantiate the user device in a scene: templates & params work like builtins.
	doc := New("t", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "店", "timeOfDay": "DAY"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "开场"},
	)
	ops, err := DeviceOps(doc, "sc1", "acme/price-tag", map[string]any{"price": "¥199"})
	if err != nil {
		t.Fatalf("device ops: %v", err)
	}
	if len(ops) != 2 {
		t.Fatalf("ops = %d", len(ops))
	}
	next, _, err := Apply(doc, ops)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	beats := next.Scenes[0].Beats
	if beats[1].ID != "price-tag-1" || beats[1].Device != "acme/price-tag" || !strings.Contains(beats[1].Summary, "¥199") || beats[2].ID != "price-tag-2" || beats[2].Role != RolePayoff {
		t.Fatalf("instantiated beats = %+v", beats)
	}
	if report := Check(next, "x"); !report.OK || len(dropCode(report.Issues, "scene_spine_missing")) != 0 {
		t.Fatalf("check issues = %+v", report.Issues)
	}

	// Installed packs listing.
	packs := InstalledDevicePacks()
	if len(packs) != 1 || packs[0].File != "acme.json" || !packs[0].OK || packs[0].Devices != 1 {
		t.Fatalf("installed packs = %+v", packs)
	}

	// Re-installing without force fails; with force succeeds.
	if _, _, err := InstallDevicePack(src, "", false); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("re-install error = %v", err)
	}
	if _, _, err := InstallDevicePack(src, "", true); err != nil {
		t.Fatalf("force re-install: %v", err)
	}

	// A second pack claiming the same id is rejected (cross-pack collision).
	dup := strings.Replace(acmePackJSON, `"name": "acme"`, `"name": "acme2"`, 1)
	dupSrc := filepath.Join(t.TempDir(), "acme2.json")
	if err := os.WriteFile(dupSrc, []byte(dup), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, report, err := InstallDevicePack(dupSrc, "acme2", false); err == nil || report == nil || packCodes(report)["device_id_duplicate"] != 1 {
		t.Fatalf("dup pack install = %v (%+v)", err, report)
	}

	if err := RemoveDevicePack("acme"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, ok := DeviceByID("acme/price-tag"); ok {
		t.Fatal("user device still visible after remove")
	}
	if err := RemoveDevicePack("acme"); err == nil {
		t.Fatal("removing a missing pack must fail")
	}
	if err := RemoveDevicePack("../evil"); err == nil {
		t.Fatal("unsafe pack name must be rejected")
	}
}

func TestDevicePackValidationErrors(t *testing.T) {
	base := func() map[string]any {
		var m map[string]any
		if err := json.Unmarshal([]byte(acmePackJSON), &m); err != nil {
			t.Fatal(err)
		}
		pack := m["devices"].([]any)[0].(map[string]any)
		return pack
	}
	checkPack := func(t *testing.T, pack map[string]any) *DevicePackReport {
		t.Helper()
		raw, err := json.Marshal(map[string]any{"devices": []any{pack}})
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "pack.json")
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		return CheckDevicePackFile(path)
	}

	t.Run("builtin namespace reserved", func(t *testing.T) {
		p := base()
		p["id"] = "builtin/price-tag"
		if r := checkPack(t, p); r.OK || packCodes(r)["device_id_builtin"] != 1 {
			t.Fatalf("report = %+v", r)
		}
	})
	t.Run("invalid ids", func(t *testing.T) {
		for _, id := range []string{"nope", "Acme/tag", "a/b/c", "acme/", "/tag"} {
			p := base()
			p["id"] = id
			if r := checkPack(t, p); r.OK || packCodes(r)["device_id_invalid"] == 0 {
				t.Fatalf("id %q report = %+v", id, r)
			}
		}
	})
	t.Run("header fields", func(t *testing.T) {
		p := base()
		p["version"] = 0
		p["category"] = "weird"
		p["label"] = ""
		p["guidance"] = ""
		r := checkPack(t, p)
		codes := packCodes(r)
		if r.OK || codes["device_version"] != 1 || codes["device_category"] != 1 || codes["device_label_missing"] != 1 || codes["device_guidance_missing"] != 1 {
			t.Fatalf("codes = %+v", codes)
		}
	})
	t.Run("params", func(t *testing.T) {
		p := base()
		p["params"] = []any{
			map[string]any{"key": "a", "type": "enum", "options": []any{"x", "y"}, "default": "z"},
			map[string]any{"key": "a", "type": "weird"},
			map[string]any{"key": "b", "type": "number", "default": "nope"},
			map[string]any{"key": "c", "type": "number", "default": 9, "min": 1, "max": 5},
			map[string]any{"key": "d", "type": "enum"},
		}
		r := checkPack(t, p)
		codes := packCodes(r)
		if r.OK || codes["device_param_duplicate"] != 1 || codes["device_param_type"] != 1 || codes["device_param_options"] != 1 || codes["device_param_default"] < 3 {
			t.Fatalf("codes = %+v issues=%+v", codes, r.Issues)
		}
	})
	t.Run("beats", func(t *testing.T) {
		p := base()
		p["beats"] = []any{
			map[string]any{"key": "a", "role": "banter"},
			map[string]any{"key": "a", "role": "setup", "payoffKey": "missing"},
		}
		r := checkPack(t, p)
		codes := packCodes(r)
		if r.OK || codes["device_beat_duplicate"] != 1 || codes["device_beat_role"] != 1 || codes["device_beat_payoff"] != 1 {
			t.Fatalf("codes = %+v issues=%+v", codes, r.Issues)
		}
		p = base()
		p["beats"] = []any{}
		if r := checkPack(t, p); r.OK || packCodes(r)["device_beats_empty"] != 1 {
			t.Fatalf("empty beats report = %+v", r)
		}
	})
	t.Run("empty pack and parse error", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "empty.json")
		if err := os.WriteFile(path, []byte(`{"devices":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if r := CheckDevicePackFile(path); r.OK || packCodes(r)["pack_empty"] != 1 {
			t.Fatalf("empty pack = %+v", r)
		}
		bad := filepath.Join(t.TempDir(), "bad.json")
		if err := os.WriteFile(bad, []byte(`{not json`), 0o644); err != nil {
			t.Fatal(err)
		}
		if r := CheckDevicePackFile(bad); r.OK || packCodes(r)["pack_parse"] != 1 {
			t.Fatalf("bad json = %+v", r)
		}
	})
}

func TestInvalidInstalledPackIsIgnored(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	if err := os.MkdirAll(DevicePacksDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	// git a) garbage JSON; b) valid pack with an invalid device.
	if err := os.WriteFile(filepath.Join(DevicePacksDir(), "a-broken.json"), []byte(`{oops`), 0o644); err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(acmePackJSON, `"id": "acme/price-tag"`, `"id": "builtin/price-tag"`, 1)
	if err := os.WriteFile(filepath.Join(DevicePacksDir(), "b-bad.json"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, d := range Devices() {
		if d.ID == "acme/price-tag" {
			t.Fatalf("invalid pack leaked device %+v", d)
		}
	}
	packs := InstalledDevicePacks()
	if len(packs) != 2 {
		t.Fatalf("packs = %+v", packs)
	}
	for _, p := range packs {
		if p.OK {
			t.Fatalf("broken pack reported ok: %+v", p)
		}
	}
}
