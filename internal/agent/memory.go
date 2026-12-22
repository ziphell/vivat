package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Memory files and their character limits. The agent's `memory` tool enforces
// the limits; files are plain markdown the user can edit directly.
const (
	MemoryFileName = "MEMORY.md"
	UserFileName   = "USER.md"
	MaxMemoryRunes = 8000
	MaxUserRunes   = 4000
)

// MemoryPath returns $VIVAT_HOME/MEMORY.md.
func MemoryPath(home string) string { return filepath.Join(home, MemoryFileName) }

// UserPath returns $VIVAT_HOME/USER.md.
func UserPath(home string) string { return filepath.Join(home, UserFileName) }

// MemoryLimit returns the character limit for MEMORY.md (user=false) or USER.md.
func MemoryLimit(user bool) int {
	if user {
		return MaxUserRunes
	}
	return MaxMemoryRunes
}

// ReadMemory returns the current contents of MEMORY.md and USER.md ("" when missing).
func ReadMemory(home string) (memory, user string) {
	if data, err := os.ReadFile(MemoryPath(home)); err == nil {
		memory = string(data)
	}
	if data, err := os.ReadFile(UserPath(home)); err == nil {
		user = string(data)
	}
	return memory, user
}

// WriteMemoryFile replaces a memory file, enforcing the character limit.
func WriteMemoryFile(home string, user bool, content string) error {
	content = strings.TrimSpace(strings.ReplaceAll(content, "\r\n", "\n"))
	limit := MemoryLimit(user)
	if n := utf8.RuneCountInString(content); n > limit {
		return fmt.Errorf("memory content is %d characters, over the %d character limit — condense it first", n, limit)
	}
	path := MemoryPath(home)
	if user {
		path = UserPath(home)
	}
	if content == "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content+"\n"), 0o600)
}

// AppendMemoryFile appends text to a memory file, refusing to exceed the limit.
func AppendMemoryFile(home string, user bool, text string) (string, error) {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if text == "" {
		return "", fmt.Errorf("text is required")
	}
	memory, userText := ReadMemory(home)
	cur := memory
	if user {
		cur = userText
	}
	next := strings.TrimSpace(cur + "\n" + text)
	limit := MemoryLimit(user)
	if n := utf8.RuneCountInString(next); n > limit {
		return "", fmt.Errorf("appending would make the memory %d characters, over the %d character limit (currently %d) — use replace to condense it", n, limit, utf8.RuneCountInString(strings.TrimSpace(cur)))
	}
	if err := WriteMemoryFile(home, user, next); err != nil {
		return "", err
	}
	return next, nil
}

// ClearMemoryFile removes a memory file.
func ClearMemoryFile(home string, user bool) error {
	return WriteMemoryFile(home, user, "")
}
