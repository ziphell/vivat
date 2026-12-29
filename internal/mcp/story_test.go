package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
)

func TestStoryToolRegisteredAndCatalog(t *testing.T) {
	if _, ok := BuildHandlers()["vivat_story"]; !ok {
		t.Fatal("vivat_story handler is not registered")
	}
	text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "devices"})
	if isErr || !strings.Contains(text, "builtin/foreshadow") || !strings.Contains(text, "builtin/quest-chain") {
		t.Fatalf("devices = %s (isErr=%v)", text, isErr)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "device", "device": "foreshadow"})
	if isErr || !strings.Contains(text, `"label":"伏笔"`) {
		t.Fatalf("device show = %s (isErr=%v)", text, isErr)
	}
	if _, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "nope"}); !isErr {
		t.Fatal("unknown action must be an error")
	}
}

func TestStoryToolDocumentFlow(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epM")
	outTimeline := filepath.Join(t.TempDir(), "cutM")

	text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "create", "path": dir, "name": "密信"})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"revision":0`) {
		t.Fatalf("create = %s (isErr=%v)", text, isErr)
	}
	if _, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "create", "path": dir}); !isErr {
		t.Fatal("create over existing without force must fail")
	}

	ops := []any{
		map[string]any{"op": "add_character", "id": "lin", "name": "林", "goal": "查清真相"},
		map[string]any{"op": "add_character", "id": "mo", "name": "莫"},
		map[string]any{"op": "add_fact", "id": "fact:rain", "text": "今夜大雨", "public": true},
		map[string]any{"op": "add_fact", "id": "fact:betray", "text": "莫家已叛变"},
		map[string]any{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		map[string]any{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "林撞见密信"},
		map[string]any{"op": "add_block", "beat": "b1", "id": "l1", "kind": "dialogue", "character": "lin", "text": "谁？"},
		map[string]any{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "雨巷", "timeOfDay": "NIGHT", "pov": "mo", "characters": []any{"mo"}},
		map[string]any{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "turn", "summary": "莫盘算"},
		map[string]any{"op": "add_block", "beat": "b2", "id": "a2", "kind": "action", "text": "莫走进雨夜。", "mentions": []any{"fact:rain"}},
		map[string]any{"op": "add_knowledge", "character": "lin", "fact": "fact:betray", "at": "sc1", "via": "witnessed"},
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "apply", "path": dir, "ops": ops, "expected_revision": 0})
	if isErr || !strings.Contains(text, `"revision":1`) || !strings.Contains(text, `"createdIds"`) {
		t.Fatalf("apply = %s (isErr=%v)", text, isErr)
	}
	// Stale revision is a conflict.
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "apply", "path": dir, "ops": map[string]any{"op": "set_meta", "name": "x"}, "expected_revision": 0})
	if !isErr || !strings.Contains(text, "revision conflict") {
		t.Fatalf("conflict = %s (isErr=%v)", text, isErr)
	}

	// Clean check.
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "check", "path": dir})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"characters":2`) {
		t.Fatalf("check = %s (isErr=%v)", text, isErr)
	}

	// POV packet for Mo at sc2: the secret is not among what Mo knows (it is a red line, secrets).
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "pov", "path": dir, "scene": "sc2"})
	if isErr || !strings.Contains(text, "fact:rain") || !strings.Contains(text, `"secrets"`) {
		t.Fatalf("pov = %s (isErr=%v)", text, isErr)
	}
	var povPayload struct {
		Context struct {
			Knows []struct {
				Fact string `json:"fact"`
			} `json:"knows"`
		} `json:"context"`
	}
	if err := json.Unmarshal([]byte(text), &povPayload); err != nil {
		t.Fatalf("pov payload = %s (%v)", text, err)
	}
	for _, kf := range povPayload.Context.Knows {
		if kf.Fact == "fact:betray" {
			t.Fatalf("secret listed as known: %s", text)
		}
	}
	// POV for Lin includes it.
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "pov", "path": dir, "scene": "sc2", "character": "lin"})
	if isErr || !strings.Contains(text, "莫家已叛变") {
		t.Fatalf("lin pov = %s (isErr=%v)", text, isErr)
	}

	// Leak: Mo's scene mentions the secret → check ok false with knowledge_leak.
	leak := []any{map[string]any{"op": "update_block", "block": "a2", "mentions": []any{"fact:rain", "fact:betray"}}}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "apply", "path": dir, "ops": leak, "expected_revision": 1}); isErr {
		t.Fatalf("apply leak = %s", text)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "check", "path": dir})
	if isErr || !strings.Contains(text, `"ok":false`) || !strings.Contains(text, "knowledge_leak") {
		t.Fatalf("leak check = %s (isErr=%v)", text, isErr)
	}
	// Fix by recording Mo learning it at sc2.
	fix := []any{map[string]any{"op": "add_knowledge", "character": "mo", "fact": "fact:betray", "at": "sc2", "via": "toldBy:lin"}}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "apply", "path": dir, "ops": fix, "expected_revision": 2}); isErr {
		t.Fatalf("apply fix = %s", text)
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "check", "path": dir}); isErr || !strings.Contains(text, `"ok":true`) {
		t.Fatalf("check after fix = %s (isErr=%v)", text, isErr)
	}

	// Replay simulation reports the beats and steps.
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "simulate", "path": dir})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"steps"`) || !strings.Contains(text, `"beats":2`) || !strings.Contains(text, `"reachable":2`) {
		t.Fatalf("simulate = %s (isErr=%v)", text, isErr)
	}

	// Export script view.
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "export", "path": dir, "form": "script"})
	if isErr || !strings.Contains(text, "INT. 茶楼 - NIGHT") || !strings.Contains(text, "谁？") {
		t.Fatalf("export = %s (isErr=%v)", text, isErr)
	}

	// Instantiate a device via the catalog.
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{
		"action": "instantiate", "path": dir, "scene": "sc2", "device": "foreshadow",
		"params": map[string]any{"subject": "密信"}, "expected_revision": 3,
	})
	if isErr || !strings.Contains(text, "foreshadow-1") || !strings.Contains(text, "foreshadow-2") {
		t.Fatalf("instantiate = %s (isErr=%v)", text, isErr)
	}

	// Project to a TLML timeline.
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "to_timeline", "path": dir, "out": outTimeline})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"captions"`) {
		t.Fatalf("to_timeline = %s (isErr=%v)", text, isErr)
	}
	if _, err := os.Stat(filepath.Join(outTimeline, "index.tlml.html")); err != nil {
		t.Fatalf("timeline not written: %v", err)
	}
	var projected struct {
		Result struct {
			Captions int     `json:"captions"`
			Duration float64 `json:"duration"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(text), &projected); err != nil || projected.Result.Captions != 1 || projected.Result.Duration <= 0 {
		t.Fatalf("to_timeline payload = %s (%v)", text, err)
	}
}

func TestStoryToolKernelFlow(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epK")

	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "kernel_create", "path": dir, "name": "雨夜 IP"}); isErr || !strings.Contains(text, `"revision":0`) {
		t.Fatalf("kernel_create = %s (isErr=%v)", text, isErr)
	}
	kops := []any{
		map[string]any{"op": "add_character", "id": "lin", "name": "林"},
		map[string]any{"op": "add_event", "id": "e1", "title": "雨夜结盟", "characters": []any{"lin"}},
		map[string]any{"op": "add_event", "id": "e2", "title": "莫家背叛", "requires": []any{"e1"}},
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "kernel_apply", "path": dir, "ops": kops, "expected_revision": 0}); isErr || !strings.Contains(text, `"revision":1`) {
		t.Fatalf("kernel_apply = %s (isErr=%v)", text, isErr)
	}
	text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "kernel_check", "path": dir})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"events":2`) {
		t.Fatalf("kernel_check = %s (isErr=%v)", text, isErr)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "kernel_show", "path": dir})
	if isErr || !strings.Contains(text, "雨夜结盟") {
		t.Fatalf("kernel_show = %s (isErr=%v)", text, isErr)
	}

	// Script in the same dir: anchored check with kernel.
	if _, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "create", "path": dir, "name": "雨夜 剧本"}); isErr {
		t.Fatal("script create failed")
	}
	sops := []any{
		map[string]any{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "characters": []any{"lin"}},
		map[string]any{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "结盟", "covers": []any{"e1"}},
		map[string]any{"op": "set_meta", "omits": []any{"e2"}},
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "apply", "path": dir, "ops": sops, "expected_revision": 0}); isErr {
		t.Fatalf("script apply = %s", text)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "check", "path": dir})
	if isErr || !strings.Contains(text, `"kernel":"ip.xml"`) || !strings.Contains(text, `"ok":true`) {
		t.Fatalf("anchored check = %s (isErr=%v)", text, isErr)
	}
	// Unknown kernel event fails check.
	bad := []any{map[string]any{"op": "update_beat", "beat": "b1", "covers": []any{"e1", "e404"}}}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "apply", "path": dir, "ops": bad, "expected_revision": 1}); isErr {
		t.Fatalf("bad anchoring apply = %s", text)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "check", "path": dir})
	if isErr || !strings.Contains(text, "kernel_unknown_event") || !strings.Contains(text, `"ok":false`) {
		t.Fatalf("kernel error check = %s (isErr=%v)", text, isErr)
	}
}

