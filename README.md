# GoShare

Share files, links and text between Linux and Android phones, over the same protocol as Quick Share. Nothing to install on the phone.

GoShare is a rewrite of [rquickshare](https://github.com/Martichou/rquickshare) in Go, with a native GTK window.

<img src="site/src/assets/receive.webp" width="420" alt="The GoShare window: two files from a phone waiting to be accepted with PIN 9251, three files on their way out">

## What it does

- Receives files, folders, links, text and Wi-Fi passwords. A notification asks before anything is saved.
- Sends files, folders, links and text. Drop them on the window, or run `goshare FILE...`.
- Shows the same four-digit PIN as the phone, so you know who you are talking to.
- Stays in the tray and can start at login.
- Works from a terminal too: `goshare-cli list`, `goshare-cli send`, `goshare-cli receive`.

## Install

Download the package for your system from [the latest release](https://github.com/azvyae/goshare/releases/latest), then:

| System | Command |
| --- | --- |
| Debian 13, Ubuntu 26.04 or later | `sudo apt install ./goshare_*_amd64.deb` |
| Fedora | `sudo dnf install ./goshare-*.x86_64.rpm` |
| Arch | `sudo pacman -U goshare-*-x86_64.pkg.tar.zst` |

The packages are for 64-bit Intel and AMD computers. GoShare needs GTK 4, libadwaita 1.6 or later, and Avahi, which the package installs when they are missing. [goshare.azvya.dev](https://goshare.azvya.dev/en/) has the steps with pictures.

### From source

Building takes Go 1.26 or later, and no C compiler.

```sh
./build.sh
./install.sh             # for your user, in ~/.local
./install.sh uninstall
```

`./build.sh package` makes the packages with [nfpm](https://nfpm.goreleaser.com).

## When a phone does not find the computer

- Both have to be on the same network, and the network must let its devices talk to each other. Guest networks often do not.
- With a firewall on, set `"port"` in `~/.config/goshare/config.json` to a fixed number and allow that TCP port.
- When sending to a phone, set Quick Share on the phone to be visible to everyone.
- `goshare --verbose` prints what happens.

## How it works

```mermaid
flowchart LR
    Phone <-->|mDNS| Avahi
    Phone <-->|Bluetooth LE| BlueZ
    Phone <-->|TCP, encrypted| nearby
    subgraph GoShare
        Avahi --- discovery
        BlueZ --- ble
        discovery --- engine
        ble --- engine
        nearby --- engine
        engine --- ui
        engine --- cli[goshare-cli]
    end
```

| Folder | What is in it |
| --- | --- |
| `internal/nearby` | The protocol: handshake, encryption, transfers, moving from Bluetooth to Wi-Fi |
| `internal/discovery` | Finding devices and being found on the network, through Avahi |
| `internal/ble` | Being found over Bluetooth, and the transport phones use there, through BlueZ |
| `internal/engine` | Puts those together |
| `internal/desktop` | Notifications, tray icon, starting at login |
| `internal/ui` | The window |
| `site` | The website, goshare.azvya.dev |

`go test ./...` runs the tests. `GOSHARE_LIVE=1 go test ./internal/engine` also uses the real network and Bluetooth, and `GOSHARE_PICTURES=folder go test ./internal/ui -run Pictures` saves a picture of every page.

## Credits and license

The protocol was worked out by [NearDrop](https://github.com/grishka/NearDrop), [rquickshare](https://github.com/Martichou/rquickshare) and its forks by [asulwer](https://github.com/asulwer/rquickshare) and [martinalderson](https://github.com/martinalderson/rquickshare), which GoShare is based on, and by Google's own [Nearby Connections](https://github.com/google/nearby), where the files in `proto/` come from (Apache 2.0).

GPL-3.0, like rquickshare. Quick Share is a trademark of Google; GoShare is not connected to Google.
