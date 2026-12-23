package timeline

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/pathx"
)

// JianyingDraftRoot returns the default 剪映/CapCut draft library directory for
// the platform, or "" when the platform is not supported.
func JianyingDraftRoot(flavor JianyingFlavor, goos string, localAppData string, homeDir string) string {
	app := "JianyingPro"
	if flavor == JianyingFlavorCapCut {
		app = "CapCut"
	}
	switch goos {
	case "windows":
		if localAppData == "" {
			return ""
		}
		return filepath.Join(localAppData, app, "User Data", "Projects", "com.lveditor.draft")
	case "darwin":
		return filepath.Join(homeDir, "Movies", app, "User Data", "Projects", "com.lveditor.draft")
	default:
		return ""
	}
}

// JianyingSafeName makes a draft directory name.
func JianyingSafeName(name string) string {
	replaced := strings.Map(func(r rune) rune {
		switch r {
		case '\\', '/', ':', '*', '?', '"', '<', '>', '|':
			return '_'
		}
		return r
	}, name)
	replaced = strings.TrimSpace(replaced)
	if replaced == "" {
		return "draft"
	}
	return replaced
}

// JianyingInstallOptions configures writing a draft folder.
type JianyingInstallOptions struct {
	// Dir is the draft folder to create (must not exist or be empty).
	Dir string
	// Root is the draft library root recorded in meta/root_meta_info.json;
	// defaults to the parent directory of Dir.
	Root string
	// Register updates <Root>/root_meta_info.json so 剪映 lists the draft.
	Register bool
	// Resolve maps a clip source (relative, absolute or asset:<id>) to a file path.
	Resolve func(src string) string
	// CoverSrc is an optional cover image (jpeg/png) installed as draft_cover.jpg.
	CoverSrc string
	// NowMillis is used for timestamps; defaults to the current time.
	NowMillis int64
}

