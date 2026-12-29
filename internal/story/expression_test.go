package story

import (
	"strings"
	"testing"
)

func TestExpressionMetaRoundTrip(t *testing.T) {
	doc := New("别关机", FormScript)
	doc = mustApply(t, doc, Op{"op": "set_meta", "expression": "删除一个东西，和失去一个人不是一回事。"})
	if doc.Expression != "删除一个东西，和失去一个人不是一回事。" {
		t.Fatalf("expression = %q", doc.Expression)
	}
	src := PrintXML(doc)
	if !strings.Contains(src, `expression="删除一个东西，和失去一个人不是一回事。"`) {
		t.Fatalf("XML missing expression:\n%s", src)
	}
	parsed, err := ParseDocumentXML([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Expression != doc.Expression {
		t.Fatalf("parsed expression = %q", parsed.Expression)
	}
	if PrintXML(parsed) != src {
		t.Fatal("round trip differs")
	}
	// set_meta clears it with an explicit "".
	cleared := mustApply(t, parsed, Op{"op": "set_meta", "expression": ""})
	if cleared.Expression != "" || strings.Contains(PrintXML(cleared), "expression=") {
		t.Fatalf("cleared expression = %q\n%s", cleared.Expression, PrintXML(cleared))
	}
}
