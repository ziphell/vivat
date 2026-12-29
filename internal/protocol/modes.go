package protocol

import "strings"

// ResolveMode evaluates a provider's declared modes (manifest "modes") against
// a request and returns the first mode whose `when` expression is truthy. A
// mode without `when` is the default and matches any request that did not
// match an earlier mode. It returns "" when the protocol declares no modes or
// no mode matched.
func ResolveMode(modes []ManifestMode, request GenerationRequest) string {
	id, _ := ResolveModeWithEstimate(modes, request)
	return id
}

// ResolveModeWithEstimate resolves the mode like ResolveMode and also returns
// the matched mode's estimate declarations (meter → input source meter, e.g.
// "audio_out_seconds": "video_in_seconds"), which pre-run quotes use to
// predict billable meters from request inputs.
func ResolveModeWithEstimate(modes []ManifestMode, request GenerationRequest) (string, map[string]string) {
	if len(modes) == 0 {
		return "", nil
	}
	var env map[string]any
	for _, mode := range modes {
		if mode.When == nil {
			return mode.ID, mode.Estimate
		}
		if env == nil {
			env = map[string]any{"request": manifestRequestValues(request)}
		}
		value, err := evaluateManifestValue(mode.When, env)
		if err != nil {
			continue
		}
		if manifestTruthy(value) {
			return mode.ID, mode.Estimate
		}
	}
	return "", nil
}

// ModeSelectable reports whether a mode is user-selectable via `gen --mode`:
// an explicit Selectable flag wins, otherwise a mode with a Preset is
// selectable and a request-derived mode (when/estimate only) is not.
func ModeSelectable(mode ManifestMode) bool {
	if mode.Selectable != nil {
		return *mode.Selectable
	}
	return mode.Preset != nil
}

// FindSelectableMode returns the selectable mode with the given id
// (case-insensitive, trimmed).
func FindSelectableMode(modes []ManifestMode, id string) (ManifestMode, bool) {
	want := normalizeModeID(id)
	if want == "" {
		return ManifestMode{}, false
	}
	for _, mode := range modes {
		if normalizeModeID(mode.ID) == want && ModeSelectable(mode) {
			return mode, true
		}
	}
	return ManifestMode{}, false
}

// SelectableModeIDs lists the user-selectable mode ids in manifest order.
func SelectableModeIDs(modes []ManifestMode) []string {
	if len(modes) == 0 {
		return nil
	}
	var out []string
	for _, mode := range modes {
		if ModeSelectable(mode) {
			out = append(out, mode.ID)
		}
	}
	return out
}

// ModeIDs lists every declared mode id in manifest order.
func ModeIDs(modes []ManifestMode) []string {
	if len(modes) == 0 {
		return nil
	}
	out := make([]string, 0, len(modes))
	for _, mode := range modes {
		out = append(out, mode.ID)
	}
	return out
}

// ModeWithSelectable returns a copy of mode with the effective Selectable flag
// filled explicitly, for discovery output.
func ModeWithSelectable(mode ManifestMode) ManifestMode {
	value := ModeSelectable(mode)
	mode.Selectable = &value
	return mode
}

// InferReferenceInputs derives the reference media kinds a provider accepts
// from its declared parameters when the manifest does not spell out
// referenceInputs: media[] parameters named images / videos / audios (or any
// media[] parameter whose name contains one of those kinds) count. Kinds are
// returned in canonical order (image, video, audio).
func InferReferenceInputs(params []Parameter) []string {
	if len(params) == 0 {
		return nil
	}
	has := map[string]bool{}
	for _, p := range params {
		name := normalizeModeID(p.Name)
		isMedia := normalizeModeID(p.Type) == "media[]" || normalizeModeID(p.Type) == "media"
		if !isMedia {
			if !stringsContainsAny(name, "image", "video", "audio") {
				continue
			}
		}
		switch {
		case stringsContainsAny(name, "audio"):
			has["audio"] = true
		case stringsContainsAny(name, "video"):
			has["video"] = true
		case stringsContainsAny(name, "image", "photo", "frame"):
			has["image"] = true
		}
	}
	if len(has) == 0 {
		return nil
	}
	out := make([]string, 0, len(has))
	for _, kind := range []string{"image", "video", "audio"} {
		if has[kind] {
			out = append(out, kind)
		}
	}
	return out
}

func normalizeModeID(id string) string {
	return strings.ToLower(strings.TrimSpace(id))
}

func stringsContainsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
