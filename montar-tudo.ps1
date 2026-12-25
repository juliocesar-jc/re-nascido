# Testa e compila o servidor com o painel, monta os dois instaladores e deixa tudo em "prontos". Nada é baixado.
# Uso: powershell -ExecutionPolicy Bypass -File montar-tudo.ps1
$ErrorActionPreference = 'Stop'
$raiz = $PSScriptRoot; $srv = "$raiz\terceiros\reverse-offline"; $inst = "$raiz\instalador-amigos"; $saida = "$raiz\prontos"
$go = "$raiz\ferramentas\go-1.27.5\go\bin\go.exe"
if (Test-Path $go) { $env:GOROOT = "$raiz\ferramentas\go-1.27.5\go" }
else { $c = Get-Command go -ErrorAction SilentlyContinue; if (-not $c) { throw 'Falta o compilador Go. Veja "Montar" no README.md.' }; $go = $c.Source }
$env:GOPATH = "$raiz\ferramentas\gopath"; $env:GOCACHE = "$raiz\ferramentas\gocache"
$env:GOTOOLCHAIN = 'local'; $env:GOPROXY = 'off'; $env:GOFLAGS = '-mod=readonly -buildvcs=false'
function Passo($nome, $comando) { Write-Host "== $nome" -ForegroundColor Red; & $comando; if ($LASTEXITCODE) { throw "Parou em: $nome" } }
Push-Location $srv
try {
  Passo 'Conferindo o código do servidor' { & $go vet ./... }
  Passo 'Testando o servidor' { & $go test -count=1 ./internal/... }
  Passo 'Compilando o RE-Nascido.exe' { & $go build -trimpath -ldflags '-H windowsgui' -o RE-Nascido.exe ./cmd/reverse-offline }
} finally { Pop-Location }
Passo 'Montando os instaladores' { & "$inst\codigo\montar.ps1" }
Passo 'Testando os instaladores' { & "$inst\codigo\teste\testar.ps1" }
Write-Host '== Montando a pasta para mandar aos amigos' -ForegroundColor Red
$pacote = "$saida\Instalar RE-NASCIDO"
if (Test-Path $pacote) { Remove-Item $pacote -Recurse -Force }   # resultado da montagem anterior
New-Item -ItemType Directory -Force $pacote | Out-Null
Copy-Item "$inst\imagens" $pacote -Recurse
Copy-Item "$inst\Instalar Mod RE-NASCIDO.exe", "$inst\Hospedar RE-NASCIDO.exe", "$inst\readme.txt" $pacote
Compress-Archive -Path $pacote -DestinationPath "$saida\Instalar RE-NASCIDO.zip" -Force
Get-ChildItem $saida -File -Recurse | Get-FileHash | ForEach-Object { $_.Hash.ToLower() + '  ' + (Split-Path $_.Path -Leaf) }
