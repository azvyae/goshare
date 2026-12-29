#!/bin/sh
# Fetches Owly, whose radio service comes with the GoShare packages, into
# dist/owly. It is the release its authors built, checked against the hash here.
# For a newer one, change both lines and run the AirDrop tests, see
# internal/airdrop/live_linux_test.go.
set -e
cd "$(dirname "$0")/.."
version=0.5.0
sha256=88563c6b3cfe20e3e62c1866a32fd976ccfee1fa3596f4463322b254ae369ea8

out=dist/owly
rm -rf $out
mkdir -p $out
# Not among the packages in dist/, which are ours and get published.
curl -fsSL -o $out/owly.deb "https://github.com/t4t5/owly/releases/download/v$version/owly_$version-1_amd64.deb"
echo "$sha256  $out/owly.deb" | sha256sum -c --quiet
ar p $out/owly.deb data.tar.xz | tar -xJ -C $out
# Fedora's SELinux lets services run programs from /usr/libexec, not /usr/lib.
sed 's|/usr/lib/owly/|/usr/libexec/owly/|' $out/usr/lib/systemd/system/owlyd.service >$out/owlyd-rpm.service
echo "Owly $version is in $out"
