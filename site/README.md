# vivat-ai.com — site + CLI distribution

> **0.2.0 update:** the apex `vivat-ai.com` is no longer served by a Worker. Since 0.2 the
> landing page (`/`), portal (`/login`, `/account/*`, `/docs`, `/models`, `/device`), installers
> and fonts are served by the gateway through Cloudflare Tunnel (source: `public/landing.html`
> and `public/index.html` in the `vivat-maas-go` project); `www.vivat-ai.com` 301-redirects to
> the apex. The Worker `vivat-site` has no custom domains any more; the files under
> `site/public/` are kept as the design reference for the landing page and the installer
> scripts — do not run `cf deploy` with apex domains bound.

Two Cloudflare properties on the `vivat-ai.com` zone:

| Property | What it serves | Deployed with |
| --- | --- | --- |
| `vivat-ai.com` (+ `www.` → 301 apex) — gateway via Cloudflare Tunnel | landing page, `/login`, `/account/*`, `/docs`, `/models`, `/device`, `/install.sh`, `/install.ps1`, `/fonts.css`, self-hosted woff2 fonts | gateway image (`vivat-maas-go`) on the VM |
| `dl.vivat-ai.com` — R2 bucket `vivat-releases` custom domain | CLI binaries at `/v/<version>/vivat_<version>_<os>_<arch>[.exe]` and channel manifests at `/update/<channel>.json` | `node scripts/publish-cli.mjs --version …` |

`site/cloudflare.config.ts` no longer binds the apex/www custom domains (the Worker name is kept
for reference only). The files are in `public/`.

## Files

- `public/index.html` — the landing page (single file, no build). Visual language:
  paper `#fff`, surface `#f4f3f0`, ink `#1b1a18`, line `#d1cdc7`, brand
  `#de3b67`; Archivo Black display + Hanken Grotesk UI + DM Mono code; 8–12px radii.
  The "Direct downloads" list is filled at runtime from `https://dl.vivat-ai.com/update/next.json`.
- `public/fonts.css`, `public/fonts/*.woff2` — self-hosted fonts (latin subset; Hanken
  Grotesk is a single variable file for 400–800). No request to Google Fonts at runtime.
- `public/install.sh` — macOS/Linux installer (POSIX sh, reads the channel manifest, verifies
  SHA-256, installs to `~/.local/bin` or `$VIVAT_INSTALL_DIR`).
- `public/install.ps1` — Windows installer (reads the manifest, verifies SHA-256, installs to
  `%LOCALAPPDATA%\Programs\vivat` and adds it to the user PATH).

## R2 bucket settings

- Custom domain: `dl.vivat-ai.com` (CNAME `public.r2.dev`, proxied — created with
  `cf r2 buckets domains custom create vivat-releases --domain dl.vivat-ai.com --enabled true --zone-id <zone>`).
- CORS (`cf r2 buckets cors replace vivat-releases --rules '[…]'`): GET/HEAD allowed for
  origins `https://vivat-ai.com` and `https://www.vivat-ai.com` so the landing page can read
  the manifest in the browser.

## Publishing the CLI

```bash
npm i -g cf && cf auth login          # once
node scripts/publish-cli.mjs --version 0.1.0-dev.2 --channel next --notes "…"
```

That cross-compiles 6 targets, uploads `v/<version>/…` and rewrites `update/<channel>.json`.
The CLI's `vivat update` reads the same manifest — see
`docs/decisions/0007-cli-distribution-and-self-update.md`.
