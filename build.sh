#!/bin/bash
# Baut picons-update für alle Zielplattformen nach dist/.
set -euo pipefail

version="$(git symbolic-ref -q --short HEAD || git describe --tags --exact-match)"
gitsha1="$(git rev-parse --short HEAD)"
version="${version/main/develop-${gitsha1}}"
version="${version/release\//}"

echo "build $version"

rm -rf dist
mkdir dist

build() {
	local goos=$1 goarch=$2 out=$3
	echo "build $goos/$goarch → dist/$out"
	env CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" GOARM=7 \
		go build -trimpath -ldflags="-s -w -X 'main.version=$version'" -o "dist/$out" ./cmd/picons-update
}

build linux   arm    picons-update-arm          # Enigma2-Boxen (VU+ 4K u.a.)
build linux   amd64  picons-update-amd64-linux
build darwin  amd64  picons-update-amd64-darwin
build darwin  arm64  picons-update-arm64-darwin
build windows amd64  picons-update.exe

chmod 0755 dist/picons-update*
