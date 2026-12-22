# Monta o "Instalar Mod RE-NASCIDO.exe" (só jogar) e o "Hospedar RE-NASCIDO.exe" (leva o servidor) com o compilador que já vem no Windows. Nada é baixado.
param([string]$Programa)   # o servidor a levar; sem nada, usa o RE-Nascido.exe da pasta do código
$ErrorActionPreference = 'Stop'
$aqui = $PSScriptRoot; $pasta = Split-Path $aqui
$tmp = Join-Path $env:TEMP 're-nascido-montar'; New-Item -ItemType Directory -Force $tmp | Out-Null
Add-Type -AssemblyName System.Drawing
# logo menor, para não pesar
$g = [Drawing.Image]::FromFile("$pasta\..\logo\RE-NASCIDO-logo-branca.png")
$b = New-Object Drawing.Bitmap 1100, ([int](1100 * $g.Height / $g.Width))
$d = [Drawing.Graphics]::FromImage($b); $d.InterpolationMode = 'HighQualityBicubic'; $d.PixelOffsetMode = 'HighQuality'
$d.DrawImage($g, 0, 0, $b.Width, $b.Height); $b.Save("$tmp\logo.png"); $d.Dispose(); $b.Dispose(); $g.Dispose()
# visual do jogo e programa do servidor, compactados
$srv = "$pasta\..\terceiros\reverse-offline"; if (-not $Programa) { $Programa = "$srv\RE-Nascido.exe" }
foreach ($x in @(@("$pasta\logo.pak", 'visual.gz'), @($Programa, 'servidor.gz'))) {
  $de = [IO.File]::OpenRead($x[0]); $para = [IO.File]::Create("$tmp\" + $x[1])
  $z = New-Object IO.Compression.GZipStream $para, ([IO.Compression.CompressionLevel]::Optimal)
  $de.CopyTo($z); $z.Dispose(); $para.Dispose(); $de.Dispose()
}
$comum = @('/nologo', '/target:winexe', '/platform:anycpu', '/optimize+', '/utf8output', '/codepage:65001', '/warnaserror+',
  "/win32icon:$pasta\..\logo\RE-NASCIDO.ico", "/win32manifest:$aqui\programa.manifest",
  "/resource:$tmp\visual.gz,visual.gz", "/resource:$tmp\logo.png,logo.png", "/resource:$pasta\..\logo\RE-NASCIDO.ico,icone.ico",
  '/r:System.dll', '/r:System.Core.dll', '/r:System.Drawing.dll', '/r:System.Windows.Forms.dll')
$servidor = @('/define:HOSPEDAR', "/resource:$tmp\servidor.gz,servidor.gz", "/resource:$aqui\LICENCAS.txt,LICENCAS.txt",
  "/resource:$srv\config\templates\host.json,host.json", "/resource:$srv\config\templates\bot-hosts.json,bot-hosts.json")
$fontes = "$aqui\Mod.cs", "$aqui\Host.cs", "$aqui\Janela.cs"
foreach ($x in @(@('Instalar Mod RE-NASCIDO', @()), @('Hospedar RE-NASCIDO', $servidor))) {
  & "$env:SystemRoot\Microsoft.NET\Framework64\v4.0.30319\csc.exe" ($comum + $x[1] + "/out:$pasta\$($x[0]).exe" + $fontes)
  if ($LASTEXITCODE) { throw 'Não compilou.' }
  Get-Item "$pasta\$($x[0]).exe" | Select-Object Name, Length
}
