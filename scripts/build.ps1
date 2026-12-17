# Builds the UI and the Windows executable into dist\
# Usage (from the project folder):  powershell -ExecutionPolicy Bypass -File scripts\build.ps1
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Push-Location "$root\frontend"
npm ci; if ($LASTEXITCODE) { throw "npm ci failed" }
npm run build; if ($LASTEXITCODE) { throw "UI build failed" }
Pop-Location
Push-Location "$root\backend"
go test ./...; if ($LASTEXITCODE) { throw "tests failed" }

$env:GOOS = "windows"; $env:GOARCH = "amd64"
go build -trimpath -ldflags "-s -w" -o "$root\SovereigntyEngine.exe" .
$env:GOARCH = "arm64"
go build -trimpath -ldflags "-s -w" -o "$root\SovereigntyEngine-arm64.exe" .
Remove-Item Env:GOOS, Env:GOARCH
Pop-Location

# Windows installer: NSIS if available, otherwise Inno Setup
$nsis = Get-Command makensis -ErrorAction SilentlyContinue
if (-not $nsis -and (Test-Path "${env:ProgramFiles(x86)}\NSIS\makensis.exe")) { $nsis = "${env:ProgramFiles(x86)}\NSIS\makensis.exe" }
$iscc = "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe"
if ($nsis) {
  & $nsis "$root\installer\SovereigntyEngineSetup.nsi"; if ($LASTEXITCODE) { throw "NSIS failed" }
  Write-Host "Built SovereigntyEngineSetup.exe"
} elseif (Test-Path $iscc) {
  & $iscc "$root\installer\SovereigntyEngineSetup.iss"; if ($LASTEXITCODE) { throw "Inno Setup failed" }
  Write-Host "Built SovereigntyEngineSetup-inno.exe"
} else {
  Write-Host "No installer compiler found (install NSIS 3 or Inno Setup 6.3 to build the setup .exe)."
}
Write-Host "Built SovereigntyEngine.exe (x64) and SovereigntyEngine-arm64.exe"
