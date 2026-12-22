# Testa e compila o servidor com o painel, monta os dois instaladores e deixa tudo em "prontos". Nada é baixado.
# Uso: powershell -ExecutionPolicy Bypass -File montar-tudo.ps1
$ErrorActionPreference = 'Stop'
$raiz = $PSScriptRoot; $srv = "$raiz\terceiros\reverse-offline"; $inst = "$raiz\instalador-amigos"; $saida = "$raiz\prontos"
$go = "$raiz\ferramentas\go-1.27.5\go\bin\go.exe"
if (Test-Path $go) { $env:GOROOT = "$raiz\ferramentas\go-1.27.5\go" }
else { $c = Get-Command go -ErrorAction SilentlyContinue; if (-not $c) { throw 'Falta o compilador Go. Veja "Preparar o PC" no LEIA-ME.md.' }; $go = $c.Source }
$env:GOPATH = "$raiz\ferramentas\gopath"; $env:GOCACHE = "$raiz\ferramentas\gocache"
$env:GOTOOLCHAIN = 'local'; $env:GOPROXY = 'off'; $env:GOFLAGS = '-mod=readonly -buildvcs=false'
function Passo($nome, $comando) { Write-Host "== $nome" -ForegroundColor Red; & $comando; if ($LASTEXITCODE) { throw "Parou em: $nome" } }
Push-Location $srv
try {
  Passo 'Conferindo o código do servidor' { & $go vet ./... }
  Passo 'Testando o servidor' { & $go test -count=1 ./internal/... }
  Passo 'Compilando o RE-Nascido.exe' { & $go build -trimpath -o RE-Nascido.exe ./cmd/reverse-offline }
} finally { Pop-Location }
Passo 'Montando os instaladores' { & "$inst\codigo\montar.ps1" }
Passo 'Testando os instaladores' { & "$inst\codigo\teste\testar.ps1" }
Write-Host '== Fazendo os zips' -ForegroundColor Red
New-Item -ItemType Directory -Force $saida | Out-Null
foreach ($x in @(@('Instalar Mod RE-NASCIDO', 'LEIA-ME jogar.txt'), @('Hospedar RE-NASCIDO', 'LEIA-ME hospedar.txt'))) {
  $d = Join-Path ([IO.Path]::GetFullPath($env:TEMP)) ('re-nascido-zip-' + [guid]::NewGuid().ToString('N').Substring(0, 8)); New-Item -ItemType Directory "$d\codigo" | Out-Null
  Copy-Item "$inst\$($x[0]).exe" $d; Copy-Item "$inst\$($x[1])" "$d\LEIA-ME.txt"
  Get-ChildItem "$inst\codigo" -File | Copy-Item -Destination "$d\codigo"
  Compress-Archive -Path "$d\*" -DestinationPath "$saida\$($x[0]).zip" -Force
  Remove-Item $d -Recurse -Force
}
Copy-Item "$srv\RE-Nascido.exe" $saida
Get-ChildItem $saida -File | Get-FileHash | ForEach-Object { $_.Hash.ToLower() + '  ' + (Split-Path $_.Path -Leaf) }
