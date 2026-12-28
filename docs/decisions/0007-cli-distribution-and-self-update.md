# 0007 — CLI distribution and self-update via vivat-ai.com

Status: **accepted** (2026-12-21).

## Context

`vivat-ai.com` is registered (Cloudflare Registrar → zone active on the same Cloudflare
account). npm (`vivat-cli` + platform packages) remains a distribution channel, but the
project also wants its own release path: users should be able to install with one line and
keep the CLI fresh with `vivat update`, with binaries and the update manifest served from a
domain we control — not only from npm or GitHub Releases. The landing page should use a quiet,
low-chrome visual language.

## Decision

Two Cloudflare properties on the `vivat-ai.com` zone:

| Host | Cloudflare resource | Serves |
| --- | --- | --- |
| `vivat-ai.com` (+ `www.vivat-ai.com` → 301 apex) | gateway (Go portal + landing) through Cloudflare Tunnel | landing page, `/login`, `/signup`, `/account/*`, `/docs`, `/models`, `/device`, `/install.sh`, `/install.ps1`, `/fonts.css`, `/fonts/*.woff2` |
| `api.vivat-ai.com` | gateway (Go) through Cloudflare Tunnel | model / tool API (unified `/v1/*`: `/v1/chat/completions`, `/v1/messages`, `/v1/responses`, `/v1/images/generations`, `/v1/videos`, `/v1/audio/speech`, `/v1/audio/tts/{voice}/streaming`, `/v1beta/*`, `/api/tools/*`; routed by namespaced API model id, vendor path prefixes removed) |
| `dl.vivat-ai.com` | R2 bucket `vivat-releases` with a custom domain (CNAME to `public.r2.dev`, proxied) | release binaries + channel manifests |

The landing page is a hand-written single file (`site/public/index.html`, no build step) using
this token set: paper `#fff`, surface `#f4f3f0`, ink `#1b1a18`, muted `#6b6963`,
line `#d1cdc7`, brand `#de3b67`; Archivo Black display, Hanken Grotesk UI, DM Mono code;
8–12px radii; 1440px shell with fluid 20–80px gutters. Fonts are self-hosted under
`/fonts/` (latin subset; Hanken Grotesk is one variable woff2 for 400–800) so the page does
not depend on Google Fonts being reachable.

**0.2.0 amendment:** the Worker `vivat-site` was detached from `vivat-ai.com` and
`www.vivat-ai.com`; the landing page now ships as `public/landing.html` in the gateway
project, and the apex serves both the landing page (with login-state navigation) and the
portal (`/login`, `/signup`, `/account/*`, `/docs`, `/models`, `/device`). Model and tool
APIs live on `api.vivat-ai.com`. `site/public/` remains the design reference and
installer-script source (copied into the gateway `public/`); do not re-run the old
`cd site && cf deploy ./public` with apex domains bound.

### Distribution layout

```
https://dl.vivat-ai.com/update/stable.json     channel manifest (releases)
https://dl.vivat-ai.com/update/next.json       channel manifest (prereleases, e.g. 0.1.0-dev.1)
https://dl.vivat-ai.com/v/<version>/vivat_<version>_<goos>_<goarch>[.exe]
```

Targets: `windows/amd64`, `windows/arm64`, `linux/amd64`, `linux/arm64`, `darwin/amd64`,
`darwin/arm64` (CGO disabled, `-trimpath`, version/commit/date injected via `-ldflags`).

Manifest (`internal/update.Manifest`):

```json
{
  "channel": "next",
  "version": "0.1.0-dev.1",
  "commit": "c7f527d",
  "released_at": "2026-12-21T05:14:22Z",
  "notes": "…",
  "assets": {
    "windows/amd64": {
      "url": "https://dl.vivat-ai.com/v/0.1.0-dev.1/vivat_0.1.0-dev.1_windows_amd64.exe",
      "sha256": "114c82a4…",
      "size": 26107904
    }
  }
}
```

- Asset keys are `<GOOS>/<GOARCH>` (same key the CLI computes at runtime).
- Old versions stay addressable by versioned path; the manifest only ever points at the latest
  build of its channel.
- The bucket has a CORS rule allowing GET/HEAD from `https://vivat-ai.com` so the landing
  page can render the platform download list from `update/next.json`.
- Publishing: `node scripts/publish-cli.mjs --version <semver> [--channel …]` builds, uploads
  to R2 via `cf r2 objects put` and rewrites the manifest; also wired to
  `.github/workflows/publish-cli.yml` (tag `v*` or manual dispatch; needs
  `CLOUDFLARE_API_TOKEN` + `CLOUDFLARE_ACCOUNT_ID` repository secrets).

### Channels

- `stable`: release versions (`0.1.0`). Not published yet — the installers fall back to `next`
  with a notice while `stable.json` returns 404.
- `next`: any version with a prerelease suffix (`0.1.0-dev.1`). `vivat update` defaults to
  `next` when the running version contains `-`, else `stable`; override with `--channel` or
  `VIVAT_UPDATE_CHANNEL`. Base URL override: `--base-url` or `VIVAT_UPDATE_BASE_URL`.

### Self-update (`vivat update`)

- `vivat update --check [--json]` fetches the manifest and prints current / latest / asset URL
  (JSON format `vivat.cli-update@1`); exit 0 either way. A missing manifest (HTTP 404) or a
  missing platform build exits `ExitCapability` (6); other failures `ExitError` (1).
- `vivat update` checks, downloads the asset beside the running executable, verifies declared
  size and SHA-256, then swaps it in (`internal/update`):
  - Unix: `rename(tmp, exe)` is atomic.
  - Windows: a running exe cannot be overwritten but can be renamed aside — `vivat.exe` →
    `vivat.exe.old`, new binary → `vivat.exe`, then best-effort delete of `.old` (it is still
    locked while the old process runs, so it lingers and is removed by the next update).
- Install scripts (`/install.sh`, `/install.ps1`) read the same manifest, verify SHA-256 and
  install to `~/.local/bin` / `%LOCALAPPDATA%\Programs\vivat` (plus user PATH on Windows);
  both support `VIVAT_CHANNEL`, `VIVAT_BASE_URL`, `VIVAT_INSTALL_DIR`.
- No HTTP redirect: manifest URL is fixed per base + channel, and every channel name is
  validated to `[a-z0-9._-]`.

## Security notes / not done yet

- Integrity: SHA-256 from the manifest catches corrupt or truncated downloads, but the
  manifest and the binary come from the same origin — an attacker who controls
  `dl.vivat-ai.com` can serve both. Next step: an Ed25519-signed manifest (public key baked
  into the CLI; sign in the publish script / CI secret).
- No code signing (Windows Authenticode / macOS notarization) yet; macOS quarantine may
  require `xattr -d com.apple.quarantine` for downloaded binaries.
- Delta updates, rollback pins, and `vivat version` "update available" hints are out of
  scope for now (explicit `vivat update` only).
