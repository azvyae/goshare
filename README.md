# GoShare

Share files, links and text between Linux or Windows and Android phones, over the same protocol as Quick Share. On Linux also with iPhone, iPad and Mac, over AirDrop, if your Wi-Fi card allows it. Nothing to install on the phone.

GoShare is a rewrite of [rquickshare](https://github.com/Martichou/rquickshare) in Go, with a native GTK window.

<img src="site/src/assets/receive.webp" width="420" alt="The GoShare window: two files from a phone waiting to be accepted with PIN 9251, three files on their way out">

## What it does

- Receives files, folders, links, text and Wi-Fi passwords. A notification asks before anything is saved.
- Sends files, folders, links and text. Drop them on the window, or run `goshare FILE...`.
- Shows the same four-digit PIN as the phone, so you know who you are talking to.
- Shares files, folders and links with iPhone, iPad and Mac over AirDrop, on [Wi-Fi cards that can](#iphone-ipad-and-mac).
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

### Windows

Run `GoShare-*-setup.exe` on 64-bit Windows 10, version 2004, or later. The installer is not signed, so Windows may say that it protected your PC: choose More info, then Run anyway. It asks for administrator rights to let phones through the firewall.

There is no AirDrop on Windows yet. The window says which Wi-Fi card the computer has, and Copy Details has what is needed to find out whether it could work.

### From source

Building takes Go 1.26 or later, and no C compiler. This makes the same packages as the ones to download, AirDrop included:

```sh
./build.sh package
sudo apt install ./dist/goshare_*_amd64.deb   # or the .rpm or .pkg.tar.zst in there
```

Without root, or on ARM, `./build.sh && ./install.sh` installs GoShare for your user in `~/.local`, without AirDrop, whose radio service has to run as the system. `./install.sh uninstall` takes it away again.

`./build.sh windows` makes the installer for Windows with [NSIS](https://nsis.sourceforge.io), also on Linux.

## iPhone, iPad and Mac

1. Turn on AirDrop in GoShare, or add `-airdrop` to a `goshare-cli` command. If your Wi-Fi card cannot do it, GoShare says so.
2. On the iPhone, open Control Center and set AirDrop to Everyone for 10 Minutes.

AirDrop does not use your Wi-Fi network but a radio link of Apple's own, AWDL. Driving the Wi-Fi card for that takes a system service. It comes with GoShare, so there is nothing else to install: it is the one from [Owly](https://github.com/t4t5/owly), whose authors keep a [list of cards](https://github.com/t4t5/owly#supported-hardware) that work. It borrows the card only while AirDrop is on. The packages replace Owly's own, so its `owly` command goes away.

Most Intel cards cannot do Wi-Fi and AirDrop at once. The AX211 with the numbers `8086:51f0` or `8086:51f1` can. On the others, GoShare says so, pauses Wi-Fi while AirDrop is on, and brings it back after ten minutes or when you turn it off. Sending to an iPhone needs Bluetooth on this computer, to wake it.

Not supported: Contacts Only, which needs an Apple account, and files over 8 GB. AirDrop has no plain text, so text arrives as a file.

## When a phone does not find the computer

- Both have to be on the same network, and the network must let its devices talk to each other. Guest networks often do not.
- With a firewall on, set `"port"` in `~/.config/goshare/config.json` to a fixed number and allow that TCP port. AirDrop uses TCP port 8771 on the interface `awdl0`.
- When sending to a phone, set Quick Share on the phone to be visible to everyone.
- `goshare --verbose` prints what happens. On Windows that is always in `%LocalAppData%\GoShare\goshare.log`.

## How it works

```mermaid
flowchart LR
    Phone <-->|mDNS| Avahi
    Phone <-->|Bluetooth LE| BlueZ
    Phone <-->|TCP, encrypted| nearby
    iPhone <-->|AWDL| Owly
    subgraph GoShare
        Owly --- airdrop
        airdrop --- engine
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
| `internal/discovery` | Finding devices and being found on the network, through Avahi, or `internal/mdns` on Windows |
| `internal/ble` | Being found over Bluetooth, and the transport phones use there, through BlueZ or WinRT |
| `internal/airdrop` | AirDrop: the protocol, being found by Apple devices, and borrowing the Wi-Fi card from Owly |
| `internal/engine` | Puts those together |
| `internal/desktop` | Notifications, tray icon, starting at login |
| `internal/ui` | The window: GTK on Linux, a page in WebView2 on Windows |
| `internal/win32`, `internal/winrt`, `internal/wificard` | What only Windows needs |
| `site` | The website, goshare.azvya.dev |

`go test ./...` runs the tests. `GOSHARE_LIVE=1 go test ./internal/engine` also uses the real network and Bluetooth, and `GOSHARE_PICTURES=folder go test ./internal/ui -run Pictures` saves a picture of every page. `GOSHARE_PAGE=folder go test ./internal/ui -run Page` writes the Windows version's page, to open in any browser. `internal/airdrop/live_linux_test.go` says how to test AirDrop against Owly without a radio.

## Credits and license

The protocol was worked out by [NearDrop](https://github.com/grishka/NearDrop), [rquickshare](https://github.com/Martichou/rquickshare) and its forks by [asulwer](https://github.com/asulwer/rquickshare) and [martinalderson](https://github.com/martinalderson/rquickshare), which GoShare is based on, and by Google's own [Nearby Connections](https://github.com/google/nearby), where the files in `proto/` come from (Apache 2.0). The packages contain `owlyd` from [Owly](https://github.com/t4t5/owly) (MIT). AirDrop follows [the specification](https://github.com/t4t5/owly/blob/main/docs/SPEC.md) by the authors of Owly, who built on [OWL and OpenDrop](https://owlink.org).

GPL-3.0, like rquickshare. Quick Share is a trademark of Google and AirDrop one of Apple; GoShare is not connected to either.
