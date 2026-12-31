package cli

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/materialize"
)

// cmdAssetURL materializes an asset's blob to the configured object storage on
// demand and prints its fetchable URL:
//
//	vivat asset url <asset_id> [--json]
//
// The local asset library stays the authority; the bucket object is a
// disposable, content-addressed cache with the storage objectTtl (re-uploaded
// on next use after expiry; `vivat storage gc` cleans expired objects).
func cmdAssetURL(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat asset url <asset_id> [--json]")
		return ExitUsage
	}
	id := strings.TrimPrefix(strings.TrimSpace(rest[0]), "asset:")
	fail := func(code int, msg string) int {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-asset-url@1", map[string]any{"ok": false, "asset": id, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return code
	}
	cfg, err := config.Load()
	if err != nil {
		return fail(ExitError, err.Error())
	}
	store := assets.NewStore(config.Home())
	asset, err := store.Get(id)
	if err != nil {
		// Not an asset id: a local file path materializes directly to a
		// fetchable URL without entering the library.
		if info, serr := os.Stat(strings.TrimSpace(rest[0])); serr == nil && !info.IsDir() {
			return cmdAssetURLPath(e, strings.TrimSpace(rest[0]), asJSON)
		}
		return fail(ExitError, err.Error())
	}
	up, uerr := materialize.NewOSS(cfg)
	if uerr != nil {
		return fail(ExitCapability, "asset url requires your own object storage (storage.oss); official temporary files only return vivat_file://<id> through the gateway: "+uerr.Error())
	}
	url, uploaded, err := up.PublicAssetURL(context.Background(), store, id)
	if err != nil {
		return fail(ExitError, err.Error())
	}
	ttl := up.ObjectTTL()
	ttlText := "never"
	if ttl > 0 {
		ttlText = ttl.String()
	} else if up.Mode() == "vivat" {
		ttlText = "server-managed"
	}
	if asJSON {
		payload := map[string]any{
			"ok":         true,
			"asset":      asset,
			"url":        url,
			"uploaded":   uploaded,
			"objectTtl":  ttlText,
			"provider":   up.Setting.Provider,
			"bucket":     up.Setting.Bucket,
			"pathPrefix": up.Setting.PathPrefix,
		}
		if up.Mode() == "vivat" {
			payload["baseUrl"] = up.BackendURL()
		}
		_ = writeJSON(e.out, "vivat.cli-asset-url@1", payload)
		return ExitOK
	}
	fmt.Fprintln(e.out, url)
	return ExitOK
}

// cmdAssetURLPath materializes a local file to a fetchable URL without adding
// it to the asset library (content-addressed upload to the configured storage
// backend; dedupe/expiry managed by the materialize index).
func cmdAssetURLPath(e *env, path string, asJSON bool) int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	up, uerr := materialize.NewOSS(cfg)
	if uerr != nil {
		msg := "asset url requires your own object storage (storage.oss); official temporary files only return vivat_file://<id> through the gateway: " + uerr.Error()
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-asset-url@1", map[string]any{"ok": false, "path": path, "error": msg})
			return ExitCapability
		}
		fmt.Fprintln(e.err, msg)
		return ExitCapability
	}
	data, rerr := os.ReadFile(path)
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	head := data
	if len(head) > 512 {
		head = head[:512]
	}
	mimeType := assets.GuessMime("", head, path)
	fetchURL, uploaded, perr := up.PublicFetchURLFrom(context.Background(), data, mimeType, path)
	if perr != nil {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-asset-url@1", map[string]any{"ok": false, "path": path, "error": perr.Error()})
			return ExitError
		}
		fmt.Fprintln(e.err, perr.Error())
		return ExitError
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-asset-url@1", map[string]any{
			"ok": true, "path": path, "url": fetchURL, "uploaded": uploaded, "mime": mimeType,
			"provider": up.Setting.Provider,
		})
		return ExitOK
	}
	fmt.Fprintln(e.out, fetchURL)
	return ExitOK
}
