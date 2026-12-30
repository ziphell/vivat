#!/usr/bin/env node
// Publish vivat CLI binaries and update manifests to vivat's own domain.
//
//   node scripts/publish-cli.mjs --version 0.1.0-dev.1 [--channel next] [--notes "…"]
//
// What it does:
//   1. cross-compiles ./cmd/vivat for every platform target (CGO disabled)
//   2. uploads each binary to the R2 bucket behind https://dl.vivat-ai.com
//      (key: v/<version>/vivat_<version>_<goos>_<goarch>[.exe])
//   3. writes + uploads the channel manifest update/<channel>.json listing
//      every platform with its SHA-256 and size — this is what `vivat update`
//      and the /install.sh, /install.ps1 site scripts read.
//
// Requirements: Go 1.25+, the Cloudflare CLI (`npm i -g cf`, signed in with
// `cf auth login` or CLOUDFLARE_API_TOKEN), and access to the bucket.
//
// Flags: --only win32-x64,linux-x64  --notes <text>  --bucket <name>
//        --base-url <url>  --skip-build  --no-upload  --dry-run
//        --site global|cn   (regional build preset; cn defaults to --channel cn and
//                            bakes the vivat-ai.cn gateway + CNY pricing defaults)

import { execFileSync } from 'node:child_process';
import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const args = process.argv.slice(2);

function argValue(name, fallback) {
  const i = args.indexOf(name);
  return i >= 0 && i + 1 < args.length ? args[i + 1] : fallback;
}

const version = argValue('--version', '');
if (!/^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$/.test(version)) {
  console.error(`missing or invalid --version "${version}" (semver like 0.1.0 or 0.1.0-dev.1)`);
  process.exit(1);
}
// Regional build presets (override with -ldflags -X at build time).
const SITES = {
  cn: { portal: 'https://vivat-ai.cn', pricingCurrency: 'CNY' },
};
const site = (argValue('--site', 'global') || 'global').toLowerCase();
if (site !== 'global' && !SITES[site]) {
  console.error(`invalid --site "${site}" (available: global, ${Object.keys(SITES).join(', ')})`);
  process.exit(1);
}
const defaultChannel = site !== 'global' ? site : version.includes('-') ? 'next' : 'stable';
const channel = argValue('--channel', defaultChannel);
if (!/^[a-z0-9._-]+$/.test(channel)) {
  console.error(`invalid --channel "${channel}"`);
  process.exit(1);
}
const notes = argValue('--notes', '');
const bucket = argValue('--bucket', 'vivat-releases');
const baseUrl = argValue('--base-url', 'https://dl.vivat-ai.com').replace(/\/+$/, '');
const skipBuild = args.includes('--skip-build');
const noUpload = args.includes('--no-upload');
const dryRun = args.includes('--dry-run');
const only = argValue('--only', '')
  .split(',')
  .map((s) => s.trim())
  .filter(Boolean);

