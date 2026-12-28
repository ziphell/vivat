package story

import (
	"embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

//go:embed data/devices.json
var deviceDataFS embed.FS

// DeviceParam describes one typed parameter of a narrative device.
type DeviceParam struct {
	Key     string   `json:"key"`
	Label   string   `json:"label,omitempty"`
	Type    string   `json:"type,omitempty"` // string | number | enum
	Default any      `json:"default,omitempty"`
	Options []string `json:"options,omitempty"`
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
}

// DeviceBeat is one beat template a device instantiates.
type DeviceBeat struct {
	Key       string   `json:"key"`
	Role      string   `json:"role,omitempty"`
	Device    bool     `json:"device,omitempty"` // stamp beat.device with the device id
	Summary   string   `json:"summary,omitempty"`
	Tags      []string `json:"tags,omitempty"`
	PayoffKey string   `json:"payoffKey,omitempty"` // beat key whose generated id becomes this beat's payoff
}

// Device is one entry of the built-in narrative device catalog (data-driven,
// versioned; beats of a device can be instantiated into a scene as add_beat
// ops through the normal ops/CAS path).
type Device struct {
	ID       string        `json:"id"`
	Version  int           `json:"version"`
	Category string        `json:"category"` // structure | reveal | pacing | time | macro
	Label    string        `json:"label"`
	When     string        `json:"when,omitempty"`
	Guidance string        `json:"guidance,omitempty"`
	Params   []DeviceParam `json:"params,omitempty"`
	Beats    []DeviceBeat  `json:"beats,omitempty"`
	// Source is set by the catalog loader: "builtin" or "user" (installed pack).
	Source string `json:"source,omitempty"`
}

var (
	deviceOnce  sync.Once
	deviceCache struct {
		Devices []Device `json:"devices"`
	}
	deviceErr error
)

func loadDevices() {
	deviceOnce.Do(func() {
		raw, err := deviceDataFS.ReadFile("data/devices.json")
		if err != nil {
			deviceErr = fmt.Errorf("device catalog: %w", err)
			return
		}
		if err := json.Unmarshal(raw, &deviceCache); err != nil {
			deviceErr = fmt.Errorf("device catalog: %w", err)
			return
		}
	})
}

// Devices returns the narrative device catalog: the built-in devices in file
// order followed by valid devices from installed user packs
// ($VIVAT_HOME/devices/*.json).
func Devices() []Device {
	loadDevices()
	out := make([]Device, 0, len(deviceCache.Devices)+4)
	if deviceErr == nil {
		for _, d := range deviceCache.Devices {
			d.Source = "builtin"
			out = append(out, d)
		}
	}
	out = append(out, userDevicePacksDevices()...)
	return out
}

// DeviceByID looks up a device; a bare name ("foreshadow") resolves to
// "builtin/foreshadow". User pack ids carry their namespace ("acme/price-tag").
func DeviceByID(id string) (Device, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Device{}, false
	}
	if !strings.Contains(id, "/") {
		id = "builtin/" + id
	}
	for _, d := range Devices() {
		if d.ID == id {
			return d, true
		}
	}
	return Device{}, false
}

// deviceIs reports whether a beat's Device value names the given builtin short
// name (accepts both "foreshadow" and "builtin/foreshadow").
func deviceIs(device, short string) bool {
	d := strings.TrimSpace(device)
	return d == short || d == "builtin/"+short
}

func deviceShortName(id string) string {
	if i := strings.LastIndex(id, "/"); i >= 0 {
		return id[i+1:]
	}
	return id
}

func anyToString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case bool:
		return strconv.FormatBool(t)
	}
	return fmt.Sprint(v)
}

