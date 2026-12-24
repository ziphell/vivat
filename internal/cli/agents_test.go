package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vivat-ai/vivat/internal/agent"
	"github.com/vivat-ai/vivat/internal/config"
)

func decodeCLIJSON(t *testing.T, out string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	return m
}

func TestAgentsCLIListShowNewExplainRemove(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	seedAgentProvider(t, "deepseek-chat", "http://127.0.0.1:1")

	code, out, errOut := runCLIBuf("agents", "ls", "--json")
	if code != ExitOK {
		t.Fatalf("agents ls exit=%d err=%s", code, errOut)
	}
	payload := decodeCLIJSON(t, out)
	agents, _ := payload["agents"].([]any)
	if len(agents) != 3 {
		t.Fatalf("agents = %v", payload)
	}
	ids := map[string]bool{}
	for _, raw := range agents {
		m := raw.(map[string]any)
		ids[m["id"].(string)] = true
	}
	for _, want := range []string{"default", "editor", "analyst"} {
		if !ids[want] {
			t.Fatalf("missing builtin %s: %v", want, ids)
		}
	}

	code, out, errOut = runCLIBuf("agents", "explain", "editor", "--json")
	if code != ExitOK {
		t.Fatalf("explain editor exit=%d err=%s", code, errOut)
	}
	ex := decodeCLIJSON(t, out)
	comp := ex["composition"].(map[string]any)
	if comp["spec"] != "editor" || comp["provider"] != "fake" || comp["model"] != "m1" {
		t.Fatalf("editor composition = %v", comp)
	}
	pol := comp["policy"].(map[string]any)
	if pol["spend"] != "deny" || pol["write"] != "ask" {
		t.Fatalf("editor policy = %v", pol)
	}
	preloaded, _ := comp["preloaded"].([]any)
	if len(preloaded) != 1 || preloaded[0] != "timeline-editing" {
		t.Fatalf("editor preloaded = %v", preloaded)
	}
	if facts, _ := ex["facts"].(map[string]any); facts["publicUrl"].(map[string]any)["ready"] != false {
		t.Fatalf("facts = %v", facts)
	}

	// Scaffold a user spec extending editor, then show/explain it.
	code, out, errOut = runCLIBuf("agents", "new", "mycut", "--from", "editor", "--json")
	if code != ExitOK {
		t.Fatalf("agents new exit=%d err=%s", code, errOut)
	}
	created := decodeCLIJSON(t, out)
	path := created["path"].(string)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("spec file missing: %v", err)
	}
	code, out, errOut = runCLIBuf("agents", "show", "mycut", "--json")
	if code != ExitOK || !strings.Contains(out, "timeline-editing") || !strings.Contains(out, `"spend": "deny"`) {
		t.Fatalf("agents show should expose the merged spec: exit=%d out=%s err=%s", code, out, errOut)
	}
	code, out, errOut = runCLIBuf("agents", "explain", "mycut", "--json")
	if code != ExitOK {
		t.Fatalf("explain mycut exit=%d err=%s", code, errOut)
	}
	my := decodeCLIJSON(t, out)
	if my["composition"].(map[string]any)["policy"].(map[string]any)["spend"] != "deny" {
		t.Fatalf("inherited policy missing: %v", my)
	}

	// rm removes the user spec; builtins cannot be removed.
	code, _, _ = runCLIBuf("agents", "rm", "mycut", "--json")
	if code != ExitOK {
		t.Fatalf("agents rm exit=%d", code)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("spec still exists after rm: %v", err)
	}
	code, _, errOut = runCLIBuf("agents", "rm", "default", "--json")
	if code == ExitOK || !strings.Contains(errOut, "built in") {
		t.Fatalf("removing builtin should fail: exit=%d err=%s", code, errOut)
	}
}

