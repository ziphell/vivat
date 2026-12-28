package story

import (
	"strings"
	"testing"
)

func xmlTestDoc(t *testing.T) *Document {
	t.Helper()
	doc := New("雨夜 & <密信>", FormScript)
	return mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林", "goal": "查清\"真相\"", "voice": "冷硬", "notes": "第一行\n第二行"},
		Op{"op": "add_fact", "id": "fact:rain", "text": "今夜大雨 & 有风", "public": true},
		Op{"op": "add_fact", "id": "fact:betray", "text": "莫家 <已叛变>"},
		Op{"op": "add_knowledge", "character": "lin", "fact": "fact:betray", "at": "sc1", "via": "witnessed", "belief": "他说\"不会\""},
		Op{"op": "set_meta", "ip": "ip.xml", "omits": []any{"e9"}, "adds": []any{"每集结尾钩子"}},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼&客栈", "timeOfDay": "NIGHT", "pov": "lin", "storyTime": "三年前", "characters": []any{"lin", "mo"}, "notes": "场注\n换行"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "setup", "summary": "林发现<密信>", "device": "foreshadow", "payoff": "b2", "tags": []any{"foreshadow", "main"}, "covers": []any{"e1", "e2"}},
		Op{"op": "add_block", "beat": "b1", "id": "l1", "kind": "dialogue", "character": "lin", "parenthetical": "低声", "text": "谁？\n（门外有脚步）", "mentions": []any{"fact:rain"}, "reveals": []any{"fact:betray"}},
		Op{"op": "add_block", "beat": "b1", "id": "s1", "kind": "shot", "framing": "特写", "movement": "缓推", "durationSec": 1.5, "ref": "asset:asset_x", "text": "门缝滑进纸条"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "林倚窗。"},
		Op{"op": "add_block", "beat": "b1", "id": "p1", "kind": "prose", "text": "第一行\n第二行 \"引号\" & <尖括号>"},
		Op{"op": "add_block", "beat": "b1", "id": "t1", "kind": "transition", "text": "cut to:"},
		Op{"op": "add_block", "beat": "b1", "id": "n1", "kind": "note", "text": "备注 [[双链]]"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "payoff", "summary": "回收", "after": "b1"},
	)
}

func TestXMLRoundTripDocument(t *testing.T) {
	doc := xmlTestDoc(t)
	xmlSrc := PrintXML(doc)
	for _, want := range []string{
		`<?xml version="1.0" encoding="UTF-8"?>`,
		`<script version="1" name="雨夜 &amp; &lt;密信&gt;" form="script" revision="1" ip="ip.xml" omits="e9" adds="每集结尾钩子">`,
		`<character id="lin" name="林" goal="查清&quot;真相&quot;" voice="冷硬" notes="第一行&#10;第二行"/>`,
		`<fact id="fact:rain" public="true">今夜大雨 &amp; 有风</fact>`,
		`<knowledge character="lin" fact="fact:betray" at="sc1" via="witnessed" belief="他说&quot;不会&quot;"/>`,
		`<scene id="sc1" intExt="INT" location="茶楼&amp;客栈" timeOfDay="NIGHT" pov="lin" storyTime="三年前" characters="lin,mo" notes="场注&#10;换行">`,
		`<beat id="b1" role="setup" summary="林发现&lt;密信&gt;" device="foreshadow" payoff="b2" tags="foreshadow,main" covers="e1,e2">`,
		`<dialogue id="l1" character="lin" parenthetical="低声" mentions="fact:rain" reveals="fact:betray">谁？`,
		`</dialogue>`,
		`<shot id="s1" framing="特写" movement="缓推" durationSec="1.5" ref="asset:asset_x">门缝滑进纸条</shot>`,
		`<action id="a1">林倚窗。</action>`,
		`<prose id="p1">第一行`,
		`第一行`,
		`<transition id="t1">cut to:</transition>`,
		`<note id="n1">备注 [[双链]]</note>`,
		`<beat id="b2" role="payoff" summary="回收"/>`,
		`</script>`,
	} {
		if !strings.Contains(xmlSrc, want) {
			t.Errorf("XML missing %q\n%s", want, xmlSrc)
		}
	}
	if !strings.Contains(xmlSrc, `notes="第一行&#10;第二行"`) {
		// attribute newlines are encoded so each element stays on one line
		t.Errorf("expected escaped newline in attribute:\n%s", xmlSrc)
	}

	parsed, err := ParseDocumentXML([]byte(xmlSrc))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := parsed.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if parsed.Name != doc.Name || parsed.Revision != 1 || parsed.IP != "ip.xml" || strings.Join(parsed.Omits, ",") != "e9" || strings.Join(parsed.Adds, ",") != "每集结尾钩子" {
		t.Fatalf("root fields = %+v", parsed)
	}
	if len(parsed.Characters) != 1 || parsed.Characters[0].Goal != `查清"真相"` || parsed.Characters[0].Notes != "第一行\n第二行" {
		t.Fatalf("characters = %+v", parsed.Characters)
	}
	if len(parsed.Facts) != 2 || !parsed.Facts[0].Public || parsed.Facts[0].Text != "今夜大雨 & 有风" || parsed.Facts[1].Text != "莫家 <已叛变>" {
		t.Fatalf("facts = %+v", parsed.Facts)
	}
	if len(parsed.Knowledge) != 1 || parsed.Knowledge[0].Belief != `他说"不会"` || parsed.Knowledge[0].At != "sc1" || parsed.Knowledge[0].Via != "witnessed" {
		t.Fatalf("knowledge = %+v", parsed.Knowledge)
	}
	sc := parsed.Scenes[0]
	if sc.Location != "茶楼&客栈" || sc.Notes != "场注\n换行" || strings.Join(sc.Characters, ",") != "lin,mo" || sc.StoryTime != "三年前" {
		t.Fatalf("scene = %+v", sc)
	}
	if len(sc.Beats) != 2 || sc.Beats[0].Device != "foreshadow" || sc.Beats[0].Payoff != "b2" || strings.Join(sc.Beats[0].Covers, ",") != "e1,e2" || strings.Join(sc.Beats[0].Tags, ",") != "foreshadow,main" {
		t.Fatalf("beats = %+v", sc.Beats)
	}
	blocks := sc.Beats[0].Blocks
	if len(blocks) != 6 {
		t.Fatalf("blocks = %d", len(blocks))
	}
	if blocks[0].Kind != KindDialogue || blocks[0].Text != "谁？\n（门外有脚步）" || blocks[0].Character != "lin" || blocks[0].Parenthetical != "低声" || strings.Join(blocks[0].Mentions, ",") != "fact:rain" || strings.Join(blocks[0].Reveals, ",") != "fact:betray" {
		t.Fatalf("dialogue block = %+v", blocks[0])
	}
	if blocks[1].Kind != KindShot || blocks[1].Shot == nil || blocks[1].Shot.Duration != 1.5 || blocks[1].Shot.Framing != "特写" || blocks[1].Shot.Movement != "缓推" || blocks[1].Shot.Ref != "asset:asset_x" || blocks[1].Text != "门缝滑进纸条" {
		t.Fatalf("shot block = %+v", blocks[1])
	}
	if blocks[3].Text != "第一行\n第二行 \"引号\" & <尖括号>" {
		t.Fatalf("prose multiline = %q", blocks[3].Text)
	}
	// Printing is deterministic and round-trips byte-for-byte.
	if again := PrintXML(parsed); again != xmlSrc {
		t.Fatalf("round trip differs:\n--- first ---\n%s\n--- second ---\n%s", xmlSrc, again)
	}
}

