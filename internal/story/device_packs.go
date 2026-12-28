package story

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
)

// DevicePack is an installable narrative-device plugin pack: a JSON file
// ({"name":"…","devices":[…]}) stored under $VIVAT_HOME/devices/<name>.json.
// Device ids must be namespaced <namespace>/<device> (builtin/ is reserved).
type DevicePack struct {
	Name    string   `json:"name,omitempty"`
	Devices []Device `json:"devices"`
}

// DevicePackReport is the answer of `vivat story devices validate` / add.
type DevicePackReport struct {
	OK      bool         `json:"ok"`
	Path    string       `json:"path,omitempty"`
	Name    string       `json:"name,omitempty"`
	Devices int          `json:"devices"`
	Issues  []CheckIssue `json:"issues"`
}

// InstalledDevicePack summarizes one pack file in $VIVAT_HOME/devices.
type InstalledDevicePack struct {
	File    string       `json:"file"`
	Name    string       `json:"name,omitempty"`
	Devices int          `json:"devices"`
	OK      bool         `json:"ok"`
	Issues  []CheckIssue `json:"issues,omitempty"`
}

var (
	devicePackNameRE  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	deviceIDSegmentRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	deviceCategories  = map[string]bool{"structure": true, "reveal": true, "pacing": true, "time": true, "macro": true}
)

// DevicePacksDir returns the installed device pack directory
// ($VIVAT_HOME/devices).
func DevicePacksDir() string { return filepath.Join(config.Home(), "devices") }

// ValidDevicePackName reports whether name is a safe installed pack file name.
func ValidDevicePackName(name string) bool {
	return devicePackNameRE.MatchString(strings.TrimSpace(name))
}

// validUserDeviceID reports whether id is a valid user device id
// (<namespace>/<name>, two lowercase segments; builtin/ is reserved).
func validUserDeviceID(id string) (ok bool, reserved bool) {
	parts := strings.Split(id, "/")
	if len(parts) != 2 {
		return false, false
	}
	if parts[0] == "builtin" {
		return false, true
	}
	for _, p := range parts {
		if !deviceIDSegmentRE.MatchString(p) {
			return false, false
		}
	}
	return true, false
}

func builtinDeviceIDs() map[string]bool {
	loadDevices()
	ids := map[string]bool{}
	if deviceErr == nil {
		for i := range deviceCache.Devices {
			ids[deviceCache.Devices[i].ID] = true
		}
	}
	return ids
}

// ValidateDevicePack checks one pack's internal validity plus collisions with
// the builtin catalog: namespaced ids, version, category, label/guidance,
// typed params (enum options, numeric default bounds) and beat templates
// (unique keys, known roles, existing payoff keys).
func ValidateDevicePack(pack DevicePack) []CheckIssue {
	seen := builtinDeviceIDs()
	return validateDevicePackAgainst(pack, seen)
}

