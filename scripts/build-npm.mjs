#!/usr/bin/env node
// Build vivat's npm distribution: one platform package per target
// (vivat-<platform>-<arch>, carrying the Go binary) plus the main `vivat`
// package whose bin shim resolves the installed platform package.
//
// Usage:
//   node scripts/build-npm.mjs [--version 0.1.0] [--only win32-x64,linux-x64] [--partial-main] [--skip-build]
//
// Output: npm/dist/vivat-<platform>/ and npm/dist/vivat/
// Publish platform packages first, then the main package (see the printed
// instructions). Publish from Linux/macOS or CI so executable bits survive.

import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const args = process.argv.slice(2);

function argValue(name, fallback) {
  const i = args.indexOf(name);
  return i >= 0 && i + 1 < args.length ? args[i + 1] : fallback;
}

function readDefaultVersion() {
  const file = path.join(root, 'internal', 'version', 'version.go');
  const text = fs.readFileSync(file, 'utf8');
  const m = /Version\s*=\s*"([^"]+)"/.exec(text);
  return m ? m[1] : '0.1.0-dev';
}

const version = argValue('--version', readDefaultVersion());
if (!/^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$/.test(version)) {
  console.error(`invalid npm version "${version}" (semver like 0.1.0 or 0.1.0-dev)`);
  process.exit(1);
}

const only = argValue('--only', '')
  .split(',')
  .map((s) => s.trim())
  .filter(Boolean);
const skipBuild = args.includes('--skip-build');
const partialMain = args.includes('--partial-main');
const prerelease = version.includes('-');
const publishTag = prerelease ? 'next' : 'latest';

const targets = [
  { platform: 'win32-x64', os: 'win32', cpu: 'x64', goos: 'windows', goarch: 'amd64', exe: 'vivat.exe' },
  { platform: 'win32-arm64', os: 'win32', cpu: 'arm64', goos: 'windows', goarch: 'arm64', exe: 'vivat.exe' },
  { platform: 'linux-x64', os: 'linux', cpu: 'x64', goos: 'linux', goarch: 'amd64', exe: 'vivat' },
  { platform: 'linux-arm64', os: 'linux', cpu: 'arm64', goos: 'linux', goarch: 'arm64', exe: 'vivat' },
  { platform: 'darwin-x64', os: 'darwin', cpu: 'x64', goos: 'darwin', goarch: 'amd64', exe: 'vivat' },
  { platform: 'darwin-arm64', os: 'darwin', cpu: 'arm64', goos: 'darwin', goarch: 'arm64', exe: 'vivat' },
].filter((t) => only.length === 0 || only.includes(t.platform));

if (targets.length === 0) {
  console.error('no matching targets (--only takes win32-x64,win32-arm64,linux-x64,linux-arm64,darwin-x64,darwin-arm64)');
  process.exit(1);
}

let commit = '';
try {
  commit = execFileSync('git', ['rev-parse', '--short', 'HEAD'], { cwd: root, encoding: 'utf8' }).trim();
} catch {
  commit = '';
}
const date = new Date().toISOString().replace(/\.\d{3}Z$/, 'Z');
const dist = path.join(root, 'npm', 'dist');
fs.mkdirSync(dist, { recursive: true });
// Best-effort clean: a terminal whose cwd is inside one of these folders blocks
// deleting it on Windows; skip busy entries instead of failing the build.
for (const entry of fs.readdirSync(dist)) {
  try {
    fs.rmSync(path.join(dist, entry), { recursive: true, force: true });
  } catch (err) {
    console.warn(`warning: could not remove ${entry} (${err.code || err.message}); continuing`);
  }
}

const platformTemplate = fs.readFileSync(path.join(root, 'npm', 'platform.package.json'), 'utf8');

