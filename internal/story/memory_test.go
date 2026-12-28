package story

import (
	"strings"
	"testing"
)

func memoryTestDoc(t *testing.T) *Document {
	t.Helper()
	doc := New("密信", FormScript)
	return mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "林撞见密信", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "develop", "summary": "莫离开", "characters": []any{"lin", "mo"}},
		Op{"op": "add_block", "beat": "b2", "id": "a2", "kind": "action", "text": "莫冒雨走出茶楼。"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "雨巷", "timeOfDay": "NIGHT", "pov": "mo", "characters": []any{"mo"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b3", "role": "turn", "summary": "莫盘算"},
		Op{"op": "add_scene", "id": "sc3", "intExt": "EXT", "location": "渡口", "timeOfDay": "DAWN", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc3", "id": "b4", "role": "turn", "summary": "林出发"},
	)
}

func TestMemoryOpsAndValidation(t *testing.T) {
	doc := memoryTestDoc(t)
	next, _, err := Apply(doc, []Op{
		{"op": "add_memory", "character": "lin", "at": "b1", "text": "林记得门缝里滑进的纸条", "feeling": "警觉", "salience": 0.9, "distortion": "他以为是风", "event": "e1"},
		{"op": "add_memory", "character": "mo", "at": "b3", "text": "莫记得雨很大", "feeling": "烦躁", "event": "e2"},
	})
	if err != nil {
		t.Fatalf("add memory: %v", err)
	}
	if len(next.Memory) != 2 || next.Counts().Memory != 2 {
		t.Fatalf("memory = %+v counts=%+v", next.Memory, next.Counts())
	}
	m := next.Memory[0]
	if m.Character != "lin" || m.At != "b1" || m.Feeling != "警觉" || m.Salience != 0.9 || m.Distortion != "他以为是风" || m.Event != "e1" || m.Text != "林记得门缝里滑进的纸条" {
		t.Fatalf("memory entry = %+v", m)
	}
	// Duplicate (character, at) is refused.
	if _, _, err := Apply(next, []Op{{"op": "add_memory", "character": "lin", "at": "b1", "text": "again"}}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate memory: %v", err)
	}
	// Update feeling / salience / text / via; clear distortion.
	up, _, err := Apply(next, []Op{
		{"op": "update_memory", "character": "lin", "at": "b1", "feeling": "后悔", "salience": 1, "distortion": "", "via": "witnessed"},
	})
	if err != nil {
		t.Fatalf("update memory: %v", err)
	}
	m = up.Memory[0]
	if m.Feeling != "后悔" || m.Salience != 1 || m.Distortion != "" || m.Via != "witnessed" {
		t.Fatalf("updated memory = %+v", m)
	}
	if _, _, err := Apply(next, []Op{{"op": "update_memory", "character": "lin", "at": "b1", "salience": 1.5}}); err == nil || !strings.Contains(err.Error(), "salience") {
		t.Fatalf("salience bounds: %v", err)
	}
	if _, _, err := Apply(next, []Op{{"op": "update_memory", "character": "lin", "at": "b1", "text": ""}}); err == nil || !strings.Contains(err.Error(), "text must not be empty") {
		t.Fatalf("empty text: %v", err)
	}
	removed, _, err := Apply(next, []Op{{"op": "remove_memory", "character": "mo", "at": "b3"}})
	if err != nil || len(removed.Memory) != 1 || removed.Memory[0].Character != "lin" {
		t.Fatalf("remove memory: %+v %v", removed.Memory, err)
	}

	// Structural validation of hand-written documents.
	cases := []struct {
		name string
		mem  Memory
		want string
	}{
		{"unknown character", Memory{Character: "ghost", At: "b1", Text: "x"}, "unknown character"},
		{"bad at", Memory{Character: "lin", At: "sc404", Text: "x"}, "not a scene or beat id"},
		{"empty text", Memory{Character: "lin", At: "b1", Text: ""}, "text is required"},
		{"salience", Memory{Character: "lin", At: "b1", Text: "x", Salience: 1.2}, "salience"},
	}
	for _, tc := range cases {
		d := memoryTestDoc(t)
		d.Memory = []Memory{tc.mem}
		if err := d.Validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: %v", tc.name, err)
		}
	}
	d := memoryTestDoc(t)
	d.Memory = []Memory{{Character: "lin", At: "b1", Text: "a"}, {Character: "lin", At: "b1", Text: "b"}}
	if err := d.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate memory") {
		t.Fatalf("duplicate memory validation: %v", err)
	}
}

