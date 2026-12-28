package story

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseXMLTreeFastMatchesSlow(t *testing.T) {
	cases := []struct {
		src      string
		fastPath bool // false = fast scanner must fall back to encoding/xml
	}{
		{`<?xml version="1.0" encoding="UTF-8"?><a/>`, true},
		{`<?xml version="1.0"?><a x="1" y="2"><b>text &amp; &lt;tag&gt; &#10; line</b><c x="a&#9;b">x</c></a>`, true},
		{"<a>\r\nline\r\n</a>", true},
		{`<a x="&quot;q&quot; &apos;s&apos; &#x4E2D;">中文</a>`, true},
		{"<a>\n  <b id=\"1\">a</b>\n  <c id=\"2\">b</c>\n</a>\n", true},
		{`<a><!-- c --><b/></a>`, false},
		{`<a x='1'/>`, false},
		{`<ns:a xmlns:ns="u"><ns:b/></ns:a>`, false},
	}
	for _, tc := range cases {
		src := []byte(tc.src)
		fast, ferr := parseXMLTreeFast(src)
		slow, serr := parseXMLTreeSlow(src)
		if tc.fastPath {
			if ferr != nil {
				t.Fatalf("fast path refused a canonical document %q: %v", tc.src, ferr)
			}
			if serr != nil {
				t.Fatalf("slow parser rejected %q: %v", tc.src, serr)
			}
			if !reflect.DeepEqual(fast, slow) {
				t.Fatalf("fast != slow for %q\nfast=%+v\nslow=%+v", tc.src, fast, slow)
			}
		} else if ferr == nil {
			t.Fatalf("fast path should fall back for %q", tc.src)
		}
		// parseXMLTree always succeeds through one path or the other.
		got, err := parseXMLTree(src)
		if (err == nil) != (serr == nil) {
			t.Fatalf("parseXMLTree(%q) err=%v, slow err=%v", tc.src, err, serr)
		}
		if err == nil && serr == nil && !reflect.DeepEqual(got, slow) {
			t.Fatalf("parseXMLTree(%q) differs from slow parse", tc.src)
		}
	}
}

// The per-batch id cache (allIDs) must behave like a fresh scan: auto ids stay
// unique inside one batch, explicit duplicates are refused, and a removed id
// becomes available again.
func TestBatchIDCache(t *testing.T) {
	doc := New("x", FormScript)
	next := mustApply(t, doc,
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "DAY"},
		Op{"op": "add_beat", "scene": "sc1", "role": "turn", "summary": "s"},
		Op{"op": "add_block", "beat": "b1", "kind": "action", "text": "a"},
		Op{"op": "add_block", "beat": "b1", "kind": "action", "text": "b"},
		Op{"op": "add_scene", "intExt": "INT", "location": "街", "timeOfDay": "DAY"},
	)
	beats := next.Scenes[0].Beats
	ids := []string{}
	for _, b := range beats[0].Blocks {
		ids = append(ids, b.ID)
	}
	if strings.Join(ids, ",") != "a1,a2" {
		t.Fatalf("auto block ids in one batch = %v", ids)
	}
	if next.Scenes[1].ID != "sc2" {
		t.Fatalf("auto scene id in one batch = %q", next.Scenes[1].ID)
	}
	// Duplicate explicit id inside one batch is refused through the cache.
	if _, _, err := Apply(doc, []Op{
		{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "x", "timeOfDay": "DAY"},
		{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "y", "timeOfDay": "DAY"},
	}); err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("duplicate id within a batch: %v", err)
	}
	// Removing a block drops the cache so the next auto id reuses the freed id
	// (the same result a fresh scan gives).
	reused := mustApply(t, doc,
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "DAY"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "s"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "a"},
		Op{"op": "remove_block", "block": "a1"},
		Op{"op": "add_block", "beat": "b1", "kind": "action", "text": "b"},
	)
	if got := reused.Scenes[0].Beats[0].Blocks[0].ID; got != "a1" {
		t.Fatalf("freed block id should be reusable: %q", got)
	}
}