func validateDevicePackAgainst(pack DevicePack, seen map[string]bool) []CheckIssue {
	issues := make([]CheckIssue, 0)
	add := func(severity, code, msg string) {
		issues = append(issues, CheckIssue{Severity: severity, Code: code, Message: msg})
	}
	if len(pack.Devices) == 0 {
		add("error", "pack_empty", "pack declares no devices")
		return issues
	}
	for i := range pack.Devices {
		dev := &pack.Devices[i]
		id := strings.TrimSpace(dev.ID)
		if id == "" {
			add("error", "device_id_invalid", fmt.Sprintf("device %d: id is required", i+1))
			continue
		}
		ok, reserved := validUserDeviceID(id)
		if reserved {
			add("error", "device_id_builtin", fmt.Sprintf("device %q: the builtin/ namespace is reserved", id))
		} else if !ok {
			add("error", "device_id_invalid", fmt.Sprintf("device %q: id must be <namespace>/<name> (lowercase letters, digits, '.', '_', '-')", id))
		}
		if seen[id] {
			if builtinDeviceIDs()[id] {
				add("error", "device_id_builtin", fmt.Sprintf("device %q: collides with a builtin device", id))
			} else {
				add("error", "device_id_duplicate", fmt.Sprintf("device %q: id is already in use", id))
			}
		}
		seen[id] = true

		if dev.Version < 1 {
			add("error", "device_version", fmt.Sprintf("device %s: version must be >= 1", id))
		}
		if !deviceCategories[dev.Category] {
			add("error", "device_category", fmt.Sprintf("device %s: category must be structure|reveal|pacing|time|macro (got %q)", id, dev.Category))
		}
		if strings.TrimSpace(dev.Label) == "" {
			add("error", "device_label_missing", fmt.Sprintf("device %s: label is required", id))
		}
		if strings.TrimSpace(dev.Guidance) == "" {
			add("warning", "device_guidance_missing", fmt.Sprintf("device %s: no guidance text", id))
		}

		paramKeys := map[string]bool{}
		for pi := range dev.Params {
			p := &dev.Params[pi]
			key := strings.TrimSpace(p.Key)
			if key == "" {
				add("error", "device_param_key", fmt.Sprintf("device %s: param %d has no key", id, pi+1))
				continue
			}
			if paramKeys[key] {
				add("error", "device_param_duplicate", fmt.Sprintf("device %s: duplicate param %q", id, key))
			}
			paramKeys[key] = true
			typ := p.Type
			if typ == "" {
				typ = "string"
			}
			switch typ {
			case "string":
				if p.Default != nil {
					if _, ok := p.Default.(string); !ok {
						add("error", "device_param_default", fmt.Sprintf("device %s: param %q default must be a string", id, key))
					}
				}
			case "number":
				if p.Default != nil {
					f, ok := numberOf(p.Default)
					if !ok {
						add("error", "device_param_default", fmt.Sprintf("device %s: param %q default must be a number", id, key))
					} else {
						if p.Min != nil && f < *p.Min {
							add("error", "device_param_default", fmt.Sprintf("device %s: param %q default %g is below min %g", id, key, f, *p.Min))
						}
						if p.Max != nil && f > *p.Max {
							add("error", "device_param_default", fmt.Sprintf("device %s: param %q default %g is above max %g", id, key, f, *p.Max))
						}
					}
				}
			case "enum":
				if len(p.Options) == 0 {
					add("error", "device_param_options", fmt.Sprintf("device %s: enum param %q needs options", id, key))
				}
				if p.Default != nil {
					s, ok := p.Default.(string)
					if !ok {
						add("error", "device_param_default", fmt.Sprintf("device %s: param %q default must be a string", id, key))
					} else if len(p.Options) > 0 {
						found := false
						for _, o := range p.Options {
							if o == s {
								found = true
								break
							}
						}
						if !found {
							add("error", "device_param_default", fmt.Sprintf("device %s: param %q default %q is not one of the options", id, key, s))
						}
					}
				}
			default:
				add("error", "device_param_type", fmt.Sprintf("device %s: param %q type must be string|number|enum (got %q)", id, key, p.Type))
			}
		}

		if len(dev.Beats) == 0 {
			add("error", "device_beats_empty", fmt.Sprintf("device %s: at least one beat template is required", id))
			continue
		}
		beatKeys := map[string]bool{}
		for bi := range dev.Beats {
			b := &dev.Beats[bi]
			key := strings.TrimSpace(b.Key)
			if key == "" {
				add("error", "device_beat_key", fmt.Sprintf("device %s: beat %d has no key", id, bi+1))
				continue
			}
			if beatKeys[key] {
				add("error", "device_beat_duplicate", fmt.Sprintf("device %s: duplicate beat key %q", id, key))
			}
			beatKeys[key] = true
			if b.Role != "" && !KnownRoles[b.Role] {
				add("error", "device_beat_role", fmt.Sprintf("device %s: beat %q has unknown role %q", id, key, b.Role))
			}
		}
		for bi := range dev.Beats {
			b := &dev.Beats[bi]
			if b.PayoffKey != "" && !beatKeys[b.PayoffKey] {
				add("error", "device_beat_payoff", fmt.Sprintf("device %s: beat %q pays off unknown key %q", id, b.Key, b.PayoffKey))
			}
		}
	}
	return issues
}

func numberOf(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	}
	return 0, false
}

func issuesHaveErrors(issues []CheckIssue) bool {
	for _, i := range issues {
		if i.Severity == "error" {
			return true
		}
	}
	return false
}

func readDevicePackFile(path string) (DevicePack, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return DevicePack{}, err
	}
	var pack DevicePack
	if err := json.Unmarshal(raw, &pack); err != nil {
		return DevicePack{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return pack, nil
}

// CheckDevicePackFile validates one pack file without installing it.
func CheckDevicePackFile(path string) *DevicePackReport {
	report := &DevicePackReport{Path: path, Issues: []CheckIssue{}}
	pack, err := readDevicePackFile(path)
	if err != nil {
		report.Issues = append(report.Issues, CheckIssue{Severity: "error", Code: "pack_parse", Message: err.Error()})
		return report
	}
	report.Name = strings.TrimSpace(pack.Name)
	report.Devices = len(pack.Devices)
	report.Issues = ValidateDevicePack(pack)
	report.OK = !issuesHaveErrors(report.Issues)
	return report
}

// installedDeviceIDs maps device ids claimed by installed packs (other than
// excludeFile) to their file name.
func installedDeviceIDs(excludeFile string) map[string]string {
	out := map[string]string{}
	entries, err := os.ReadDir(DevicePacksDir())
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".json") || e.Name() == excludeFile {
			continue
		}
		pack, perr := readDevicePackFile(filepath.Join(DevicePacksDir(), e.Name()))
		if perr != nil {
			continue
		}
		for i := range pack.Devices {
			id := strings.TrimSpace(pack.Devices[i].ID)
			if id != "" {
				if _, dup := out[id]; !dup {
					out[id] = e.Name()
				}
			}
		}
	}
	return out
}

