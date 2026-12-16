#!/bin/sh
# Build the playground WASM and copy the Go runtime shim next to the site.
set -eu
cd "$(dirname "$0")/.."
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o site/guard.wasm ./cmd/gitincognito-wasm
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" site/wasm_exec.js
ls -l site/guard.wasm