for (const t of targets) {
  const dirName = `vivat-${t.platform}`;
  const pkgName = `vivat-${t.platform}`;
  const outDir = path.join(dist, dirName);
  const binDir = path.join(outDir, 'bin');
  fs.mkdirSync(binDir, { recursive: true });
  const outBin = path.join(binDir, t.exe);
  if (!skipBuild) {
    const ldflags = [
      '-s',
      '-w',
      '-X',
      `github.com/vivat-ai/vivat/internal/version.Version=${version}`,
      '-X',
      `github.com/vivat-ai/vivat/internal/version.Commit=${commit}`,
      '-X',
      `github.com/vivat-ai/vivat/internal/version.Date=${date}`,
    ].join(' ');
    console.log(`building ${pkgName} (${t.goos}/${t.goarch})…`);
    execFileSync(
      'go',
      ['build', '-trimpath', '-ldflags', ldflags, '-o', outBin, './cmd/vivat'],
      {
        cwd: root,
        stdio: 'inherit',
        env: { ...process.env, CGO_ENABLED: '0', GOOS: t.goos, GOARCH: t.goarch, GOTOOLCHAIN: process.env.GOTOOLCHAIN || 'local' },
      }
    );
  } else if (!fs.existsSync(outBin)) {
    console.error(`--skip-build but ${outBin} does not exist; build it first or drop --skip-build`);
    process.exit(1);
  }
  try {
    fs.chmodSync(outBin, 0o755);
  } catch {
    // Windows hosts cannot set POSIX exec bits; publish from Linux/macOS or CI.
  }
  const meta = JSON.parse(
    platformTemplate
      .replaceAll('__PLATFORM__', pkgName)
      .replaceAll('__VERSION__', version)
      .replaceAll('__OS__', t.os)
      .replaceAll('__CPU__', t.cpu)
  );
  fs.copyFileSync(path.join(root, 'npm', 'vivat', 'bin', 'postinstall.js'), path.join(outDir, 'postinstall.js'));
  const licensePath = path.join(root, 'LICENSE');
  if (fs.existsSync(licensePath)) fs.copyFileSync(licensePath, path.join(outDir, 'LICENSE'));
  fs.writeFileSync(path.join(outDir, 'package.json'), JSON.stringify(meta, null, 2) + '\n');
}

// Main package: shim + optionalDependencies pinned to this version.
const mainSrc = path.join(root, 'npm', 'vivat');
const mainOut = path.join(dist, 'vivat');
fs.mkdirSync(path.join(mainOut, 'bin'), { recursive: true });
for (const name of fs.readdirSync(path.join(mainSrc, 'bin'))) {
  const from = path.join(mainSrc, 'bin', name);
  if (!fs.statSync(from).isFile()) continue;
  const to = path.join(mainOut, 'bin', name);
  fs.copyFileSync(from, to);
  try {
    fs.chmodSync(to, 0o755);
  } catch {
    // Windows hosts cannot set POSIX exec bits.
  }
}
const mainPkg = JSON.parse(fs.readFileSync(path.join(mainSrc, 'package.json'), 'utf8'));
mainPkg.version = version;
const builtNames = new Set(targets.map((t) => `vivat-${t.platform}`));
for (const key of Object.keys(mainPkg.optionalDependencies || {})) {
  if (partialMain && !builtNames.has(key)) {
    delete mainPkg.optionalDependencies[key];
    continue;
  }
  mainPkg.optionalDependencies[key] = version;
}
if (partialMain) {
  console.log(`partial main package: optionalDependencies limited to ${[...builtNames].join(', ')}`);
}
fs.writeFileSync(path.join(mainOut, 'package.json'), JSON.stringify(mainPkg, null, 2) + '\n');
// README shown on the npm page.
const readme = path.join(root, 'README.md');
if (fs.existsSync(readme)) {
  fs.copyFileSync(readme, path.join(mainOut, 'README.md'));
}
const mainLicense = path.join(root, 'LICENSE');
if (fs.existsSync(mainLicense)) {
  fs.copyFileSync(mainLicense, path.join(mainOut, 'LICENSE'));
}

const names = targets.map((t) => ({ dir: `vivat-${t.platform}`, pkg: `vivat-${t.platform}` }));
console.log(`\nbuilt npm packages in ${path.relative(root, dist)} (version ${version}):`);
console.log(`  platform: ${names.map((n) => n.pkg).join(', ')}`);
console.log(`  main:     vivat-cli`);
console.log('\nPublish (platform packages first, then main; use --tag next for prereleases):');
for (const n of names) {
  console.log(`  (cd ${path.relative(root, path.join(dist, n.dir))} && npm publish --access public --tag ${publishTag})`);
}
console.log(`  (cd ${path.relative(root, mainOut)} && npm publish --access public --tag ${publishTag})`);
console.log('\nSee npm/README.md for the full checklist.');
