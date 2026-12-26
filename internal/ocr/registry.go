// Package ocr implements vivat's built-in local OCR engine: PP-OCRv6
// (detection + recognition ONNX) running inside the system Chromium render
// host via onnxruntime-web (WebGPU, WASM fallback).
//
// Model archives are the official PaddleOCR ONNX exports (Apache-2.0); they
// are downloaded from the Paddle model CDN (with dl.vivat-ai.com as fallback),
// verified by size + sha256, and unpacked into det.onnx/rec.onnx plus their
// inference.yml configs. The onnxruntime-web WebGPU runtime files come from
// jsDelivr with dl.vivat-ai.com as fallback.
package ocr

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// DefaultModel is the built-in default local OCR model id.
const DefaultModel = "pp-ocrv6-small"

const (
	modelCDN = "https://paddle-model-ecology.bj.bcebos.com/paddlex/official_inference_model/paddle3.0.0/"
	modelDL  = "https://dl.vivat-ai.com/models/pp-ocrv6/"
)

// FileSpec is one final installed file (extracted from a model archive) or
// one runtime file: exact size and sha256.
type FileSpec struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// ArchiveSpec describes one downloaded tar archive and the two final files it
// yields (inference.onnx + inference.yml renamed to prefix.onnx/prefix.yml).
type ArchiveSpec struct {
	Prefix   string `json:"prefix"` // det | rec
	URL      string `json:"url"`
	Fallback string `json:"-"`
	Bytes    int64  `json:"bytes"`
	SHA256   string `json:"sha256"`
	ONNXSize int64  `json:"onnxBytes"`
	ONNXSHA  string `json:"onnxSha256"`
	YMLSize  int64  `json:"ymlBytes"`
	YMLSHA   string `json:"ymlSha256"`
}

// ModelSpec describes one installable local OCR model.
type ModelSpec struct {
	ID          string        `json:"id"`
	Title       string        `json:"title"`
	Description string        `json:"description,omitempty"`
	License     string        `json:"license"`
	Tier        string        `json:"tier,omitempty"` // small
	TotalBytes  int64         `json:"totalBytes"`
	Files       []FileSpec    `json:"files"`
	Archives    []ArchiveSpec `json:"-"`
}

// Models is the built-in local OCR model registry.
var Models = []ModelSpec{
	{
		ID:          "pp-ocrv6-small",
		Title:       "PP-OCRv6 Small (det + rec, ONNX)",
		Description: "50 languages (Simplified/Traditional Chinese, English, Japanese + 46 Latin-script languages). Recommended for video hard-subtitle OCR; runs via onnxruntime-web WebGPU (WASM fallback).",
		License:     "Apache-2.0 (PaddleOCR PP-OCRv6)",
		Tier:        "small",
		TotalBytes:  31191354,
		Files: []FileSpec{
			{Name: "det.onnx", Bytes: 9880512, SHA256: "d73e0058b7a8086bbd57f3d10b8bcd4ff95363f67e06e2762b5e814fe9c9410e"},
			{Name: "det.yml", Bytes: 885, SHA256: "193f435274bf9f0b5f71a929bbfbcf148282df7e633b34e7c373e8f44741b516"},
			{Name: "rec.onnx", Bytes: 21159378, SHA256: "5435fd747c9e0efe15a96d0b378d5bd157e9492ed8fd80edf08f30d02fa24634"},
			{Name: "rec.yml", Bytes: 150579, SHA256: "ab078671bb49f06228eadccd34f1bb501e157f7a047095ffb943ba81512c77d1"},
		},
		Archives: []ArchiveSpec{
			{Prefix: "det", URL: modelCDN + "PP-OCRv6_small_det_onnx_infer.tar", Fallback: modelDL + "PP-OCRv6_small_det.tar", Bytes: 9891840, SHA256: "d218f6fbf0f1c23d2161bd6ac7f5eaa6104fa89955c09290497e31008e2618e4", ONNXSize: 9880512, ONNXSHA: "d73e0058b7a8086bbd57f3d10b8bcd4ff95363f67e06e2762b5e814fe9c9410e", YMLSize: 885, YMLSHA: "193f435274bf9f0b5f71a929bbfbcf148282df7e633b34e7c373e8f44741b516"},
			{Prefix: "rec", URL: modelCDN + "PP-OCRv6_small_rec_onnx_infer.tar", Fallback: modelDL + "PP-OCRv6_small_rec.tar", Bytes: 21319680, SHA256: "d267ab077a44a0eedb1ea8f8c542d263f211de8e9d7a029bf9fcfff7e5a88fb1", ONNXSize: 21159378, ONNXSHA: "5435fd747c9e0efe15a96d0b378d5bd157e9492ed8fd80edf08f30d02fa24634", YMLSize: 150579, YMLSHA: "ab078671bb49f06228eadccd34f1bb501e157f7a047095ffb943ba81512c77d1"},
		},
	},
}

