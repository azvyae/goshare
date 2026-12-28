---
title: Quick Share without Wi-Fi or internet: does it work?
h1: Does Quick Share work without Wi-Fi?
label: Quick Share without Wi-Fi
description: Two phones can use Quick Share with no router and no internet. A Linux computer needs a shared network, and a phone hotspot is enough. Here is how.
short: Between two phones, yes. Between a phone and Linux you need a network both are on, but it does not need internet. A hotspot from the phone will do.
next: is-quick-share-safe airdrop-for-linux transfer-files-android-to-linux
---
## Wi-Fi and internet are two different things

Quick Share sends files straight from one device to the other. Nothing goes through the internet, so it works on a train, in a village or on a router with an unpaid bill.

It does use the Wi-Fi radio. Keep Wi-Fi and Bluetooth turned on, even when you aren't connected to anything.

| Between | Without internet | Without any network |
| --- | --- | --- |
| Android and Android | Works | Works, the phones make their own link |
| Android and Windows, with Google's app | Works | Often works |
| Android and Linux | Works | No, make a hotspot |

## Why Linux needs a network

Two phones start talking over Bluetooth and then set up a direct Wi-Fi link between them. The open source apps for Linux, GoShare included, support only the simplest path: both devices on one network. Your laptop has the radio for the other paths, but nobody has finished that part yet.

## Use the phone's hotspot

No router around? Make the network yourself.

1. On the phone, turn on the hotspot in the network settings.
2. On the laptop, join that hotspot like any other Wi-Fi.
3. Open GoShare on the laptop, then share from the phone as usual.

Mobile data can stay off. Files between the phone and the laptop never leave the hotspot, so they don't count towards your data plan.

Some phones don't look for devices on their own hotspot. If the laptop doesn't appear, turn it around: create a hotspot on the laptop and join it from the phone. In GNOME that is Settings, Wi-Fi, then Turn On Wi-Fi Hotspot in the menu.

## When Wi-Fi is there but doesn't help

Hotels, cafés, offices and campuses often stop devices from seeing each other. Both show full bars, and still neither finds the other. The hotspot trick gets around that as well.

## Does it fall back to mobile data?

Only when you ask it to share through a link or QR code to a device that isn't nearby, such as an iPhone without support. Those files go through Google's servers. Look for "Use mobile data" in the Quick Share settings if you want to stop that.

## Questions

### Is it faster on 5 GHz?

Usually, and by a lot. Put both devices on the 5 GHz band if your router offers two names.

### Can I use only Bluetooth?

Not with Quick Share. For one small file, ordinary Bluetooth sharing works without any network.