func TestMemoryXMLRoundTrip(t *testing.T) {
	doc := memoryTestDoc(t)
	doc = mustApply(t, doc,
		Op{"op": "add_memory", "character": "lin", "at": "b1", "text": "林记得“纸条”滑进来", "feeling": "警觉", "salience": 0.9, "distortion": "以为是风 & <雨>", "event": "e1", "via": "witnessed"},
	)
	src := PrintXML(doc)
	want := `<memory character="lin" at="b1" feeling="警觉" salience="0.9" distortion="以为是风 &amp; &lt;雨&gt;" event="e1" via="witnessed">林记得“纸条”滑进来</memory>`
	if !strings.Contains(src, want) {
		t.Fatalf("XML missing memory:\n%s", src)
	}
	parsed, err := ParseDocumentXML([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsed.Memory) != 1 {
		t.Fatalf("memory = %+v", parsed.Memory)
	}
	m := parsed.Memory[0]
	if m.Character != "lin" || m.At != "b1" || m.Text != "林记得“纸条”滑进来" || m.Feeling != "警觉" || m.Salience != 0.9 || m.Distortion != "以为是风 & <雨>" || m.Event != "e1" || m.Via != "witnessed" {
		t.Fatalf("parsed memory = %+v", m)
	}
	if PrintXML(parsed) != src {
		t.Fatal("round trip differs")
	}
}

func TestMemoryStreamPOV(t *testing.T) {
	doc := memoryTestDoc(t)
	doc = mustApply(t, doc,
		Op{"op": "add_memory", "character": "lin", "at": "b1", "text": "林记得那晚门缝滑进的纸条", "feeling": "警觉", "salience": 0.9},
		Op{"op": "add_memory", "character": "lin", "at": "b3", "text": "莫说雨夜有人跟踪", "via": "toldBy:mo"},
	)

	// Mo at sc2: derived memories from sc1 beats where mo is in the cast.
	mo, err := BuildPOVContext(doc, "sc2", "mo")
	if err != nil {
		t.Fatal(err)
	}
	if len(mo.Memories) != 2 {
		t.Fatalf("mo memories = %+v", mo.Memories)
	}
	if mo.Memories[0].At != "b1" || mo.Memories[0].Text != "林撞见密信" || !mo.Memories[0].Derived || mo.Memories[0].Salience != 0.5 || mo.Memories[0].Scene != "sc1" {
		t.Fatalf("mo mem[0] = %+v", mo.Memories[0])
	}
	if mo.Memories[1].At != "b2" || mo.Memories[1].Text != "莫离开" {
		t.Fatalf("mo mem[1] = %+v", mo.Memories[1])
	}

	// Lin at sc2: the authored b1 memory replaces the derived one; b2 stays
	// derived (lin is the scene POV, hence present at b2). The told-by memory at
	// b3 (current scene) is not included yet.
	lin2, err := BuildPOVContext(doc, "sc2", "lin")
	if err != nil {
		t.Fatal(err)
	}
	if len(lin2.Memories) != 2 {
		t.Fatalf("lin@sc2 memories = %+v", lin2.Memories)
	}
	first := lin2.Memories[0]
	if first.At != "b1" || first.Derived || first.Text != "林记得那晚门缝滑进的纸条" || first.Feeling != "警觉" || first.Salience != 0.9 {
		t.Fatalf("lin@sc2 mem[0] = %+v", first)
	}
	if lin2.Memories[1].At != "b2" || !lin2.Memories[1].Derived {
		t.Fatalf("lin@sc2 mem[1] = %+v", lin2.Memories[1])
	}

	// Lin at sc3: b1 authored, b2 derived, b3 authored (told by mo) — chrono.
	lin3, err := BuildPOVContext(doc, "sc3", "lin")
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, m := range lin3.Memories {
		got = append(got, m.At)
	}
	if strings.Join(got, ",") != "b1,b2,b3" {
		t.Fatalf("lin@sc3 memory order = %v (%+v)", got, lin3.Memories)
	}
	if lin3.Memories[2].Via != "toldBy:mo" || lin3.Memories[2].Derived {
		t.Fatalf("told-by memory = %+v", lin3.Memories[2])
	}
}

func TestMemoryStreamFallbackAndCap(t *testing.T) {
	doc := New("长夜", FormScript)
	ops := []Op{
		{"op": "add_character", "id": "lin", "name": "林"},
		{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin"}},
	}
	for i := 1; i <= 30; i++ {
		id := "b" + itoa(i)
		ops = append(ops, Op{"op": "add_beat", "scene": "sc1", "id": id, "role": "develop", "summary": "第" + itoa(i) + "件事"})
	}
	// Beat b1's summary empty -> derived text falls back to its first block text.
	ops = append(ops,
		Op{"op": "update_beat", "beat": "b1", "summary": ""},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "林在门口站了很久，直到雨停。"},
		Op{"op": "add_memory", "character": "lin", "at": "b1", "text": "那晚他站了很久", "salience": 1},
		Op{"op": "add_scene", "id": "sc2", "intExt": "INT", "location": "屋", "timeOfDay": "DAY", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b99", "role": "turn", "summary": "次日"},
	)
	doc = mustApply(t, doc, ops...)
	ctx, err := BuildPOVContext(doc, "sc2", "lin")
	if err != nil {
		t.Fatal(err)
	}
	if len(ctx.Memories) != memoryStreamCap {
		t.Fatalf("cap not applied: %d memories", len(ctx.Memories))
	}
	// The high-salience authored memory survives; chronological order is kept.
	if ctx.Memories[0].At != "b1" || ctx.Memories[0].Derived || ctx.Memories[0].Salience != 1 {
		t.Fatalf("first memory = %+v", ctx.Memories[0])
	}
	for i := 1; i < len(ctx.Memories); i++ {
		if ctx.Memories[i].Salience != 0.5 {
			t.Fatalf("unexpected memory at %d: %+v", i, ctx.Memories[i])
		}
	}
	// Fallback from block text when a beat has no summary.
	derived := memoryStreamAt(doc, "lin", 1)
	_ = derived
	// Remove the authored entry and check b1's block fallback appears (truncated).
	doc2 := memoryTestDoc(t)
	doc2 = mustApply(t, doc2,
		Op{"op": "update_beat", "beat": "b2", "summary": ""},
		Op{"op": "add_scene", "id": "sc9", "intExt": "INT", "location": "远处", "timeOfDay": "DAY", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc9", "id": "b9", "role": "turn", "summary": "后来"},
	)
	c9, err := BuildPOVContext(doc2, "sc9", "lin")
	if err != nil {
		t.Fatal(err)
	}
	foundFallback := false
	for _, m := range c9.Memories {
		if m.At == "b2" && m.Derived && m.Text == "莫冒雨走出茶楼。" {
			foundFallback = true
		}
	}
	if !foundFallback {
		t.Fatalf("block-text fallback memory missing: %+v", c9.Memories)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func TestMemoryChecks(t *testing.T) {
	doc := memoryTestDoc(t)
	// Memory anchored at sc2 (cast: mo only) for lin without via → warning.
	noWitness := mustApply(t, doc, Op{"op": "add_memory", "character": "lin", "at": "sc2", "text": "林记得雨巷的灯"})
	report := Check(noWitness, "x")
	codes := issueCodes(report)
	if !report.OK || codes["memory_without_witness"] != 1 || report.Memory != 1 {
		t.Fatalf("expected memory_without_witness warning: ok=%v codes=%+v issues=%+v", report.OK, codes, report.Issues)
	}
	// With via (told by someone) it is not flagged.
	withVia := mustApply(t, doc, Op{"op": "add_memory", "character": "lin", "at": "sc2", "text": "莫说雨巷的灯很暗", "via": "toldBy:mo"})
	if codes := issueCodes(Check(withVia, "x")); codes["memory_without_witness"] != 0 {
		t.Fatalf("via memory wrongly flagged: %+v", Check(withVia, "x").Issues)
	}
	// Divergent accounts of the same kernel event → memory_conflict warning.
	conflict := mustApply(t, doc,
		Op{"op": "add_memory", "character": "lin", "at": "b1", "text": "纸条是莫塞进来的", "event": "e1"},
		Op{"op": "add_memory", "character": "mo", "at": "b3", "text": "那晚只有雨，没有纸条", "event": "e1"},
	)
	cr := Check(conflict, "x")
	if !cr.OK || issueCodes(cr)["memory_conflict"] != 1 {
		t.Fatalf("expected memory_conflict warning: %+v", cr.Issues)
	}
	same := mustApply(t, doc,
		Op{"op": "add_memory", "character": "lin", "at": "b1", "text": "那晚有纸条", "event": "e1"},
		Op{"op": "add_memory", "character": "mo", "at": "b3", "text": "那晚有纸条", "event": "e1"},
	)
	if codes := issueCodes(Check(same, "x")); codes["memory_conflict"] != 0 {
		t.Fatalf("same text wrongly flagged as conflict: %+v", Check(same, "x").Issues)
	}
}