// RuntimeFile is one browser runtime file (onnxruntime-web WebGPU build).
type RuntimeFile struct {
	Name     string
	Bytes    int64
	SHA256   string
	URL      string
	Fallback string
}

// RuntimeVersion is the onnxruntime-web version the OCR page loads.
const RuntimeVersion = "1.31.1"

const (
	runtimeCDN = "https://cdn.jsdelivr.net/npm/onnxruntime-web@" + RuntimeVersion + "/dist/"
	runtimeDL  = "https://dl.vivat-ai.com/runtime/onnxruntime-web-" + RuntimeVersion + "/"
)

// RuntimeFiles is the minimal onnxruntime-web WebGPU asset set (~28 MiB):
// the webgpu loader plus the asyncify wasm pair it loads (WebGPU and WASM).
var RuntimeFiles = []RuntimeFile{
	{Name: "ort.webgpu.min.js", Bytes: 70811, SHA256: "03f4423bd12fdbf5eb4ffcf6c1a3c471c760e10c2a1533f1ca64f5a7619c7731", URL: runtimeCDN + "ort.webgpu.min.js", Fallback: runtimeDL + "ort.webgpu.min.js"},
	{Name: "ort-wasm-simd-threaded.asyncify.mjs", Bytes: 53457, SHA256: "59cf781530e1a16df2a291d78798e3ec1152467edaec402d6f9599d85047c302", URL: runtimeCDN + "ort-wasm-simd-threaded.asyncify.mjs", Fallback: runtimeDL + "ort-wasm-simd-threaded.asyncify.mjs"},
	{Name: "ort-wasm-simd-threaded.asyncify.wasm", Bytes: 28747738, SHA256: "ca319e9539cd0f1e291cf56074760121eaf39650f5dbf84b6e52c07f4b2944ec", URL: runtimeCDN + "ort-wasm-simd-threaded.asyncify.wasm", Fallback: runtimeDL + "ort-wasm-simd-threaded.asyncify.wasm"},
}

// Dir is the local OCR root ($VIVAT_HOME/models/ocr).
func Dir(home string) string { return filepath.Join(home, "models", "ocr") }

// ModelDir is the on-disk directory of one installed model.
func ModelDir(home, id string) string { return filepath.Join(Dir(home), id) }

// RuntimeDir is the cached onnxruntime-web directory.
func RuntimeDir(home string) string { return filepath.Join(Dir(home), "ort") }

// ModelIDs lists registered model ids.
func ModelIDs() string {
	ids := make([]string, 0, len(Models))
	for _, m := range Models {
		ids = append(ids, m.ID)
	}
	return strings.Join(ids, " | ")
}

// LookupModel finds a registered model by id (case-insensitive; the "small"
// tier name is accepted as shorthand).
func LookupModel(id string) (ModelSpec, bool) {
	key := strings.ToLower(strings.TrimSpace(id))
	if key == "small" || key == "ppocrv6-small" {
		key = "pp-ocrv6-small"
	}
	for _, m := range Models {
		if strings.EqualFold(m.ID, key) {
			return m, true
		}
	}
	return ModelSpec{}, false
}

