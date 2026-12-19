package uploadcache

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestFingerprintAndScopeIsolation(t *testing.T) {
	home := t.TempDir()
	fpA, err := Fingerprint(home, "key-a-secret", "")
	if err != nil {
		t.Fatal(err)
	}
	fpA2, _ := Fingerprint(home, "key-a-secret", "")
	if fpA != fpA2 || len(fpA) != 16 {
		t.Fatalf("fingerprint not stable: %q vs %q", fpA, fpA2)
	}
	fpB, _ := Fingerprint(home, "key-b-secret", "")
	if fpA == fpB {
		t.Fatal("different credentials must have different fingerprints")
	}
	fpS, _ := Fingerprint(home, "key-a-secret", "sk-extra")
	if fpS == fpA {
		t.Fatal("apiKey+secretKey must be part of the fingerprint")
	}
	if strings.Contains(fpA, "key-a") {
		t.Fatal("fingerprint must not embed the raw credential")
	}
	if _, err := os.Stat(SaltPath(home)); err != nil {
		t.Fatalf("salt file missing: %v", err)
	}
	// a second home gets a different salt → different fingerprint for the same key
	home2 := t.TempDir()
	fpOtherHome, _ := Fingerprint(home2, "key-a-secret", "")
	if fpOtherHome == fpA {
		t.Fatal("different homes should not share fingerprints")
	}

	open := func(home, proto, endpoint, key string) *Store {
		st, err := Open(home, proto, endpoint, key, "")
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	base := open(home, "minimax-video", "https://api.minimax.cn", "key-a-secret")
	same := open(home, "minimax-video", "https://API.minimax.cn/", "key-a-secret")
	if base.Scope.ID() != same.Scope.ID() || base.Path != same.Path {
		t.Fatalf("same tenant should map to the same scope: %s vs %s", base.Path, same.Path)
	}
	cases := map[string]*Store{
		"other key":      open(home, "minimax-video", "https://api.minimax.cn", "key-b-secret"),
		"other endpoint": open(home, "minimax-video", "https://gateway.example/v1", "key-a-secret"),
		"other protocol": open(home, "seedance-mini1", "https://api.minimax.cn", "key-a-secret"),
	}
	for name, other := range cases {
		if other.Scope.ID() == base.Scope.ID() || other.Path == base.Path {
			t.Fatalf("%s must not share the scope", name)
		}
	}
}

func TestStorePutGetPersistExpireDelete(t *testing.T) {
	home := t.TempDir()
	now := time.Now().UTC()
	st, err := Open(home, "minimax-video", "https://api.minimax.cn", "key-a-secret", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := st.Get("sha1", now); ok {
		t.Fatal("empty store should miss")
	}
	if err := st.Put("sha1", "mm_file://111", 7*24*time.Hour, now); err != nil {
		t.Fatal(err)
	}
	if entry, ok := st.Get("sha1", now.Add(time.Hour)); !ok || entry.RemoteID != "mm_file://111" {
		t.Fatalf("fresh entry = %+v, %v", entry, ok)
	}
	if _, ok := st.Get("sha1", now.Add(8*24*time.Hour)); ok {
		t.Fatal("entry past its TTL must not be returned")
	}
	// no declared TTL → reusable indefinitely
	if err := st.Put("sha2", "mm_file://222", 0, now); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.Get("sha2", now.Add(365*24*time.Hour)); !ok {
		t.Fatal("entry without TTL should never expire")
	}

	// persistence: a fresh store on the same scope sees the entries
	reopened, err := Open(home, "minimax-video", "https://api.minimax.cn", "key-a-secret", "")
	if err != nil {
		t.Fatal(err)
	}
	if entry, ok := reopened.Get("sha1", now.Add(time.Minute)); !ok || entry.RemoteID != "mm_file://111" {
		t.Fatalf("persisted entry = %+v, %v", entry, ok)
	}

	// isolation: another credential never sees these ids
	other, _ := Open(home, "minimax-video", "https://api.minimax.cn", "key-b-secret", "")
	if _, ok := other.Get("sha1", now); ok {
		t.Fatal("another credential must not read this scope's entries")
	}

	// delete
	if err := reopened.Delete("sha1"); err != nil {
		t.Fatal(err)
	}
	if _, ok := reopened.Get("sha1", now); ok {
		t.Fatal("deleted entry should be gone")
	}
	// the scope file carries the fingerprint and remote ids, never the raw key or salt
	raw, err := os.ReadFile(st.Path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "mm_file://222") || !strings.Contains(text, st.Scope.Credential) {
		t.Fatalf("scope file content unexpected: %s", text)
	}
	if strings.Contains(text, "key-a-secret") {
		t.Fatal("scope file leaked the raw api key")
	}
	salt, _ := os.ReadFile(SaltPath(home))
	if strings.Contains(text, strings.TrimSpace(string(salt))) {
		t.Fatal("scope file leaked the salt")
	}
}

func TestNilStoreIsSafe(t *testing.T) {
	var s *Store
	now := time.Now()
	if _, ok := s.Get("x", now); ok {
		t.Fatal("nil store Get should miss")
	}
	if err := s.Put("x", "id", time.Hour, now); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("x"); err != nil {
		t.Fatal(err)
	}
	if s.All() != nil {
		t.Fatal("nil store All should be nil")
	}
}
