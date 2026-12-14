# Install ia on native Windows (PowerShell 5.1+ or 7):
#   irm https://raw.githubusercontent.com/Jathin-24/install-anything/main/scripts/install.ps1 | iex
#
# Optional environment variables: IA_VERSION, IA_REPO, IA_BIN_DIR, IA_BASE_URL, IA_NO_PATH
# IA_NO_PATH=1 skips the PATH change (used by tests).
$ErrorActionPreference = "Stop"
# PowerShell 5.1's progress bar makes downloads very slow. Turn it off.
$ProgressPreference = "SilentlyContinue"

$repo    = if ($env:IA_REPO)    { $env:IA_REPO }    else { "Jathin-24/install-anything" }
$version = if ($env:IA_VERSION) { $env:IA_VERSION } else { "latest" }
$binDir  = if ($env:IA_BIN_DIR) { $env:IA_BIN_DIR } else { Join-Path $env:LOCALAPPDATA "ia\bin" }

$arch = switch ($env:PROCESSOR_ARCHITECTURE) {
  "AMD64" { "amd64" }
  "ARM64" { "arm64" }
  default { throw "Unsupported CPU: $($env:PROCESSOR_ARCHITECTURE)" }
}
if ($env:IA_BASE_URL) { $base = $env:IA_BASE_URL }
elseif ($version -eq "latest") { $base = "https://github.com/$repo/releases/latest/download" }
else { $base = "https://github.com/$repo/releases/download/$version" }

$asset = "ia_windows_$arch.exe"
$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("ia-install-" + [guid]::NewGuid())
New-Item -ItemType Directory -Force -Path $tmp | Out-Null
try {
  Write-Host "Downloading $asset ($version) ..."
  Invoke-WebRequest "$base/$asset" -OutFile (Join-Path $tmp $asset) -UseBasicParsing
  Invoke-WebRequest "$base/checksums.txt" -OutFile (Join-Path $tmp "checksums.txt") -UseBasicParsing

  $line = Get-Content (Join-Path $tmp "checksums.txt") | Where-Object { ($_ -split "\s+")[1] -eq $asset -or ($_ -split "\s+")[1] -eq "*$asset" } | Select-Object -First 1
  if (-not $line) { throw "No checksum listed for $asset; refusing to install." }
  $expected = ($line -split "\s+")[0].ToLower()
  $actual = (Get-FileHash (Join-Path $tmp $asset) -Algorithm SHA256).Hash.ToLower()
  if ($expected -ne $actual) { throw "Checksum mismatch (expected $expected, got $actual). Nothing was installed." }

  New-Item -ItemType Directory -Force -Path $binDir | Out-Null
  Move-Item -Force (Join-Path $tmp $asset) (Join-Path $binDir "ia.exe")
  # Windows may show a SmartScreen or antivirus warning for a new program.
  # The checksum above already proved this is the real file, so clear the
  # downloaded-from-internet flag. If a warning still appears, check that
  # it says ia.exe from this installer, then choose "Run anyway".
  try { Unblock-File (Join-Path $binDir "ia.exe") -ErrorAction Stop } catch { }
  Write-Host "Installed: $(Join-Path $binDir 'ia.exe')"

  $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
  if ($env:IA_NO_PATH -eq "1") {
    Write-Host "IA_NO_PATH=1: PATH left unchanged. Add $binDir to PATH yourself if you need it."
  } elseif (($userPath -split ";") -notcontains $binDir) {
    if ([string]::IsNullOrWhiteSpace($userPath)) { $newPath = $binDir } else { $newPath = "$userPath;$binDir" }
    [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
    Write-Host "Added $binDir to your user PATH. Open a NEW terminal to use 'ia'."
    Write-Host 'Or refresh this window now:  $env:Path = [Environment]::GetEnvironmentVariable("Path","User") + ";" + [Environment]::GetEnvironmentVariable("Path","Machine")'
  }
  & (Join-Path $binDir "ia.exe") version
  Write-Host "Try:  ia search   |   ia install git   |   ia upgrade --self"
}
finally { Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue }
