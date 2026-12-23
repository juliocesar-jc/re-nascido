# Testa os instaladores em pastas de Steam falsas. Não toca na Steam, no jogo nem no registro deste PC.
param([string]$Programa)   # o servidor levado pelo instalador; sem nada, usa o RE-Nascido.exe da pasta do código
$ErrorActionPreference = 'Stop'
$aqui = $PSScriptRoot; $codigo = Split-Path $aqui; $pasta = Split-Path $codigo; $raiz = Split-Path $pasta
$srv = "$raiz\terceiros\reverse-offline"; if (-not $Programa) { $Programa = "$srv\RE-Nascido.exe" }
$rec = Join-Path $env:TEMP 're-nascido-montar'   # criado pelo montar.ps1
if (-not (Test-Path "$rec\servidor.gz")) { throw 'Rode o montar.ps1 antes.' }
$t = Join-Path ([IO.Path]::GetFullPath($env:TEMP)) ('re-nascido-teste-' + [guid]::NewGuid().ToString('N').Substring(0, 8)); New-Item -ItemType Directory $t | Out-Null
try {
  & "$env:SystemRoot\Microsoft.NET\Framework64\v4.0.30319\csc.exe" /nologo /utf8output /codepage:65001 /main:T "/win32manifest:$codigo\programa.manifest" `
    "/resource:$rec\visual.gz,visual.gz" "/resource:$rec\servidor.gz,servidor.gz" "/resource:$rec\logo.png,logo.png" "/resource:$codigo\LICENCAS.txt,LICENCAS.txt" `
    "/resource:$srv\config\templates\host.json,host.json" "/resource:$srv\config\templates\bot-hosts.json,bot-hosts.json" "/resource:$raiz\logo\RE-NASCIDO.ico,icone.ico" `
    /r:System.dll /r:System.Core.dll /r:System.Drawing.dll /r:System.Windows.Forms.dll "/out:$t\teste.exe" "$aqui\Teste.cs" "$codigo\Mod.cs" "$codigo\Host.cs" "$codigo\Janela.cs"
  if ($LASTEXITCODE) { throw 'O teste não compilou.' }
  $de = New-Object IO.Compression.GZipStream ([IO.File]::OpenRead("$pasta\logo.pak.gz")), ([IO.Compression.CompressionMode]::Decompress)
  $para = [IO.File]::Create("$t\logo.pak"); $de.CopyTo($para); $para.Dispose(); $de.Dispose()
  & "$t\teste.exe" "$t\pastas" "$aqui\exemplo.vdf" "$t\logo.pak" $t $Programa
  if ($LASTEXITCODE) { throw 'Algum teste do instalador falhou.' }
} finally { Remove-Item $t -Recurse -Force -ErrorAction SilentlyContinue }
