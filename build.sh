#!/bin/sh
# Builds GoShare into dist/. With "package" it also makes .deb, .rpm and Arch
# packages, for which nfpm has to be installed (https://nfpm.goreleaser.com).
#
#   ./build.sh            build for this computer
#   ./build.sh package    build and package, for 64-bit Intel and AMD only
#   GOARCH=arm64 ./build.sh
set -e
cd "$(dirname "$0")"
VERSION=${VERSION:-$(cat VERSION)}
GOARCH=${GOARCH:-$(go env GOARCH)}
export VERSION GOARCH CGO_ENABLED=0 GOOS=linux
out=dist/$GOARCH
mkdir -p "$out"
go build -trimpath -ldflags "-s -w -X github.com/azvyae/goshare/internal/ui.Version=$VERSION" -o "$out/" ./cmd/...
if [ "$1" = package ]; then
	[ "$GOARCH" = amd64 ] || { echo "There is no radio service for $GOARCH to put in the package"; exit 1; }
	packaging/owly.sh
	for kind in deb rpm archlinux; do
		nfpm package --config packaging/nfpm.yaml --packager $kind --target dist/
	done
fi
ls -lh "$out"
