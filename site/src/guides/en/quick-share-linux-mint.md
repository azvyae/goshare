---
title: Quick Share on Linux Mint: what works on 21, 22 and 27
h1: Quick Share on Linux Mint
label: Quick Share on Linux Mint
description: Which Quick Share app runs on your Linux Mint version, how to install it from Flathub, and when Mint's own Warpinator is the better choice for Android.
short: On Mint 21 and 22, use Packet from the Software Manager. GoShare needs newer libraries, which arrive with the Mint release built on Ubuntu 26.04.
next: rquickshare-alternatives transfer-files-android-to-linux android-not-showing-up-linux
---
## Check your version first

Open System Info from the menu, or run `cat /etc/linuxmint/info`. Mint takes its system libraries from an Ubuntu release, and those decide what runs.

| Linux Mint | Built on | Quick Share app |
| --- | --- | --- |
| 21.x | Ubuntu 22.04 | Packet (Flatpak) |
| 22.x | Ubuntu 24.04 | Packet (Flatpak) |
| 27 | Ubuntu 26.04 | Packet, or [GoShare](/en/install) |

We make GoShare, so here is the plain version: on Mint 22 it does not start. It draws its window with libadwaita 1.6, and Mint 22 has 1.5. On the release built on Ubuntu 26.04 the libraries are there, but we have only tested the package on Ubuntu itself.

## Install Packet on Mint 21 or 22

Mint has Flathub switched on already. Open Software Manager, search for Packet and choose the one described as a Quick Share client. Or use a terminal:

```sh
flatpak install flathub io.github.nozwock.Packet
```

Packet needs Bluetooth turned on, and both devices on the same Wi-Fi network. On a desktop computer without Bluetooth, a cheap USB adapter is enough.

## Or use Warpinator, which you already have

Mint ships with its own file sharing app, Warpinator. It is excellent between two Linux computers. For a phone there is an Android app, written by a volunteer, that speaks the same language.

- **Choose Warpinator** if the phone is yours and you don't mind installing an app on it.
- **Choose Quick Share** if you want to receive from other people. Their phone has it already, and nobody has to install anything.

## When the phone doesn't see your Mint computer

1. **The firewall.** Open Firewall Configuration from the menu. If it is on, set a static port in Packet's preferences and add a rule that allows incoming TCP on that port.
2. **Guest Wi-Fi.** Many routers keep guests apart from each other. Use the main network.
3. **A VPN.** Turn it off on both sides while you test.

## The cable still works

Nemo, Mint's file manager, opens an Android phone over USB. Plug it in, unlock it, and choose File transfer in the USB notification. If the phone stays invisible, go through [the checks for a phone that doesn't show up](/en/android-not-showing-up-linux).