// WriteJianyingDraft installs a draft folder: copies media into Resources/,
// rewrites their paths to absolute ones, writes draft_info.json,
// draft_content.json, draft_meta_info.json and the scaffold configs 剪映 reads,
// and optionally registers the draft in root_meta_info.json. It mutates draft.
func WriteJianyingDraft(draft *JianyingDraft, opts JianyingInstallOptions) (string, error) {
	if strings.TrimSpace(opts.Dir) == "" {
		return "", errors.New("draft output directory is required")
	}
	dir, err := pathx.Abs(opts.Dir)
	if err != nil {
		return "", err
	}
	if entries, rerr := os.ReadDir(dir); rerr == nil && len(entries) > 0 {
		return "", fmt.Errorf("draft directory %s already exists and is not empty", dir)
	}
	root := opts.Root
	if strings.TrimSpace(root) == "" {
		root = filepath.Dir(dir)
	}
	root, _ = pathx.Abs(root)
	nowMillis := opts.NowMillis
	if nowMillis == 0 {
		nowMillis = time.Now().UnixMilli()
	}
	resolve := opts.Resolve
	if resolve == nil {
		resolve = func(src string) string { return src }
	}

	if err := os.MkdirAll(filepath.Join(dir, "Resources"), 0o755); err != nil {
		return "", err
	}
	for _, sub := range []string{"adjust_mask", "matting", "qr_upload", "smart_crop", "subdraft", "common_attachment"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return "", err
		}
	}
	copied := map[string]string{}
	var materialsSize int64
	for _, item := range draft.Media {
		src := resolve(item.Src)
		in, oerr := os.Open(src)
		if oerr != nil {
			_ = os.RemoveAll(dir)
			return "", fmt.Errorf("copy media %s: %w", item.Src, oerr)
		}
		dest := filepath.Join(dir, "Resources", item.DestName)
		out, cerr := os.Create(dest)
		if cerr != nil {
			_ = in.Close()
			_ = os.RemoveAll(dir)
			return "", cerr
		}
		n, copyErr := io.Copy(out, in)
		_ = out.Close()
		_ = in.Close()
		if copyErr != nil {
			_ = os.RemoveAll(dir)
			return "", fmt.Errorf("copy media %s: %w", item.Src, copyErr)
		}
		materialsSize += n
		abs, _ := pathx.Abs(dest)
		copied[item.DestName] = abs
	}

	content := draft.Content
	meta := draft.Meta
	if materials, ok := content["materials"].(map[string]any); ok {
		for _, group := range []string{"videos", "audios"} {
			items, _ := materials[group].([]map[string]any)
			if items == nil {
				// content built from JSON maps uses []any; handle both shapes
				if raw, ok := materials[group].([]any); ok {
					for _, item := range raw {
						if m, ok := item.(map[string]any); ok {
							if name, ok := m["path"].(string); ok {
								if abs, ok := copied[name]; ok {
									m["path"] = abs
								}
							}
						}
					}
				}
				continue
			}
			for _, item := range items {
				if name, ok := item["path"].(string); ok {
					if abs, ok := copied[name]; ok {
						item["path"] = abs
					}
				}
			}
		}
	}
	meta["draft_fold_path"] = dir
	meta["draft_root_path"] = root
	if groups, ok := meta["draft_materials"].([]any); ok {
		for _, rawGroup := range groups {
			group, _ := rawGroup.(map[string]any)
			value, _ := group["value"].([]any)
			for _, rawEntry := range value {
				entry, _ := rawEntry.(map[string]any)
				if entry == nil {
					continue
				}
				name, _ := entry["file_Path"].(string)
				abs, ok := copied[name]
				if !ok {
					abs, ok = copied[jyBaseName(name)]
				}
				if !ok {
					continue
				}
				entry["file_Path"] = abs
				if _, isString := entry["extra_info"].(string); isString {
					entry["extra_info"] = abs
				}
			}
		}
	}
	meta["draft_timeline_materials_size_"] = materialsSize

	// Optional cover: decode jpeg/png and write draft_cover.jpg.
	installedCover := ""
	if strings.TrimSpace(opts.CoverSrc) != "" {
		if f, oerr := os.Open(opts.CoverSrc); oerr == nil {
			if img, _, derr := image.Decode(f); derr == nil {
				var buf bytes.Buffer
				if eerr := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); eerr == nil {
					target := filepath.Join(dir, "draft_cover.jpg")
					if werr := os.WriteFile(target, buf.Bytes(), 0o644); werr == nil {
						meta["draft_cover"] = "draft_cover.jpg"
						installedCover = target
					}
				}
			}
			_ = f.Close()
		}
	}

	writeJSON := func(path string, value any) error {
		data := []byte(jyMarshalNoEscape(value))
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, data, 0o644); err != nil {
			return err
		}
		return os.Rename(tmp, path)
	}
	if err := writeJSON(filepath.Join(dir, "draft_info.json"), content); err != nil {
		return "", err
	}
	if err := writeJSON(filepath.Join(dir, "draft_content.json"), content); err != nil {
		return "", err
	}
	if err := writeJSON(filepath.Join(dir, "draft_meta_info.json"), meta); err != nil {
		return "", err
	}
	if err := jianyingScaffoldConfigs(dir, content, nowMillis/1000); err != nil {
		return "", err
	}
	if opts.Register {
		if err := registerJianyingRootMeta(root, dir, content, installedCover, nowMillis, materialsSize); err != nil {
			return "", err
		}
	}
	return dir, nil
}

func jianyingScaffoldConfigs(dir string, content map[string]any, nowSeconds int64) error {
	height := 1080.0
	if canvas := jyMap(content["canvas_config"]); canvas != nil {
		if h, ok := toNumber(canvas["height"]); ok && h > 0 {
			height = h
		}
	}
	resolution := 1080
	if height >= 2160 {
		resolution = 2160
	}
	timelineID := fmt.Sprint(content["id"])
	if timelineID == "" || timelineID == "<nil>" {
		timelineID = "timeline-default"
	}
	duration := int64(0)
	if d, ok := toNumber(content["duration"]); ok {
		duration = int64(d)
	}
	writeJSON := func(name string, value any) error {
		return os.WriteFile(filepath.Join(dir, name), []byte(jyMarshalNoEscape(value)), 0o644)
	}
	if err := writeJSON("draft_agency_config.json", map[string]any{
		"is_auto_agency_enabled": false, "is_auto_agency_popup": false, "is_single_agency_mode": false,
		"marterials": nil, "use_converter": false, "video_resolution": resolution,
	}); err != nil {
		return err
	}
	if err := writeJSON("draft_biz_config.json", map[string]any{
		"timeline_settings": map[string]any{timelineID: map[string]any{"adsorb_enabled": true}},
	}); err != nil {
		return err
	}
	settings := []string{
		"[General]",
		"ai_cover_agent_prompt_text=",
		"cloud_last_modify_platform=mac",
		"cover_editor_last_seek_time=0",
		fmt.Sprintf("draft_create_time=%d", nowSeconds),
		fmt.Sprintf("draft_last_edit_time=%d", nowSeconds),
		"real_edit_keys=1",
		fmt.Sprintf("real_edit_seconds=%d", (duration+500000)/1000000),
		"",
	}
	if err := os.WriteFile(filepath.Join(dir, "draft_settings"), []byte(strings.Join(settings, "\n")), 0o644); err != nil {
		return err
	}
	if err := writeJSON("performance_opt_info.json", map[string]any{
		"manual_cancle_precombine_segs": nil, "need_auto_precombine_segs": nil,
	}); err != nil {
		return err
	}
	return writeJSON("timeline_layout.json", map[string]any{
		"activeTimeline": timelineID,
		"dockItems": []any{
			map[string]any{"dockIndex": 0, "ratio": 1, "timelineIds": []any{timelineID}, "timelineNames": []any{"时间线01"}},
		},
		"layoutOrientation": 1,
	})
}

