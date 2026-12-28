# Testa e compila o RE:NASCIDO e deixa o arquivo pronto para mandar em "prontos". Nada é baixado.
# Uso: powershell -ExecutionPolicy Bypass -File montar-tudo.ps1 [-Tag v1.0.0]
param([string]$Tag = "")
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_REF_TYPE -eq 'tag' -and $env:GITHUB_REF_NAME) { $Tag = $env:GITHUB_REF_NAME }
$ld = '-H windowsgui'
# A hora da montagem vai no arquivo: entre dois arquivos da mesma versão, vale o montado por último.
$ld += " -X renascido/internal/update.Built=$([DateTime]::UtcNow.ToString('yyyyMMddHHmm'))"
if ($Tag) {
  if ($Tag -notmatch '^v\d+\.\d+\.\d+(-rc\d+)?$') { throw "Tag de versão inválida: $Tag" }
  $ld += " -X renascido/internal/update.Version=$($Tag.Substring(1))"
}
# A versão de quatro números que o Windows mostra em Propriedades > Detalhes: v1.2.3-rc6 vira 1.2.3.6, e a versão
# final, v1.2.3, vira 1.2.3.1000 (maior que qualquer RC dela). Sem tag, vale a que já está no arquivo de recursos.
$versao4 = ''
if ($Tag -match '^v(\d+)\.(\d+)\.(\d+)(-rc(\d+))?$') {
  $quarto = if ($Matches[5]) { $Matches[5] } else { '1000' }
  $versao4 = "$($Matches[1]).$($Matches[2]).$($Matches[3]).$quarto"
}
$raiz = $PSScriptRoot; $srv = "$raiz\codigo"; $saida = "$raiz\prontos"
$go = "$raiz\ferramentas\go-1.27.5\go\bin\go.exe"
if (Test-Path $go) { $env:GOROOT = "$raiz\ferramentas\go-1.27.5\go" }
else { $c = Get-Command go -ErrorAction SilentlyContinue; if (-not $c) { throw 'Falta o compilador Go. Veja "Montar" no README.md.' }; $go = $c.Source }
$env:GOPATH = "$raiz\ferramentas\gopath"; $env:GOCACHE = "$raiz\ferramentas\gocache"
$env:GOTOOLCHAIN = 'local'; $env:GOPROXY = 'off'; $env:GOFLAGS = '-mod=vendor -buildvcs=false'
function Passo($nome, $comando) { Write-Host "== $nome" -ForegroundColor Red; & $comando; if ($LASTEXITCODE) { throw "Parou em: $nome" } }
if ($versao4) {
  $node = Get-Command node -ErrorAction SilentlyContinue
  if (-not $node) { throw 'Falta o Node para gravar a versão no arquivo. Instale o Node ou monte sem -Tag.' }
  Passo "Gravando a versão $versao4 no arquivo" { & $node.Source "$raiz\ferramentas\gerar-icone.js" "$raiz\logo\RE-NASCIDO.ico" "$srv\cmd\re-nascido\icone_windows_amd64.syso" $versao4 | Out-Null }
  if ($env:GITHUB_OUTPUT) { [IO.File]::AppendAllText($env:GITHUB_OUTPUT, "versao=$versao4`n") }
}
Push-Location $srv
try {
  Passo 'Conferindo o código do servidor' { & $go vet ./... }
  Passo 'Testando o servidor' { & $go test -count=1 ./internal/... }
  New-Item -ItemType Directory -Force $saida | Out-Null
  Passo 'Compilando o RE-NASCIDO.exe' { & $go build -trimpath -ldflags $ld -o "$saida\RE-NASCIDO.exe" ./cmd/re-nascido }
} finally { Pop-Location }
# O antivírus do Windows olha o arquivo pronto. Se acusar, não é para mandar: descubra o que mudou e conserte.
$mp = "$env:ProgramFiles\Windows Defender\MpCmdRun.exe"
if (Test-Path $mp) {
  Write-Host '== Passando o antivírus do Windows no arquivo' -ForegroundColor Red
  $visto = & $mp -Scan -ScanType 3 -File "$saida\RE-NASCIDO.exe" -DisableRemediation 2>&1 | Out-String
  if ($visto -match 'DETECTED THREATS|Threat\s+:') { Write-Host $visto; throw 'O antivírus do Windows acusou o RE-NASCIDO.exe. Não publique este arquivo.' }
  if ($visto -notmatch 'found no threats') { Write-Host 'O antivírus não respondeu (pode estar desligado neste PC). Arquivo não conferido por ele.' }
}
Get-FileHash "$saida\RE-NASCIDO.exe" | ForEach-Object { $_.Hash.ToLower() + '  RE-NASCIDO.exe' }
