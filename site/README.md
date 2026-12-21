# vivat-ai.com — site + CLI distribution

Two Cloudflare properties on the `vivat-ai.com` zone:

| Property | What it serves | Deployed with |
| --- | --- | --- |
| `vivat-ai.com` (+ `www.`) — Worker `vivat-site` (static assets) | landing page, `/install.sh`, `/install.ps1`, `/fonts.css`, self-hosted woff2 fonts | `cd site && npm install && cf deploy ./public` |
| `dl.vivat-ai.com` — R2 bucket `vivat-releases` custom domain | CLI binaries at `/v/<version>/vivat_<version>_<os>_<arch>[.exe]` and channel manifests at `/update/<channel>.json` | `node scripts/publish-cli.mjs --version …` |

`cloudflare.config.ts` names the Worker and its custom domains; the static files are in
`public/`. Deploying needs the Cloudflare CLI (`npm i -g cf`, signed in with `cf auth login`
or `CLOUDFLARE_API_TOKEN`).

## Files

- `public/index.html` — the landing page (single file, no build). Visual language follows
  hypit.ai: paper `#fff`, surface `#f4f3f0`, ink `#1b1a18`, line `#d1cdc7`, brand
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
