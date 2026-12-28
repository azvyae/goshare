---
title: Android phone not showing up on Linux over USB? Fix it
h1: Android phone not showing up on Linux
label: Phone not showing up over USB
description: Your Android phone charges but Linux doesn't see its files. Check the USB mode, the cable, MTP support and who else holds the phone, in that order.
short: Unlock the phone, pull down its notifications and set USB to File transfer. If that option never appears, the cable is almost always the reason.
next: transfer-files-android-to-linux send-files-linux-to-android quick-share-ubuntu
---
## 1. Set the USB mode on the phone

Android only charges by default. It hides your files until you say otherwise.

1. Connect the cable and unlock the screen.
2. Pull down the notifications and tap the one about USB.
3. Choose File transfer. Some phones call it Android Auto or MTP.

The phone forgets this every time you unplug it. To make it stick, turn on developer options and set Default USB configuration to File transfer.

## 2. See whether Linux notices anything

Run this, plug the phone in, and watch:

```sh
sudo dmesg --follow
```

- **Nothing new appears.** The computer gets no signal. Try another cable, then another port. Many cables sold with chargers carry power only.
- **Lines about a new USB device appear.** The cable is fine. Go on.

`lsusb` should then list the phone, usually under the name of its maker or as Google.

## 3. Install MTP support

Android uses MTP, not a normal USB drive. The big desktops support it, small ones may not.

```sh
# Ubuntu, Debian, Mint
sudo apt install gvfs-backends mtp-tools

# Fedora
sudo dnf install gvfs-mtp libmtp-examples

# Arch
sudo pacman -S gvfs-mtp
```

On KDE Plasma the package is `kio-extras`. Log out and back in, then connect the phone again.

## 4. "Unable to open MTP device"

Only one program can hold the phone at a time. A photo manager that opened by itself, or a second file manager, blocks the rest. Close them, unplug, and connect again with the phone unlocked.

To see whether the phone answers at all:

```sh
mtp-detect
```

If that prints the phone's name and storage, the connection works and the file manager is the problem. Restarting the desktop session usually clears it.

## 5. In a virtual machine or a sandbox

A virtual machine doesn't see USB devices until you hand them over in its settings. A file manager or photo app installed as a Flatpak or Snap may not be allowed to see them either.

## Or leave the cable out

If you only need a few files, the cable may not be worth the trouble. Android has Quick Share built in, and with [GoShare](/en/install) your Linux computer shows up in it. Both devices need to be on the same Wi-Fi network, and nothing gets installed on the phone.

For thousands of photos, stay with the cable. The other ways are compared in [Android to Linux transfers](/en/transfer-files-android-to-linux).
