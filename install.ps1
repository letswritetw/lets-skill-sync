# Install lss on Windows (PowerShell):
#   irm https://raw.githubusercontent.com/letswritetw/lets-skill-sync/main/install.ps1 | iex
# Options: $env:LSS_VERSION = "v0.1.0" (default: latest), $env:INSTALL_DIR
$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"

$repo = "letswritetw/lets-skill-sync"
$version = if ($env:LSS_VERSION) { $env:LSS_VERSION } else { "latest" }
$dir = if ($env:INSTALL_DIR) { $env:INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "Programs\lss" }
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$asset = "lss_windows_$arch.zip"

if (-not (Get-Command git -ErrorAction SilentlyContinue)) {
  Write-Host "note: lss needs git. Install Git for Windows: winget install --id Git.Git -e"
}

if ($env:LSS_DOWNLOAD_BASE) { $base = $env:LSS_DOWNLOAD_BASE }
elseif ($version -eq "latest") { $base = "https://github.com/$repo/releases/latest/download" }
else { $base = "https://github.com/$repo/releases/download/$version" }

$tmp = Join-Path ([IO.Path]::GetTempPath()) ("lss-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
  Write-Host "Downloading $asset ..."
  try {
    Invoke-WebRequest "$base/$asset" -OutFile (Join-Path $tmp $asset) -UseBasicParsing
    Invoke-WebRequest "$base/checksums.txt" -OutFile (Join-Path $tmp "checksums.txt") -UseBasicParsing
  } catch {
    if (Get-Command gh -ErrorAction SilentlyContinue) {
      Write-Host "Direct download failed; trying the GitHub CLI (gh) ..."
      $ghArgs = @("release", "download")
      if ($version -ne "latest") { $ghArgs += $version }
      $ghArgs += @("--repo", $repo, "--pattern", $asset, "--pattern", "checksums.txt", "--dir", $tmp, "--clobber")
      & gh @ghArgs
      if ($LASTEXITCODE -ne 0) { throw "could not download the release (is 'gh auth login' done?)" }
    } else {
      throw "could not download $base/$asset. If the repository is private: winget install GitHub.cli, run 'gh auth login', then run this again."
    }
  }

  $line = Get-Content (Join-Path $tmp "checksums.txt") | Where-Object { $_ -match " $([regex]::Escape($asset))$" }
  $expected = ($line -split " ")[0]
  $actual = (Get-FileHash (Join-Path $tmp $asset) -Algorithm SHA256).Hash.ToLower()
  if (-not $expected -or $expected -ne $actual) { throw "checksum mismatch for $asset" }

  Expand-Archive (Join-Path $tmp $asset) -DestinationPath $tmp -Force
  New-Item -ItemType Directory -Path $dir -Force | Out-Null
  Copy-Item (Join-Path $tmp "lss.exe") (Join-Path $dir "lss.exe") -Force
} finally {
  Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue
}

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if (-not (($userPath -split ";") -contains $dir)) {
  [Environment]::SetEnvironmentVariable("Path", (($userPath.TrimEnd(";")) + ";" + $dir).TrimStart(";"), "User")
  $env:Path = "$env:Path;$dir"
  Write-Host "Added $dir to your user PATH (new terminals will see it)."
}
& (Join-Path $dir "lss.exe") version
Write-Host ""
Write-Host "Done. Run 'lss' to open the interface, or 'lss help' for commands."
