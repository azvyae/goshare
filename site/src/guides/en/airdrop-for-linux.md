---
title: AirDrop for Linux: what you can use instead
h1: Is there an AirDrop for Linux?
label: AirDrop for Linux
description: AirDrop runs only on Apple devices, but Linux has good replacements. Pick by the phone you have: Quick Share for Android, LocalSend for iPhone.
short: No. AirDrop belongs to Apple and does not run on Linux. With an Android phone, Quick Share feels closest. With an iPhone, use LocalSend.
next: localsend-vs-kde-connect quick-share-without-wifi quick-share-ubuntu
---
## Pick by the phone in your hand

| You have | Closest to AirDrop | Needs an app on the phone? |
| --- | --- | --- |
| Android | Quick Share, through GoShare, Packet or rquickshare | No |
| iPhone or iPad | LocalSend | Yes |
| Both | LocalSend everywhere, or one of each | Yes |
| Another Linux computer | Warpinator or LocalSend | |

## Why AirDrop itself doesn't work

AirDrop finds devices over Bluetooth and then moves the file over a direct Wi-Fi link of Apple's own, called AWDL. Ordinary Wi-Fi drivers on Linux can't join that link. Researchers built a working version called [OpenDrop](https://github.com/seemoo-lab/opendrop), but it needs a Wi-Fi card that can go into monitor mode and is meant for experiments, not for sending holiday photos.

## Didn't Quick Share get AirDrop support?

On some phones, yes. Recent Pixels and certain Samsung, Oppo, OnePlus, Vivo, Xiaomi, Honor and Motorola phones can now exchange files with an iPhone. That happens inside the phone. A Quick Share app on Linux, ours included, does not gain it: your laptop still can't see an iPhone.

There is a detour if you own one of those phones. Send from the iPhone to the Android phone, then from the Android phone to Linux.

## Android: the closest match

Quick Share is on every phone with Android 6 or later, in the same place as AirDrop on an iPhone: behind the Share button. Install [GoShare](/en/install) on Linux, and your computer appears in that list. A notification asks before anything is saved, and both screens show the same four digits.

What differs from AirDrop:

- Both devices have to be on the same Wi-Fi network. AirDrop makes its own.
- You accept every transfer. There is no automatic yes for your own devices.

## iPhone: LocalSend

[LocalSend](https://localsend.org) is free, open source and available for iOS, Android, Linux, Windows and macOS. Install it on both sides, open it on both sides, and the devices see each other on the same network. Incoming traffic uses port 53317, so allow that if your firewall is on.

For a single photo, a cable or iCloud in the browser may be quicker than installing anything.

## Questions

### Can I AirDrop from a Mac to Linux?

No, for the same reason. Between a Mac and Linux, use LocalSend, or turn on Remote Login on the Mac and copy with `scp`.

### Is anything here made by Apple or Google?

No. GoShare, Packet, rquickshare and LocalSend are independent open source projects.