const targets = [
  { platform: 'win32-x64', goos: 'windows', goarch: 'amd64', ext: '.exe' },
  { platform: 'win32-arm64', goos: 'windows', goarch: 'arm64', ext: '.exe' },
  { platform: 'linux-x64', goos: 'linux', goarch: 'amd64', ext: '' },
  { platform: 'linux-arm64', goos: 'linux', goarch: 'arm64', ext: '' },
  { platform: 'darwin-x64', goos: 'darwin', goarch: 'amd64', ext: '' },
  { platform: 'darwin-arm64', goos: 'darwin', goarch: 'arm64', ext: '' },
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
const releasedAt = new Date().toISOString().replace(/\.\d{3}Z$/, 'Z');
const dist = path.join(root, 'dist', 'cli', site === 'global' ? version : `${version}-${site}`);
fs.mkdirSync(dist, { recursive: true });

function sha256File(file) {
  return crypto.createHash('sha256').update(fs.readFileSync(file)).digest('hex');
}

function cf(argsList) {
  const printable = ['cf', ...argsList].map((a) => (/\s/.test(a) ? JSON.stringify(a) : a)).join(' ');
  if (dryRun) {
    console.log(`  [dry-run] ${printable}`);
    return;
  }
  execFileSync('cf', argsList, { cwd: root, stdio: 'inherit', shell: process.platform === 'win32' });
}

const assets = {};
for (const t of targets) {
  const file = `vivat_${version}_${t.goos}_${t.goarch}${t.ext}`;
  const outBin = path.join(dist, file);
  if (!skipBuild) {
    const siteFlags = [];
    if (site !== 'global') {
      const preset = SITES[site];
      siteFlags.push(
        '-X', `github.com/vivat-ai/vivat/internal/onboard.DefaultSiteID=${site}`,
        '-X', `github.com/vivat-ai/vivat/internal/onboard.DefaultPortalURL=${preset.portal}`,
        '-X', `github.com/vivat-ai/vivat/internal/onboard.DefaultAPIBaseURL=${preset.portal}`,
        '-X', `github.com/vivat-ai/vivat/internal/pricing.DefaultCurrency=${preset.pricingCurrency}`,
        '-X', `github.com/vivat-ai/vivat/internal/update.DefaultChannelName=${channel}`,
        '-X', `github.com/vivat-ai/vivat/internal/update.DefaultBaseURL=${baseUrl}`,
      );
    }
    const ldflags = [
      '-s',
      '-w',
      '-X',
      `github.com/vivat-ai/vivat/internal/version.Version=${version}`,
      '-X',
      `github.com/vivat-ai/vivat/internal/version.Commit=${commit}`,
      '-X',
      `github.com/vivat-ai/vivat/internal/version.Date=${releasedAt}`,
      ...siteFlags,
    ].join(' ');
    console.log(`building ${t.platform} (${t.goos}/${t.goarch})…`);
    execFileSync('go', ['build', '-trimpath', '-ldflags', ldflags, '-o', outBin, './cmd/vivat'], {
      cwd: root,
      stdio: 'inherit',
      env: { ...process.env, CGO_ENABLED: '0', GOOS: t.goos, GOARCH: t.goarch, GOTOOLCHAIN: process.env.GOTOOLCHAIN || 'local' },
    });
  } else if (!fs.existsSync(outBin)) {
    console.error(`--skip-build but ${outBin} does not exist`);
    process.exit(1);
  }
  if (t.goos !== 'windows') {
    try {
      fs.chmodSync(outBin, 0o755);
    } catch {
      // Windows hosts cannot set POSIX exec bits; build in WSL/Linux/CI so the
      // uploaded Linux/macOS binaries keep 0755. (Install/update also chmods
      // the downloaded binary on the client side.)
    }
  }
  const size = fs.statSync(outBin).size;
  const sha256 = sha256File(outBin);
  const key = site === 'global' ? `v/${version}/${file}` : `v/${version}/${site}/${file}`;
  assets[`${t.goos}/${t.goarch}`] = { url: `${baseUrl}/${key}`, sha256, size };
  console.log(`  ${t.platform}: ${(size / 1048576).toFixed(1)} MB  sha256 ${sha256.slice(0, 16)}…`);
  if (!noUpload) {
    cf(['r2', 'objects', 'put', key, '--bucket-name', bucket, '--file', outBin, '--content-type', 'application/octet-stream']);
  }
}

const manifest = {
  channel,
  version,
  ...(site !== 'global' ? { site } : {}),
  ...(commit ? { commit } : {}),
  released_at: releasedAt,
  ...(notes ? { notes } : {}),
  assets,
};
const manifestFile = path.join(dist, `update-${channel}.json`);
fs.writeFileSync(manifestFile, JSON.stringify(manifest, null, 2) + '\n');

if (!noUpload) {
  cf([
    'r2', 'objects', 'put', `update/${channel}.json`,
    '--bucket-name', bucket,
    '--file', manifestFile,
    '--content-type', 'application/json',
  ]);
}

console.log(`\npublished vivat ${version} to the ${channel} channel (${Object.keys(assets).length} platforms):`);
console.log(`  manifest local:  ${path.relative(root, manifestFile)}`);
console.log(`  manifest remote: ${baseUrl}/update/${channel}.json`);
console.log('  next: curl -fsSL ' + baseUrl + '/update/' + channel + '.json | head');
