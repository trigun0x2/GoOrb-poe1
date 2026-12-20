# Repack the source PNG for Windows. Normal Go builds use the checked-in .syso.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$root = Join-Path (Split-Path -Parent $PSScriptRoot) 'internal\desktop'
$assets = Join-Path $root 'assets'
$source = [Drawing.Image]::FromFile((Join-Path $assets 'goorb.png'))
$sizes = 16, 20, 24, 28, 32, 40, 48, 64, 96, 128, 256
$ico = [IO.MemoryStream]::new()
$writer = [IO.BinaryWriter]::new($ico)
try {
    # ICONDIR followed by one 16-byte ICONDIRENTRY per PNG frame.
    $writer.Write([uint16]0)
    $writer.Write([uint16]1)
    $writer.Write([uint16]$sizes.Count)
    $offset = 6 + 16 * $sizes.Count
    foreach ($size in $sizes) {
        $frame = [Drawing.Bitmap]::new($size, $size)
        $graphics = [Drawing.Graphics]::FromImage($frame)
        try {
            $graphics.InterpolationMode = 'HighQualityBicubic'
            $graphics.PixelOffsetMode = 'HighQuality'
            $graphics.DrawImage($source, 0, 0, $size, $size)
            $entry = $ico.Position
            $ico.Position = $offset
            $frame.Save($ico, [Drawing.Imaging.ImageFormat]::Png)
            $end = $ico.Position
            $ico.Position = $entry
            $writer.Write([byte]($size % 256))
            $writer.Write([byte]($size % 256))
            $writer.Write([uint16]0)
            $writer.Write([uint16]1)
            $writer.Write([uint16]32)
            $writer.Write([uint32]($end - $offset))
            $writer.Write([uint32]$offset)
            $offset = $end
        } finally {
            $graphics.Dispose()
            $frame.Dispose()
        }
    }
    [IO.File]::WriteAllBytes((Join-Path $assets 'goorb.ico'), $ico.ToArray())
} finally {
    $writer.Dispose()
    $source.Dispose()
}

Push-Location $root
try {
    go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico assets/goorb.ico -o icon_windows_amd64.syso
    if ($LASTEXITCODE) { throw 'rsrc failed' }
} finally {
    Pop-Location
}
