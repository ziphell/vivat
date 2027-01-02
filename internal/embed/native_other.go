//go:build !(linux && cgo)

package embed

import "context"

// NativeStatus reports the resolved local-embedding backend; without cgo on
// Linux the native engine is not compiled in and embedding uses the browser
// (onnxruntime-web WebGPU) page.
type NativeInfo struct {
	Backend  string `json:"backend"`
	Reason   string `json:"reason,omitempty"`
	LibPath  string `json:"libPath,omitempty"`
	ORT      string `json:"ortVersion,omitempty"`
	Provider string `json:"provider,omitempty"`
	Device   string `json:"device,omitempty"`
	Fallback bool   `json:"providerFallback,omitempty"`
	Threads  int    `json:"threads,omitempty"`
}

func NativeStatus() NativeInfo {
	return NativeInfo{Backend: "browser", Reason: "native onnx runtime is not built on this platform (needs linux + cgo)"}
}

// nativeEngineActive is always false without the native engine.
func nativeEngineActive() bool { return false }

// TryNative is always unhandled without the native engine.
func TryNative(ctx context.Context, job Job, opts Options) (*Result, bool, error) {
	return nil, false, nil
}
