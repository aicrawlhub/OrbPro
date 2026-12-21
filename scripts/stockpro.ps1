# StockPro local helper for Windows (PowerShell).
#
#   .\scripts\stockpro.ps1 setup    # check Go, install the Wails CLI
#   .\scripts\stockpro.ps1 test     # unit tests + 90% coverage gate (same as CI)
#   .\scripts\stockpro.ps1 scan     # terminal scan on offline demo data
#   .\scripts\stockpro.ps1 demo     # desktop app on offline demo data, with live reload
#   .\scripts\stockpro.ps1 live     # desktop app on live NSE data, with live reload
#   .\scripts\stockpro.ps1 build    # production StockPro.exe in build\bin\
#   .\scripts\stockpro.ps1 package  # build plus the setup .exe (needs NSIS: winget install NSIS.NSIS)
#
# If scripts are blocked, run once:  Set-ExecutionPolicy -Scope CurrentUser RemoteSigned
# Settings, journal and licence for demo/live runs live in .localhome\ in the repo.
param([string]$Command = "help")
$ErrorActionPreference = "Stop"
Set-Location (Split-Path $PSScriptRoot -Parent)

$WailsVersion = "v2.10.1"
if (-not $env:VERSION) { $env:VERSION = "0.1.0" }
if (-not $env:STOCKPRO_HOME) { $env:STOCKPRO_HOME = Join-Path (Get-Location) ".localhome" }

function Need-Go {
  if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Host "Go is not installed. Run: winget install GoLang.Go   (then open a new terminal)"; exit 1
  }
  $env:PATH += ";" + (Join-Path (go env GOPATH) "bin")
  go version
}
function Need-Wails {
  if (-not (Get-Command wails -ErrorAction SilentlyContinue)) {
    Write-Host "Installing Wails CLI $WailsVersion"
    go install "github.com/wailsapp/wails/v2/cmd/wails@$WailsVersion"
  }
}
function Check { if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE } }

switch ($Command) {
  "setup" {
    Need-Go; Need-Wails
    go mod download; Check
    wails doctor
    Write-Host "Setup done. Try: .\scripts\stockpro.ps1 demo"
  }
  "test" {
    Need-Go
    go vet ./...; Check
    # The race detector needs cgo/gcc on Windows, so it runs in CI instead.
    go test "-coverprofile=coverage.out" ./...; Check
    $total = (go tool cover "-func=coverage.out" | Select-String "^total:").ToString()
    $pct = [double](($total -split "\s+")[-1].TrimEnd("%"))
    Write-Host "Total coverage: $pct%"
    if ($pct -lt 90) { Write-Host "Below the 90% gate"; exit 1 }
  }
  "scan" { Need-Go; go run ./cmd/stockpro-scan -data demo -swing }
  "demo" { Need-Go; Need-Wails; $env:STOCKPRO_DATA = "demo"; wails dev -skipbindings }
  "live" { Need-Go; Need-Wails; Remove-Item Env:STOCKPRO_DATA -ErrorAction SilentlyContinue; wails dev -skipbindings }
  "build" {
    Need-Go; Need-Wails
    wails build -clean -skipbindings -o StockPro-amd64.exe -ldflags "-X github.com/Artificial-Unintellegence/OrbPro/internal/buildinfo.Version=$env:VERSION"; Check
    Write-Host "Built build\bin\StockPro-amd64.exe"
  }
  "package" {
    & $PSCommandPath build
    if (-not (Get-Command makensis -ErrorAction SilentlyContinue)) { Write-Host "NSIS not found. Run: winget install NSIS.NSIS"; exit 1 }
    $wv2 = "build\windows\installer\MicrosoftEdgeWebview2Setup.exe"
    if (-not (Test-Path $wv2)) { Invoke-WebRequest "https://go.microsoft.com/fwlink/p/?LinkId=2124703" -OutFile $wv2 }
    Push-Location build\windows\installer
    makensis -V2 "-DVERSION=$env:VERSION" "-DARCH=amd64" "-DBINARY=..\..\bin\StockPro-amd64.exe" "-DWEBVIEW2_BOOTSTRAPPER=MicrosoftEdgeWebview2Setup.exe" stockpro.nsi
    Pop-Location; Check
    Write-Host "Installer written to build\bin\"
  }
  default { Get-Content $PSCommandPath | Select-Object -Skip 1 -First 12 | ForEach-Object { $_ -replace '^# ?', '' } }
}