func TestStoryLeakScanTool(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epML")
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "create", "path": dir, "name": "密信"}); isErr {
		t.Fatalf("create = %s", text)
	}
	ops := []any{
		map[string]any{"op": "add_character", "id": "lin", "name": "林"},
		map[string]any{"op": "add_fact", "id": "fact:rain", "text": "今夜大雨", "public": true},
		map[string]any{"op": "add_fact", "id": "fact:betray", "text": "莫家已叛变"},
		map[string]any{"op": "add_fact", "id": "fact:letter", "text": "那封信在莫手里"},
		map[string]any{"op": "add_knowledge", "character": "lin", "fact": "fact:betray", "at": "sc1", "via": "witnessed"},
		map[string]any{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin"}},
		map[string]any{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "开场"},
		map[string]any{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "林倚窗，想着那封信。"},
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "apply", "path": dir, "ops": ops, "expected_revision": 0}); isErr {
		t.Fatalf("apply = %s", text)
	}
	oldAsk := storyLeakAsk
	t.Cleanup(func() { storyLeakAsk = oldAsk })
	var gotProvider, gotModel, gotPrompt string
	storyLeakAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		gotProvider, gotModel, gotPrompt = provider, model, prompt
		return `{"findings":[{"block":"a1","fact":"fact:letter","quote":"想着那封信","reason":"林还没收到信","confidence":0.9}]}`, nil
	}
	text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "leakscan", "path": dir, "provider": "p1", "model": "m1"})
	if isErr || !strings.Contains(text, `"ok":false`) || !strings.Contains(text, "knowledge_leak_llm") || !strings.Contains(text, "fact:letter") || !strings.Contains(text, `"block":"a1"`) {
		t.Fatalf("leakscan = %s (isErr=%v)", text, isErr)
	}
	if gotProvider != "p1" || gotModel != "m1" || !strings.Contains(gotPrompt, "SECRET FACTS") || !strings.Contains(gotPrompt, "fact:letter") {
		t.Fatalf("ask provider=%q model=%q prompt=%s", gotProvider, gotModel, gotPrompt)
	}
	storyLeakAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		return `{"findings":[]}`, nil
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "leakscan", "path": dir})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"units":1`) {
		t.Fatalf("clean leakscan = %s (isErr=%v)", text, isErr)
	}
	// Same content + parameters → cached (the model is not called); refresh=true recomputes.
	storyLeakAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		return "", fmt.Errorf("model offline")
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "leakscan", "path": dir})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"cached":true`) {
		t.Fatalf("cached leakscan = %s (isErr=%v)", text, isErr)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "leakscan", "path": dir, "refresh": true})
	if !isErr || !strings.Contains(text, "model offline") {
		t.Fatalf("refresh leakscan = %s (isErr=%v)", text, isErr)
	}
}

