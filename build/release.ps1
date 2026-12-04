# Builds the release artifacts into dist\:
#   ScreenOps-<version>-windows-amd64.zip        portable: ScreenOps.exe + screenops-cli.exe
#   ScreenOps-<version>-windows-amd64-setup.exe  per-user installer (no admin)
#   SHA256SUMS.txt
#
# The version comes from the tag on HEAD (vX.Y.Z or vX.Y.Z-suffix). -Version
# overrides it for a test build; the binaries then report that version too.
# Needs Go, npm, wails3 and NSIS (makensis). Nothing is downloaded: the WebView2
# bootstrapper comes from wails3.
#
#   wails3 task release
#   wails3 task release VERSION=v1.0.0-test
[CmdletBinding()]
param(
    [string]$Version = "",
    [switch]$AllowDirty
)
$ErrorActionPreference = "Stop"
Set-StrictMode -Version Latest

$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

function Invoke-Checked([string]$what, [scriptblock]$cmd) {
    & $cmd
    if ($LASTEXITCODE -ne 0) { throw "$what failed (exit $LASTEXITCODE)" }
}

if (-not $Version) {
    $Version = (git describe --tags --exact-match HEAD 2>$null)
    if (-not $Version) { throw "HEAD has no tag. Tag it (vX.Y.Z) or pass -Version for a test build." }
}
if ($Version -notmatch '^v(\d+\.\d+\.\d+)(-[0-9A-Za-z.]+)?$') {
    throw "Version '$Version' is not vX.Y.Z or vX.Y.Z-suffix."
}
$numeric = $Matches[1]          # Windows version resources take numbers only
$plain = $Version.Substring(1)  # file names: 1.0.0, 1.0.0-rc.1

if (-not $AllowDirty -and (git status --porcelain)) {
    throw "The working tree has uncommitted changes. Commit them or pass -AllowDirty."
}
foreach ($tool in "go", "npm", "wails3") {
    if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) { throw "$tool is not on PATH." }
}
# The NSIS installer does not add itself to PATH; look in its default folder too.
$makensis = Get-Command makensis -ErrorAction SilentlyContinue
if ($makensis) { $makensis = $makensis.Source }
else {
    $candidate = Join-Path ${env:ProgramFiles(x86)} "NSIS\makensis.exe"
    if (Test-Path $candidate) { $makensis = $candidate }
    else { throw "makensis is not on PATH or in $candidate. Install NSIS: winget install --id NSIS.NSIS -e" }
}

$dist = Join-Path $root "dist"
if (Test-Path $dist) { Remove-Item -Recurse -Force $dist }
New-Item -ItemType Directory $dist | Out-Null

# The exe version resource is generated from build\windows\info.json; give it
# this version for the build and put the file back afterwards.
$infoPath = Join-Path $root "build\windows\info.json"
$infoOriginal = [IO.File]::ReadAllText($infoPath)
try {
    $info = $infoOriginal | ConvertFrom-Json
    $info.fixed.file_version = $numeric
    $info.fixed.product_version = $numeric
    $info.info.'0409'.FileVersion = $numeric
    $info.info.'0409'.ProductVersion = $plain
    [IO.File]::WriteAllText($infoPath, ($info | ConvertTo-Json -Depth 5))

    Invoke-Checked "build" { wails3 task build "GIT_DESCRIBE=$Version" }
}
finally {
    [IO.File]::WriteAllText($infoPath, $infoOriginal)
}

$app = Join-Path $root "bin\screenops.exe"
$cli = Join-Path $root "bin\screenops-cli.exe"
$reported = (& $cli version | Select-Object -First 1)
if ($reported -notlike "screenops-cli $Version *") { throw "The CLI reports '$reported', expected $Version." }

# Portable zip.
$stage = Join-Path $dist "stage"
New-Item -ItemType Directory $stage | Out-Null
Copy-Item $app (Join-Path $stage "ScreenOps.exe")
Copy-Item $cli (Join-Path $stage "screenops-cli.exe")
Copy-Item (Join-Path $root "LICENSE") (Join-Path $stage "LICENSE.txt")
$zip = Join-Path $dist "ScreenOps-$plain-windows-amd64.zip"
Compress-Archive -Path (Join-Path $stage "*") -DestinationPath $zip
Remove-Item -Recurse -Force $stage

# Installer (per user, no admin).
$nsis = Join-Path $root "build\windows\nsis"
Invoke-Checked "webview2 bootstrapper" { wails3 generate webview2bootstrapper -dir $nsis }
Push-Location $nsis
try {
    Invoke-Checked "makensis" {
        & $makensis -V2 "-DWAILS_INSTALL_SCOPE=user" "-DREQUEST_EXECUTION_LEVEL=user" "-DINFO_PRODUCTVERSION=$numeric" `
            "-DARG_WAILS_AMD64_BINARY=$app" "-DARG_CLI_BINARY=$cli" project.nsi
    }
}
finally { Pop-Location }
Move-Item (Join-Path $root "bin\ScreenOps-amd64-installer.exe") (Join-Path $dist "ScreenOps-$plain-windows-amd64-setup.exe")

# Checksums (sha256sum format).
$sums = Get-ChildItem $dist -File | Sort-Object Name | ForEach-Object {
    "{0}  {1}" -f (Get-FileHash -Algorithm SHA256 $_.FullName).Hash.ToLower(), $_.Name
}
[IO.File]::WriteAllText((Join-Path $dist "SHA256SUMS.txt"), ($sums -join "`n") + "`n")

Get-ChildItem $dist | Format-Table Name, Length
