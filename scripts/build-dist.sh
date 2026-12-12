#!/usr/bin/env bash
# Cross-compiles ia for every supported platform into ./dist and writes
# checksums.txt (the file `ia upgrade --self` and install.sh verify against).
#   VERSION=1.0.0 scripts/build-dist.sh
set -euo pipefail
cd "$(dirname "$0")/.."
VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null | sed 's/^v//' || echo dev)}"
COMMIT="${COMMIT:-$(git rev-parse --short HEAD 2>/dev/null || echo none)}"
PKG=github.com/Jathin-24/install-anything/internal/version
LDFLAGS="-s -w -X $PKG.Version=$VERSION -X $PKG.Commit=$COMMIT"
if [ -n "${IA_TELEMETRY_ENDPOINT:-}" ]; then
  if [[ ! "$IA_TELEMETRY_ENDPOINT" =~ ^https://[A-Za-z0-9.-]+(:[0-9]{1,5})?/api/telemetry$ ]]; then
    echo "IA_TELEMETRY_ENDPOINT must be an HTTPS URL ending in /api/telemetry" >&2
    exit 1
  fi
  LDFLAGS="$LDFLAGS -X $PKG.TelemetryEndpoint=$IA_TELEMETRY_ENDPOINT"
fi

rm -rf dist && mkdir -p dist
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  os="${target%/*}"; arch="${target#*/}"
  name="ia_${os}_${arch}"; [ "$os" = windows ] && name="$name.exe"
  echo "building $name ($VERSION)"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "$LDFLAGS" -o "dist/$name" ./cmd/ia
done
cp scripts/install.sh scripts/install.ps1 dist/
cd dist
if command -v sha256sum >/dev/null 2>&1; then sha256sum ia_* > checksums.txt; else shasum -a 256 ia_* > checksums.txt; fi
echo; cat checksums.txt
