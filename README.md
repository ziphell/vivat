# vivat

**vivat** is the AI video agent CLI — generate, understand and edit media from the terminal, or from an agent through MCP.

Like Ollama hides model-runner differences, vivat hides the differences between image / video / speech generation APIs behind one CLI and one local engine, and turns every input and output into a reusable **asset**.

> Status: **P1 — local generation closed loop**. The CLI can configure BYOK providers, inspect protocols, generate media through the manifest protocol host, store results in the local content-addressed asset library and record jobs. Timeline/MCP/WebUI/Chromium rendering follow in later milestones — see [docs/decisions/0001-v1-scope.md](docs/decisions/0001-v1-scope.md).

```bash
vivat provider add ark-main --protocol volcengine-ark-video --key $ARK_KEY --model seedream-5-lite
vivat models list
vivat gen image --provider ark-main --model seedream-5-lite --prompt "a cat" --json
vivat task list
vivat asset get asset_… --out out.png
```

## Product shape

```
vivat            CLI client (--json, stable exit codes)
vivat serve      local daemon + embedded WebUI (assets / tasks / workbench / timeline / config);
                 prints a /?token=… URL — /api/* needs Authorization: Bearer <token> (--no-auth disables)
vivat mcp        MCP server (8 fixed tools) + skill
vivat pack       capability packs (tool subset + skills + model defaults)
```

v1 is **local-first and single-user (BYOK)**: providers are direct API keys, assets live in `~/.vivat`, object storage is optional.

### WebUI (`vivat serve`)

Overview · Generate · Assets · Tasks · Timeline · Config — every page calls the same `/api/*` the CLI uses. The **Config** page edits providers (add / edit / test / delete) and settings (browser, storage/OSS, tools) through `POST/PUT/DELETE /api/providers…` and `PUT/PATCH /api/config`; secrets are write-only and blank inputs keep stored values.

- **Assets**: browse the content-addressed library and upload files (browser file picker → `POST /api/assets`, or a local path via JSON).
- **Generate**: prompt/model form with **dry run**; the image refs list accepts a local path, a URL, `asset:<id>` or the bare `asset_<id>` shown on asset cards, and an **image asset picker** ("+ add as image ref") appends `asset:<id>` for you.
- **Timeline**: load a timeline directory, scrub + snapshot, storyboard, ops JSON dry-run/apply, export MP4/WebM/MP3.
- **Subtitles**: `vivat gen transcription … --srt subs.srt` writes SRT from ASR segments; `vivat timeline srt import|export` moves SRT in and out of the caption track (burned into rendered frames); `vivat asset url <srt asset>` materializes an asset to a fetchable object-storage URL (e.g. an SRT link for a video dubbing / translation API).

### Install

```bash
# npm
npm install -g vivat-cli          # stable
npm install -g vivat-cli@next     # prerelease (e.g. 0.1.0-dev.1)

# one-line installers (binaries + update manifest served from dl.vivat-ai.com)
curl -fsSL https://vivat-ai.com/install.sh | sh          # macOS / Linux -> ~/.local/bin
irm https://vivat-ai.com/install.ps1 | iex               # Windows -> %LOCALAPPDATA%\Programs\vivat

# self-update
vivat update --check     # report current vs the channel manifest
vivat update             # download, verify SHA-256, replace the running binary
```

Release binaries and the channel manifests (`update/stable.json`, `update/next.json`) live at
`https://dl.vivat-ai.com` (R2 bucket behind the `vivat-ai.com` zone); `vivat update` defaults to
the `next` channel on prerelease builds and `stable` on releases (`--channel` / `VIVAT_UPDATE_CHANNEL`
to override). See [docs/decisions/0007-cli-distribution-and-self-update.md](docs/decisions/0007-cli-distribution-and-self-update.md).

The landing page lives in [site/](site/README.md) (Cloudflare Worker static assets, deployed with
`cd site && cf deploy ./public`); publish a release with `node scripts/publish-cli.mjs --version <semver>`.

The `vivat-cli` npm package is a tiny Node shim that resolves the Go binary from a
platform package (`vivat-<os>-<arch>`) installed as an optional dependency — no
postinstall download. Build the packages locally with
`node scripts/build-npm.mjs --version <semver>`; see [npm/README.md](npm/README.md)
for the publish checklist and the tag-driven GitHub Actions workflow.

## Repository layout

```
cmd/vivat/               CLI entry point
internal/cli/            command dispatch, JSON envelopes, doctor, protocol inspection
internal/config/         ~/.vivat/config.json (+ VIVAT_HOME)
internal/manifests/      embedded protocol manifests (123 plugins)
internal/protocol/       manifest-driven protocol engine (expression eval, adapter, validation, response mapping)
internal/storage/        object storage backends (aliyun / tencent / qiniu / volcengine TOS / S3)
internal/providercatalog/  provider/model catalog seed + pricing helpers
internal/agent/tool/     tool policy metadata (Kind, approval, schema)
internal/kernel/         error codes and shared helpers
internal/outbound/       outbound HTTP policy (timeouts, proxy, SSRF guards)
plugin-packages/         generated test fixtures (.yingce-plugin zips + manifest copies)
scripts/                 fixture generation, provider catalog data
```

## Development

```bash
make build          # bin/vivat
make test           # go test ./...
make fixtures       # regenerate plugin-packages/ from internal/manifests/
make fmt-check
```

Requires Go 1.25+. Test fixtures under `plugin-packages/` are generated from
`internal/manifests/` by `scripts/gen-plugin-fixtures.py` and committed so a
plain `go test ./...` works on a fresh clone.

## Design decisions

Architecture decisions are recorded in [docs/decisions/](docs/decisions/):

- [0001 — v1 scope](docs/decisions/0001-v1-scope.md)
- [0002 — The local asset library is the authority](docs/decisions/0002-local-assets-are-authoritative.md)
- [0003 — Reference media transport: protocol declaration + provider override](docs/decisions/0003-reference-media-transport.md)
- [0004 — Remote upload ids cached per tenant (credential fingerprint)](docs/decisions/0004-remote-upload-cache-scope.md)
- [0005 — High-level understanding: Responses session + bounded media loop (planned)](docs/decisions/0005-understand-subagent-responses-session.md)

## Provenance

The protocol engine, storage backends, provider catalog and tool policy are vendored from
[open-ai-canvas](https://github.com/…/open-ai-canvas) (MIT) and adapted; the timeline
design follows Craft Agents (Apache-2.0) and the CLI/skill ergonomics follow hypit
(Apache-2.0 with conditions). See `LICENSE`.

## License

MIT — see [LICENSE](LICENSE).
