package timeline

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pathx"
)

// GlobalMotionRoot is the user-level motion plugin directory:
// $VIVAT_HOME/motion/<namespace>/<name>/component.json + component.js (+ any
// supporting files).
func GlobalMotionRoot() string {
	return filepath.Join(config.Home(), "motion")
}

// NormalizeMotionID validates a plugin motion component id. Built-ins own the
// "builtin/" namespace; every other component id is <namespace>/<name> (up to
// four slash-separated segments of lowercase letters, digits, '.', '_' or '-').
func NormalizeMotionID(raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if id == "" {
		return "", errors.New("motion component id is required")
	}
	lower := strings.ToLower(id)
	if lower == "builtin" || strings.HasPrefix(lower, "builtin/") {
		return "", fmt.Errorf("motion component id %q uses the reserved builtin/ namespace", raw)
	}
	parts := strings.Split(id, "/")
	if len(parts) < 2 || len(parts) > 4 {
		return "", fmt.Errorf("motion component id %q must be <namespace>/<name> (for example acme/price-tag)", raw)
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", fmt.Errorf("motion component id %q has an empty or unsafe segment", raw)
		}
		for i := 0; i < len(part); i++ {
			c := part[i]
			ok := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.'
			if !ok {
				return "", fmt.Errorf("motion component id %q: segment %q may only use lowercase letters, digits, '.', '_' and '-'", raw, part)
			}
		}
		if part[0] == '.' || part[0] == '-' || part[0] == '_' {
			return "", fmt.Errorf("motion component id %q: segment %q must start with a letter or digit", raw, part)
		}
	}
	return id, nil
}

// GlobalMotionDir returns the install directory for one validated global id
// (whether or not it exists yet).
func GlobalMotionDir(id string) (string, error) {
	clean, err := NormalizeMotionID(id)
	if err != nil {
		return "", err
	}
	return filepath.Join(GlobalMotionRoot(), filepath.FromSlash(clean)), nil
}

// MotionManifestIssue is one validation problem in a motion plugin package.
type MotionManifestIssue struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Path     string `json:"path,omitempty"`
	Message  string `json:"message"`
}

// MotionPackageCheck is the answer of `vivat motion validate` and the basis of
// install/test.
type MotionPackageCheck struct {
	OK        bool                  `json:"ok"`
	ID        string                `json:"id,omitempty"`
	Dir       string                `json:"dir,omitempty"`
	Manifest  map[string]any        `json:"manifest,omitempty"`
	CodeBytes int                   `json:"codeBytes,omitempty"`
	Files     []string              `json:"files,omitempty"`
	Issues    []MotionManifestIssue `json:"issues"`
}

// GlobalMotionInfo describes one component installed under GlobalMotionRoot.
type GlobalMotionInfo struct {
	ID     string                `json:"id"`
	Dir    string                `json:"dir"`
	Valid  bool                  `json:"valid"`
	Issues []MotionManifestIssue `json:"issues,omitempty"`
}

var motionParamTypes = map[string]bool{
	"string": true, "multiline": true, "number": true, "boolean": true,
	"enum": true, "color": true, "asset": true, "list": true,
}

var motionForbiddenPatterns = []struct{ needle, label string }{
	{"eval(", "eval()"},
	{"new Function", "new Function()"},
	{"fetch(", "fetch()"},
	{"XMLHttpRequest", "XMLHttpRequest"},
	{"WebSocket", "WebSocket"},
	{"EventSource", "EventSource"},
	{"importScripts", "importScripts()"},
	{"Date.now", "Date.now()"},
	{"new Date", "new Date()"},
	{"performance.now", "performance.now()"},
	{"requestAnimationFrame", "requestAnimationFrame()"},
	{"setInterval(", "setInterval()"},
	{"setTimeout(", "setTimeout()"},
	{"Math.random", "Math.random()"},
	{"localStorage", "localStorage"},
	{"sessionStorage", "sessionStorage"},
}

const maxMotionCodeBytes = 512 * 1024
const maxMotionPackageBytes = 50 * 1024 * 1024
const maxMotionPackageFiles = 500

// MotionDefaultDuration returns the manifest's defaultDuration when it is a
// positive number.
func MotionDefaultDuration(manifest map[string]any) (float64, bool) {
	if manifest == nil {
		return 0, false
	}
	if n, ok := toNumber(manifest["defaultDuration"]); ok && n > 0 {
		return n, true
	}
	return 0, false
}

