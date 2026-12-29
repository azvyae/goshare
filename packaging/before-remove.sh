#!/bin/sh
# Runs before GoShare is removed: ending the radio service gives Wi-Fi back.
# For an upgrade, dpkg says "upgrade" and rpm says 1.
case $1 in
upgrade | failed-upgrade | deconfigure | 1) exit 0 ;;
esac
[ ! -d /run/systemd/system ] || systemctl stop owlyd.service 2>/dev/null || true
exit 0
