//go:build linux && cgo

// Package ortc is a thin cgo binding over the ONNX Runtime C API used by the
// native local-embedding engine. The runtime library is dlopen'ed at runtime,
// so the same binary works with the CPU, OpenVINO or CUDA builds of
// libonnxruntime placed at VIVAT_ORT_LIB.
package ortc

/*
#cgo linux LDFLAGS: -ldl
#include <stdlib.h>
#include "shim.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"
)

const (
	KindFloat32 = int(C.VIVAT_ORT_FLOAT32)
	KindInt64   = int(C.VIVAT_ORT_INT64)
)

var (
	mu       sync.Mutex
	libPath  string
	initDone bool
)

// Init loads libonnxruntime from path (idempotent; only one path per process).
func Init(path string) error {
	mu.Lock()
	defer mu.Unlock()
	if initDone {
		if path == libPath {
			return nil
		}
		return fmt.Errorf("ortc already initialized from %q", libPath)
	}
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var errbuf [512]C.char
	if rc := C.vivat_ort_init(cpath, &errbuf[0], C.int(len(errbuf))); rc != 0 {
		return fmt.Errorf("load onnxruntime %s: %s", path, C.GoString(&errbuf[0]))
	}
	libPath = path
	initDone = true
	return nil
}

// Initialized reports whether Init succeeded.
func Initialized() bool {
	mu.Lock()
	defer mu.Unlock()
	return initDone
}

// Version is the ONNX Runtime version string of the loaded library.
func Version() string {
	mu.Lock()
	defer mu.Unlock()
	if !initDone {
		return ""
	}
	return C.GoString(C.vivat_ort_version())
}

// Session is one loaded ONNX Runtime session.
type Session struct {
	ptr  unsafe.Pointer
	name string
}

// OpenSession creates a session for modelPath. threads <= 0 means 1. provider
// is an execution provider name ("" = CPU only; e.g. "CUDAExecutionProvider",
// "OpenVINOExecutionProvider") with provider options as key/value pairs.
func OpenSession(modelPath string, threads int, provider string, options map[string]string) (*Session, error) {
	mu.Lock()
	inited := initDone
	mu.Unlock()
	if !inited {
		return nil, errors.New("ortc: not initialized")
	}
	if threads <= 0 {
		threads = 1
	}
	cpath := C.CString(modelPath)
	defer C.free(unsafe.Pointer(cpath))
	var cprov *C.char
	if provider != "" {
		cprov = C.CString(provider)
		defer C.free(unsafe.Pointer(cprov))
	}
	var (
		keys []*C.char
		vals []*C.char
	)
	for k, v := range options {
		keys = append(keys, C.CString(k))
		vals = append(vals, C.CString(v))
	}
	defer func() {
		for _, k := range keys {
			C.free(unsafe.Pointer(k))
		}
		for _, v := range vals {
			C.free(unsafe.Pointer(v))
		}
	}()
	var keyPtr, valPtr **C.char
	if n := len(keys); n > 0 {
		keyPtr = (**C.char)(C.malloc(C.size_t(n) * C.size_t(unsafe.Sizeof((*C.char)(nil)))))
		valPtr = (**C.char)(C.malloc(C.size_t(n) * C.size_t(unsafe.Sizeof((*C.char)(nil)))))
		defer C.free(unsafe.Pointer(keyPtr))
		defer C.free(unsafe.Pointer(valPtr))
		ks := unsafe.Slice(keyPtr, n)
		vs := unsafe.Slice(valPtr, n)
		for i := 0; i < n; i++ {
			ks[i] = keys[i]
			vs[i] = vals[i]
		}
	}
	var errbuf [1024]C.char
	ptr := C.vivat_ort_session_open(cpath, C.int(threads), cprov, keyPtr, valPtr, C.int(len(keys)),
		&errbuf[0], C.int(len(errbuf)))
	if ptr == nil {
		return nil, fmt.Errorf("open session %s: %s", modelPath, C.GoString(&errbuf[0]))
	}
	return &Session{ptr: ptr, name: modelPath}, nil
}

// RegisterEPPlugin registers an execution-provider plugin library (ORT plugin
// EP API, e.g. onnxruntime-ep-openvino) under registrationName.
func RegisterEPPlugin(registrationName, pluginPath string) error {
	mu.Lock()
	inited := initDone
	mu.Unlock()
	if !inited {
		return errors.New("ortc: not initialized")
	}
	creg := C.CString(registrationName)
	defer C.free(unsafe.Pointer(creg))
	cpath := C.CString(pluginPath)
	defer C.free(unsafe.Pointer(cpath))
	var errbuf [1024]C.char
	if rc := C.vivat_ort_register_ep_plugin(creg, cpath, &errbuf[0], C.int(len(errbuf))); rc != 0 {
		return fmt.Errorf("register EP plugin %s: %s", pluginPath, C.GoString(&errbuf[0]))
	}
	return nil
}

// OpenSessionPlugin creates a session on a device enumerated by a registered
// plugin EP. device is "AUTO" (EP meta-device), "CPU", "GPU"/"GPU.N" or "".
func OpenSessionPlugin(modelPath string, threads int, device string, options map[string]string) (*Session, error) {
	mu.Lock()
	inited := initDone
	mu.Unlock()
	if !inited {
		return nil, errors.New("ortc: not initialized")
	}
	if threads <= 0 {
		threads = 1
	}
	cpath := C.CString(modelPath)
	defer C.free(unsafe.Pointer(cpath))
	cdev := C.CString(device)
	defer C.free(unsafe.Pointer(cdev))
	keys, _, keyPtr, valPtr, cleanup := cOptionArrays(options)
	defer cleanup()
	var errbuf [1024]C.char
	ptr := C.vivat_ort_session_open_plugin(cpath, C.int(threads), cdev, keyPtr, valPtr, C.int(len(keys)),
		&errbuf[0], C.int(len(errbuf)))
	if ptr == nil {
		return nil, fmt.Errorf("open session %s (plugin device %q): %s", modelPath, device, C.GoString(&errbuf[0]))
	}
	return &Session{ptr: ptr, name: modelPath}, nil
}

// cOptionArrays builds the C option key/value arrays for provider options.
func cOptionArrays(options map[string]string) (keys []*C.char, vals []*C.char, keyPtr **C.char, valPtr **C.char, cleanup func()) {
	var toFree []unsafe.Pointer
	n := len(options)
	if n > 0 {
		keyPtr = (**C.char)(C.malloc(C.size_t(n) * C.size_t(unsafe.Sizeof((*C.char)(nil)))))
		valPtr = (**C.char)(C.malloc(C.size_t(n) * C.size_t(unsafe.Sizeof((*C.char)(nil)))))
		ks := unsafe.Slice(keyPtr, n)
		vs := unsafe.Slice(valPtr, n)
		i := 0
		for k, v := range options {
			ck := C.CString(k)
			cv := C.CString(v)
			toFree = append(toFree, unsafe.Pointer(ck), unsafe.Pointer(cv))
			ks[i], vs[i] = ck, cv
			keys = append(keys, ck)
			vals = append(vals, cv)
			i++
		}
	}
	cleanup = func() {
		for _, p := range toFree {
			C.free(p)
		}
		if keyPtr != nil {
			C.free(unsafe.Pointer(keyPtr))
		}
		if valPtr != nil {
			C.free(unsafe.Pointer(valPtr))
		}
	}
	return keys, vals, keyPtr, valPtr, cleanup
}

// Close releases the session.
func (s *Session) Close() {
	if s == nil || s.ptr == nil {
		return
	}
	mu.Lock()
	if initDone {
		C.vivat_ort_session_close(s.ptr)
	}
	mu.Unlock()
	s.ptr = nil
}

// Input is one typed input tensor.
type Input struct {
	Name string
	Kind int
	Dims []int64
	F32  []float32
	I64  []int64
}

func (in *Input) byteLen() int {
	switch in.Kind {
	case KindInt64:
		return len(in.I64) * 8
	default:
		return len(in.F32) * 4
	}
}

// Output is one result tensor copied out of the runtime.
type Output struct {
	Kind int
	Dims []int64
	F32  []float32
	I64  []int64
}

// Run executes the session over inputs and returns the named outputs.
func (s *Session) Run(inputs []Input, outputNames []string) ([]Output, error) {
	mu.Lock()
	inited := initDone
	mu.Unlock()
	if !inited || s == nil || s.ptr == nil {
		return nil, errors.New("ortc: session closed or runtime not initialized")
	}
	if len(inputs) == 0 || len(outputNames) == 0 {
		return nil, errors.New("ortc: no inputs or no outputs")
	}
	nIn, nOut := len(inputs), len(outputNames)
	// Input structs + copied C data buffers.
	inArr := C.malloc(C.size_t(nIn) * C.size_t(unsafe.Sizeof(C.vivat_ort_in{})))
	defer C.free(inArr)
	inSlice := unsafe.Slice((*C.vivat_ort_in)(inArr), nIn)
	toFree := make([]unsafe.Pointer, 0, nIn*2)
	defer func() {
		for _, p := range toFree {
			C.free(p)
		}
	}()
	for i := range inputs {
		in := &inputs[i]
		if len(in.Dims) > 8 {
			return nil, fmt.Errorf("ortc: %s has rank %d (>8)", in.Name, len(in.Dims))
		}
		cname := C.CString(in.Name)
		toFree = append(toFree, unsafe.Pointer(cname))
		var data unsafe.Pointer
		var nbytes int
		if in.Kind == KindInt64 {
			nbytes = len(in.I64) * 8
			if nbytes > 0 {
				data = C.CBytes(unsafe.Slice((*byte)(unsafe.Pointer(&in.I64[0])), nbytes))
				toFree = append(toFree, data)
			}
		} else {
			nbytes = len(in.F32) * 4
			if nbytes > 0 {
				data = C.CBytes(unsafe.Slice((*byte)(unsafe.Pointer(&in.F32[0])), nbytes))
				toFree = append(toFree, data)
			}
		}
		inSlice[i].name = cname
		inSlice[i].kind = C.int(in.Kind)
		inSlice[i].rank = C.int(len(in.Dims))
		for d := range in.Dims {
			inSlice[i].dims[d] = C.int64_t(in.Dims[d])
		}
		inSlice[i].data = data
		inSlice[i].bytes = C.size_t(nbytes)
	}
	// Output names array.
	outNamesArr := C.malloc(C.size_t(nOut) * C.size_t(unsafe.Sizeof((*C.char)(nil))))
	defer C.free(outNamesArr)
	outSlice := unsafe.Slice((**C.char)(outNamesArr), nOut)
	for i, n := range outputNames {
		cn := C.CString(n)
		toFree = append(toFree, unsafe.Pointer(cn))
		outSlice[i] = cn
	}
	outArr := C.malloc(C.size_t(nOut) * C.size_t(unsafe.Sizeof(C.vivat_ort_out{})))
	defer C.free(outArr)
	outSliceGo := unsafe.Slice((*C.vivat_ort_out)(outArr), nOut)
	for i := range outSliceGo {
		outSliceGo[i] = C.vivat_ort_out{}
	}
	var errbuf [1024]C.char
	rc := C.vivat_ort_run(s.ptr, (*C.vivat_ort_in)(inArr), C.int(nIn), (**C.char)(outNamesArr), C.int(nOut),
		(*C.vivat_ort_out)(outArr), &errbuf[0], C.int(len(errbuf)))
	if rc != 0 {
		for i := range outSliceGo {
			if outSliceGo[i].data != nil {
				C.vivat_ort_free(outSliceGo[i].data)
			}
		}
		return nil, fmt.Errorf("onnx runtime run: %s", C.GoString(&errbuf[0]))
	}
	outs := make([]Output, nOut)
	for i := range outSliceGo {
		o := &outSliceGo[i]
		rank := int(o.rank)
		if rank > 8 {
			rank = 8
		}
		dims := make([]int64, rank)
		count := 1
		for d := 0; d < rank; d++ {
			dims[d] = int64(o.dims[d])
			count *= int(o.dims[d])
		}
		out := Output{Kind: int(o.kind), Dims: dims}
		if o.data != nil && o.bytes > 0 {
			if out.Kind == KindInt64 {
				src := unsafe.Slice((*int64)(o.data), count)
				out.I64 = append([]int64(nil), src...)
			} else {
				src := unsafe.Slice((*float32)(o.data), count)
				out.F32 = append([]float32(nil), src...)
			}
			C.vivat_ort_free(o.data)
		}
		outs[i] = out
	}
	return outs, nil
}
