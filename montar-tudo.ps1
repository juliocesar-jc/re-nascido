# Testa e compila o RE:NASCIDO e deixa o arquivo pronto para mandar em "prontos". Nada é baixado.
# Uso: powershell -ExecutionPolicy Bypass -File montar-tudo.ps1
$ErrorActionPreference = 'Stop'
$raiz = $PSScriptRoot; $srv = "$raiz\terceiros\reverse-offline"; $saida = "$raiz\prontos"
$go = "$raiz\ferramentas\go-1.27.5\go\bin\go.exe"
if (Test-Path $go) { $env:GOROOT = "$raiz\ferramentas\go-1.27.5\go" }
else { $c = Get-Command go -ErrorAction SilentlyContinue; if (-not $c) { throw 'Falta o compilador Go. Veja "Montar" no README.md.' }; $go = $c.Source }
$env:GOPATH = "$raiz\ferramentas\gopath"; $env:GOCACHE = "$raiz\ferramentas\gocache"
$env:GOTOOLCHAIN = 'local'; $env:GOPROXY = 'off'; $env:GOFLAGS = '-mod=vendor -buildvcs=false'
function Passo($nome, $comando) { Write-Host "== $nome" -ForegroundColor Red; & $comando; if ($LASTEXITCODE) { throw "Parou em: $nome" } }
Push-Location $srv
try {
  Passo 'Conferindo o código do servidor' { & $go vet ./... }
  Passo 'Testando o servidor' { & $go test -count=1 ./internal/... }
  New-Item -ItemType Directory -Force $saida | Out-Null
  Passo 'Compilando o RE-NASCIDO.exe' { & $go build -trimpath -ldflags '-H windowsgui' -o "$saida\RE-NASCIDO.exe" ./cmd/reverse-offline }
} finally { Pop-Location }
Get-FileHash "$saida\RE-NASCIDO.exe" | ForEach-Object { $_.Hash.ToLower() + '  RE-NASCIDO.exe' }