// ValidateMotionPackage validates a motion plugin source directory (id in
// component.json, manifest schema, component.js presence and forbidden APIs).
func ValidateMotionPackage(dir string) *MotionPackageCheck {
	check := &MotionPackageCheck{Dir: dir, Issues: []MotionManifestIssue{}}
	add := func(severity, code, path, message string) {
		check.Issues = append(check.Issues, MotionManifestIssue{Severity: severity, Code: code, Path: path, Message: message})
		if severity == "error" {
			check.OK = false
		}
	}
	check.OK = true
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		add("error", "motion-dir", "", fmt.Sprintf("%s is not a readable directory", dir))
		return check
	}
	manifestPath := filepath.Join(dir, "component.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		add("error", "motion-manifest-missing", "component.json", "component.json is required")
		return check
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		add("error", "motion-manifest-invalid", "component.json", fmt.Sprintf("component.json is not valid JSON: %v", err))
		return check
	}
	check.Manifest = manifest

	id := ""
	if v, ok := manifest["id"].(string); ok {
		id = strings.TrimSpace(v)
	}
	if id == "" {
		add("error", "motion-id-required", "id", `component.json must declare "id": "<namespace>/<name>" (for example "acme/price-tag")`)
	} else if norm, ierr := NormalizeMotionID(id); ierr != nil {
		add("error", "motion-id-invalid", "id", ierr.Error())
	} else {
		check.ID = norm
	}

	validateMotionManifestFields(manifest, add)

	codePath := filepath.Join(dir, "component.js")
	code, cerr := os.ReadFile(codePath)
	if cerr != nil {
		add("error", "motion-code-missing", "component.js", "component.js is required")
	} else {
		check.CodeBytes = len(code)
		if len(strings.TrimSpace(string(code))) == 0 {
			add("error", "motion-code-empty", "component.js", "component.js is empty")
		}
		if len(code) > maxMotionCodeBytes {
			add("error", "motion-code-too-large", "component.js", fmt.Sprintf("component.js is %d bytes (limit %d)", len(code), maxMotionCodeBytes))
		}
		if !motionCodeRegisters(string(code)) {
			add("error", "motion-code-entry", "component.js", "component.js must register the component with window.TimelineMotion.define({...})")
		}
		lines := strings.Split(string(code), "\n")
		for i, line := range lines {
			for _, pattern := range motionForbiddenPatterns {
				if strings.Contains(line, pattern.needle) {
					add("error", "forbidden-api", fmt.Sprintf("component.js:%d", i+1), fmt.Sprintf("%s is not allowed in motion components (deterministic, side-effect free rendering required)", pattern.label))
				}
			}
		}
	}
	files, ferr := motionPackageFiles(dir)
	if ferr != nil {
		add("error", "motion-package-files", "", ferr.Error())
	}
	check.Files = files
	return check
}

