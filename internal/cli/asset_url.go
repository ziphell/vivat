package cli

import (
	"context"
	"fmt"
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
		return fail(ExitError, err.Error())
	}
	up, uerr := materialize.New(cfg)
	if uerr != nil {
		return fail(ExitCapability, uerr.Error())
	}
	url, uploaded, err := up.PublicAssetURL(context.Background(), store, id)
	if err != nil {
		return fail(ExitError, err.Error())
	}
	ttl := up.ObjectTTL()
	ttlText := "never"
	if ttl > 0 {
		ttlText = ttl.String()
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-asset-url@1", map[string]any{
			"ok":         true,
			"asset":      asset,
			"url":        url,
			"uploaded":   uploaded,
			"objectTtl":  ttlText,
			"provider":   up.Setting.Provider,
			"bucket":     up.Setting.Bucket,
			"pathPrefix": up.Setting.PathPrefix,
		})
		return ExitOK
	}
	fmt.Fprintln(e.out, url)
	return ExitOK
}