// FileStatus reports the install state of one installed file.
type FileStatus struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Installed bool   `json:"installed"`
	SizeOk    bool   `json:"sizeOk"`
}

// ModelStatus reports registry + installation state for one model.
type ModelStatus struct {
	ModelSpec
	Installed bool         `json:"installed"`
	Path      string       `json:"path"`
	Size      int64        `json:"size"`
	Files     []FileStatus `json:"files"`
}

// Status lists every registered model with its install state.
func Status(home string) []ModelStatus {
	out := make([]ModelStatus, 0, len(Models))
	for _, m := range Models {
		dir := ModelDir(home, m.ID)
		st := ModelStatus{ModelSpec: m, Path: dir, Installed: true, Size: m.TotalBytes}
		for _, f := range m.Files {
			p := filepath.Join(dir, f.Name)
			fs := FileStatus{Name: f.Name, Path: p}
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				fs.Installed = true
				fs.SizeOk = fi.Size() == f.Bytes
			}
			if !fs.Installed || !fs.SizeOk {
				st.Installed = false
			}
			st.Files = append(st.Files, fs)
		}
		out = append(out, st)
	}
	return out
}

// ModelInstalled reports whether id is fully installed (every file present with expected size).
func ModelInstalled(home, id string) bool {
	spec, ok := LookupModel(id)
	if !ok {
		return false
	}
	for _, st := range Status(home) {
		if st.ID == spec.ID {
			return st.Installed
		}
	}
	return false
}

// MissingFiles lists the files of model id that are absent or have the wrong size.
func MissingFiles(home, id string) []string {
	spec, ok := LookupModel(id)
	if !ok {
		return nil
	}
	var missing []string
	for _, st := range Status(home) {
		if st.ID != spec.ID {
			continue
		}
		for _, f := range st.Files {
			if !f.Installed || !f.SizeOk {
				missing = append(missing, f.Name)
			}
		}
	}
	return missing
}

// RuntimeInstalled reports whether every runtime file exists with the expected size.
func RuntimeInstalled(home string) bool {
	dir := RuntimeDir(home)
	for _, rf := range RuntimeFiles {
		if fi, err := os.Stat(filepath.Join(dir, rf.Name)); err != nil || fi.IsDir() || fi.Size() != rf.Bytes {
			return false
		}
	}
	return true
}

// ProgressFunc receives (label, downloadedBytes, totalBytes); total may be 0.
type ProgressFunc func(label string, done, total int64)

// InstallRuntime downloads the onnxruntime-web WebGPU files (idempotent).
func InstallRuntime(ctx context.Context, home string, progress ProgressFunc) error {
	if RuntimeInstalled(home) {
		return nil
	}
	dir := RuntimeDir(home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, rf := range RuntimeFiles {
		dest := filepath.Join(dir, rf.Name)
		if fi, err := os.Stat(dest); err == nil && !fi.IsDir() && fi.Size() == rf.Bytes {
			continue
		}
		if err := downloadFileURLs(ctx, candidateURLs(rf.URL, rf.Fallback), dest, rf.SHA256, rf.Bytes, func(done, total int64) {
			if progress != nil {
				progress("runtime/"+rf.Name, done, total)
			}
		}); err != nil {
			return fmt.Errorf("download onnxruntime-web %s: %w", rf.Name, err)
		}
	}
	return nil
}

// InstallModel downloads, verifies and extracts one local OCR model (idempotent).
// The onnxruntime-web runtime is installed beforehand.
func InstallModel(ctx context.Context, home, id string, progress ProgressFunc) (ModelSpec, error) {
	spec, ok := LookupModel(id)
	if !ok {
		return ModelSpec{}, fmt.Errorf("unknown local OCR model %q (available: %s)", id, ModelIDs())
	}
	if err := InstallRuntime(ctx, home, progress); err != nil {
		return ModelSpec{}, err
	}
	dir := ModelDir(home, spec.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ModelSpec{}, err
	}
	for _, arch := range spec.Archives {
		onnxPath := filepath.Join(dir, arch.Prefix+".onnx")
		ymlPath := filepath.Join(dir, arch.Prefix+".yml")
		if fileSize(onnxPath) == arch.ONNXSize && fileSize(ymlPath) == arch.YMLSize {
			continue
		}
		archivePath := filepath.Join(dir, "."+arch.Prefix+".tar")
		if err := downloadFileURLs(ctx, candidateURLs(arch.URL, arch.Fallback), archivePath, arch.SHA256, arch.Bytes, func(done, total int64) {
			if progress != nil {
				progress(spec.ID+"/"+arch.Prefix+".tar", done, total)
			}
		}); err != nil {
			_ = os.Remove(archivePath)
			return ModelSpec{}, fmt.Errorf("download model %s file %s: %w", spec.ID, arch.Prefix, err)
		}
		if err := extractArchive(archivePath, arch, onnxPath, ymlPath); err != nil {
			_ = os.Remove(archivePath)
			return ModelSpec{}, fmt.Errorf("extract model %s %s: %w", spec.ID, arch.Prefix, err)
		}
		_ = os.Remove(archivePath)
	}
	return spec, nil
}

func fileSize(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return -1
	}
	return fi.Size()
}

