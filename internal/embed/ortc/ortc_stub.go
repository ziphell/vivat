//go:build !(linux && cgo)

// Package ortc is a thin cgo binding over the ONNX Runtime C API. On
// platforms/builds without cgo the native engine is unavailable and the
// browser (onnxruntime-web WebGPU) path is used instead.
package ortc

import "errors"

const (
	KindFloat32 = 1
	KindInt64   = 7
)

func Init(path string) error {
	return errors.New("native onnx runtime is not built on this platform (needs linux + cgo)")
}
func Initialized() bool { return false }
func Version() string   { return "" }

type Session struct{}

func OpenSession(modelPath string, threads int, provider string, options map[string]string) (*Session, error) {
	return nil, errors.New("native onnx runtime is not available on this platform")
}

func (s *Session) Close() {}

func RegisterEPPlugin(registrationName, pluginPath string) error {
	return errors.New("native onnx runtime is not available on this platform")
}

func OpenSessionPlugin(modelPath string, threads int, device string, options map[string]string) (*Session, error) {
	return nil, errors.New("native onnx runtime is not available on this platform")
}

type Input struct {
	Name string
	Kind int
	Dims []int64
	F32  []float32
	I64  []int64
}

type Output struct {
	Kind int
	Dims []int64
	F32  []float32
	I64  []int64
}

func (s *Session) Run(inputs []Input, outputNames []string) ([]Output, error) {
	return nil, errors.New("native onnx runtime is not available on this platform")
}