func TestCapabilitiesCLI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"fake": {Protocol: "deepseek-chat", APIKey: "k", Models: []string{"m1"}},
			"ark":  {Protocol: "volcengine-ark-audio", APIKey: "k", Models: []string{"doubao-seed-audio-1-5-261128"}},
		},
		Models: config.Models{Defaults: map[string]string{"text": "fake/m1"}},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}

	code, out, errOut := runCLIBuf("capabilities", "ls", "--json")
	if code != ExitOK {
		t.Fatalf("capabilities ls exit=%d err=%s", code, errOut)
	}
	all := decodeCLIJSON(t, out)
	facts := all["facts"].(map[string]any)
	if facts["models"] != float64(2) || facts["publicUrl"].(map[string]any)["ready"] != false {
		t.Fatalf("facts = %v", facts)
	}
	if all["count"].(float64) < 14 {
		t.Fatalf("capabilities count = %v", all["count"])
	}

	code, out, errOut = runCLIBuf("capabilities", "ls", "--kind", "skill", "--for", "ark/doubao-seed-audio-1-5-261128", "--json")
	if code != ExitOK {
		t.Fatalf("capabilities --for exit=%d err=%s", code, errOut)
	}
	forPayload := decodeCLIJSON(t, out)
	names := map[string]bool{}
	for _, raw := range forPayload["capabilities"].([]any) {
		names[raw.(map[string]any)["name"].(string)] = true
	}
	if !names["seed-audio-1-5"] {
		t.Fatalf("--for audio model should include seed-audio-1-5: %v", names)
	}

	code, out, errOut = runCLIBuf("capabilities", "show", "seed-audio-1-5", "--json")
	if code != ExitOK {
		t.Fatalf("capabilities show exit=%d err=%s", code, errOut)
	}
	show := decodeCLIJSON(t, out)
	capd := show["capability"].(map[string]any)
	if capd["kind"] != "skill" || capd["source"] != "bundled" {
		t.Fatalf("capability = %v", capd)
	}
	matched, _ := show["matchedModels"].([]any)
	if len(matched) != 1 || matched[0] != "ark://doubao-seed-audio-1-5-261128" {
		t.Fatalf("matchedModels = %v", show["matchedModels"])
	}
	code, out, errOut = runCLIBuf("capabilities", "show", "vivat_generate", "--json")
	if code != ExitOK {
		t.Fatalf("show tool exit=%d err=%s", code, errOut)
	}
	tool := decodeCLIJSON(t, out)["capability"].(map[string]any)
	if tool["kind"] != "tool" || tool["policy"] != "spend" {
		t.Fatalf("tool descriptor = %v", tool)
	}

	// models list JSON carries usageSkills / mediaTransports / limitations.
	code, out, errOut = runCLIBuf("models", "list", "--json")
	if code != ExitOK {
		t.Fatalf("models list exit=%d err=%s", code, errOut)
	}
	models := decodeCLIJSON(t, out)["models"].([]any)
	var audio map[string]any
	for _, raw := range models {
		m := raw.(map[string]any)
		if m["id"] == "doubao-seed-audio-1-5-261128" && m["ref"] == "ark://doubao-seed-audio-1-5-261128" {
			audio = m
		}
	}
	if audio == nil {
		t.Fatalf("audio model missing: %v", models)
	}
	usage, _ := audio["usageSkills"].([]any)
	if len(usage) != 1 || usage[0] != "seed-audio-1-5" {
		t.Fatalf("usageSkills = %v", audio["usageSkills"])
	}
	transports, _ := audio["mediaTransports"].(map[string]any)
	if transports["video"] != "url" {
		t.Fatalf("mediaTransports = %v", audio["mediaTransports"])
	}
	lims, _ := audio["limitations"].([]any)
	if len(lims) == 0 {
		t.Fatalf("expected limitations without storage.oss: %v", audio)
	}

	// Adding object storage changes the catalog on the very next call.
	oss := &config.OSS{Provider: "aliyun", Bucket: "b", Endpoint: "e", AccessKeyID: "k", AccessKeySecret: "s"}
	cfg.Storage = config.Storage{Backend: "oss", OSS: oss}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	code, out, _ = runCLIBuf("capabilities", "ls", "--json")
	if code != ExitOK {
		t.Fatal("capabilities ls after OSS failed")
	}
	if decodeCLIJSON(t, out)["facts"].(map[string]any)["publicUrl"].(map[string]any)["ready"] != true {
		t.Fatalf("publicUrl not ready after OSS: %s", out)
	}
	code, out, _ = runCLIBuf("capabilities", "show", "seed-audio-dubbing", "--json")
	if code != ExitOK {
		t.Fatal("show dubbing skill failed")
	}
	if decodeCLIJSON(t, out)["capability"].(map[string]any)["available"] != true {
		t.Fatalf("dubbing skill should be available with OSS: %s", out)
	}
}

