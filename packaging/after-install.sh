#!/bin/sh
# Runs after GoShare is installed or upgraded: the system has to notice Owly's
# radio service.
[ -d /run/systemd/system ] || exit 0
systemctl daemon-reload || true
# NetworkManager has to leave the radio's interfaces alone. This rereads its
# settings and touches no connection.
if systemctl is-active --quiet NetworkManager; then
	nmcli general reload conf >/dev/null 2>&1 || true
fi
# A running service is still the old one. During a transfer it stays.
if [ "$(busctl --auto-start=no get-property io.github.t4t5.Owly /io/github/t4t5/Owly \
	io.github.t4t5.Owly.Radio1 State 2>/dev/null)" = 's "idle"' ]; then
	systemctl try-restart owlyd.service || true
fi
exit 0
