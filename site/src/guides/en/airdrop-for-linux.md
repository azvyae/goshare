---
title: AirDrop for Linux: how to use it with an iPhone
h1: Is there an AirDrop for Linux?
label: AirDrop for Linux
description: Linux can AirDrop with an iPhone, iPad or Mac if the Wi-Fi card allows it. What you need, how to turn it on, and what to use if your card can't.
short: Yes, on many Wi-Fi cards. GoShare shares with iPhone, iPad and Mac over AirDrop, with nothing to install on the phone. If your card can't, use LocalSend.
next: localsend-vs-kde-connect quick-share-without-wifi quick-share-ubuntu
---
## Pick by the phone in your hand

| You have | Use | Needs an app on the phone? |
| --- | --- | --- |
| iPhone, iPad or Mac | AirDrop, through GoShare | No |
| The same, but your Wi-Fi card can't | LocalSend | Yes |
| Android | Quick Share, through GoShare, Packet or rquickshare | No |
| Another Linux computer | Warpinator or LocalSend | |

## Set it up

1. Install [GoShare](/en/install), version 0.2.0 or later.
2. Open it and turn on AirDrop. If your Wi-Fi card can't do it, the reason is written there.

To check before installing, run `lspci -nn | grep -i network` and look for your card in [this list](https://github.com/t4t5/owly#supported-hardware). Many Intel, MediaTek and Realtek cards are there. Most Qualcomm ones don't work yet.

## Why the Wi-Fi card matters

AirDrop finds devices over Bluetooth and then moves the file over a direct Wi-Fi link of Apple's own, called AWDL. Linux doesn't have that link. An open source project, [Owly](https://github.com/t4t5/owly), adds it on the cards that allow it, and its radio service is part of the GoShare package.

## Send from the iPhone

1. On the iPhone, open Control Center, hold the group with the Wi-Fi button, tap AirDrop and choose Everyone for 10 Minutes.
2. Open a photo, tap Share, then AirDrop. Your computer's name appears after a few seconds.
3. Accept on the computer.

## Send to the iPhone

Turn on Bluetooth on the computer: it wakes the iPhone. Keep the iPhone's screen on, with AirDrop set to Everyone for 10 Minutes. Then drop the file on GoShare's window, choose to look for iPhones too, and pick yours.

## Wi-Fi goes away while it is on

Most Intel cards can't stay on your network and do AirDrop together. GoShare warns you, pauses Wi-Fi for at most ten minutes, and brings it back when you turn AirDrop off. These cards are slow at it too: a photo takes 10 to 17 seconds. For a long video, a cable is quicker.

## When your card can't: LocalSend

[LocalSend](https://localsend.org) is free, open source and available for iOS, Android, Linux, Windows and macOS. Install it on both sides, open it on both sides, and the devices see each other on the same network. Incoming traffic uses port 53317, so allow that if your firewall is on.

## Questions

### The iPhone doesn't see my computer

Check that AirDrop is still set to Everyone, since it goes back after ten minutes. If a firewall is on, allow TCP port 8771 on the interface `awdl0`. If it worked before and stopped, restart the iPhone.

### Does Contacts Only work?

No. That mode checks an identity that Apple gives to devices with an Apple account.

### Can I AirDrop from a Mac to Linux?

Yes, the same way. Set AirDrop on the Mac to Everyone.

### Is any of this made by Apple or Google?

No. GoShare, Owly, Packet, rquickshare and LocalSend are independent open source projects. AirDrop is a trademark of Apple.
