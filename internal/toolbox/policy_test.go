package toolbox

import "testing"

func TestPolicyTableCoversCatalog(t *testing.T) {
	for _, tool := range Catalog() {
		if _, ok := PolicyOf(tool.Name); !ok {
			t.Errorf("tool %s has no policy entry", tool.Name)
		}
	}
	for name := range toolPolicies {
		if !IsTool(name) {
			t.Errorf("policy entry %s is not a catalog tool", name)
		}
	}
}

func TestPolicyKindsAndApproval(t *testing.T) {
	gen, _ := PolicyOf("vivat_generate")
	if gen.ForAction("") != KindSpend || !gen.Spends("") || !gen.ApprovalRequired("") || gen.ReadOnly("") {
		t.Fatalf("generate policy = %+v", gen)
	}
	asset, _ := PolicyOf("vivat_asset")
	if !asset.ReadOnly("list") || asset.ApprovalRequired("list") {
		t.Fatalf("asset list should be read: %+v", asset)
	}
	if asset.ForAction("add") != KindLocal || asset.ApprovalRequired("add") {
		t.Fatalf("asset add should be local/auto: %+v", asset)
	}
	task, _ := PolicyOf("vivat_task")
	if !task.ReadOnly("show") || task.ForAction("cancel") != KindWrite || !task.ApprovalRequired("cancel") {
		t.Fatalf("task policy = %+v", task)
	}
	tl, _ := PolicyOf("vivat_timeline")
	if !tl.ReadOnly("state") || !tl.ApprovalRequired("apply") || tl.ForAction("apply") != KindWrite {
		t.Fatalf("timeline policy = %+v", tl)
	}
	if _, ok := PolicyOf("nope"); ok {
		t.Fatal("unknown tool should have no policy")
	}
}
