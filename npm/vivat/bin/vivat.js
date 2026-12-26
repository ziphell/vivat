#!/usr/bin/env node
'use strict';

// npm entry point for the vivat CLI. The actual binary is provided by a
// platform-specific optional dependency (vivat-<platform>-<arch>) built from
// the same Go source; npm installs only the package matching this machine.
// VIVAT_BIN overrides the lookup (useful for local development).

const fs = require('fs');
const path = require('path');
const { spawn } = require('child_process');

function fail(message) {
  console.error('vivat: ' + message);
  process.exit(1);
}

function resolveBinary() {
  if (process.env.VIVAT_BIN) {
    const override = process.env.VIVAT_BIN;
    if (!fs.existsSync(override)) fail('VIVAT_BIN does not exist: ' + override);
    return override;
  }
  const pkgName = 'vivat-' + process.platform + '-' + process.arch;
  let pkgDir;
  try {
    pkgDir = path.dirname(require.resolve(pkgName + '/package.json'));
  } catch (err) {
    fail(
      'no prebuilt binary for ' + process.platform + '/' + process.arch +
        ' (package ' + pkgName + ' is not installed). ' +
        'If npm was run with --omit=optional, reinstall without it, or set VIVAT_BIN to a local vivat binary.'
    );
  }
  const exe = path.join(pkgDir, 'bin', process.platform === 'win32' ? 'vivat.exe' : 'vivat');
  if (!fs.existsSync(exe)) {
    fail('platform package ' + pkgName + ' is missing its binary at ' + exe + '; reinstall vivat.');
  }
  return exe;
}

const binary = resolveBinary();
// Defensive: a platform tarball packed on Windows can lose the +x bit, and
// npm may skip the postinstall script. Make the binary executable before
// spawning; if the chmod fails spawn reports the real error.
if (process.platform !== 'win32') {
  try {
    const st = fs.statSync(binary);
    if ((st.mode & 0o111) === 0) fs.chmodSync(binary, 0o755);
  } catch {
    /* ignore */
  }
}
const child = spawn(binary, process.argv.slice(2), {
  stdio: 'inherit',
  env: process.env,
  windowsHide: false,
});

child.on('error', (err) => {
  fail('failed to start ' + binary + ': ' + (err && err.message ? err.message : String(err)));
});

child.on('exit', (code, signal) => {
  if (signal) {
    process.kill(process.pid, signal);
    return;
  }
  process.exit(code === null ? 1 : code);
});
