#!/bin/sh
set -eu
mkdir -p dist
export CGO_ENABLED=0
for os in darwin linux; do
  for arch in arm64 amd64; do
    GOOS="$os" GOARCH="$arch" go build -trimpath -buildvcs=false -ldflags="-s -w" -o "dist/prs-$os-$arch" .
  done
done
cd dist
shasum -a 256 prs-darwin-* prs-linux-* > checksums.txt
