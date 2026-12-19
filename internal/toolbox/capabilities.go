package toolbox

import "github.com/vivat-ai/vivat/internal/browser"

// Capabilities reports optional runtime capabilities that gate tools. A tool
// with Requires="browser" is only advertised when a Chromium binary resolves.
type Capabilities struct {
	Browser bool
}

// DetectCapabilities inspects the local environment (no browser launch).
func DetectCapabilities() Capabilities {
	return Capabilities{Browser: browser.Resolve().Found}
}

// Gate drops tools whose required capability is unavailable.
func Gate(tools []Tool, caps Capabilities) []Tool {
	out := make([]Tool, 0, len(tools))
	for _, t := range tools {
		switch t.Requires {
		case "", "browser":
			if t.Requires == "browser" && !caps.Browser {
				continue
			}
			out = append(out, t)
		default:
			out = append(out, t)
		}
	}
	return out
}

// GateReason explains why a tool is not available, or returns "" when it is.
func GateReason(t Tool, caps Capabilities) string {
	if t.Requires == "browser" && !caps.Browser {
		return "needs a Chromium browser (none found — see `vivat browser status`)"
	}
	return ""
}

// ResolveAvailable resolves packs and then gates the result by the current
// runtime capabilities. It is what MCP/CLI/WebUI advertising should use.
func ResolveAvailable(packs []string, disabled []string) ([]Tool, error) {
	tools, err := Resolve(packs, disabled)
	if err != nil {
		return nil, err
	}
	return Gate(tools, DetectCapabilities()), nil
}
