package renderhost

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// directRenderAllowed lists the files that may call render.New / render.Shared
// in a function that does not also call the warm render daemon. Every entry
// needs a reason; keep the list short.
//
// The rule (docs/decisions/0043-render-warm-host-coverage.md): a render call
// site either tries the warm render daemon first (renderhost.Try*, or one of
// the hooks the CLI wires to it — DaemonRunner / DaemonExport / DaemonMute /
// WarmAudioLevels) and keeps the in-process render.New host as the !handled
// fallback, or lives in a long-lived process that owns an in-process
// render.Shared() host.
var directRenderAllowed = map[string]string{
	"internal/editing/media_tools.go": "long-lived editing agent: withHost returns the in-process render.Shared host",
	"internal/mcp/creative.go":        "long-lived MCP server: in-process render.Shared host",
	"internal/mcp/project_export.go":  "long-lived MCP server: in-process render.Shared host",
	"internal/mcp/timeline.go":        "long-lived MCP server: in-process render.Shared host",
	"internal/mcp/video.go":           "long-lived MCP server: in-process render.Shared host",
	"internal/server/timeline_api.go": "long-lived HTTP server: in-process render.Shared host",
}

// warmHookNames are identifiers of the hooks internal/cli wires to renderhost
// (see internal/cli/renderhost_wire.go, asr.go, ocr.go).
var warmHookNames = map[string]bool{
	"DaemonRunner":    true, // asr.DaemonRunner / ocr.DaemonRunner
	"DaemonExport":    true, // gen.DaemonExport
	"DaemonMute":      true, // gen.DaemonMute
	"WarmAudioLevels": true, // timeline.WarmAudioLevels
}

// TestWarmRenderCoverage guards the rule above: every render.New / render.Shared
// call inside a function must sit next to a warm render daemon attempt
// (renderhost.Try* or a wired hook), unless the file is listed in
// directRenderAllowed.
func TestWarmRenderCoverage(t *testing.T) {
	internalDir := ".." // internal/, from internal/renderhost
	skipDirs := map[string]bool{
		"renderhost": true, // the daemon itself owns the shared host
		"render":     true, // host implementation
	}
	used := map[string]bool{}
	var violations []string

	fset := token.NewFileSet()
	err := filepath.WalkDir(internalDir, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			return perr
		}
		rel, rerr := filepath.Rel(internalDir, path)
		if rerr != nil {
			return rerr
		}
		key := "internal/" + filepath.ToSlash(rel)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			direct := ""
			hasWarm := false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.Ident:
					if warmHookNames[x.Name] {
						hasWarm = true
					}
				case *ast.CallExpr:
					sel, ok := x.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					ident, ok := sel.X.(*ast.Ident)
					if !ok {
						return true
					}
					switch ident.Name {
					case "render":
						if sel.Sel.Name == "New" {
							direct = "render.New"
						} else if sel.Sel.Name == "Shared" {
							direct = "render.Shared"
						}
					case "renderhost":
						if strings.HasPrefix(sel.Sel.Name, "Try") {
							hasWarm = true
						}
					}
				}
				return true
			})
			if direct == "" || hasWarm {
				continue
			}
			if reason, ok := directRenderAllowed[key]; ok && reason != "" {
				used[key] = true
				continue
			}
			pos := fset.Position(fn.Pos())
			violations = append(violations, pos.String()+": "+fn.Name.Name+" calls "+direct+" without a warm render daemon attempt in the same function (see docs/decisions/0043-render-warm-host-coverage.md)")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(violations)
	for _, v := range violations {
		t.Error(v)
	}
	for key := range directRenderAllowed {
		if !used[key] {
			t.Errorf("stale directRenderAllowed entry %q (no direct render.New/Shared call without a warm attempt there anymore)", key)
		}
	}
}