// resolveDeviceParams applies defaults, type coercion and bounds checks.
func resolveDeviceParams(dev Device, params map[string]any) (strs map[string]string, numbers map[string]float64, err error) {
	declared := map[string]DeviceParam{}
	for _, p := range dev.Params {
		declared[p.Key] = p
	}
	for k := range params {
		if _, ok := declared[k]; !ok {
			return nil, nil, fmt.Errorf("unknown param %q for device %s", k, dev.ID)
		}
	}
	stringsMap := map[string]string{}
	numbersMap := map[string]float64{}
	for _, p := range dev.Params {
		raw, ok := params[p.Key]
		if !ok || raw == nil {
			raw = p.Default
		}
		typ := p.Type
		if typ == "" {
			typ = "string"
		}
		switch typ {
		case "number":
			var f float64
			switch t := raw.(type) {
			case float64:
				f = t
			case int:
				f = float64(t)
			case string:
				parsed, perr := strconv.ParseFloat(strings.TrimSpace(t), 64)
				if perr != nil {
					return nil, nil, fmt.Errorf("param %q must be a number", p.Key)
				}
				f = parsed
			case nil:
				f = 0
			default:
				return nil, nil, fmt.Errorf("param %q must be a number", p.Key)
			}
			if p.Min != nil && f < *p.Min {
				return nil, nil, fmt.Errorf("param %q must be >= %g", p.Key, *p.Min)
			}
			if p.Max != nil && f > *p.Max {
				return nil, nil, fmt.Errorf("param %q must be <= %g", p.Key, *p.Max)
			}
			numbersMap[p.Key] = f
			stringsMap[p.Key] = anyToString(f)
		case "enum":
			s := anyToString(raw)
			if len(p.Options) > 0 {
				valid := false
				for _, opt := range p.Options {
					if s == opt {
						valid = true
						break
					}
				}
				if !valid {
					return nil, nil, fmt.Errorf("param %q must be one of %s", p.Key, strings.Join(p.Options, "|"))
				}
			}
			stringsMap[p.Key] = s
		default:
			stringsMap[p.Key] = anyToString(raw)
		}
	}
	return stringsMap, numbersMap, nil
}

func substituteParams(text string, strs map[string]string) string {
	for k, v := range strs {
		text = strings.ReplaceAll(text, "{"+k+"}", v)
	}
	return text
}

// DeviceOps builds the add_beat ops instantiating deviceID into sceneID.
// Generated beat ids use the device short name as prefix (`foreshadow-1`,
// `quest-chain-1`, …) skipping ids already in use. Nothing is mutated.
func DeviceOps(doc *Document, sceneID, deviceID string, params map[string]any) ([]Op, error) {
	if doc == nil {
		return nil, fmt.Errorf("nil document")
	}
	sceneID = strings.TrimSpace(sceneID)
	if _, _, err := findScene(doc, sceneID); err != nil {
		return nil, err
	}
	dev, ok := DeviceByID(deviceID)
	if !ok {
		return nil, fmt.Errorf("unknown device %q (see `vivat story devices`)", deviceID)
	}
	strs, nums, err := resolveDeviceParams(dev, params)
	if err != nil {
		return nil, err
	}

	var specs []DeviceBeat
	if dev.ID == "builtin/quest-chain" {
		stages := 3
		if v, ok := nums["stages"]; ok {
			stages = int(v)
		}
		if stages < 2 || stages > 6 {
			return nil, fmt.Errorf("param \"stages\" must be between 2 and 6")
		}
		for i := 1; i <= stages; i++ {
			spec := DeviceBeat{Key: fmt.Sprintf("step%d", i), Device: true, Tags: []string{"quest"}}
			switch {
			case i == 1:
				spec.Role = RoleSetup
				spec.Summary = "接取任务：{subject}"
			case i == stages:
				spec.Role = RolePayoff
				spec.Summary = fmt.Sprintf("任务结算（%d/%d）：{subject}（完成/失败）", i, stages)
			default:
				spec.Role = RoleDevelop
				spec.Summary = fmt.Sprintf("任务推进（%d/%d）：{subject}", i, stages)
			}
			specs = append(specs, spec)
		}
	} else {
		specs = dev.Beats
	}
	if len(specs) == 0 {
		return nil, fmt.Errorf("device %s has no beat template", dev.ID)
	}

	used := allIDs(doc)
	prefix := deviceShortName(dev.ID)
	ids := map[string]string{}
	n := 0
	for _, spec := range specs {
		if spec.Key == "" {
			return nil, fmt.Errorf("device %s: beat template without key", dev.ID)
		}
		for {
			n++
			cand := fmt.Sprintf("%s-%d", prefix, n)
			if !used[cand] {
				used[cand] = true
				ids[spec.Key] = cand
				break
			}
		}
	}

	ops := make([]Op, 0, len(specs))
	for _, spec := range specs {
		op := Op{
			"op":      "add_beat",
			"scene":   sceneID,
			"id":      ids[spec.Key],
			"role":    spec.Role,
			"summary": substituteParams(spec.Summary, strs),
		}
		if spec.Device {
			op["device"] = dev.ID
		}
		if spec.PayoffKey != "" {
			target, ok := ids[spec.PayoffKey]
			if !ok {
				return nil, fmt.Errorf("device %s: beat %s pays off unknown beat key %q", dev.ID, spec.Key, spec.PayoffKey)
			}
			op["payoff"] = target
		}
		if len(spec.Tags) > 0 {
			tags := make([]any, 0, len(spec.Tags))
			for _, t := range spec.Tags {
				tags = append(tags, substituteParams(t, strs))
			}
			op["tags"] = tags
		}
		ops = append(ops, op)
	}
	return ops, nil
}
