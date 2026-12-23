package render

import (
	"context"
	"testing"
	"time"
)

// Shared() hands every caller the same host: the daemon and MCP server keep
// one browser warm across requests, and Close on it must not stop the browser.
func TestSharedHostReusesSession(t *testing.T) {
	h1, err := Shared()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	t.Cleanup(CloseShared)
	h2, err := Shared()
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 {
		t.Fatal("Shared() returned different hosts")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	s1, err := h1.Session(ctx)
	if err != nil {
		t.Fatal(err)
	}
	h1.Close() // shared host ignores Close
	if !s1.Alive() {
		t.Fatal("Close on a shared host stopped the browser")
	}
	s2, err := h2.Session(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if s1 != s2 {
		t.Fatal("Shared session was not reused across calls")
	}
}

// A Host whose browser died (crash / external kill) starts a fresh one on
// the next call instead of failing forever.
func TestHostRelaunchesDeadBrowser(t *testing.T) {
	host, err := New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	s1, err := host.Session(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s1.Close() // simulate the browser process dying
	if s1.Alive() {
		t.Fatal("session should not be alive after Close")
	}
	s2, err := host.Session(ctx)
	if err != nil {
		t.Fatalf("host should relaunch a fresh browser: %v", err)
	}
	defer s2.Close()
	if s2 == s1 || !s2.Alive() {
		t.Fatal("host did not start a fresh browser session")
	}
}
