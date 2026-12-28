package skill

import (
	"strings"
	"testing"
)

func TestBundledStoryWritingSkill(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	sk, err := Load(home, "story-writing")
	if err != nil {
		t.Fatalf("bundled story-writing missing: %v", err)
	}
	if sk.Source != "bundled" || sk.Description == "" {
		t.Fatalf("summary = %+v", sk.Summary)
	}
	for _, want := range []string{
		"POV → write → check → revise",
		"vivat story pov",
		"knowledge_leak",
		"expected_revision",
		"reveal_not_recorded",
		"story leakscan",
		"vivat story devices",
		"vivat story to-timeline",
		"vivat story kernel",
	} {
		if !strings.Contains(sk.Body, want) {
			t.Errorf("story-writing body missing %q", want)
		}
	}
	md := MarkdownFor(home)
	if !strings.Contains(md, "`story-writing`") {
		t.Fatal("MarkdownFor index missing story-writing")
	}
}