func TestStoryPersonaScanTool(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epMP")
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "create", "path": dir, "name": "人设"}); isErr {
		t.Fatalf("create = %s", text)
	}
	ops := []any{
		map[string]any{"op": "add_character", "id": "lin", "name": "林", "want": "查清真相"},
		map[string]any{"op": "add_state", "character": "lin", "at": "sc1", "goal": "查清真相", "tension": "嘴硬心软"},
		map[string]any{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin"}},
		map[string]any{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "林拒绝求助"},
		map[string]any{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "林冷冷地拒绝了求助。"},
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "apply", "path": dir, "ops": ops, "expected_revision": 0}); isErr {
		t.Fatalf("apply = %s", text)
	}
	oldAsk := storyPersonaAsk
	t.Cleanup(func() { storyPersonaAsk = oldAsk })
	storyPersonaAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		return `{"findings":[{"block":"a1","issue":"out_of_character","quote":"冷冷地拒绝","reason":"嘴硬心软","confidence":0.9}]}`, nil
	}
	text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "personascan", "path": dir, "provider": "p1", "model": "m1"})
	if isErr || !strings.Contains(text, `"ok":false`) || !strings.Contains(text, "persona_drift") || !strings.Contains(text, `"block":"a1"`) {
		t.Fatalf("personascan = %s (isErr=%v)", text, isErr)
	}
	storyPersonaAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		return `{"findings":[]}`, nil
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "personascan", "path": dir})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"units":1`) {
		t.Fatalf("clean personascan = %s (isErr=%v)", text, isErr)
	}
}

func TestStoryPlausibilityScanTool(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epPL")
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "create", "path": dir, "name": "别关机"}); isErr {
		t.Fatalf("create = %s", text)
	}
	ops := []any{
		map[string]any{"op": "add_fact", "id": "fact:phone", "text": "老人机是 2005 年款"},
		map[string]any{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "老楼", "timeOfDay": "NIGHT", "storyTime": "2005 年冬", "pov": "lin", "characters": []any{"lin"}},
		map[string]any{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "老人机响起"},
		map[string]any{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "她把语音存进 SIM 卡。"},
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "apply", "path": dir, "ops": ops, "expected_revision": 0}); isErr {
		t.Fatalf("apply = %s", text)
	}
	oldAsk := storyPlausibilityAsk
	t.Cleanup(func() { storyPlausibilityAsk = oldAsk })
	var gotPrompt string
	storyPlausibilityAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		gotPrompt = prompt
		return `{"findings":[{"block":"a1","issue":"physics","quote":"语音存进 SIM 卡","reason":"SIM 卡不能存储录音","confidence":0.9}]}`, nil
	}
	text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "plausibilityscan", "path": dir, "provider": "p1", "model": "m1"})
	if isErr || !strings.Contains(text, `"ok":false`) || !strings.Contains(text, "plausibility_llm") || !strings.Contains(text, `"block":"a1"`) {
		t.Fatalf("plausibilityscan = %s (isErr=%v)", text, isErr)
	}
	if !strings.Contains(gotPrompt, "STORY FACTS") || !strings.Contains(gotPrompt, "2005 年冬") || !strings.Contains(gotPrompt, "[a1] action") {
		t.Fatalf("ask prompt = %s", gotPrompt)
	}
	storyPlausibilityAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		return `{"findings":[]}`, nil
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "plausibilityscan", "path": dir})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"units":1`) {
		t.Fatalf("clean plausibilityscan = %s (isErr=%v)", text, isErr)
	}
}

