package storage

import "testing"

func TestNormalizeSettingsDefaultPathPrefixIsVivat(t *testing.T) {
	for _, prefix := range []string{"", "   ", "/", "///"} {
		got := NormalizeSettings(Settings{PathPrefix: prefix}).PathPrefix
		if got != "vivat" {
			t.Errorf("NormalizeSettings(PathPrefix=%q).PathPrefix = %q, want vivat", prefix, got)
		}
	}
	if got := NormalizeSettings(Settings{PathPrefix: " /media/vivat/ "}).PathPrefix; got != "media/vivat" {
		t.Errorf("explicit prefix = %q, want media/vivat", got)
	}
}
