# Tests and builds RE:NASCIDO, and leaves the file ready to send in "dist". Nothing is downloaded.
# Use: powershell -ExecutionPolicy Bypass -File build.ps1 [-Tag v1.0.0]
param([string]$Tag = "")
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_REF_TYPE -eq 'tag' -and $env:GITHUB_REF_NAME) { $Tag = $env:GITHUB_REF_NAME }
# -s -w: without the table of symbols, which only a debugger uses. The text of a crash stays whole.
$ld = '-H windowsgui -s -w'
# The time of the build goes in the file: between two files of the same version, the one built last wins.
$ld += " -X renascido/internal/update.Built=$([DateTime]::UtcNow.ToString('yyyyMMddHHmm'))"
if ($Tag) {
  if ($Tag -notmatch '^v\d+\.\d+\.\d+(-rc\d+)?$') { throw "Invalid version tag: $Tag" }
  $ld += " -X renascido/internal/update.Version=$($Tag.Substring(1))"
}
# The version of four numbers that Windows shows in Properties > Details: v1.2.3-rc6 becomes 1.2.3.6, and the final one,
# v1.2.3, becomes 1.2.3.1000 (higher than any RC of it). Without a tag, the one already in the resource file is used.
$version4 = ''
if ($Tag -match '^v(\d+)\.(\d+)\.(\d+)(-rc(\d+))?$') {
  $fourth = if ($Matches[5]) { $Matches[5] } else { '1000' }
  $version4 = "$($Matches[1]).$($Matches[2]).$($Matches[3]).$fourth"
}
$root = $PSScriptRoot; $src = "$root\src"; $dist = "$root\dist"
$go = "$root\tools\go-1.27.5\go\bin\go.exe"
if (Test-Path $go) { $env:GOROOT = "$root\tools\go-1.27.5\go" }
else { $c = Get-Command go -ErrorAction SilentlyContinue; if (-not $c) { throw 'The Go compiler is missing. See "Build" in README.en.md.' }; $go = $c.Source }
$env:GOPATH = "$root\tools\gopath"; $env:GOCACHE = "$root\tools\gocache"
# nojsonv2: one JSON library in the file instead of two. The tests below run with the same one.
$env:GOEXPERIMENT = 'nojsonv2'
$env:GOTOOLCHAIN = 'local'; $env:GOPROXY = 'off'; $env:GOFLAGS = '-mod=vendor -buildvcs=false'
function Step($name, $command) { Write-Host "== $name" -ForegroundColor Red; & $command; if ($LASTEXITCODE) { throw "Stopped at: $name" } }
if ($version4) {
  $node = Get-Command node -ErrorAction SilentlyContinue
  if (-not $node) { throw 'Node is needed to write the version in the file. Install Node, or build without -Tag.' }
  Step "Writing version $version4 in the file" { & $node.Source "$root\tools\make-icon.js" "$root\logo\RE-NASCIDO.ico" "$src\cmd\re-nascido\icon_windows_amd64.syso" $version4 | Out-Null }
}
Push-Location $src
try {
  Step 'Checking the code' { & $go vet ./... }
  Step 'Testing' { & $go test -count=1 . ./internal/... }
  New-Item -ItemType Directory -Force $dist | Out-Null
  # nethttpomithttp2: the program only talks HTTP/1.1, so the other one stays out of the file.
  # -l: small functions are not copied to each place that calls them, except in our own code and in the reader of the
  # game's file, where speed matters.
  $gc = '-gcflags=all=-l', '-gcflags=renascido/...=', '-gcflags=github.com/klauspost/...='
  Step 'Building RE-NASCIDO.exe' { & $go build -trimpath -tags nethttpomithttp2 @gc -ldflags $ld -o "$dist\RE-NASCIDO.exe" ./cmd/re-nascido }
} finally { Pop-Location }
# The antivirus of Windows looks at the finished file. If it finds something, do not send it: find what changed and fix it.
$mp = "$env:ProgramFiles\Windows Defender\MpCmdRun.exe"
if (Test-Path $mp) {
  Write-Host '== Scanning the file with the antivirus of Windows' -ForegroundColor Red
  $seen = & $mp -Scan -ScanType 3 -File "$dist\RE-NASCIDO.exe" -DisableRemediation 2>&1 | Out-String
  if ($seen -match 'DETECTED THREATS|Threat\s+:') { Write-Host $seen; throw 'The antivirus of Windows flagged RE-NASCIDO.exe. Do not publish this file.' }
  if ($seen -match 'found no threats') { Write-Host 'Nothing found.' } else { Write-Host 'The antivirus did not answer (it may be off on this PC). The file was not checked by it.' }
}
Get-FileHash "$dist\RE-NASCIDO.exe" | ForEach-Object { $_.Hash.ToLower() + '  RE-NASCIDO.exe' }
