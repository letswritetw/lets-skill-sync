# Build lss.msi with the WiX Toolset (runs on Windows).
# Usage: packaging/windows/build-msi.ps1 -Version v1.2.3 -Exe path\to\lss.exe -Arch x64 -Out dist\lss_windows_amd64.msi
param(
  [Parameter(Mandatory)] [string]$Version,
  [Parameter(Mandatory)] [string]$Exe,
  [ValidateSet("x64", "arm64")] [string]$Arch = "x64",
  [Parameter(Mandatory)] [string]$Out
)
$ErrorActionPreference = "Stop"
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$v = $Version.TrimStart("v")
if ($v -notmatch '^\d+\.\d+\.\d+$') { $v = "0.0.0" }

if (-not (Get-Command wix -ErrorAction SilentlyContinue)) {
  dotnet tool install --global wix --version 5.0.2
  $env:PATH += ";$env:USERPROFILE\.dotnet\tools"
}
wix extension add -g WixToolset.UI.wixext/5.0.2
wix extension add -g WixToolset.Util.wixext/5.0.2

# The wizard shows the MIT license; WiX wants it as RTF.
$license = Join-Path ([IO.Path]::GetTempPath()) "lss-license.rtf"
$text = (Get-Content (Join-Path $here "..\..\LICENSE") -Raw) -replace '\\', '\\' -replace '\{', '\{' -replace '\}', '\}' -replace "`r?`n", "\par`n"
Set-Content -Path $license -Value "{\rtf1\ansi\deff0{\fonttbl{\f0 Segoe UI;}}\fs18 $text}" -Encoding ascii

New-Item -ItemType Directory -Force -Path (Split-Path -Parent $Out) | Out-Null
wix build (Join-Path $here "lss.wxs") -arch $Arch -o $Out `
  -d "Version=$v" -d "Exe=$((Resolve-Path $Exe).Path)" -d "License=$license" `
  -d "Icons=$((Resolve-Path (Join-Path $here "..\icons")).Path)" `
  -ext WixToolset.UI.wixext -ext WixToolset.Util.wixext
if ($LASTEXITCODE -ne 0) { throw "wix build failed" }
Write-Host "built $Out"
