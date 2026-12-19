package manifests

import (
	"bytes"
	"testing"

	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestList(t *testing.T) {
	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != Count() || len(list) < 100 {
		t.Fatalf("list = %d, count = %d", len(list), Count())
	}
	for i := 1; i < len(list); i++ {
		if list[i-1].ID >= list[i].ID {
			t.Fatalf("not sorted: %q >= %q", list[i-1].ID, list[i].ID)
		}
	}
}

func TestEveryManifestLoads(t *testing.T) {
	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range list {
		if !bytes.Contains(m.Data, []byte(`"contributions"`)) && !bytes.Contains(m.Data, []byte(`"contributes"`)) {
			t.Fatalf("%s: manifest has no contributes block", m.ID)
		}
		if _, err := protocol.LoadInstalledProviders(m.Data, nil); err != nil {
			t.Fatalf("%s: %v", m.ID, err)
		}
	}
}
