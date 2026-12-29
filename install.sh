#!/bin/sh
# Installs what build.sh made for the current user, without root. Run it with
# "uninstall" to take it away again.
set -e
cd "$(dirname "$0")"
bin=$HOME/.local/bin
share=${XDG_DATA_HOME:-$HOME/.local/share}
config=${XDG_CONFIG_HOME:-$HOME/.config}
id=dev.azvya.GoShare
if [ "$1" = uninstall ]; then
	rm -f "$bin/goshare" "$bin/goshare-cli" "$share/applications/$id.desktop" "$config/autostart/$id.desktop" \
		"$share/icons/hicolor/scalable/apps/$id.svg" "$share/icons/hicolor/symbolic/apps/$id-symbolic.svg"
	echo "GoShare is removed. Your settings are still in $config/goshare."
	exit
fi
case $(uname -m) in x86_64) arch=amd64 ;; aarch64) arch=arm64 ;; *) echo "Unsupported processor: $(uname -m)"; exit 1 ;; esac
install -Dm755 -t "$bin" "dist/$arch/goshare" "dist/$arch/goshare-cli"
install -Dm644 -t "$share/icons/hicolor/scalable/apps" "packaging/icons/$id.svg"
install -Dm644 -t "$share/icons/hicolor/symbolic/apps" "packaging/icons/$id-symbolic.svg"
# The full path: the desktop does not always look in ~/.local/bin.
mkdir -p "$share/applications"
sed "s|^Exec=goshare|Exec=\"$bin/goshare\"|" "packaging/$id.desktop" >"$share/applications/$id.desktop"
update-desktop-database -q "$share/applications" 2>/dev/null || true
echo "Installed. Start GoShare from the app menu, or run: goshare"
echo "This is without AirDrop, whose radio service runs as the system: ./build.sh package makes a package with it."
