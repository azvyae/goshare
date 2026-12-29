#!/bin/sh
# Installs the package in a fresh container and starts the app, to see that every
# dependency it needs comes along. Run as root with the repository as the current folder.
set -e
if command -v apt-get >/dev/null; then
	apt-get update -qq
	apt-get install -y -qq ./dist/*.deb xvfb dbus >/dev/null
elif command -v dnf >/dev/null; then
	dnf install -y -q ./dist/*.rpm xorg-x11-server-Xvfb dbus-daemon
else
	pacman -Syu --noconfirm --quiet xorg-server-xvfb dbus >/dev/null
	pacman -U --noconfirm ./dist/*.pkg.tar.zst
fi
[ "$(goshare --version)" = "GoShare $(cat VERSION)" ]
goshare-cli 2>&1 | grep -q '^Usage:'
# The radio service for AirDrop starts, and its unit names the right place.
owlyd=$(sed -n 's/^ExecStart=//p' /usr/lib/systemd/system/owlyd.service)
"$owlyd" --help | grep -q '^usage:'
Xvfb :9 >/dev/null 2>&1 &
export DISPLAY=:9 GSK_RENDERER=cairo HOME=/tmp
sleep 1
# 124 is timeout ending an app that was still running, which is what should happen.
code=0
timeout 10 dbus-run-session -- goshare --verbose || code=$?
[ "$code" = 124 ] || { echo "GoShare ended by itself with code $code"; exit 1; }
echo "Installed and running"
