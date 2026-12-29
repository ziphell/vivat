package story

import (
	"sort"
	"strings"
	"testing"
)

func TestOpSchemasCoverDispatchers(t *testing.T) {
	want := map[string][]string{
		"script": {
			"set_meta",
			"add_scene", "update_scene", "move_scene", "remove_scene",
			"add_beat", "update_beat", "move_beat", "remove_beat",
			"add_block", "update_block", "move_block", "remove_block",
			"add_character", "update_character", "remove_character",
			"add_fact", "update_fact", "remove_fact",
			"add_knowledge", "update_knowledge", "remove_knowledge",
			"add_flag", "update_flag", "remove_flag",
			"add_memory", "update_memory", "remove_memory",
			"add_state", "update_state", "remove_state",
			"add_arc", "update_arc", "remove_arc",
			"add_relation", "update_relation", "remove_relation",
		},
		"shots":  {"set_meta", "add_shot", "update_shot", "remove_shot", "add_take", "remove_take"},
		"kernel": {"set_meta", "add_character", "update_character", "remove_character", "add_fact", "update_fact", "remove_fact", "add_event", "update_event", "remove_event"},
		"series": {"set_meta", "add_episode", "update_episode", "move_episode", "remove_episode"},
	}
	validTypes := map[string]bool{"string": true, "string[]": true, "number": true, "integer": true, "boolean": true}
	for set, names := range want {
		schema, ok := OpSchemaFor(set)
		if !ok {
			t.Fatalf("OpSchemaFor(%q) missing", set)
		}
		if schema.Set != set || schema.Document == "" {
			t.Fatalf("schema %q header = %+v", set, schema)
		}
		sort.Strings(names)
		if got := schema.OpNames(); strings.Join(got, ",") != strings.Join(names, ",") {
			t.Fatalf("schema %s ops = %v\nwant %v", set, got, names)
		}
		for _, op := range schema.Ops {
			if strings.TrimSpace(op.Summary) == "" {
				t.Errorf("%s.%s has no summary", set, op.Name)
			}
			seen := map[string]bool{}
			for _, f := range op.Fields {
				if f.Name == "" || f.Type == "" {
					t.Errorf("%s.%s has an empty field: %+v", set, op.Name, f)
				}
				if seen[f.Name] {
					t.Errorf("%s.%s lists field %q twice", set, op.Name, f.Name)
				}
				seen[f.Name] = true
				if !validTypes[f.Type] {
					t.Errorf("%s.%s.%s has unknown type %q", set, op.Name, f.Name, f.Type)
				}
				for _, v := range f.Enum {
					if v == "" {
						t.Errorf("%s.%s.%s has an empty enum value", set, op.Name, f.Name)
					}
				}
			}
		}
	}
}

func TestScriptSchemaRequiredAndEnum(t *testing.T) {
	schema, _ := OpSchemaFor("script")
	for _, name := range []string{"add_character", "update_character", "add_state", "add_arc", "add_scene", "add_block", "add_fact"} {
		if _, ok := schema.FindOp(name); !ok {
			t.Fatalf("script schema missing op %q", name)
		}
	}
	check := func(opName, field string, wantReq bool) {
		t.Helper()
		op, _ := schema.FindOp(opName)
		for _, f := range op.Fields {
			if f.Name == field {
				if f.Required != wantReq {
					t.Errorf("%s.%s required = %v, want %v", opName, field, f.Required, wantReq)
				}
				return
			}
		}
		t.Errorf("%s.%s not found in schema", opName, field)
	}
	check("add_character", "want", false)
	check("add_character", "wound", false)
	check("add_state", "character", true)
	check("add_state", "at", true)
	check("add_arc", "from", true)
	check("add_block", "kind", true)
	check("add_block", "beat", true)
	check("add_fact", "text", true)

	op, _ := schema.FindOp("add_block")
	for _, f := range op.Fields {
		if f.Name == "kind" {
			if strings.Join(f.Enum, "|") != "prose|action|dialogue|shot|transition|note" {
				t.Errorf("add_block.kind enum = %v", f.Enum)
			}
		}
	}
}

func TestUnknownOpErrorSuggests(t *testing.T) {
	msg := UnknownOpError("script", "add_charcter").Error()
	if !strings.HasPrefix(msg, `unknown op "add_charcter"`) {
		t.Fatalf("prefix = %q", msg)
	}
	if !strings.Contains(msg, `(did you mean "add_character"?)`) {
		t.Errorf("missing suggestion: %s", msg)
	}
	if !strings.Contains(msg, "valid ops (37):") {
		t.Errorf("missing valid op list: %s", msg)
	}
	if !strings.Contains(msg, "vivat story schema --set script") {
		t.Errorf("missing schema pointer: %s", msg)
	}
	noHint := UnknownOpError("script", "bogus").Error()
	if strings.Contains(noHint, "did you mean") {
		t.Errorf("unexpected suggestion for bogus: %s", noHint)
	}
	if !strings.Contains(noHint, "add_character") {
		t.Errorf("bogus error should still list valid ops: %s", noHint)
	}
	shots := UnknownOpError("shots", "add_taks").Error()
	if !strings.Contains(shots, `did you mean "add_take"`) || !strings.Contains(shots, "--set shots") {
		t.Errorf("shots suggestion = %s", shots)
	}
	series := UnknownOpError("series", "add_episod").Error()
	if !strings.Contains(series, `did you mean "add_episode"`) {
		t.Errorf("series suggestion = %s", series)
	}
}