func TestXMLRoundTripKernel(t *testing.T) {
	k := sampleKernel(t)
	k = mustApplyKernel(t, k,
		Op{"op": "update_event", "event": "e2", "summary": "莫家 <暗中> 投敌 & 出卖"},
		Op{"op": "add_event", "id": "e4", "title": "结局", "storyTime": "现在", "requires": []any{"e2"}, "characters": []any{"lin"}},
	)
	src := PrintKernelXML(k)
	for _, want := range []string{
		`<kernel version="1" name="雨夜 IP" revision="2">`,
		`<character id="lin" name="林"/>`,
		`<fact id="fact:rain" public="true">今夜大雨</fact>`,
		`<event id="e2" title="莫家背叛" characters="lin,mo" requires="e1">莫家 &lt;暗中&gt; 投敌 &amp; 出卖</event>`,
		`<event id="e3" title="另一条路：莫家救场" variant="true"/>`,
		`<event id="e4" title="结局" storyTime="现在" characters="lin" requires="e2"/>`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("kernel XML missing %q\n%s", want, src)
		}
	}
	parsed, err := ParseKernelXML([]byte(src))
	if err != nil {
		t.Fatalf("parse kernel: %v", err)
	}
	if err := parsed.Validate(); err != nil {
		t.Fatalf("validate kernel: %v", err)
	}
	if parsed.Revision != k.Revision || parsed.Counts() != k.Counts() {
		t.Fatalf("round trip counts = %+v vs %+v", parsed.Counts(), k.Counts())
	}
	ev := parsed.Events[1]
	if ev.Summary != "莫家 <暗中> 投敌 & 出卖" || strings.Join(ev.Requires, ",") != "e1" || strings.Join(ev.Characters, ",") != "lin,mo" {
		t.Fatalf("event e2 = %+v", ev)
	}
	if !parsed.Events[2].Variant || parsed.Events[3].StoryTime != "现在" {
		t.Fatalf("events = %+v", parsed.Events)
	}
	if PrintKernelXML(parsed) != src {
		t.Fatalf("kernel round trip differs")
	}
}

func TestXMLParseErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"wrong root", `<story/>`, "want <script>"},
		{"unknown element", `<script version="1"><scenes/></script>`, "unknown element <scenes>"},
		{"unknown attribute", `<script version="1" foo="x"/>`, `unknown attribute "foo"`},
		{"bad boolean", `<script version="1"><fact id="f1" public="maybe">x</fact></script>`, "invalid boolean"},
		{"bad version", `<script version="9"/>`, "unsupported script-source version 9"},
		{"unknown block", `<script version="1"><scene id="sc1"><beat id="b1"><bark/></beat></scene></script>`, "unknown block element <bark>"},
		{"shot attr on action", `<script version="1"><scene id="sc1"><beat id="b1"><action id="a1" framing="特写">x</action></beat></scene></script>`, `unknown attribute "framing"`},
		{"bad duration", `<script version="1"><scene id="sc1"><beat id="b1"><shot id="s1" durationSec="abc"/></beat></scene></script>`, "invalid number"},
		{"unclosed", `<script version="1"><scene id="sc1">`, "XML parse error"},
		{"container text", `<script version="1">junk</script>`, "unexpected text content"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseDocumentXML([]byte(tc.src)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ParseDocumentXML(%s) error = %v, want %q", tc.src, err, tc.want)
			}
		})
	}
	if _, err := ParseKernelXML([]byte(`<script version="1"/>`)); err == nil || !strings.Contains(err.Error(), "want <kernel>") {
		t.Fatalf("kernel wrong root error = %v", err)
	}
	if _, err := ParseKernelXML([]byte(`<kernel version="1"><scene/></kernel>`)); err == nil || !strings.Contains(err.Error(), "unknown element <scene>") {
		t.Fatalf("kernel unknown element error = %v", err)
	}
}