// InstallDevicePack validates a pack file and copies it to
// $VIVAT_HOME/devices/<name>.json. name defaults to the pack's name or the
// source file base name. Existing files are only replaced with force.
func InstallDevicePack(src, name string, force bool) (string, *DevicePackReport, error) {
	src = strings.TrimSpace(src)
	report := CheckDevicePackFile(src)
	if !report.OK {
		return "", report, fmt.Errorf("%s is not a valid device pack", src)
	}
	pack, err := readDevicePackFile(src)
	if err != nil {
		return "", report, err
	}
	packName := strings.TrimSpace(name)
	if packName == "" {
		packName = strings.TrimSpace(pack.Name)
	}
	if packName == "" {
		packName = strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	}
	if !ValidDevicePackName(packName) {
		return "", report, fmt.Errorf("invalid pack name %q (letters, digits, '.', '_', '-')", packName)
	}
	dir := DevicePacksDir()
	dest := filepath.Join(dir, packName+".json")
	if _, serr := os.Stat(dest); serr == nil && !force {
		return "", report, fmt.Errorf("%s already exists (use --force to overwrite)", dest)
	}
	// Cross-pack collisions (ids already claimed by another installed pack;
	// the destination file itself is excluded so --force can replace a pack).
	existing := installedDeviceIDs(packName + ".json")
	for i := range pack.Devices {
		id := strings.TrimSpace(pack.Devices[i].ID)
		if file, dup := existing[id]; dup {
			report.Issues = append(report.Issues, CheckIssue{Severity: "error", Code: "device_id_duplicate",
				Message: fmt.Sprintf("device %q: id is already used by installed pack %s", id, file)})
		}
	}
	if issuesHaveErrors(report.Issues) {
		report.OK = false
		return "", report, fmt.Errorf("%s is not a valid device pack", src)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", report, err
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		return "", report, err
	}
	if err := os.WriteFile(dest, raw, 0o644); err != nil {
		return "", report, err
	}
	report.Path = dest
	return dest, report, nil
}

// RemoveDevicePack removes an installed pack file by name.
func RemoveDevicePack(name string) error {
	name = strings.TrimSpace(name)
	if !ValidDevicePackName(name) {
		return fmt.Errorf("invalid pack name %q", name)
	}
	dest := filepath.Join(DevicePacksDir(), name+".json")
	if _, err := os.Stat(dest); err != nil {
		return err
	}
	return os.Remove(dest)
}

// InstalledDevicePacks lists the installed pack files with per-pack validation
// (ids colliding across packs are reported on the later file).
func InstalledDevicePacks() []InstalledDevicePack {
	out := []InstalledDevicePack{}
	entries, err := os.ReadDir(DevicePacksDir())
	if err != nil {
		return out
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	seen := builtinDeviceIDs()
	for _, name := range names {
		path := filepath.Join(DevicePacksDir(), name)
		item := InstalledDevicePack{File: name}
		pack, perr := readDevicePackFile(path)
		if perr != nil {
			item.Issues = []CheckIssue{{Severity: "error", Code: "pack_parse", Message: perr.Error()}}
			out = append(out, item)
			continue
		}
		item.Name = strings.TrimSpace(pack.Name)
		item.Devices = len(pack.Devices)
		issues := validateDevicePackAgainst(pack, seen)
		for _, issue := range issues {
			if issue.Code == "device_id_duplicate" {
				item.Issues = append(item.Issues, issue)
			}
		}
		item.OK = !issuesHaveErrors(issues)
		out = append(out, item)
	}
	return out
}

// userDevicePacksDevices loads the valid devices from installed packs in file
// order; invalid packs (or later packs with colliding ids) are skipped.
func userDevicePacksDevices() []Device {
	out := []Device{}
	entries, err := os.ReadDir(DevicePacksDir())
	if err != nil {
		return out
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	seen := builtinDeviceIDs()
	for _, name := range names {
		pack, perr := readDevicePackFile(filepath.Join(DevicePacksDir(), name))
		if perr != nil {
			continue
		}
		if issuesHaveErrors(validateDevicePackAgainst(pack, seen)) {
			continue
		}
		for _, d := range pack.Devices {
			d.Source = "user"
			out = append(out, d)
			seen[strings.TrimSpace(d.ID)] = true
		}
	}
	return out
}
