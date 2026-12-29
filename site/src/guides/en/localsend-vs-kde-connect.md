---
title: LocalSend vs KDE Connect vs Quick Share on Linux
h1: LocalSend, KDE Connect or Quick Share?
label: LocalSend vs KDE Connect
description: Three ways to link an Android phone and a Linux computer. KDE Connect pairs them for good, LocalSend works on everything, Quick Share needs no phone app.
short: KDE Connect is for your own phone, every day. LocalSend is for a mix of systems. Quick Share is for anyone's Android phone, with nothing to install on it.
next: airdrop-for-linux transfer-files-android-to-linux is-quick-share-safe
---
## The short comparison

| | KDE Connect | LocalSend | Quick Share on Linux |
| --- | --- | --- | --- |
| App on the phone | Yes | Yes | No, it is built in |
| iPhone | Yes, limited | Yes | Over AirDrop, on some Wi-Fi cards |
| Windows, macOS | Yes | Yes | Windows has Google's own app |
| Pair first | Yes, once | No | No |
| Beyond files | Notifications, clipboard, media keys, remote input | Text | Links, text, Wi-Fi passwords |
| Firewall | 1714 to 1764, TCP and UDP | 53317, TCP and UDP | One port you choose |

## KDE Connect: your phone, always linked

You pair once, and from then on the phone and the computer know each other. Phone notifications appear on the desktop, copying on one side pastes on the other, and the phone can control music or act as a touchpad. Sending files is one feature among many.

It runs outside KDE as well. On GNOME, the GSConnect extension speaks the same protocol.

It makes less sense for a visitor. Nobody wants to pair a stranger's phone to send three photos.

## LocalSend: one app on everything

LocalSend looks and works the same on Linux, Windows, macOS, Android and iOS. Open it on two devices and they see each other. Transfers are encrypted, and nothing goes through a server.

The price is that both sides need it, and on a phone it has to be open to receive.

## Quick Share: nothing on the phone

Every Android phone from version 6 has Quick Share behind the Share button. On Linux you add an app that speaks its protocol, such as [GoShare](/en/install) or Packet. From then on, anyone with an Android phone on your network can send you a file, and you decide with one click.

It moves things once and then forgets the other device. There is no shared clipboard and there are no notifications.

## Using more than one

They don't get in each other's way, because each uses its own ports. A common pair is KDE Connect for your own phone and Quick Share for everyone else's.

## Which is fastest?

All three send over your Wi-Fi, so the network sets the pace. If one feels slow, check that both devices are on the 5 GHz band and close to the router before you blame the app.
