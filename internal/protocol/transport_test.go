package protocol

import (
	"strings"
	"testing"
)

func TestMetadataMediaTransportDefaults(t *testing.T) {
	md := Metadata{ID: "p", RequiresPublicMediaURLs: true, Upload: &ManifestUpload{Kinds: []string{"Image", " image "}}}
	if !md.SupportsUpload("image") || md.SupportsUpload("video") {
		t.Fatalf("SupportsUpload mismatch: image=%v video=%v", md.SupportsUpload("image"), md.SupportsUpload("video"))
	}
	if got := md.UploadKinds(); len(got) != 2 || got[0] != "image" {
		t.Fatalf("UploadKinds = %v", got)
	}
	if got := md.DefaultMediaTransport("image"); got != MediaTransportUpload {
		t.Fatalf("image default = %q, want upload", got)
	}
	if got := md.DefaultMediaTransport("video"); got != MediaTransportURL {
		t.Fatalf("video default = %q, want url", got)
	}
	transports := md.DefaultMediaTransports()
	if transports["image"] != MediaTransportUpload || transports["video"] != MediaTransportURL || transports["audio"] != MediaTransportURL {
		t.Fatalf("defaults = %v", transports)
	}

	inlineOnly := Metadata{ID: "inline"}
	for _, kind := range MediaKinds {
		if got := inlineOnly.DefaultMediaTransport(kind); got != MediaTransportInline {
			t.Fatalf("%s default = %q, want inline", kind, got)
		}
	}
	if len(inlineOnly.UploadKinds()) != 0 {
		t.Fatal("no upload declaration should yield no upload kinds")
	}
}

func TestNormalizeMediaTransport(t *testing.T) {
	cases := map[string]string{
		"":           "",
		"inherit":    "",
		"protocol":   "",
		"auto":       "",
		"INLINE":     MediaTransportInline,
		"base64":     MediaTransportInline,
		"data":       MediaTransportInline,
		"url":        MediaTransportURL,
		"public-url": MediaTransportURL,
		"oss":        MediaTransportURL,
		"upload":     MediaTransportUpload,
		"native":     MediaTransportUpload,
		"files":      MediaTransportUpload,
		"asset":      MediaTransportUpload,
	}
	for in, want := range cases {
		got, err := NormalizeMediaTransport(in)
		if err != nil || got != want {
			t.Errorf("NormalizeMediaTransport(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := NormalizeMediaTransport("carrier-pigeon"); err == nil {
		t.Error("unknown transport should fail")
	}
}

func TestResolveMediaTransport(t *testing.T) {
	md := Metadata{ID: "p", RequiresPublicMediaURLs: true, Upload: &ManifestUpload{Kinds: []string{"image"}}}

	// no override → protocol default
	if got, err := ResolveMediaTransport(nil, md, "image"); err != nil || got != MediaTransportUpload {
		t.Fatalf("image default = %q, %v", got, err)
	}
	if got, err := ResolveMediaTransport(nil, md, "video"); err != nil || got != MediaTransportURL {
		t.Fatalf("video default = %q, %v", got, err)
	}

	// per-kind override wins over the generic "media" key; "inherit"/"" fall through
	if got, _ := ResolveMediaTransport(map[string]string{"image": "url"}, md, "image"); got != MediaTransportURL {
		t.Fatalf("image=url → %q", got)
	}
	if got, _ := ResolveMediaTransport(map[string]string{"image": "base64"}, md, "image"); got != MediaTransportInline {
		t.Fatalf("image=base64 → %q", got)
	}
	if got, _ := ResolveMediaTransport(map[string]string{"media": "url"}, md, "image"); got != MediaTransportURL {
		t.Fatalf("media=url → %q", got)
	}
	if got, _ := ResolveMediaTransport(map[string]string{"media": "url", "image": "upload"}, md, "image"); got != MediaTransportUpload {
		t.Fatalf("image=upload should beat media=url → %q", got)
	}
	if got, _ := ResolveMediaTransport(map[string]string{"image": "inherit"}, md, "image"); got != MediaTransportUpload {
		t.Fatalf("image=inherit → %q, want protocol default upload", got)
	}

	// forcing upload on a kind the protocol does not upload is an error
	if _, err := ResolveMediaTransport(map[string]string{"video": "upload"}, md, "video"); err == nil || !strings.Contains(err.Error(), "declares no native upload") || !strings.Contains(err.Error(), "upload kinds: image") {
		t.Fatalf("video=upload err = %v", err)
	}
	// unknown value is an error naming the key
	if _, err := ResolveMediaTransport(map[string]string{"audio": "bogus"}, md, "audio"); err == nil || !strings.Contains(err.Error(), "transport.audio") {
		t.Fatalf("bogus err = %v", err)
	}
}

func TestSeedAudioVideoRequiresPublicURL(t *testing.T) {
	for _, id := range []string{
		"maas-seed-audio-1-5",
		"tokendance-seed-audio-1-5",
		"tokendance-video-dubbing",
		"volcengine-ark-video-dubbing",
		"volcengine-ark-audio",
	} {
		md := Metadata{ID: id}
		if got := md.DefaultMediaTransport("video"); got != MediaTransportURL {
			t.Errorf("%s video default = %q, want url", id, got)
		}
		if got := md.DefaultMediaTransport("audio"); got != MediaTransportInline {
			t.Errorf("%s audio default = %q, want inline", id, got)
		}
		if got, err := ResolveMediaTransport(map[string]string{"video": "inline"}, md, "video"); err != nil || got != MediaTransportInline {
			t.Errorf("%s explicit inline override = %q, %v", id, got, err)
		}
		if got, err := ResolveMediaTransport(map[string]string{"video": "url"}, md, "video"); err != nil || got != MediaTransportURL {
			t.Errorf("%s url override = %q, %v", id, got, err)
		}
	}
	other := Metadata{ID: "openai-chat"}
	if got := other.DefaultMediaTransport("video"); got != MediaTransportInline {
		t.Fatalf("non-seed video default = %q, want inline", got)
	}
	if got, err := ResolveMediaTransport(map[string]string{"video": "inline"}, other, "video"); err != nil || got != MediaTransportInline {
		t.Fatalf("non-seed inline override = %q, %v", got, err)
	}
}
