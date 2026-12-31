#!/bin/sh
# Builds GoShare into dist/. With "package" it also makes .deb, .rpm and Arch
# packages, with the radio service for AirDrop in them.
# With "windows" it makes the installer for Windows, which works on Linux too
# and takes makensis (https://nsis.sourceforge.io).
#
#   ./build.sh            build for this computer
#   ./build.sh package    build and package, for 64-bit Intel and AMD only
#   ./build.sh windows    the same for Windows
#   GOARCH=arm64 ./build.sh
set -e
cd "$(dirname "$0")"
VERSION=${VERSION:-$(cat VERSION)}
GOARCH=${GOARCH:-$(go env GOARCH)}
export VERSION GOARCH CGO_ENABLED=0
version="-X github.com/azvyae/goshare/internal/ui.Version=$VERSION"

if [ "$1" = windows ]; then
	export GOOS=windows GOARCH=amd64
	numbers=${VERSION%%-*} # Windows takes nothing else
	out=dist/windows
	rm -rf dist/windows
	mkdir -p $out
	# The icon and the version, which the compiler picks up by the file name.
	for cmd in goshare goshare-cli; do
		GOOS='' GOARCH='' go run github.com/tc-hib/go-winres@v0.3.3 make --in packaging/windows/winres.json --arch amd64 \
			--out cmd/$cmd/rsrc --file-version "$numbers" --product-version "$numbers"
	done
	go build -trimpath -ldflags "-s -w -H windowsgui $version" -o $out/ ./cmd/goshare
	go build -trimpath -ldflags "-s -w $version" -o $out/ ./cmd/goshare-cli
	cp packaging/windows/goshare.png packaging/windows/goshare.ico $out/
	cp LICENSE $out/LICENSE.txt
	packaging/windows/licenses.sh >$out/THIRD-PARTY.txt
	makensis -V2 -DVERSION="$VERSION" -DNUMBERS="$numbers" -DFROM="$PWD/$out" -DOUT="$PWD/dist/GoShare-$VERSION-setup.exe" packaging/windows/goshare.nsi
	ls -lh $out dist/GoShare-"$VERSION"-setup.exe
	exit
fi

export GOOS=linux
out=dist/$GOARCH
mkdir -p "$out"
go build -trimpath -ldflags "-s -w $version" -o "$out/" ./cmd/...
if [ "$1" = package ]; then
	[ "$GOARCH" = amd64 ] || { echo "There is no radio service for $GOARCH to put in the package"; exit 1; }
	packaging/owly.sh
	GOOS='' GOARCH='' GOBIN="$PWD/dist/tools" go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2
	for kind in deb rpm archlinux; do
		dist/tools/nfpm package --config packaging/nfpm.yaml --packager $kind --target dist/
	done
fi
ls -lh "$out"
