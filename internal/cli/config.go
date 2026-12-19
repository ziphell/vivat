package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
)

func cmdConfig(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat config show|get <key>|set <key> <value>|path [--json]")
		return ExitUsage
	}
	switch args[0] {
	case "show", "ls", "list":
		return configShow(e, args[1:])
	case "path":
		_, asJSON := splitJSON(args[1:])
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-config-path@1", map[string]any{"path": config.Path()})
			return ExitOK
		}
		fmt.Fprintln(e.out, config.Path())
		return ExitOK
	case "get":
		rest, asJSON := splitJSON(args[1:])
		if len(rest) != 1 {
			fmt.Fprintln(e.err, "usage: vivat config get <dotted.key> [--json]")
			return ExitUsage
		}
		cfg, err := config.Load()
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		value, ok := lookupDotted(configToMap(cfg), rest[0])
		if !ok {
			fmt.Fprintf(e.err, "config key %q not found\n", rest[0])
			return ExitError
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-config-value@1", map[string]any{"key": rest[0], "value": value})
			return ExitOK
		}
		if s, ok := value.(string); ok {
			fmt.Fprintln(e.out, s)
		} else if data, err := json.Marshal(value); err == nil {
			fmt.Fprintln(e.out, string(data))
		}
		return ExitOK
	case "set":
		rest, asJSON := splitJSON(args[1:])
		if len(rest) != 2 {
			fmt.Fprintln(e.err, "usage: vivat config set <dotted.key> <value> [--json]")
			return ExitUsage
		}
		cfg, err := config.Load()
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		m := configToMap(cfg)
		value := parseJSONOrString(rest[1])
		if err := setDotted(m, rest[0], value); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		data, err := json.Marshal(m)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		var next config.Config
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&next); err != nil {
			fmt.Fprintf(e.err, "invalid config key or value: %v\n", err)
			return ExitUsage
		}
		if err := config.Save(&next); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-config-value@1", map[string]any{"key": rest[0], "value": value})
			return ExitOK
		}
		fmt.Fprintf(e.out, "set %s\n", rest[0])
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown config subcommand %q\n", args[0])
		return ExitUsage
	}
}

func configShow(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	redacted := cfg.Redacted()
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-config@1", map[string]any{"path": config.Path(), "config": redacted})
		return ExitOK
	}
	fmt.Fprintf(e.out, "path: %s\n", config.Path())
	fmt.Fprintf(e.out, "providers: %d\n", len(redacted.Providers))
	for id, p := range redacted.Providers {
		fmt.Fprintf(e.out, "  %-16s protocol=%-22s models=%d apiKey=%s\n", id, p.Protocol, len(p.Models), p.APIKey)
	}
	fmt.Fprintf(e.out, "tools.allowConfig: %v\n", redacted.Tools.AllowConfig)
	return ExitOK
}

func configToMap(cfg *config.Config) map[string]any {
	data, _ := json.Marshal(cfg)
	var m map[string]any
	_ = json.Unmarshal(data, &m)
	if m == nil {
		m = map[string]any{}
	}
	return m
}

func lookupDotted(m map[string]any, key string) (any, bool) {
	parts := strings.Split(key, ".")
	var cur any = m
	for _, part := range parts {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = obj[part]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

func setDotted(m map[string]any, key string, value any) error {
	parts := strings.Split(key, ".")
	cur := m
	for i, part := range parts[:len(parts)-1] {
		next, ok := cur[part]
		if !ok || next == nil {
			child := map[string]any{}
			cur[part] = child
			cur = child
			continue
		}
		child, ok := next.(map[string]any)
		if !ok {
			return fmt.Errorf("%s is not an object (cannot set %s)", strings.Join(parts[:i+1], "."), key)
		}
		cur = child
	}
	cur[parts[len(parts)-1]] = value
	return nil
}
