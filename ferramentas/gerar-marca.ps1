# Refaz os ícones do projeto a partir da logo que aparece dentro do jogo (logo\RE-NASCIDO-logo-branca.png).
# Uso: powershell -ExecutionPolicy Bypass -File ferramentas\gerar-marca.ps1
# Gera: logo\RE-NASCIDO-icone.png, logo\RE-NASCIDO.ico, o ícone da aba em page.html e o .syso do servidor (precisa do Node).
$ErrorActionPreference = 'Stop'
$raiz = Split-Path $PSScriptRoot
$srv = "$raiz\terceiros\reverse-offline"
Add-Type -AssemblyName System.Drawing

$logo = New-Object Drawing.Bitmap "$raiz\logo\RE-NASCIDO-logo-branca.png"

# Fim do "RE:": o ponto do meio do vão transparente entre os dois-pontos e o N.
function Get-FimDoRE {
  $m = New-Object Drawing.Bitmap $logo, 598, 160
  try {
    $cheia = @(for ($x = 0; $x -lt 598; $x++) { $t = $false; for ($y = 0; $y -lt 160; $y += 2) { if ($m.GetPixel($x, $y).A -gt 60) { $t = $true; break } }; $t })
  } finally { $m.Dispose() }
  $vaos = 0; $ini = -1
  for ($x = 1; $x -lt 598; $x++) {
    if (-not $cheia[$x] -and $cheia[$x - 1]) { $ini = $x }
    if ($cheia[$x] -and -not $cheia[$x - 1] -and $ini -gt 0) { $vaos++; if ($vaos -eq 3) { return [int](($ini + $x) / 2 / 598 * $logo.Width) } }
  }
  throw 'Não achei o "RE:" na logo.'
}
$fimRE = Get-FimDoRE

# Fundo preto, como o ícone original do jogo. Até 32 px a logo inteira vira um borrão, então fica só o "RE:" dela.
function New-Icone([int]$n) {
  $b = New-Object Drawing.Bitmap $n, $n, ([Drawing.Imaging.PixelFormat]::Format32bppArgb)
  $g = [Drawing.Graphics]::FromImage($b)
  $g.Clear([Drawing.Color]::Black)
  $g.InterpolationMode = 'HighQualityBicubic'; $g.PixelOffsetMode = 'HighQuality'; $g.CompositingQuality = 'HighQuality'
  $larg = if ($n -le 32) { $fimRE } else { $logo.Width }
  $w = $n * 0.92; $h = $w * $logo.Height / $larg
  if ($h -gt $n * 0.92) { $h = $n * 0.92; $w = $h * $larg / $logo.Height }
  $para = New-Object Drawing.RectangleF (($n - $w) / 2), (($n - $h) / 2), $w, $h
  $de = New-Object Drawing.RectangleF 0, 0, $larg, $logo.Height
  $g.DrawImage($logo, $para, $de, [Drawing.GraphicsUnit]::Pixel)
  $g.Dispose()
  $ms = New-Object IO.MemoryStream
  $b.Save($ms, [Drawing.Imaging.ImageFormat]::Png); $b.Dispose()
  return , $ms.ToArray()
}

[IO.File]::WriteAllBytes("$raiz\logo\RE-NASCIDO-icone.png", (New-Icone 1024))

$tam = 16, 24, 32, 48, 64, 128, 256
$png = @{}; foreach ($n in $tam) { $png[$n] = New-Icone $n }
$ms = New-Object IO.MemoryStream; $w = New-Object IO.BinaryWriter $ms
$w.Write([uint16]0); $w.Write([uint16]1); $w.Write([uint16]$tam.Count)
$pos = 6 + 16 * $tam.Count
foreach ($n in $tam) {
  $w.Write([byte]($n % 256)); $w.Write([byte]($n % 256)); $w.Write([uint16]0); $w.Write([uint16]1); $w.Write([uint16]32)
  $w.Write([uint32]$png[$n].Length); $w.Write([uint32]$pos); $pos += $png[$n].Length
}
foreach ($n in $tam) { $w.Write([byte[]]$png[$n]) }
$w.Flush(); [IO.File]::WriteAllBytes("$raiz\logo\RE-NASCIDO.ico", $ms.ToArray())

# ícone da aba do painel: 32 px, o tamanho em que os navegadores mostram
$pag = "$srv\internal\panel\page.html"; $t = [IO.File]::ReadAllText($pag)
$re = New-Object Text.RegularExpressions.Regex '(<link rel="icon" href="data:image/png;base64,)[^"]*(")'
if ($re.Matches($t).Count -ne 1) { throw 'Não achei o ícone da aba em page.html.' }
$b64 = [Convert]::ToBase64String($png[32])
[IO.File]::WriteAllText($pag, $re.Replace($t, ('${1}' + $b64 + '${2}')), (New-Object Text.UTF8Encoding $false))

$logo.Dispose()
& node "$PSScriptRoot\gerar-icone.js" "$raiz\logo\RE-NASCIDO.ico" "$srv\cmd\reverse-offline\icone_windows_amd64.syso"
if ($LASTEXITCODE) { throw 'O gerar-icone.js falhou.' }
'Ícones refeitos.'