// extractArchive reads inference.onnx + inference.yml from an uncompressed tar
// archive, verifies their sizes and sha256, and writes the two final files.
func extractArchive(archivePath string, arch ArchiveSpec, onnxPath, ymlPath string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	tr := tar.NewReader(f)
	gotONNX, gotYML := false, false
	writeFinal := func(dest string, data []byte, wantSize int64, wantSHA string) error {
		if int64(len(data)) != wantSize {
			return fmt.Errorf("size mismatch: got %d bytes, want %d", len(data), wantSize)
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); !strings.EqualFold(got, wantSHA) {
			return fmt.Errorf("sha256 mismatch: got %s, want %s", got, wantSHA)
		}
		tmp := dest + ".part"
		if werr := os.WriteFile(tmp, data, 0o644); werr != nil {
			return werr
		}
		return os.Rename(tmp, dest)
	}
	for {
		hdr, terr := tr.Next()
		if errors.Is(terr, io.EOF) {
			break
		}
		if terr != nil {
			return terr
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}
		base := path.Base(hdr.Name)
		switch base {
		case "inference.onnx":
			data, rerr := io.ReadAll(tr)
			if rerr != nil {
				return rerr
			}
			if werr := writeFinal(onnxPath, data, arch.ONNXSize, arch.ONNXSHA); werr != nil {
				return werr
			}
			gotONNX = true
		case "inference.yml":
			data, rerr := io.ReadAll(tr)
			if rerr != nil {
				return rerr
			}
			if werr := writeFinal(ymlPath, data, arch.YMLSize, arch.YMLSHA); werr != nil {
				return werr
			}
			gotYML = true
		}
		if gotONNX && gotYML {
			break
		}
	}
	if !gotONNX || !gotYML {
		return fmt.Errorf("archive missing inference.onnx or inference.yml (onnx=%v yml=%v)", gotONNX, gotYML)
	}
	return nil
}

// RemoveModel deletes an installed local OCR model directory.
func RemoveModel(home, id string) error {
	spec, ok := LookupModel(id)
	if !ok {
		return fmt.Errorf("unknown local OCR model %q (available: %s)", id, ModelIDs())
	}
	dir := ModelDir(home, spec.ID)
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("local OCR model %q is not installed", id)
	}
	return os.RemoveAll(dir)
}

// candidateURLs returns the primary URL followed by its mirror fallback.
func candidateURLs(raw, fallback string) []string {
	out := make([]string, 0, 2)
	if u := strings.TrimSpace(raw); u != "" {
		out = append(out, u)
	}
	if fb := strings.TrimSpace(fallback); fb != "" {
		dup := false
		for _, x := range out {
			if x == fb {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, fb)
		}
	}
	return out
}

var downloadHTTPClient = &http.Client{
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	},
}

type httpStatusError struct {
	code int
	url  string
}

