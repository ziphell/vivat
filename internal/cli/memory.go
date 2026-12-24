package cli

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/vivat-ai/vivat/internal/agent"
	"github.com/vivat-ai/vivat/internal/config"
)

func cmdMemory(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat memory show|edit|append|clear [--user] [--json]")
		return ExitUsage
	}
	home := config.Home()
	switch args[0] {
	case "show":
		fs := newFlagSet("memory show")
		user := fs.Bool("user", false, "show USER.md (user profile) instead of MEMORY.md")
		all := fs.Bool("all", false, "show both files")
		asJSON := fs.Bool("json", false, "JSON output")
		if err := parseFlagSet(fs, args[1:]); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		showFile := func(isUser bool) {
			path := agent.MemoryPath(home)
			if isUser {
				path = agent.UserPath(home)
			}
			content := ""
			if data, err := os.ReadFile(path); err == nil {
				content = string(data)
			}
			name := agent.MemoryFileName
			if isUser {
				name = agent.UserFileName
			}
			limit := agent.MemoryLimit(isUser)
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-memory@1", map[string]any{
					"file": name, "path": path, "content": content,
					"chars": utf8.RuneCountInString(strings.TrimSpace(content)), "limit": limit,
				})
				return
			}
			fmt.Fprintf(e.out, "%s (%s, %d/%d chars)\n", name, path, utf8.RuneCountInString(strings.TrimSpace(content)), limit)
			if strings.TrimSpace(content) == "" {
				fmt.Fprintln(e.out, "(empty)")
			} else {
				fmt.Fprint(e.out, content)
				if !strings.HasSuffix(content, "\n") {
					fmt.Fprintln(e.out)
				}
			}
		}
		if *all {
			if *asJSON {
				m, u := agent.ReadMemory(home)
				_ = writeJSON(e.out, "vivat.cli-memory@1", map[string]any{
					"memory": map[string]any{"file": agent.MemoryFileName, "path": agent.MemoryPath(home), "content": m},
					"user":   map[string]any{"file": agent.UserFileName, "path": agent.UserPath(home), "content": u},
				})
				return ExitOK
			}
			showFile(false)
			fmt.Fprintln(e.out)
			showFile(true)
			return ExitOK
		}
		showFile(*user)
		return ExitOK
	case "append":
		fs := newFlagSet("memory append")
		user := fs.Bool("user", false, "append to USER.md")
		asJSON := fs.Bool("json", false, "JSON output")
		rest, err := parseWithLeadingPositional(fs, args[1:])
		if err != nil || len(rest) == 0 {
			fmt.Fprintln(e.err, `usage: vivat memory append "<text>" [--user] [--json]`)
			return ExitUsage
		}
		next, aerr := agent.AppendMemoryFile(home, *user, strings.Join(rest, " "))
		if aerr != nil {
			fmt.Fprintln(e.err, aerr)
			return ExitError
		}
		if *asJSON {
			name := agent.MemoryFileName
			if *user {
				name = agent.UserFileName
			}
			_ = writeJSON(e.out, "vivat.cli-memory-append@1", map[string]any{
				"ok": true, "file": name, "chars": utf8.RuneCountInString(strings.TrimSpace(next)), "limit": agent.MemoryLimit(*user),
			})
			return ExitOK
		}
		fmt.Fprintf(e.out, "appended (%d/%d chars)\n", utf8.RuneCountInString(strings.TrimSpace(next)), agent.MemoryLimit(*user))
		return ExitOK
	case "edit", "set":
		fs := newFlagSet("memory edit")
		user := fs.Bool("user", false, "edit USER.md")
		text := fs.String("text", "", "replace the whole file with this text instead of opening an editor")
		if err := parseFlagSet(fs, args[1:]); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		path := agent.MemoryPath(home)
		if *user {
			path = agent.UserPath(home)
		}
		if *text != "" {
			if err := agent.WriteMemoryFile(home, *user, *text); err != nil {
				fmt.Fprintln(e.err, err)
				return ExitError
			}
			fmt.Fprintf(e.out, "wrote %s\n", path)
			return ExitOK
		}
		editor := strings.TrimSpace(os.Getenv("VISUAL"))
		if editor == "" {
			editor = strings.TrimSpace(os.Getenv("EDITOR"))
		}
		if editor == "" {
			if runtime.GOOS == "windows" {
				editor = "notepad"
			} else {
				editor = "vi"
			}
		}
		_ = os.MkdirAll(home, 0o700)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			_ = os.WriteFile(path, nil, 0o600)
		}
		parts := strings.Fields(editor)
		cmd := exec.Command(parts[0], append(parts[1:], path)...)
		if f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
			_ = f.Close()
		}
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintln(e.err, "editor failed:", err)
			return ExitError
		}
		fmt.Fprintf(e.out, "edited %s\n", path)
		return ExitOK
	case "clear":
		fs := newFlagSet("memory clear")
		user := fs.Bool("user", false, "clear USER.md")
		asJSON := fs.Bool("json", false, "JSON output")
		if err := parseFlagSet(fs, args[1:]); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		if err := agent.ClearMemoryFile(home, *user); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-memory-clear@1", map[string]any{"ok": true, "user": *user})
			return ExitOK
		}
		fmt.Fprintln(e.out, "cleared")
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown memory subcommand %q\n", args[0])
		return ExitUsage
	}
}
