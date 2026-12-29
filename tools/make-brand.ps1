# Makes the project's icons again out of the logo shown inside the game (logo\RE-NASCIDO-logo-white.png).
# Use: powershell -ExecutionPolicy Bypass -File tools\make-brand.ps1
# Makes: logo\RE-NASCIDO-icon.png, logo\RE-NASCIDO.ico and the .syso of the program (needs Node).
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$src = "$root\src"
Add-Type -AssemblyName System.Drawing

$logo = New-Object Drawing.Bitmap "$root\logo\RE-NASCIDO-logo-white.png"

# The end of "RE:": the middle of the transparent gap between the colon and the N.
function Get-EndOfRE {
  $m = New-Object Drawing.Bitmap $logo, 598, 160
  try {
    $full = @(for ($x = 0; $x -lt 598; $x++) { $t = $false; for ($y = 0; $y -lt 160; $y += 2) { if ($m.GetPixel($x, $y).A -gt 60) { $t = $true; break } }; $t })
  } finally { $m.Dispose() }
  $gaps = 0; $start = -1
  for ($x = 1; $x -lt 598; $x++) {
    if (-not $full[$x] -and $full[$x - 1]) { $start = $x }
    if ($full[$x] -and -not $full[$x - 1] -and $start -gt 0) { $gaps++; if ($gaps -eq 3) { return [int](($start + $x) / 2 / 598 * $logo.Width) } }
  }
  throw '"RE:" was not found in the logo.'
}
$endRE = Get-EndOfRE

# Black background, like the game's own icon. Up to 32 px the whole logo turns into a blur, so only its "RE:" stays.
function New-Icon([int]$n) {
  $b = New-Object Drawing.Bitmap $n, $n, ([Drawing.Imaging.PixelFormat]::Format32bppArgb)
  $g = [Drawing.Graphics]::FromImage($b)
  $g.Clear([Drawing.Color]::Black)
  $g.InterpolationMode = 'HighQualityBicubic'; $g.PixelOffsetMode = 'HighQuality'; $g.CompositingQuality = 'HighQuality'
  $wide = if ($n -le 32) { $endRE } else { $logo.Width }
  $w = $n * 0.92; $h = $w * $logo.Height / $wide
  if ($h -gt $n * 0.92) { $h = $n * 0.92; $w = $h * $wide / $logo.Height }
  $to = New-Object Drawing.RectangleF (($n - $w) / 2), (($n - $h) / 2), $w, $h
  $from = New-Object Drawing.RectangleF 0, 0, $wide, $logo.Height
  $g.DrawImage($logo, $to, $from, [Drawing.GraphicsUnit]::Pixel)
  $g.Dispose()
  $ms = New-Object IO.MemoryStream
  $b.Save($ms, [Drawing.Imaging.ImageFormat]::Png); $b.Dispose()
  return , $ms.ToArray()
}

[IO.File]::WriteAllBytes("$root\logo\RE-NASCIDO-icon.png", (New-Icon 1024))

$sizes = 16, 24, 32, 48, 64, 128, 256
$png = @{}; foreach ($n in $sizes) { $png[$n] = New-Icon $n }
$ms = New-Object IO.MemoryStream; $w = New-Object IO.BinaryWriter $ms
$w.Write([uint16]0); $w.Write([uint16]1); $w.Write([uint16]$sizes.Count)
$pos = 6 + 16 * $sizes.Count
foreach ($n in $sizes) {
  $w.Write([byte]($n % 256)); $w.Write([byte]($n % 256)); $w.Write([uint16]0); $w.Write([uint16]1); $w.Write([uint16]32)
  $w.Write([uint32]$png[$n].Length); $w.Write([uint32]$pos); $pos += $png[$n].Length
}
foreach ($n in $sizes) { $w.Write([byte[]]$png[$n]) }
$w.Flush(); [IO.File]::WriteAllBytes("$root\logo\RE-NASCIDO.ico", $ms.ToArray())

$logo.Dispose()
& node "$PSScriptRoot\make-icon.js" "$root\logo\RE-NASCIDO.ico" "$src\cmd\re-nascido\icon_windows_amd64.syso"
if ($LASTEXITCODE) { throw 'make-icon.js failed.' }
'Icons made.'
