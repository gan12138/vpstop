param(
    [switch]$All
)

$ErrorActionPreference = 'Stop'
$goBin = Join-Path $env:LOCALAPPDATA 'Programs\Go\bin\go.exe'
if (-not (Test-Path $goBin)) { $goBin = 'go' }

New-Item -ItemType Directory -Force -Path 'dist' | Out-Null

function Build-Target($goos, $goarch, $outName) {
    Write-Host "Building $outName ($goos/$goarch)..." -ForegroundColor Cyan
    $env:GOOS = $goos
    $env:GOARCH = $goarch
    $env:CGO_ENABLED = '0'
    & $goBin build -trimpath -ldflags="-s -w" -o "dist\$outName" .
    if ($LASTEXITCODE -ne 0) { throw "Build failed for $outName" }
    $sizeMB = [math]::Round((Get-Item "dist\$outName").Length / 1MB, 2)
    Write-Host "  -> dist\$outName ($sizeMB MB)" -ForegroundColor Green
}

Build-Target 'linux' 'amd64' 'chachanide-linux-amd64'

if ($All) {
    Build-Target 'linux' 'arm64' 'chachanide-linux-arm64'
    Build-Target 'windows' 'amd64' 'chachanide-windows-amd64.exe'
}