func validateMotionManifestFields(manifest map[string]any, add func(severity, code, path, message string)) {
	if v, exists := manifest["version"]; exists {
		n, ok := toNumber(v)
		if !ok || n < 1 || n != float64(int(n)) {
			add("error", "motion-version-invalid", "version", "version must be a positive integer")
		}
	}
	if v, exists := manifest["three"]; exists {
		if _, ok := v.(bool); !ok {
			add("error", "motion-three-invalid", "three", "three must be true or false")
		}
	}
	if v, exists := manifest["fontFamily"]; exists {
		raw, ok := v.(string)
		if !ok {
			add("error", "motion-font-invalid", "fontFamily", "fontFamily must be a project font id string")
		} else if strings.TrimSpace(raw) != "" && ProjectFontIDOf(raw) == "" {
			add("error", "motion-font-invalid", "fontFamily", fmt.Sprintf("fontFamily %q is not a project font id; use a commercial-safe catalog id like noto-sans-sc", raw))
		}
	}
	if v, exists := manifest["defaultDuration"]; exists {
		n, ok := toNumber(v)
		if !ok || n <= 0 {
			add("error", "motion-duration-invalid", "defaultDuration", "defaultDuration must be a positive number")
		}
	}
	if v, exists := manifest["defaultBox"]; exists {
		box, ok := v.(map[string]any)
		if !ok {
			add("error", "motion-box-invalid", "defaultBox", "defaultBox must be an object with x, y, w, h")
		} else {
			for _, key := range []string{"x", "y", "w", "h"} {
				if _, has := box[key]; !has {
					add("error", "motion-box-invalid", "defaultBox."+key, fmt.Sprintf("defaultBox.%s is required", key))
				}
			}
			x, xok := toNumber(box["x"])
			y, yok := toNumber(box["y"])
			w, wok := toNumber(box["w"])
			h, hok := toNumber(box["h"])
			if xok && yok && wok && hok {
				if x < 0 || x > 1 || y < 0 || y > 1 || w <= 0 || w > 1 || h <= 0 || h > 1 {
					add("error", "motion-box-invalid", "defaultBox", "defaultBox needs 0<=x,y<=1 and 0<w,h<=1")
				}
			}
		}
	}

	seenKeys := map[string]string{}
	readParamList := func(field string, required bool) {
		raw, exists := manifest[field]
		if !exists {
			if required {
				add("error", "motion-content-params-required", field, "component.json must declare a contentParams array (it may be empty for pure decoration)")
			}
			return
		}
		list, ok := raw.([]any)
		if !ok {
			add("error", "motion-param-invalid", field, field+" must be an array of parameter definitions")
			return
		}
		for i, entry := range list {
			path := fmt.Sprintf("%s[%d]", field, i)
			def, ok := entry.(map[string]any)
			if !ok {
				add("error", "motion-param-invalid", path, path+" must be an object")
				continue
			}
			key, _ := def["key"].(string)
			key = strings.TrimSpace(key)
			if key == "" {
				add("error", "motion-param-key", path+".key", path+".key must be a non-empty string")
				continue
			}
			if prev, dup := seenKeys[key]; dup {
				add("error", "motion-param-duplicate", path+".key", fmt.Sprintf("parameter %q is already declared in %s", key, prev))
			} else {
				seenKeys[key] = path
			}
			typ, _ := def["type"].(string)
			if !motionParamTypes[typ] {
				add("error", "motion-param-type", path+".type", fmt.Sprintf("%s.type must be one of string, multiline, number, boolean, enum, color, asset, list", path))
				continue
			}
			if v, has := def["min"]; has {
				if _, ok := toNumber(v); !ok {
					add("error", "motion-param-min", path+".min", path+".min must be a number")
				}
			}
			if v, has := def["max"]; has {
				if _, ok := toNumber(v); !ok {
					add("error", "motion-param-max", path+".max", path+".max must be a number")
				}
			}
			if typ == "number" {
				minV, minOK := toNumber(def["min"])
				maxV, maxOK := toNumber(def["max"])
				if minOK && maxOK && minV > maxV {
					add("error", "motion-param-range", path, path+".min cannot exceed max")
				}
			}
			if v, has := def["step"]; has {
				if n, ok := toNumber(v); !ok || n <= 0 {
					add("error", "motion-param-step", path+".step", path+".step must be a positive number")
				}
			}
			options := []string{}
			if typ == "enum" {
				rawOpts, ok := def["options"].([]any)
				if !ok || len(rawOpts) == 0 {
					add("error", "motion-param-options", path+".options", path+".options must list the allowed values")
				} else {
					for _, o := range rawOpts {
						if s, ok := o.(string); ok && s != "" {
							options = append(options, s)
						}
					}
					if len(options) == 0 {
						add("error", "motion-param-options", path+".options", path+".options must contain non-empty strings")
					}
				}
			}
			if defVal, has := def["default"]; has {
				switch typ {
				case "number":
					n, ok := toNumber(defVal)
					if !ok {
						add("error", "motion-param-default", path+".default", "default must be a number")
					} else {
						if minV, ok := toNumber(def["min"]); ok && n < minV {
							add("error", "motion-param-default", path+".default", "default is below min")
						}
						if maxV, ok := toNumber(def["max"]); ok && n > maxV {
							add("error", "motion-param-default", path+".default", "default is above max")
						}
					}
				case "boolean":
					if _, ok := defVal.(bool); !ok {
						add("error", "motion-param-default", path+".default", "default must be true or false")
					}
				case "enum":
					s, ok := defVal.(string)
					if !ok {
						add("error", "motion-param-default", path+".default", "default must be a string")
					} else if len(options) > 0 {
						found := false
						for _, o := range options {
							if o == s {
								found = true
								break
							}
						}
						if !found {
							add("error", "motion-param-default", path+".default", fmt.Sprintf("default %q is not one of the enum options", s))
						}
					}
				case "list":
					switch v := defVal.(type) {
					case string:
					case []any:
						for _, item := range v {
							if _, ok := item.(string); !ok {
								add("error", "motion-param-default", path+".default", "list defaults must be strings")
								break
							}
						}
					default:
						add("error", "motion-param-default", path+".default", "list defaults must be an array of strings or a JSON string array")
					}
				default:
					if _, ok := defVal.(string); !ok {
						add("error", "motion-param-default", path+".default", "default must be a string")
					}
				}
			}
		}
	}
	readParamList("contentParams", true)
	readParamList("params", false)
}

