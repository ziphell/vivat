package editing

import (
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/project"
)

// toolImportMedia copies a local file into the project's media scope so the
// loop can place it on a timeline as asset:<id>. The source file is left
// untouched and identical bytes deduplicate by content.
func (s *loopState) toolImportMedia(args map[string]any) toolOutcome {
	if strings.TrimSpace(s.projectRoot) == "" {
		return errorOutcome("import_media requires a project context")
	}
	path := strings.TrimSpace(strArg(args, "path"))
	if path == "" {
		path = strings.TrimSpace(strArg(args, "media"))
	}
	if path == "" {
		return errorOutcome("import_media requires path (a local media file)")
	}
	p, err := project.Load(s.projectRoot)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	asset, err := p.ImportMediaPath(path, strArg(args, "mime"))
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	handle := "asset:" + asset.ID
	payload := map[string]any{
		"ok": true, "asset": asset, "assetId": asset.ID, "handle": handle, "path": path,
	}
	return toolOutcome{ok: true, result: payload, summary: fmt.Sprintf("imported %s as %s", path, handle)}
}

func (s *loopState) toolProjectMedia(args map[string]any) toolOutcome {
	if strings.TrimSpace(s.projectRoot) == "" {
		return errorOutcome("project_media requires a project context")
	}
	p, err := project.Load(s.projectRoot)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	list, err := p.ListMedia()
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	items := make([]map[string]any, 0, len(list))
	for _, a := range list {
		items = append(items, map[string]any{
			"id": a.ID, "handle": "asset:" + a.ID, "mediaType": a.MediaType, "mime": a.Mime, "size": a.Size,
			"name": a.Source.Name, "createdAt": a.CreatedAt,
		})
	}
	return toolOutcome{ok: true, result: map[string]any{"ok": true, "project": p.Manifest.Name, "count": len(items), "media": items}, summary: fmt.Sprintf("project %s has %d media item(s)", p.Manifest.Name, len(items))}
}
