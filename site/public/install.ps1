# vivat installer (Windows) — https://vivat-ai.com/install.ps1
#
#   irm https://vivat-ai.com/install.ps1 | iex
#
# Environment overrides: VIVAT_CHANNEL (stable|next), VIVAT_BASE_URL, VIVAT_INSTALL_DIR.
[CmdletBinding()]
param(
  [string]$BaseUrl = $(if ($env:VIVAT_BASE_URL) { $env:VIVAT_BASE_URL } else { 'https://dl.vivat-ai.com' }),
  [string]$Channel = $(if ($env:VIVAT_CHANNEL) { $env:VIVAT_CHANNEL } else { 'stable' }),
  [string]$InstallDir = $(if ($env:VIVAT_INSTALL_DIR) { $env:VIVAT_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\vivat' })
)
$ErrorActionPreference = 'Stop'

$arch = switch ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture) {
  'X64' { 'amd64' }
  'Arm64' { 'arm64' }
  default { throw "vivat install: unsupported architecture $_" }
}

function Get-Manifest([string]$channel) {
  try {
    return Invoke-RestMethod -Uri "$BaseUrl/update/$channel.json" -UseBasicParsing -Headers @{ 'Cache-Control' = 'no-cache' }
  } catch {
    return $null
  }
}

$requestedChannel = $Channel
$manifest = Get-Manifest $Channel
if (-not $manifest -and $requestedChannel -eq 'stable') {
  Write-Host 'vivat install: stable channel is not published yet - using the next channel'
  $Channel = 'next'
  $manifest = Get-Manifest $Channel
}
if (-not $manifest) { throw "vivat install: could not fetch the $Channel manifest from $BaseUrl" }

$key = "windows/$arch"
$asset = $manifest.assets.PSObject.Properties[$key].Value
if (-not $asset -or -not $asset.url) { throw "vivat install: no build for $key in the $Channel manifest (v$($manifest.version))" }
if (-not $asset.sha256) { throw "vivat install: the $Channel manifest has no sha256 for $key" }

Write-Host "vivat install: downloading vivat $($manifest.version) ($key)"
$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("vivat-" + [guid]::NewGuid().ToString('N') + '.exe')
Invoke-WebRequest -Uri $asset.url -OutFile $tmp -UseBasicParsing
$actual = (Get-FileHash -Path $tmp -Algorithm SHA256).Hash.ToLowerInvariant()
if ($actual -ne $asset.sha256.ToLowerInvariant()) {
  Remove-Item $tmp -Force -ErrorAction SilentlyContinue
  throw "vivat install: checksum mismatch for $key (expected $($asset.sha256), got $actual)"
}

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
$target = Join-Path $InstallDir 'vivat.exe'
try {
  Move-Item -Path $tmp -Destination $target -Force
} catch {
  Remove-Item $tmp -Force -ErrorAction SilentlyContinue
  throw "vivat install: could not replace $target — close any running vivat process and retry ($($_.Exception.Message))"
}

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $InstallDir) {
  $newPath = if ($userPath) { "$InstallDir;$userPath" } else { $InstallDir }
  [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
  Write-Host "vivat install: added $InstallDir to your user PATH (open a new terminal to pick it up)"
}
Write-Host "vivat install: installed vivat $($manifest.version) -> $target"
Write-Host 'vivat install: run: vivat version'
