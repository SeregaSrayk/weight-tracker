Add-Type -AssemblyName System.Drawing

function Draw-Logo([int]$size) {
    $bmp = New-Object System.Drawing.Bitmap($size, $size, [System.Drawing.Imaging.PixelFormat]::Format32bppArgb)
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::AntiAlias
    $g.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
    $g.PixelOffsetMode = [System.Drawing.Drawing2D.PixelOffsetMode]::HighQuality

    # Rounded square background with gradient
    $rect = New-Object System.Drawing.Rectangle(0, 0, $size, $size)
    $brush = New-Object System.Drawing.Drawing2D.LinearGradientBrush(
        $rect,
        [System.Drawing.Color]::FromArgb(255, 79, 70, 229),
        [System.Drawing.Color]::FromArgb(255, 124, 58, 237),
        45.0
    )

    $r = [int]($size * 0.22)
    if ($r -lt 2) { $r = 2 }
    $path = New-Object System.Drawing.Drawing2D.GraphicsPath
    $path.AddArc(0, 0, $r * 2, $r * 2, 180, 90)
    $path.AddArc($size - $r * 2, 0, $r * 2, $r * 2, 270, 90)
    $path.AddArc($size - $r * 2, $size - $r * 2, $r * 2, $r * 2, 0, 90)
    $path.AddArc(0, $size - $r * 2, $r * 2, $r * 2, 90, 90)
    $path.CloseFigure()
    $g.FillPath($brush, $path)

    # Subtle inner highlight
    $highlight = New-Object System.Drawing.Drawing2D.LinearGradientBrush(
        $rect,
        [System.Drawing.Color]::FromArgb(40, 255, 255, 255),
        [System.Drawing.Color]::FromArgb(0, 255, 255, 255),
        90.0
    )
    $g.FillPath($highlight, $path)

    # Chart line going down (4 points)
    $lineW = [single]([math]::Max(1.2, $size * 0.085))
    $pen = New-Object System.Drawing.Pen([System.Drawing.Color]::White, $lineW)
    $pen.StartCap = [System.Drawing.Drawing2D.LineCap]::Round
    $pen.EndCap = [System.Drawing.Drawing2D.LineCap]::Round
    $pen.LineJoin = [System.Drawing.Drawing2D.LineJoin]::Round

    $pts = New-Object 'System.Drawing.PointF[]' 4
    $pts[0] = New-Object System.Drawing.PointF([single]($size * 0.22), [single]($size * 0.30))
    $pts[1] = New-Object System.Drawing.PointF([single]($size * 0.44), [single]($size * 0.55))
    $pts[2] = New-Object System.Drawing.PointF([single]($size * 0.62), [single]($size * 0.45))
    $pts[3] = New-Object System.Drawing.PointF([single]($size * 0.82), [single]($size * 0.78))
    $g.DrawLines($pen, $pts)

    # Dots at vertices (slightly larger at the last to emphasize "destination")
    $dotR = $size * 0.075
    $whiteBrush = [System.Drawing.Brushes]::White
    foreach ($p in $pts) {
        $g.FillEllipse($whiteBrush, [single]($p.X - $dotR), [single]($p.Y - $dotR), [single]($dotR * 2), [single]($dotR * 2))
    }
    # Highlight final point
    $finalR = $size * 0.11
    $g.FillEllipse($whiteBrush, [single]($pts[3].X - $finalR), [single]($pts[3].Y - $finalR), [single]($finalR * 2), [single]($finalR * 2))
    # Inner accent ring
    $innerR = $size * 0.055
    $accent = New-Object System.Drawing.SolidBrush([System.Drawing.Color]::FromArgb(255, 79, 70, 229))
    $g.FillEllipse($accent, [single]($pts[3].X - $innerR), [single]($pts[3].Y - $innerR), [single]($innerR * 2), [single]($innerR * 2))

    $g.Dispose()
    $brush.Dispose()
    $highlight.Dispose()
    $pen.Dispose()
    $accent.Dispose()
    return $bmp
}

$sizes = @(256, 64, 48, 32, 16)
$entries = @()
foreach ($s in $sizes) {
    $bmp = Draw-Logo $s
    $ms = New-Object System.IO.MemoryStream
    $bmp.Save($ms, [System.Drawing.Imaging.ImageFormat]::Png)
    $bytes = $ms.ToArray()
    $entries += [pscustomobject]@{ Size = $s; Bytes = $bytes }
    $bmp.Dispose()
    $ms.Close()
}

$icoPath = Join-Path $PSScriptRoot 'icon.ico'
$out = New-Object System.IO.FileStream($icoPath, [System.IO.FileMode]::Create)
$bw = New-Object System.IO.BinaryWriter($out)
$bw.Write([uint16]0)
$bw.Write([uint16]1)
$bw.Write([uint16]$entries.Count)

$offset = 6 + 16 * $entries.Count
foreach ($e in $entries) {
    $w = if ($e.Size -ge 256) { [byte]0 } else { [byte]$e.Size }
    $h = if ($e.Size -ge 256) { [byte]0 } else { [byte]$e.Size }
    $bw.Write($w)
    $bw.Write($h)
    $bw.Write([byte]0)
    $bw.Write([byte]0)
    $bw.Write([uint16]1)
    $bw.Write([uint16]32)
    $bw.Write([uint32]$e.Bytes.Length)
    $bw.Write([uint32]$offset)
    $offset += $e.Bytes.Length
}

foreach ($e in $entries) {
    $bw.Write($e.Bytes)
}

$bw.Close()
$out.Close()
Write-Output ("saved " + $icoPath + " (" + (Get-Item $icoPath).Length + " bytes)")
