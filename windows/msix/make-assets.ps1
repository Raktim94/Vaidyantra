param([Parameter(Mandatory)][string]$OutDir, [Parameter(Mandatory)][string]$IconPath)
# Generates every Store/tile asset from one original mark (a teal rounded square with a white cross
# and a small pulse line). No third-party or trademarked artwork.
Add-Type -AssemblyName System.Drawing
$teal = [Drawing.Color]::FromArgb(0x0f, 0x76, 0x6e)
$paper = [Drawing.Color]::FromArgb(0xf7, 0xf6, 0xf3)

function New-Mark([int]$w, [int]$h, [bool]$wide, [Drawing.Color]$bg) {
  $bmp = New-Object Drawing.Bitmap $w, $h
  $g = [Drawing.Graphics]::FromImage($bmp)
  $g.SmoothingMode = 'AntiAlias'; $g.Clear($bg)
  $s = [Math]::Min($w, $h) * 0.62
  $x = ($w - $s) / 2; $y = ($h - $s) / 2
  $r = $s * 0.22
  $path = New-Object Drawing.Drawing2D.GraphicsPath
  $path.AddArc($x, $y, $r * 2, $r * 2, 180, 90); $path.AddArc($x + $s - $r * 2, $y, $r * 2, $r * 2, 270, 90)
  $path.AddArc($x + $s - $r * 2, $y + $s - $r * 2, $r * 2, $r * 2, 0, 90); $path.AddArc($x, $y + $s - $r * 2, $r * 2, $r * 2, 90, 90); $path.CloseFigure()
  $g.FillPath((New-Object Drawing.SolidBrush $teal), $path)
  $pen = New-Object Drawing.Pen ([Drawing.Color]::White), ([float]($s * 0.11))
  $pen.StartCap = 'Round'; $pen.EndCap = 'Round'; $pen.LineJoin = 'Round'
  $cx = $x + $s / 2; $cy = $y + $s / 2; $a = $s * 0.22
  $g.DrawLine($pen, $cx, $cy - $a, $cx, $cy + $a); $g.DrawLine($pen, $cx - $a, $cy, $cx + $a, $cy)
  $g.Dispose(); return $bmp
}
function Save($bmp, $name) { $bmp.Save((Join-Path $OutDir $name), [Drawing.Imaging.ImageFormat]::Png); $bmp.Dispose() }

$clear = [Drawing.Color]::Transparent
foreach ($sc in 100, 125, 150, 200, 400) {
  $f = $sc / 100.0
  Save (New-Mark ([int](44 * $f)) ([int](44 * $f)) $false $clear) "Square44x44Logo.scale-$sc.png"
  Save (New-Mark ([int](150 * $f)) ([int](150 * $f)) $false $clear) "Square150x150Logo.scale-$sc.png"
}
Save (New-Mark 44 44 $false $clear) 'Square44x44Logo.png'
Save (New-Mark 44 44 $false $clear) 'Square44x44Logo.targetsize-44.png'
Save (New-Mark 44 44 $false $clear) 'Square44x44Logo.altform-unplated_targetsize-44.png'
foreach ($t in 16, 24, 32, 48, 256) { Save (New-Mark $t $t $false $clear) "Square44x44Logo.targetsize-$t.png" }
Save (New-Mark 71 71 $false $clear) 'Square71x71Logo.png'
Save (New-Mark 150 150 $false $clear) 'Square150x150Logo.png'
Save (New-Mark 310 310 $false $clear) 'Square310x310Logo.png'
Save (New-Mark 310 150 $true $clear) 'Wide310x150Logo.png'
Save (New-Mark 50 50 $false $clear) 'StoreLogo.png'
Save (New-Mark 620 300 $true $paper) 'SplashScreen.png'

# app.ico (PNG-compressed 256px icon, valid for Vista+ and the MSIX shell)
$png = New-Mark 256 256 $false $clear
$ms = New-Object IO.MemoryStream; $png.Save($ms, [Drawing.Imaging.ImageFormat]::Png); $bytes = $ms.ToArray(); $png.Dispose()
$fs = [IO.File]::Create($IconPath); $bw = New-Object IO.BinaryWriter $fs
$bw.Write([uint16]0); $bw.Write([uint16]1); $bw.Write([uint16]1)
$bw.Write([byte]0); $bw.Write([byte]0); $bw.Write([byte]0); $bw.Write([byte]0); $bw.Write([uint16]1); $bw.Write([uint16]32)
$bw.Write([uint32]$bytes.Length); $bw.Write([uint32]22); $bw.Write($bytes); $bw.Close(); $fs.Close()
Write-Host "assets written to $OutDir"
