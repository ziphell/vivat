package toolbox

import (
	"strings"
	"testing"
)

func TestCatalogUniqueNamesAndPackOwnership(t *testing.T) {
	seen := map[string]bool{}
	for _, tool := range Catalog() {
		if seen[tool.Name] {
			t.Fatalf("duplicate tool %q", tool.Name)
		}
		seen[tool.Name] = true
		members, ok := corePacks[tool.Pack]
		if !ok {
			t.Fatalf("tool %s has unknown core pack %q", tool.Name, tool.Pack)
		}
		found := false
		for _, m := range members {
			if m == tool.Name {
				found = true
			}
		}
		if !found {
			t.Fatalf("tool %s not listed in its core pack %q", tool.Name, tool.Pack)
		}
	}
	// Every core pack member exists in the catalog.
	for pack, members := range corePacks {
		for _, m := range members {
			if !seen[m] {
				t.Fatalf("core pack %s names unknown tool %q", pack, m)
			}
		}
	}
}

func TestResolveCoreAndAll(t *testing.T) {
	core, err := Resolve([]string{"core"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(core) != 5 {
		t.Fatalf("core tools = %d (%v)", len(core), names(core))
	}
	for _, tool := range core {
		if tool.Name == "vivat_config" || tool.Name == "vivat_doctor" {
			t.Fatalf("core should not include %s", tool.Name)
		}
	}
	all, err := Resolve([]string{"all"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != len(Catalog()) {
		t.Fatalf("all tools = %d, catalog = %d", len(all), len(Catalog()))
	}
	star, err := Resolve([]string{"*"}, nil)
	if err != nil || len(star) != len(all) {
		t.Fatalf("wildcard resolve: %d (%v)", len(star), err)
	}
}

func TestResolveDisabledAndUnknown(t *testing.T) {
	tools, err := Resolve([]string{"all"}, []string{"vivat_config"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		if tool.Name == "vivat_config" {
			t.Fatal("disabled tool still resolved")
		}
	}
	if _, err := Resolve([]string{"no-such-pack"}, nil); err == nil || !strings.Contains(err.Error(), "unknown pack") {
		t.Fatalf("err = %v", err)
	}
	// Tool names can be used directly.
	one, err := Resolve([]string{"vivat_doctor"}, nil)
	if err != nil || len(one) != 1 || one[0].Name != "vivat_doctor" {
		t.Fatalf("single tool resolve = %v (%v)", names(one), err)
	}
}

func TestSchemaBytes(t *testing.T) {
	for _, tool := range Catalog() {
		if b := SchemaBytes(tool); b < 50 {
			t.Fatalf("%s schema bytes = %d", tool.Name, b)
		}
	}
}

func names(tools []Tool) []string {
	out := make([]string, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.Name)
	}
	return out
}

func TestGateDropsTimelineWithoutBrowser(t *testing.T) {
	all, err := Resolve([]string{"all"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	noBrowser := Gate(all, Capabilities{Browser: false})
	for _, tool := range noBrowser {
		if tool.Name == "vivat_timeline" {
			t.Fatal("timeline tool must be gated when no browser is available")
		}
	}
	if len(noBrowser) != len(all)-1 {
		t.Fatalf("gated = %d tools, want %d", len(noBrowser), len(all)-1)
	}
	withBrowser := Gate(all, Capabilities{Browser: true})
	if len(withBrowser) != len(all) {
		t.Fatalf("browser gate dropped tools: %d vs %d", len(withBrowser), len(all))
	}
	found := false
	for _, tool := range all {
		if tool.Name == "vivat_timeline" {
			found = tool.Requires == "browser"
		}
	}
	if !found {
		t.Fatal("vivat_timeline must require the browser capability")
	}
	if GateReason(Tool{Name: "x", Requires: "browser"}, Capabilities{Browser: false}) == "" {
		t.Fatal("expected a gate reason without browser")
	}
}
