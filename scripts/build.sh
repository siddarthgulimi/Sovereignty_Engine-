#!/usr/bin/env bash
# Builds the UI, a native binary and the Windows executables into dist/
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
(cd "$root/frontend" && npm ci && npm run build)
cd "$root/backend"
go test ./...

go build -trimpath -ldflags "-s -w" -o "$root/sovereignty-engine" .
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o "$root/SovereigntyEngine.exe" .
GOOS=windows GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o "$root/SovereigntyEngine-arm64.exe" .
if command -v makensis >/dev/null; then
  (cd "$root/installer" && makensis -V2 SovereigntyEngineSetup.nsi)
  echo "Built $root/SovereigntyEngineSetup.exe"
else
  echo "makensis not found: install NSIS (apt install nsis / brew install makensis) to build the Windows installer"
fi
echo "Built into $root"