func TestStorySeriesTool(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	root := t.TempDir()
	text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "series_create", "path": root, "name": "雨夜"})
	if isErr || !strings.Contains(text, `"name":"雨夜"`) {
		t.Fatalf("series_create = %s (isErr=%v)", text, isErr)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "series_apply", "path": root, "expected_revision": 0,
		"ops": []any{map[string]any{"op": "add_episode", "id": "ep01", "path": "ep01"}}})
	if isErr || !strings.Contains(text, `"revision":1`) {
		t.Fatalf("series_apply = %s (isErr=%v)", text, isErr)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "series_show", "path": root})
	if isErr || !strings.Contains(text, "ep01") {
		t.Fatalf("series_show = %s (isErr=%v)", text, isErr)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "series_outline", "path": root})
	if isErr || !strings.Contains(text, `"outline"`) || !strings.Contains(text, `"exists":false`) {
		t.Fatalf("series_outline = %s (isErr=%v)", text, isErr)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "series_grep", "path": root, "pattern": "雨"})
	if isErr || !strings.Contains(text, `"skipped"`) {
		t.Fatalf("series_grep = %s (isErr=%v)", text, isErr)
	}
	// ep01/script.xml does not exist yet: series_check reports it and ok=false.
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "series_check", "path": root})
	if isErr || !strings.Contains(text, `"ok":false`) || !strings.Contains(text, "series_episode_missing") {
		t.Fatalf("series_check missing = %s (isErr=%v)", text, isErr)
	}
	// Create the episode and check again.
	epDir := filepath.Join(root, "ep01")
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "create", "path": epDir, "name": "第一集"}); isErr {
		t.Fatalf("create ep01 = %s", text)
	}
	ops := []any{
		map[string]any{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "goal": "g", "conflict": "c", "outcome": "o"},
		map[string]any{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "开场"},
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "apply", "path": epDir, "ops": ops}); isErr {
		t.Fatalf("apply ep01 = %s", text)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "series_check", "path": root})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"episodes"`) {
		t.Fatalf("series_check = %s (isErr=%v)", text, isErr)
	}
}

func TestStoryNavTool(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	root := t.TempDir()
	dir := filepath.Join(root, "ep01")
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "create", "path": dir, "name": "导航"}); isErr {
		t.Fatalf("create = %s", text)
	}
	ops := []any{
		map[string]any{"op": "add_character", "id": "lin", "name": "林"},
		map[string]any{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin"}, "goal": "g", "conflict": "c", "outcome": "o"},
		map[string]any{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "林开口"},
		map[string]any{"op": "add_block", "beat": "b1", "id": "l1", "kind": "dialogue", "character": "lin", "text": "茶凉了。"},
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "apply", "path": dir, "ops": ops}); isErr {
		t.Fatalf("apply = %s", text)
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "outline", "path": dir, "depth": "beat"}); isErr || !strings.Contains(text, `"id":"b1"`) || !strings.Contains(text, `"goal":"g"`) {
		t.Fatalf("outline = %s (isErr=%v)", text, isErr)
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "read", "path": dir, "id": "l1"}); isErr || !strings.Contains(text, "茶凉了") || !strings.Contains(text, `"kind":"block"`) {
		t.Fatalf("read = %s (isErr=%v)", text, isErr)
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "grep", "path": dir, "pattern": "茶凉"}); isErr || !strings.Contains(text, `"kind":"block"`) || !strings.Contains(text, `"block":"l1"`) {
		t.Fatalf("grep = %s (isErr=%v)", text, isErr)
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "refs", "path": dir, "id": "lin"}); isErr || !strings.Contains(text, `"pov"`) || !strings.Contains(text, `"dialogue"`) {
		t.Fatalf("refs = %s (isErr=%v)", text, isErr)
	}
	if _, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "read", "path": dir, "id": "nope"}); !isErr {
		t.Fatal("read of unknown id should be an error")
	}
}

func TestStoryShotsTool(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epMShots")
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "create", "path": dir, "name": "密信"}); isErr {
		t.Fatalf("create = %s", text)
	}
	scriptOps := []any{
		map[string]any{"op": "add_character", "id": "lin", "name": "林"},
		map[string]any{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin"}, "goal": "g", "conflict": "c", "outcome": "o"},
		map[string]any{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "对峙"},
		map[string]any{"op": "add_block", "beat": "b1", "id": "s1", "kind": "shot", "framing": "特写", "movement": "缓推", "durationSec": 2.0, "text": "林低头看纸条"},
		map[string]any{"op": "add_block", "beat": "b1", "id": "s2", "kind": "shot", "framing": "全景", "text": "茶楼外雨夜"},
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "apply", "path": dir, "ops": scriptOps, "expected_revision": 0}); isErr {
		t.Fatalf("apply script = %s", text)
	}
	// ledger absent → shots_show reports the create hint.
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "shots_show", "path": dir}); !isErr || !strings.Contains(text, "no shots ledger") {
		t.Fatalf("missing ledger = %s (isErr=%v)", text, isErr)
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "shots_create", "path": dir}); isErr || !strings.Contains(text, "shots.xml") || !strings.Contains(text, `"name":"密信"`) {
		t.Fatalf("shots_create = %s (isErr=%v)", text, isErr)
	}
	shotsOps := []any{
		map[string]any{"op": "set_meta", "stylePrompt": "冷色雨夜", "provider": "p1", "model": "m1"},
		map[string]any{"op": "add_shot", "block": "s1", "selected": "asset:asset_s1", "approved": true, "prompt": "特写纸条"},
		map[string]any{"op": "add_shot", "block": "s2"},
	}
	text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "shots_apply", "path": dir, "expected_revision": 0, "ops": shotsOps})
	if isErr || !strings.Contains(text, `"revision":1`) || !strings.Contains(text, `"changed":true`) || !strings.Contains(text, `"diff":`) {
		t.Fatalf("shots_apply = %s (isErr=%v)", text, isErr)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "shots_show", "path": dir})
	if isErr || !strings.Contains(text, `"total":2`) || !strings.Contains(text, `"approved":1`) || !strings.Contains(text, `"unproduced":1`) || !strings.Contains(text, `"status":"approved"`) {
		t.Fatalf("shots_show = %s (isErr=%v)", text, isErr)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "shots_show", "path": dir, "block": "s1"})
	if isErr || !strings.Contains(text, `"requirement"`) || !strings.Contains(text, `"text":"林低头看纸条"`) || !strings.Contains(text, `"fingerprint"`) || len(text) == 0 {
		t.Fatalf("shots_show block = %s (isErr=%v)", text, isErr)
	}
	// check: unproduced + missing selected asset warnings, ok true; require=approved fails with unmet s2.
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "shots_check", "path": dir})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, "shot_unproduced") || !strings.Contains(text, "shot_asset_missing") {
		t.Fatalf("shots_check = %s (isErr=%v)", text, isErr)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "shots_check", "path": dir, "require": "approved"})
	if isErr || !strings.Contains(text, `"ok":false`) || !strings.Contains(text, `"unmet":["s2"]`) {
		t.Fatalf("shots_check require = %s (isErr=%v)", text, isErr)
	}
	// produce (dry run): provider/model from the args, plan returned, meta tags the take.
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ark": {Protocol: "volcengine-ark-video", APIKey: "k", BaseURL: "https://ark.example.test", Models: []string{"seedance"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "shots_produce", "path": dir, "block": "s1", "capability": "video", "provider": "ark", "model": "seedance", "dry_run": true})
	if isErr || !strings.Contains(text, `"dryRun":true`) || !strings.Contains(text, `"plan"`) || !strings.Contains(text, "林低头看纸条") || !strings.Contains(text, "seedance") {
		t.Fatalf("shots_produce = %s (isErr=%v)", text, isErr)
	}
	// shots_attach links an ordinary generation job (no meta) as a take.
	store := jobs.NewStore(config.Home())
	now := time.Now().UTC()
	if err := store.Save(jobs.Job{ID: "job_mcp_plain", Kind: "generate", Status: jobs.StatusSucceeded, Provider: "ark", Model: "seedance",
		Prompt: "茶楼外雨夜", Assets: []string{"asset_mcp_plain"}, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "shots_attach", "path": dir, "block": "s2", "job": "job_mcp_plain", "note": "ordinary gen"})
	if isErr || !strings.Contains(text, `"changed":true`) || !strings.Contains(text, `"revision":2`) {
		t.Fatalf("shots_attach = %s (isErr=%v)", text, isErr)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "shots_show", "path": dir, "block": "s2"})
	if isErr || !strings.Contains(text, `"job":"job_mcp_plain"`) || !strings.Contains(text, `"linked":true`) || !strings.Contains(text, `"asset_mcp_plain"`) {
		t.Fatalf("shots_show after attach = %s (isErr=%v)", text, isErr)
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "shots_attach", "path": dir, "block": "s2", "job": "job_mcp_plain", "asset": "asset_x"}); !isErr || !strings.Contains(text, "exactly one") {
		t.Fatalf("shots_attach both = %s (isErr=%v)", text, isErr)
	}
	// story check carries shotsCoverage.
	text, _ = callTool(t, []string{"core"}, "vivat_story", map[string]any{"action": "check", "path": dir})
	if !strings.Contains(text, `"shotsCoverage"`) {
		t.Fatalf("check coverage = %s", text)
	}
}
