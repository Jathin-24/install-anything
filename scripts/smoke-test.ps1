# Smoke test for ia on native Windows (PowerShell).
#   .\scripts\smoke-test.ps1          safe checks only
#   .\scripts\smoke-test.ps1 -Real    ALSO installs/upgrades/removes 'jq' (needs winget or scoop)
param([switch]$Real, [string]$Tool = $env:IA_SMOKE_TOOL)
# CI passes a tool that is not on the runner image, so the real test
# proves a real install instead of a skip.
if (-not $Tool) { $Tool = "jq" }
$ErrorActionPreference = "Continue"
Set-Location (Join-Path $PSScriptRoot "..")

$bin = if ($env:IA_BIN) { $env:IA_BIN } else { ".\bin\ia.exe" }
if (-not $env:IA_BIN) {
  Write-Host "building $bin ..."
  New-Item -ItemType Directory -Force -Path (Split-Path $bin) | Out-Null
  $env:CGO_ENABLED = "0"
  go build -o $bin .\cmd\ia
  if ($LASTEXITCODE -ne 0) { exit 1 }
}
$env:IA_HOME = Join-Path ([System.IO.Path]::GetTempPath()) ("ia-smoke-" + [guid]::NewGuid())
New-Item -ItemType Directory -Force -Path $env:IA_HOME | Out-Null

$script:pass = 0; $script:fail = 0
function Check($desc, $want, [scriptblock]$cmd, $wantCode = 0) {
  $out = (& $cmd 2>&1 | Out-String)
  $code = $LASTEXITCODE
  if ($code -eq $wantCode -and ($out -like "*$want*")) { Write-Host "  PASS  $desc"; $script:pass++ }
  else { Write-Host "  FAIL  $desc (exit $code, wanted $wantCode; expected '$want')"; Write-Host $out; $script:fail++ }
}

Write-Host "== ia smoke test ($bin) =="
Check "version prints a version"     "ia "          { & $bin version }
Check "help lists install"           "install"      { & $bin help }
Check "search finds git"             "git"          { & $bin search git }
Check "info shows install methods"   "Installs via" { & $bin info node }
Check "scan --json is JSON"          '"os"'         { & $bin scan --json }
Check "list starts empty"            "No tools"     { & $bin list }
Check "presets validate example"     "[ok]"         { & $bin presets validate examples\presets\bat.json }
Check "unknown command exits 2"      ""             { & $bin nonsense } 2
Check "install with no args exits 2" ""             { & $bin install } 2
Check "unknown preset exits 1"       ""             { & $bin install definitely-not-a-preset --yes } 1
Check "dry-run shows a plan or skip" ""             { & $bin install git --dry-run }

if ($Real) {
  Write-Host "== real install/upgrade/uninstall of $Tool =="
  Check "install $Tool"              ""                  { & $bin install $Tool --yes }
  Check "list shows $Tool"           $Tool               { & $bin list }
  Check "install again is a no-op"   "already installed" { & $bin install $Tool --yes }
  Check "upgrade $Tool"              ""                  { & $bin upgrade $Tool --yes }
  Check "uninstall $Tool"            ""                  { & $bin uninstall $Tool --yes }
}
Remove-Item -Recurse -Force $env:IA_HOME -ErrorAction SilentlyContinue
Write-Host "== $script:pass passed, $script:fail failed =="
if ($script:fail -gt 0) { exit 1 }