func TestAgentCLICompositionRecordedAndSwitched(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()
	seedAgentProvider(t, "deepseek-chat", srv.URL)
	var calls int32

	runOnce := func(args ...string) (string, string) {
		code, out, errOut := runCLIBuf(append([]string{"agent"}, args...)...)
		if code != ExitOK {
			t.Fatalf("agent %v exit=%d err=%s out=%s", args, code, errOut, out)
		}
		atomic.AddInt32(&calls, 1)
		return out, errOut
	}

	out, _ := runOnce("hello", "--json", "--yes")
	if !strings.Contains(out, `"type":"composition"`) || !strings.Contains(out, `"type":"final"`) {
		t.Fatalf("first run output = %s", out)
	}
	latest := agent.LatestSession(home)
	if latest == "" {
		t.Fatal("no session created")
	}
	countCompositions := func(id string) int {
		sess, err := agent.LoadSession(home, id)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range sess.Entries {
			if e.Type == agent.EntryComposition {
				n++
			}
		}
		return n
	}
	if got := countCompositions(latest); got != 1 {
		t.Fatalf("composition entries after first run = %d", got)
	}
	// Same composition on resume: no duplicate record; recorded agent/model reused.
	runOnce("again", "--session", latest, "--json", "--yes")
	if got := countCompositions(latest); got != 1 {
		t.Fatalf("composition entries after identical resume = %d", got)
	}
	// Switching agent appends a new composition record.
	runOnce("analyse", "--session", latest, "--agent", "analyst", "--json", "--yes")
	if got := countCompositions(latest); got != 2 {
		t.Fatalf("composition entries after agent switch = %d", got)
	}
	// The session detail surfaces the last composition for resume defaults.
	comp, ok := mustLoad(t, home, latest).LastComposition()
	if !ok || comp.Spec != "analyst" || comp.Provider != "fake" || comp.Model != "m1" {
		t.Fatalf("last composition = %+v", comp)
	}
	// A following plain resume keeps using the recorded agent (no --agent flag).
	out, _ = runOnce("follow-up", "--session", latest, "--json", "--yes")
	if got := countCompositions(latest); got != 2 {
		t.Fatalf("resume should reuse the recorded agent composition, entries = %d; out=%s", got, out)
	}
	if atomic.LoadInt32(&calls) != 4 {
		t.Fatalf("runs = %d", calls)
	}
	// --agent pointing to a file also works.
	specFile := filepath.Join(home, "agents", "my-analyst.json")
	if err := os.MkdirAll(filepath.Dir(specFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specFile, []byte(`{"id":"my-analyst","extends":"analyst","instructions":"extra"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _ = runOnce("file agent", "--agent", specFile, "--json", "--yes")
	if !strings.Contains(out, `"type":"composition"`) {
		t.Fatalf("file agent output = %s", out)
	}
}

func mustLoad(t *testing.T, home, id string) *agent.Session {
	t.Helper()
	sess, err := agent.LoadSession(home, id)
	if err != nil {
		t.Fatal(err)
	}
	return sess
}

func TestFormatEntryLineComposition(t *testing.T) {
	comp := agent.Composition{
		Spec: "editor", Provider: "p", Model: "m", Tools: []string{"a", "b"},
		Policy: agent.Policy{Spend: "deny", Write: "ask"}, Digest: "abcd1234",
	}
	data, _ := json.Marshal(comp)
	line := formatEntryLine(agent.Entry{ID: "e1", Type: agent.EntryComposition, Content: string(data)})
	for _, want := range []string{"agent editor", "p/m", "2 tools", "spend=deny", "digest abcd1234"} {
		if !strings.Contains(line, want) {
			t.Fatalf("composition line missing %q: %s", want, line)
		}
	}
}
