#!/bin/sh
# Runs after GoShare is removed, so systemd forgets the radio service.
[ ! -d /run/systemd/system ] || systemctl daemon-reload || true
exit 0