func registerJianyingRootMeta(root, dir string, content map[string]any, coverPath string, nowMillis int64, size int64) error {
	path := filepath.Join(root, "root_meta_info.json")
	rootMeta := map[string]any{}
	if raw, err := os.ReadFile(path); err == nil {
		if jerr := json.Unmarshal(raw, &rootMeta); jerr != nil {
			rootMeta = map[string]any{}
		}
	}
	store, _ := rootMeta["all_draft_store"].([]any)
	if store == nil {
		store = []any{}
	}
	now := nowMillis * 1000
	duration, _ := toNumber(content["duration"])
	entry := map[string]any{
		"cloud_draft_cover": false, "cloud_draft_sync": false, "draft_cloud_last_action_download": false,
		"draft_cloud_purchase_info": "", "draft_cloud_template_id": "", "draft_cloud_tutorial_info": "",
		"draft_cloud_videocut_purchase_info": "", "draft_cover": coverPath,
		"draft_fold_path": dir, "draft_id": strings.ToUpper(fmt.Sprint(content["id"])),
		"draft_is_ai_shorts": false, "draft_is_cloud_temp_draft": false, "draft_is_invisible": false,
		"draft_is_web_article_video": false, "draft_json_file": filepath.Join(dir, "draft_info.json"),
		"draft_name": filepath.Base(dir), "draft_new_version": "", "draft_root_path": root,
		"draft_timeline_materials_size": size, "draft_type": "",
		"draft_web_article_video_enter_from": "", "streaming_edit_draft_ready": true,
		"tm_draft_cloud_completed": "", "tm_draft_cloud_entry_id": -1, "tm_draft_cloud_modified": 0,
		"tm_draft_cloud_parent_entry_id": -1, "tm_draft_cloud_space_id": -1, "tm_draft_cloud_user_id": -1,
		"tm_draft_create": now, "tm_draft_modified": now, "tm_draft_removed": 0,
		"tm_duration": duration,
	}
	replaced := false
	for i, raw := range store {
		if existing, ok := raw.(map[string]any); ok {
			if p, _ := existing["draft_fold_path"].(string); p == dir {
				if created, ok := toNumber(existing["tm_draft_create"]); ok && created != 0 {
					entry["tm_draft_create"] = int64(created)
				}
				if id, ok := existing["draft_id"].(string); ok && id != "" {
					entry["draft_id"] = id
				}
				store[i] = entry
				replaced = true
				break
			}
		}
	}
	if !replaced {
		store = append(store, entry)
	}
	rootMeta["all_draft_store"] = store
	rootMeta["draft_ids"] = len(store) + 1
	if s, _ := rootMeta["root_path"].(string); s == "" {
		rootMeta["root_path"] = root
	}
	return os.WriteFile(path, []byte(jyMarshalNoEscape(rootMeta)), 0o644)
}

// DefaultJianyingDraftRoot resolves the platform draft root for the running OS.
func DefaultJianyingDraftRoot(flavor JianyingFlavor) string {
	home, _ := os.UserHomeDir()
	return JianyingDraftRoot(flavor, runtime.GOOS, os.Getenv("LOCALAPPDATA"), home)
}
