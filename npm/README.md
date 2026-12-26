# Publishing vivat to npm

`vivat-cli` is published as a small main package plus one platform package per
target. The main package is a Node shim (`bin/vivat.js`) that spawns the native
Go binary from the matching optional dependency; npm installs only the platform
package for the current OS/CPU (`os`/`cpu` fields in each platform package).

```
vivat-cli               # main package: bin/vivat.js + optionalDependencies
vivat-win32-x64              # bin/vivat.exe
vivat-win32-arm64            # bin/vivat.exe
vivat-linux-x64              # bin/vivat (chmod 755)
vivat-linux-arm64            # bin/vivat (chmod 755)
vivat-darwin-x64             # bin/vivat (chmod 755)
vivat-darwin-arm64           # bin/vivat (chmod 755)
```

## Build the packages

Requires Go 1.25+ and Node 18+ (no npm dependencies). Cross-compiling is pure Go
(`CGO_ENABLED=0`); build all six targets:

```bash
node scripts/build-npm.mjs --version 0.1.0
# or build a subset while iterating:
node scripts/build-npm.mjs --only win32-x64 --version 0.1.0-dev
```

Output goes to `npm/dist/` (gitignored). The script sets the version/commit/date
ldflags so `vivat version --json` reports the published version.

> Publish from Linux/macOS or GitHub Actions: Windows cannot preserve POSIX
> executable bits for `vivat-linux-*` / `vivat-darwin-*` binaries inside the npm
> tarball. The bundled workflow (`.github/workflows/publish-npm.yml`) runs on
> `ubuntu-latest`.
>
> On a Windows machine, build and pack inside WSL on its native filesystem
> (e.g. `~/vivat-build`) so the 0755 bits survive; a checkout under `/mnt/c`
> goes through drvfs and may lose them. The `postinstall` script and the CLI
> shim also chmod the binary before running as a fallback.
>
> ```bash
> # inside WSL (Ubuntu): native copy of the repo
> git clone /mnt/c/Users/Ryan/code/vivat ~/vivat-build
> cd ~/vivat-build && export PATH="/usr/local/go/bin:$HOME/.nvm/versions/node/v22.23.1/bin:$PATH"
> node scripts/build-npm.mjs --version 0.1.14
> ```

### Windows-only preview from Windows

A Windows machine can build and publish the Windows platform packages by itself
(the `.exe` needs no POSIX executable bit). Use a distinct preview version and
`--partial-main` so the main package only declares the built Windows platform
packages (later a full release with all six platforms should use a new version):

```bash
node scripts/build-npm.mjs --only win32-x64,win32-arm64 --partial-main --version 0.1.0-win-preview.1
npm login
(cd npm/dist/vivat-win32-x64 && npm publish --access public --tag next)
(cd npm/dist/vivat-win32-arm64 && npm publish --access public --tag next)
(cd npm/dist/vivat && npm publish --access public --tag next)
```

Install the preview on Windows with `npm install -g vivat-cli@next`.

## Publish

```bash
npm login                      # or set NODE_AUTH_TOKEN / NPM_TOKEN in CI
# 1) platform packages first (each has its own name/version)
for d in npm/dist/vivat-*; do
  (cd "$d" && npm publish --access public --tag next)   # omit --tag next for a stable release
done
# 2) main package last (its optionalDependencies are pinned to the same version)
(cd npm/dist/vivat && npm publish --access public --tag next)
```

Stable versions use the default `latest` tag; prerelease versions such as
`0.1.0-dev` must use `--tag next` (the build script prints the exact commands).

## Verify locally before publishing

```bash
node scripts/build-npm.mjs --only win32-x64 --version 0.1.0-dev
# pack the platform package and main package, then install the tarballs in a temp dir:
(cd npm/dist/vivat-win32-x64 && npm pack)
(cd npm/dist/vivat && npm pack)
mkdir -p /tmp/vivat-npm-test && cd /tmp/vivat-npm-test
npm init -y
npm install /path/to/vivat-win32-x64-0.1.0-dev.tgz /path/to/vivat-0.1.0-dev.tgz
npx vivat version --json
```

Alternatively, `npm install -g .` inside `npm/dist/vivat` resolves the sibling
platform package from the local registry/links; for a single-machine smoke test
`VIVAT_BIN=/path/to/vivat vivat version` also bypasses package resolution.

## GitHub Actions (tag release)

`.github/workflows/publish-npm.yml` runs on `workflow_dispatch` or tags
`v*`; it builds all packages on Ubuntu, publishes platform packages then the
main package using the `NPM_TOKEN` repository secret. The same workflow can
publish to GitHub Releases as an optional next step; npm is self-contained.
