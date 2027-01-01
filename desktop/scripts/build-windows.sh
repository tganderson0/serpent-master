#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
architecture=$(go env GOARCH)
resource="favicon_windows_${architecture}.syso"
trap 'rm -f "$resource"' EXIT
# Wails looks up icon group 3 for the window icon.
GOOS=$(go env GOHOSTOS) GOARCH=$(go env GOHOSTARCH) go run github.com/tc-hib/go-winres@v0.3.3 make \
    --arch "$architecture" --in windows-icon.json --out favicon
GOOS=windows go build -tags production -ldflags="-H windowsgui" -o dist/Serpentmaster.exe .
