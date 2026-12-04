# Signs NAME.exe, which "goje package -after-build" has built, with the command in GOJE_SIGN_COMMAND.
# Usage: windows.ps1 DIR PLATFORM NAME. The command runs with the file name as its last argument.
# See specs/installers-m54.md.
param(
  [Parameter(Mandatory = $true)][string]$Dir,
  [Parameter(Mandatory = $true)][string]$Platform,
  [Parameter(Mandatory = $true)][string]$Name
)
$ErrorActionPreference = 'Stop'

if (-not $env:GOJE_SIGN_COMMAND) {
  Write-Output 'Windows signing is off: GOJE_SIGN_COMMAND is not set'
  exit 0
}
$file = Join-Path $Dir "$Name.exe"
# shortcut: the command splits on whitespace, so a program path with spaces needs a wrapper script.
$words = $env:GOJE_SIGN_COMMAND -split '\s+' | Where-Object { $_ }
& $words[0] @($words | Select-Object -Skip 1) $file
if ($LASTEXITCODE -ne 0) {
  throw "GOJE_SIGN_COMMAND failed with exit code $LASTEXITCODE"
}
