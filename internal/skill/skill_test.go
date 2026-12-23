package skill

import (
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/toolbox"
)

func TestMarkdownBackticksAreBalanced(t *testing.T) {
	md := Markdown()
	if strings.ContainsAny(md, "«»") {
		t.Fatal("rendered SKILL.md still contains the template's «/» placeholders")
	}
	for _, want := range []string{"`vivat_generate`", "`vivat_timeline`", "`--no-auth`", "`vivat serve`"} {
		if !strings.Contains(md, want) {
			t.Fatalf("rendered SKILL.md lacks %s", want)
		}
	}
	// every line must have an even number of backticks inside prose/fences we generate
	if c := strings.Count(md, "`"); c%2 != 0 {
		t.Fatalf("odd number of backticks in SKILL.md (%d)", c)
	}
}

func TestMarkdownMentionsEveryCatalogTool(t *testing.T) {
	md := Markdown()
	for _, tool := range toolbox.Catalog() {
		if !strings.Contains(md, tool.Name) {
			t.Errorf("rendered SKILL.md does not mention catalog tool %s", tool.Name)
		}
	}
}