func motionPackageFiles(dir string) ([]string, error) {
	var files []string
	var total int64
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" || entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, ierr := entry.Info()
		if ierr != nil {
			return ierr
		}
		total += info.Size()
		if total > maxMotionPackageBytes {
			return fmt.Errorf("motion package exceeds %d MB", maxMotionPackageBytes/(1024*1024))
		}
		if len(files) >= maxMotionPackageFiles {
			return fmt.Errorf("motion package has more than %d files", maxMotionPackageFiles)
		}
		rel, rerr := filepath.Rel(dir, path)
		if rerr != nil {
			return rerr
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// InstallMotionPackage validates a source directory and copies it into the
// global motion library at $VIVAT_HOME/motion/<id>.
func InstallMotionPackage(srcDir string, force bool) (string, string, *MotionPackageCheck, error) {
	check := ValidateMotionPackage(srcDir)
	if !check.OK || check.ID == "" {
		return "", "", check, fmt.Errorf("motion package validation failed (%d issue(s))", len(check.Issues))
	}
	id := check.ID
	dst, err := GlobalMotionDir(id)
	if err != nil {
		return "", "", check, err
	}
	if _, serr := os.Stat(dst); serr == nil && !force {
		return id, dst, check, fmt.Errorf("motion component %q is already installed at %s (use --force to replace it)", id, dst)
	}
	root := GlobalMotionRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return id, dst, check, err
	}
	tmp, err := os.MkdirTemp(root, ".install-")
	if err != nil {
		return id, dst, check, err
	}
	defer os.RemoveAll(tmp)
	stage := filepath.Join(tmp, "pkg")
	if err := copyMotionDir(srcDir, stage); err != nil {
		return id, dst, check, err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return id, dst, check, err
	}
	if err := os.RemoveAll(dst); err != nil {
		return id, dst, check, err
	}
	if err := os.Rename(stage, dst); err != nil {
		return id, dst, check, fmt.Errorf("install motion component: %w", err)
	}
	return id, dst, check, nil
}

func copyMotionDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(src, path)
		if rerr != nil {
			return rerr
		}
		if entry.IsDir() {
			if entry.Name() == ".git" || entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
			if rel == "." {
				return os.MkdirAll(dst, 0o755)
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		out := filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		return os.WriteFile(out, data, 0o644)
	})
}