func (e *httpStatusError) Error() string { return fmt.Sprintf("HTTP %d from %s", e.code, e.url) }

// downloadFileURLs tries each candidate URL until one downloads and verifies.
func downloadFileURLs(ctx context.Context, urls []string, dest, wantSHA string, wantSize int64, progress func(done, total int64)) error {
	var failures []string
	for round := 1; round <= 2; round++ {
		for _, u := range urls {
			err := downloadOne(ctx, u, dest, wantSHA, wantSize, progress)
			if err == nil {
				return nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			failures = append(failures, fmt.Sprintf("%s: %v", u, err))
			if se, ok := err.(*httpStatusError); ok && se.code != http.StatusTooManyRequests && se.code < 500 {
				continue
			}
		}
		if round == 1 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(400 * time.Millisecond):
			}
		}
	}
	return fmt.Errorf("all mirrors failed: %s", strings.Join(failures, "; "))
}

func downloadOne(ctx context.Context, rawURL, dest, wantSHA string, wantSize int64, progress func(done, total int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "vivat/ocr")
	resp, err := downloadHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return &httpStatusError{code: resp.StatusCode, url: rawURL}
	}
	total := resp.ContentLength
	if total <= 0 {
		total = wantSize
	}
	tmp := dest + ".part"
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	hash := sha256.New()
	written, copyErr := copyWithProgress(ctx, io.MultiWriter(f, hash), resp.Body, total, progress)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	if wantSize > 0 && written != wantSize {
		_ = os.Remove(tmp)
		return fmt.Errorf("size mismatch: got %d bytes, want %d", written, wantSize)
	}
	if got := hex.EncodeToString(hash.Sum(nil)); wantSHA != "" && !strings.EqualFold(got, wantSHA) {
		_ = os.Remove(tmp)
		return fmt.Errorf("sha256 mismatch: got %s, want %s", got, wantSHA)
	}
	return os.Rename(tmp, dest)
}

func copyWithProgress(ctx context.Context, dst io.Writer, src io.Reader, total int64, progress func(done, total int64)) (int64, error) {
	buf := make([]byte, 1<<20)
	var written int64
	last := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		n, rerr := src.Read(buf)
		if n > 0 {
			w, werr := dst.Write(buf[:n])
			written += int64(w)
			if werr != nil {
				return written, werr
			}
			if n != w {
				return written, io.ErrShortWrite
			}
			if progress != nil && time.Since(last) >= 200*time.Millisecond {
				last = time.Now()
				progress(written, total)
			}
		}
		if rerr == io.EOF {
			if progress != nil {
				progress(written, total)
			}
			return written, nil
		}
		if rerr != nil {
			return written, rerr
		}
	}
}

// parseCharacterDict extracts PostProcess.character_dict from a rec inference.yml.
// The yml is written by PaddleOCR's exporter and lists one scalar per line
// under `character_dict:`; single-quoted scalars escape a quote as ”.
func parseCharacterDict(yml []byte) []string {
	lines := strings.Split(strings.ReplaceAll(string(yml), "\r\n", "\n"), "\n")
	start := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "character_dict:" {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return nil
	}
	out := make([]string, 0, 19000)
	for _, line := range lines[start:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !strings.HasPrefix(line, "  - ") && !strings.HasPrefix(line, "    - ") {
			break
		}
		idx := strings.Index(line, "- ")
		if idx < 0 {
			continue
		}
		v := strings.TrimSpace(line[idx+2:])
		if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
			v = strings.ReplaceAll(v[1:len(v)-1], "''", "'")
		} else if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
			v = v[1 : len(v)-1]
		}
		out = append(out, v)
	}
	return out
}

// writeFileAtomic writes data via a temp file and rename.
func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".part"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Example config read helper (det defaults are fixed for PP-OCRv6; kept in
// one place so tests can assert the character dict parser).
func readConfigYAML(dir, prefix string) ([]byte, error) {
	return os.ReadFile(filepath.Join(dir, prefix+".yml"))
}
