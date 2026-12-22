package protocol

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
