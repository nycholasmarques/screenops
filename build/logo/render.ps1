# Renders the logo SVGs in this folder to the files the build uses:
#   build\appicon.png           1024 px app icon (mark.svg)
#   build\windows\icon.ico      exe, window, taskbar and notification-area icon
#   build\logo\logo-dark.png    README logo for dark backgrounds
#   build\logo\logo-light.png   README logo for light backgrounds
#
# The .ico gets hand-drawn small sizes: 16 px from mark-16.svg, 20-32 px from
# mark-32.svg, larger sizes from mark.svg. Run it after editing an SVG:
#   powershell -NoProfile -ExecutionPolicy Bypass -File build\logo\render.ps1
# Rendering uses Microsoft Edge in headless mode (installed with Windows 11);
# the logo text needs the Segoe UI Variable font (also part of Windows 11).
$ErrorActionPreference = "Stop"
Set-StrictMode -Version Latest

$logo = $PSScriptRoot
$build = Split-Path -Parent $logo
$edge = Join-Path ${env:ProgramFiles(x86)} "Microsoft\Edge\Application\msedge.exe"
if (-not (Test-Path $edge)) { throw "Microsoft Edge not found at $edge." }

$work = Join-Path ([IO.Path]::GetTempPath()) ("screenops-logo-" + [guid]::NewGuid())
New-Item -ItemType Directory $work | Out-Null

# Renders an SVG at width x height px with a transparent background.
function Export-Png([string]$svg, [int]$width, [int]$height, [string]$out) {
    $src = ([Uri](Join-Path $logo $svg)).AbsoluteUri
    $page = Join-Path $work "page.html"
    [IO.File]::WriteAllText($page, "<!DOCTYPE html><html><body style='margin:0;background:transparent'>" +
        "<img src='$src' width='$width' height='$height' style='display:block'></body></html>")
    if (Test-Path $out) { Remove-Item $out }
    $p = Start-Process $edge -Wait -PassThru -WindowStyle Hidden -ArgumentList @(
        "--headless", "--disable-gpu", "--hide-scrollbars", "--force-device-scale-factor=1",
        "--default-background-color=00000000", "--user-data-dir=$work\edge",
        "--window-size=$width,$height", "--screenshot=$out", ([Uri]$page).AbsoluteUri)
    if ($p.ExitCode -ne 0 -or -not (Test-Path $out)) { throw "Rendering $svg at ${width}x$height failed (exit $($p.ExitCode))." }
}

try {
    Export-Png "mark.svg" 1024 1024 (Join-Path $build "appicon.png")
    Export-Png "logo-dark.svg" 960 600 (Join-Path $logo "logo-dark.png")
    Export-Png "logo-light.svg" 960 600 (Join-Path $logo "logo-light.png")

    # ICO with PNG-compressed images (supported since Windows Vista):
    # ICONDIR (6 bytes), one ICONDIRENTRY (16 bytes) per image, then the images.
    # https://learn.microsoft.com/en-us/previous-versions/ms997538(v=msdn.10)
    $sizes = @(16, 20, 24, 32, 40, 48, 64, 128, 256)
    $images = foreach ($size in $sizes) {
        $svg = if ($size -le 16) { "mark-16.svg" } elseif ($size -le 32) { "mark-32.svg" } else { "mark.svg" }
        $png = Join-Path $work "icon-$size.png"
        Export-Png $svg $size $size $png
        , [IO.File]::ReadAllBytes($png)
    }
    $ms = New-Object IO.MemoryStream
    $w = New-Object IO.BinaryWriter($ms)
    $w.Write([uint16]0); $w.Write([uint16]1); $w.Write([uint16]$sizes.Count)
    $offset = 6 + 16 * $sizes.Count
    $i = 0
    foreach ($size in $sizes) {
        $dim = if ($size -ge 256) { 0 } else { $size }   # 0 means 256
        $w.Write([byte]$dim); $w.Write([byte]$dim); $w.Write([byte]0); $w.Write([byte]0)
        $w.Write([uint16]1); $w.Write([uint16]32)
        $w.Write([uint32]$images[$i].Length); $w.Write([uint32]$offset)
        $offset += $images[$i].Length
        $i++
    }
    foreach ($img in $images) { $w.Write($img) }
    $w.Flush()
    [IO.File]::WriteAllBytes((Join-Path $build "windows\icon.ico"), $ms.ToArray())
}
finally {
    Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
}
Get-Item (Join-Path $build "appicon.png"), (Join-Path $build "windows\icon.ico"), (Join-Path $logo "logo-*.png") |
    Format-Table Name, Length