// ExtractMotionZip extracts a .zip motion package into a temp directory and
// returns the directory that holds component.json plus a cleanup function.
func ExtractMotionZip(zipPath string) (dir string, cleanup func(), err error) {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", nil, fmt.Errorf("open motion zip: %w", err)
	}
	tmp, err := os.MkdirTemp("", "vivat-motion-zip-")
	if err != nil {
		reader.Close()
		return "", nil, err
	}
	cleanup = func() { _ = os.RemoveAll(tmp) }
	defer func() {
		if err != nil {
			cleanup()
			cleanup = nil
		}
	}()
	var total uint64
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		name := filepath.ToSlash(file.Name)
		clean := filepath.Clean(filepath.FromSlash(name))
		if clean == "." || filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") || strings.Contains(name, "../") {
			reader.Close()
			err = fmt.Errorf("motion zip entry %q is unsafe", file.Name)
			return "", nil, err
		}
		total += file.UncompressedSize64
		if total > maxMotionPackageBytes {
			reader.Close()
			err = fmt.Errorf("motion zip exceeds %d MB", maxMotionPackageBytes/(1024*1024))
			return "", nil, err
		}
		rc, oerr := file.Open()
		if oerr != nil {
			reader.Close()
			err = oerr
			return "", nil, err
		}
		data, rerr := io.ReadAll(io.LimitReader(rc, maxMotionPackageBytes))
		rc.Close()
		if rerr != nil {
			reader.Close()
			err = rerr
			return "", nil, err
		}
		out := filepath.Join(tmp, clean)
		if werr := os.MkdirAll(filepath.Dir(out), 0o755); werr != nil {
			reader.Close()
			err = werr
			return "", nil, err
		}
		if werr := os.WriteFile(out, data, 0o644); werr != nil {
			reader.Close()
			err = werr
			return "", nil, err
		}
	}
	reader.Close()
	root, ferr := findMotionPackageRoot(tmp)
	if ferr != nil {
		err = ferr
		return "", nil, err
	}
	return root, cleanup, nil
}

