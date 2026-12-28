---
title: rquickshare alternatives: GoShare and Packet compared
h1: rquickshare alternatives for Linux
label: rquickshare alternatives
description: Three open source apps bring Quick Share to Linux. See how rquickshare, Packet and GoShare differ in packages, Bluetooth, terminal use and system age.
short: Packet is the safe pick for older systems and Flatpak users. GoShare adds a command line and normal packages, but needs a recent distro. rquickshare still works and also runs on macOS.
next: quick-share-ubuntu send-files-linux-to-android quick-share-linux-mint
---
GoShare is ours, so read this page with that in mind. It began as a rewrite of rquickshare, and that project did much of the hard work of explaining the protocol.

## Side by side

| | rquickshare | Packet | GoShare |
| --- | --- | --- | --- |
| Window | Web view (Tauri) | GTK 4 | GTK 4 |
| Written in | Rust | Rust | Go |
| Packages | .deb, .rpm, AppImage | Flatpak | .deb, .rpm, Arch |
| Older systems | Yes, with the legacy build | Yes | No, needs libadwaita 1.6 |
| Works without Bluetooth | Yes, with some phones missing | Bluetooth required | Yes, with some phones missing |
| Command line | No | No | `goshare-cli` |
| File manager menu | No | Yes, in GNOME Files | No |
| macOS | Yes | No | No |
| Latest release | 0.11.5, February 2025 | 0.7.3, October 2026 | 0.1.0, December 2026 |

Checked on 28 December 2026. All three need both devices on the same Wi-Fi network, and all three are GPL-3.0.

## Stay with rquickshare if it works for you

It is the best known of the three, and some code changes have landed since its last release. If it runs on your system and finds your phone, switching gains you little.

People usually start looking around for one of these reasons:

- **It won't start after a system upgrade.** The web view it draws with changes between distro releases. Try the other build, main or legacy, before giving up.
- **The phone appears and disappears.** Android announces itself only for short moments. This affects every app of this kind, not just rquickshare.
- **The window stays open as a process.** Closing it leaves the app in the tray. There is a switch for that in its menu.

## Choose Packet for

An older Ubuntu, Debian or Mint, an immutable system such as Fedora Silverblue, or a right-click entry in GNOME Files. As a Flatpak it can only save where you have given it permission, so you may have to allow your folder once.

## Choose GoShare for

A terminal, a script, or a server without a screen: [goshare-cli](/en/send-files-linux-to-android) sends and receives without a window. Also if you prefer a normal package over a Flatpak and run Ubuntu 26.04, Debian 13, Fedora 44, Arch or later.

It is the youngest of the three. Version 0.1.0 came out in December 2026, so expect rough edges, and [tell us about them](https://github.com/azvyae/goshare/issues/new).

## Don't run two at once

Each of them announces your computer under its own name. With two running, the phone shows two entries and it is hard to tell which one failed. Quit one before you try the other.
