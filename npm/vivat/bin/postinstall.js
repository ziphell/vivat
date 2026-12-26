#!/usr/bin/env node
'use strict';

// Stop a running render-host daemon before/after a global npm upgrade.
// On Windows the daemon keeps the old vivat.exe open; asking it to shut down
// (via $VIVAT_HOME/render-host.json, the same sidecar the CLI uses) lets npm
// replace the binary and clean its staging directory. Best effort only: a
// missing sidecar, dead daemon or any network error is ignored.
const fs = require('fs');
const path = require('path');
const os = require('os');
const http = require('http');

function configHome() {
  if (process.env.VIVAT_HOME && process.env.VIVAT_HOME.trim()) return process.env.VIVAT_HOME.trim();
  return path.join(os.homedir(), '.vivat');
}

// Make sure the native binary beside this script is executable on POSIX
// systems. Platform tarballs built on Windows can drop the +x bit, and newer
// npm versions may skip lifecycle scripts by default; the CLI shim also
// retries this chmod right before spawning the binary.
if (process.platform !== 'win32') {
  try {
    const exe = path.join(__dirname, 'bin', 'vivat');
    if (fs.existsSync(exe)) fs.chmodSync(exe, 0o755);
  } catch {
    // Best effort: the shim tries again when vivat runs.
  }
}

let done = false;
function finish() {
  if (done) return;
  done = true;
  process.exit(0);
}

try {
  const sidecar = path.join(configHome(), 'render-host.json');
  if (!fs.existsSync(sidecar)) finish();
  const info = JSON.parse(fs.readFileSync(sidecar, 'utf8'));
  if (!info || !info.port || !info.token) finish();
  const req = http.request(
    {
      host: '127.0.0.1',
      port: info.port,
      path: '/shutdown',
      method: 'POST',
      headers: { Authorization: 'Bearer ' + info.token },
      timeout: 800,
    },
    (res) => {
      res.resume();
      // Give the daemon a moment to release the executable, then exit.
      setTimeout(finish, 600);
    }
  );
  req.on('timeout', () => {
    req.destroy();
    finish();
  });
  req.on('error', finish);
  req.end();
  // Never hold npm's install scripts hostage.
  setTimeout(finish, 2000).unref();
} catch {
  finish();
}