func findMotionPackageRoot(dir string) (string, error) {
	if _, err := os.Stat(filepath.Join(dir, "component.json")); err == nil {
		return dir, nil
	}
	var found []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		sub := filepath.Join(dir, entry.Name())
		if _, serr := os.Stat(filepath.Join(sub, "component.json")); serr == nil {
			found = append(found, sub)
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	return "", errors.New("motion zip must contain component.json at its root (or in a single top-level folder)")
}

// PackMotionPackage zips a motion source directory to outPath (default
// <id>.vivat-motion.zip in the current directory).
func PackMotionPackage(srcDir, outPath string) (string, error) {
	check := ValidateMotionPackage(srcDir)
	if !check.OK || check.ID == "" {
		return "", fmt.Errorf("motion package validation failed (%d issue(s))", len(check.Issues))
	}
	if strings.TrimSpace(outPath) == "" {
		outPath = strings.ReplaceAll(check.ID, "/", "-") + ".vivat-motion.zip"
	}
	files, err := motionPackageFiles(srcDir)
	if err != nil {
		return "", err
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	out, err := os.Create(outPath)
	if err != nil {
		return "", err
	}
	defer out.Close()
	zw := zip.NewWriter(out)
	for _, rel := range files {
		data, rerr := os.ReadFile(filepath.Join(srcDir, filepath.FromSlash(rel)))
		if rerr != nil {
			zw.Close()
			return "", rerr
		}
		w, werr := zw.Create(rel)
		if werr != nil {
			zw.Close()
			return "", werr
		}
		if _, werr := w.Write(data); werr != nil {
			zw.Close()
			return "", werr
		}
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	return outPath, nil
}

// ListGlobalMotions scans $VIVAT_HOME/motion for installed components.
func ListGlobalMotions() []GlobalMotionInfo {
	root := GlobalMotionRoot()
	infos := []GlobalMotionInfo{}
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if entry.Name() == ".install-" || strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Name() != "component.json" {
			return nil
		}
		dir := filepath.Dir(path)
		check := ValidateMotionPackage(dir)
		id := check.ID
		if id == "" {
			if rel, rerr := filepath.Rel(root, dir); rerr == nil {
				id = filepath.ToSlash(rel)
			}
		}
		infos = append(infos, GlobalMotionInfo{ID: id, Dir: dir, Valid: check.OK, Issues: check.Issues})
		return nil
	})
	sort.Slice(infos, func(i, j int) bool { return infos[i].ID < infos[j].ID })
	return infos
}

// RemoveGlobalMotion removes one installed global motion component.
func RemoveGlobalMotion(id string) error {
	dir, err := GlobalMotionDir(id)
	if err != nil {
		return err
	}
	if _, serr := os.Stat(dir); serr != nil {
		return fmt.Errorf("motion component %q is not installed", id)
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	root := filepath.Clean(GlobalMotionRoot())
	parent := filepath.Dir(dir)
	for parent != root && strings.HasPrefix(parent, root) {
		if entries, rerr := os.ReadDir(parent); rerr == nil && len(entries) == 0 {
			_ = os.Remove(parent)
			parent = filepath.Dir(parent)
		} else {
			break
		}
	}
	return nil
}

// ResolveInstalledMotionDir returns the global directory for an installed id.
func ResolveInstalledMotionDir(id string) (string, error) {
	dir, err := GlobalMotionDir(id)
	if err != nil {
		return "", err
	}
	if _, serr := os.Stat(filepath.Join(dir, "component.json")); serr != nil {
		return "", fmt.Errorf("motion component %q is not installed (install it with: vivat motion install <dir|zip>)", id)
	}
	return dir, nil
}

// ScaffoldMotionComponent writes a starter component.json + component.js for a
// new global motion plugin at dir (or $VIVAT_HOME/motion/<id> when dir is empty).
func ScaffoldMotionComponent(id, dir string, three, force bool) (string, error) {
	clean, err := NormalizeMotionID(id)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(dir) == "" {
		dir, err = GlobalMotionDir(clean)
		if err != nil {
			return "", err
		}
	}
	dir = pathx.Normalize(dir)
	if _, serr := os.Stat(dir); serr == nil && !force {
		return "", fmt.Errorf("%s already exists (use --force to overwrite component.json and component.js)", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	manifest := map[string]any{
		"id":              clean,
		"version":         1,
		"three":           three,
		"fontFamily":      "noto-sans-sc",
		"defaultDuration": 4,
		"defaultBox":      map[string]any{"x": 0, "y": 0, "w": 1, "h": 1},
		"contentParams": []any{
			map[string]any{"key": "title", "label": "标题", "type": "string", "default": "Hello Motion"},
			map[string]any{"key": "accent", "label": "主色", "type": "color", "default": "#38bdf8"},
		},
		"params": []any{
			map[string]any{"key": "speed", "label": "速度", "type": "number", "min": 0.2, "max": 4, "step": 0.1, "default": 1},
		},
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "component.json"), append(data, '\n'), 0o644); err != nil {
		return "", err
	}
	code := scaffoldMotionCanvasCode(clean)
	if three {
		code = scaffoldMotionThreeCode(clean)
	}
	if err := os.WriteFile(filepath.Join(dir, "component.js"), []byte(code), 0o644); err != nil {
		return "", err
	}
	return dir, nil
}

// motionCodeRegisters reports whether a component script calls the neutral registration API or a
// legacy branded alias (older component.js files still run through the worker aliases).
func motionCodeRegisters(code string) bool {
	for _, marker := range []string{"TimelineMotion.define", "CraftMotion.define", "VivatMotion.define"} {
		if strings.Contains(code, marker) {
			return true
		}
	}
	return false
}

func scaffoldMotionCanvasCode(id string) string {
	return "// " + id + " — generated by `vivat motion scaffold`. Deterministic Canvas2D component.\n" +
		"window.TimelineMotion.define({\n" +
		"  async mount(host, params) {\n" +
		"    this.ctx = host.canvas.getContext('2d')\n" +
		"    this.width = host.width\n" +
		"    this.height = host.height\n" +
		"    this.params = params\n" +
		"    this.family = host.fontFamily\n" +
		"    if (!this.family) throw new Error('project font is not loaded for this motion component')\n" +
		"  },\n" +
		"  renderFrame(time) {\n" +
		"    const ctx = this.ctx\n" +
		"    if (!ctx) return\n" +
		"    const W = this.width\n" +
		"    const H = this.height\n" +
		"    const p = this.params\n" +
		"    const family = this.family\n" +
		"    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }\n" +
		"    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }\n" +
		"    ctx.clearRect(0, 0, W, H)\n" +
		"    const t = time * Math.max(0.05, Number(p.speed ?? 1))\n" +
		"    const enter = easeOut(clamp(t / 0.6))\n" +
		"    const accent = String(p.accent ?? '#38bdf8')\n" +
		"    const title = String(p.title ?? '')\n" +
		"    const boxW = W * 0.62\n" +
		"    const boxH = H * 0.2\n" +
		"    const x = (W - boxW) / 2\n" +
		"    const y = H * 0.42\n" +
		"    ctx.save()\n" +
		"    ctx.globalAlpha = enter\n" +
		"    ctx.translate(0, (1 - enter) * H * 0.04)\n" +
		"    ctx.fillStyle = 'rgba(15, 23, 42, 0.78)'\n" +
		"    ctx.beginPath()\n" +
		"    ctx.roundRect(x, y, boxW, boxH, boxH * 0.22)\n" +
		"    ctx.fill()\n" +
		"    ctx.lineWidth = Math.max(1.5, H * 0.0025)\n" +
		"    ctx.strokeStyle = accent\n" +
		"    ctx.stroke()\n" +
		"    const size = Math.max(18, Math.round(boxH * 0.34))\n" +
		"    ctx.font = '700 ' + size + 'px ' + family\n" +
		"    ctx.fillStyle = '#ffffff'\n" +
		"    ctx.textAlign = 'center'\n" +
		"    ctx.textBaseline = 'middle'\n" +
		"    ctx.fillText(title, W / 2, y + boxH * 0.42)\n" +
		"    const lineW = boxW * 0.3 * enter\n" +
		"    ctx.fillStyle = accent\n" +
		"    ctx.beginPath()\n" +
		"    ctx.roundRect(W / 2 - lineW / 2, y + boxH * 0.68, Math.max(1, lineW), Math.max(3, boxH * 0.05), 3)\n" +
		"    ctx.fill()\n" +
		"    ctx.restore()\n" +
		"  },\n" +
		"  dispose() {},\n" +
		"})\n"
}

func scaffoldMotionThreeCode(id string) string {
	return "// " + id + " — generated by `vivat motion scaffold --three`. Deterministic Three.js component.\n" +
		"window.TimelineMotion.define({\n" +
		"  async mount(host, params) {\n" +
		"    const T = host.THREE ?? (typeof THREE !== 'undefined' ? THREE : null)\n" +
		"    if (!T) throw new Error('timeline-three.js is missing')\n" +
		"    this.width = host.width\n" +
		"    this.height = host.height\n" +
		"    this.params = params\n" +
		"    const accent = String(params.accent ?? '#38bdf8')\n" +
		"    const renderer = new T.WebGLRenderer({ canvas: host.canvas, alpha: true, antialias: true, preserveDrawingBuffer: true })\n" +
		"    renderer.setPixelRatio(1)\n" +
		"    renderer.setSize(host.width, host.height, false)\n" +
		"    renderer.setClearColor(0x000000, 0)\n" +
		"    this.renderer = renderer\n" +
		"    const scene = new T.Scene()\n" +
		"    const aspect = host.width / host.height\n" +
		"    const camera = new T.PerspectiveCamera(40, aspect, 0.1, 100)\n" +
		"    camera.position.set(0, 0, Math.max(3.2, 4.2 / Math.max(0.25, aspect)))\n" +
		"    this.scene = scene\n" +
		"    this.camera = camera\n" +
		"    const geometry = new T.BoxGeometry(2.0, 1.15, 0.22)\n" +
		"    const material = new T.MeshStandardMaterial({ color: new T.Color(accent), roughness: 0.25, metalness: 0.3 })\n" +
		"    this.mesh = new T.Mesh(geometry, material)\n" +
		"    scene.add(this.mesh)\n" +
		"    this.disposables = [geometry, material]\n" +
		"    const key = new T.DirectionalLight(0xffffff, 2.2)\n" +
		"    key.position.set(3, 4, 5)\n" +
		"    scene.add(key)\n" +
		"    scene.add(new T.AmbientLight(0xffffff, 0.8))\n" +
		"  },\n" +
		"  renderFrame(time) {\n" +
		"    const p = this.params\n" +
		"    const speed = Math.max(0.05, Number(p.speed ?? 1))\n" +
		"    const enter = Math.min(1, Math.max(0, time / 0.7))\n" +
		"    const ease = 1 - Math.pow(1 - enter, 3)\n" +
		"    this.mesh.rotation.y = time * speed * 0.9\n" +
		"    this.mesh.rotation.x = Math.sin(time * speed) * 0.16\n" +
		"    this.mesh.scale.setScalar(0.75 + 0.25 * ease)\n" +
		"    this.renderer.render(this.scene, this.camera)\n" +
		"  },\n" +
		"  dispose() {\n" +
		"    for (const item of this.disposables ?? []) {\n" +
		"      if (item && typeof item.dispose === 'function') item.dispose()\n" +
		"    }\n" +
		"    this.disposables = []\n" +
		"    this.renderer?.dispose?.()\n" +
		"    this.renderer = null\n" +
		"  },\n" +
		"})\n"
}
