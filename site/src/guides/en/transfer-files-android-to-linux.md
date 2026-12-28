---
title: Transfer files from Android to Linux: 5 ways that work
h1: How to transfer files from Android to Linux
label: Android to Linux transfers
description: Move photos and files from an Android phone to Linux over Wi-Fi, USB or a browser. When to use Quick Share, MTP, adb, KDE Connect or Syncthing.
short: For a few files, use Quick Share over Wi-Fi. For thousands of photos, use a USB cable. For a folder that should always match, use Syncthing.
next: android-not-showing-up-linux localsend-vs-kde-connect quick-share-ubuntu
---
## Choose by the job

| What you want | Use |
| --- | --- |
| A few photos or a PDF, right now | Quick Share |
| Everything on the phone, thousands of files | USB cable |
| A folder that stays the same on both | Syncthing |
| Notifications and clipboard as well | KDE Connect |
| No app on either side | A cloud drive in the browser |

## 1. Quick Share, over Wi-Fi

The phone has it already. On Linux, install an app that speaks the protocol, such as [GoShare](/en/install). Then on the phone: Share, Quick Share, your computer's name. Compare the four digits, click Accept, and the files land in Downloads.

It asks once per transfer, so select all the photos first and send them together.

## 2. A USB cable

The slow start pays off with large amounts.

1. Connect the phone and unlock it.
2. Pull down the notifications, tap the one about USB and choose File transfer.
3. Open your file manager. The phone is in the sidebar.

Photos are in `DCIM/Camera`. Copy them to the computer first and sort them there, because browsing thousands of files over MTP is slow.

Nothing in the sidebar? See [why Android doesn't show up on Linux](/en/android-not-showing-up-linux).

## 3. adb, for people who like a terminal

With USB debugging turned on in the phone's developer options, `adb` copies whole folders and doesn't choke on long lists:

```sh
adb pull /sdcard/DCIM/Camera ~/Pictures/phone
```

Turn USB debugging off again when you are done. A computer you have approved can do almost anything with the phone while it is on.

## 4. Syncthing, for a folder that keeps itself up to date

Install Syncthing on both (on Android it is now the community app Syncthing-Fork), share the camera folder, and new photos arrive by themselves whenever the two can reach each other. Remember that it mirrors: with the default settings, a photo you delete on the phone is deleted on the computer too. Set the phone's side to Send Only and keep file versions on the computer if you want a backup.

## 5. A cloud drive

Upload on the phone, download in the browser. It works anywhere, but every file travels to a server and back, uses your data plan twice and counts towards your storage.

## What about Bluetooth?

It works with every distro and suits a contact card or a single photo. Classic Bluetooth moves about 2 megabits per second at best, so a 1 GB video takes over an hour.

## Do photos lose quality?

Not with any of the ways above. They copy the file as it is. Chat apps are the ones that shrink pictures.
