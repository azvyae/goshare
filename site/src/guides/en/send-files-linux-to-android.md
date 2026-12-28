---
title: Send files from Linux to Android, terminal included
h1: Send files from Linux to Android
label: Linux to Android transfers
description: Send files, folders, links and text from Linux to an Android phone, from a window or the command line. With goshare-cli, adb push and KDE Connect.
short: Open Quick Share on the phone and choose Receive, then drop the file on GoShare or run goshare-cli send. Accept on the phone and it lands in Downloads.
next: transfer-files-android-to-linux rquickshare-alternatives localsend-vs-kde-connect
---
## With a window

1. On the phone, open Quick Share from the quick settings and choose Receive. It is visible to devices nearby while that page is open.
2. On Linux, open [GoShare](/en/install) and drop files or a folder on the window.
3. Pick the phone from the list, compare the PIN, and accept on the phone.

Files arrive in Downloads, in a folder called Quick Share. Text and links work too: click Send Text, and the phone offers to copy or open them.

## From the command line

`goshare-cli` comes with GoShare. See who is nearby:

```sh
goshare-cli list
```

Send files to your phone, by the name in that list:

```sh
goshare-cli send -to Phone report.pdf photos/
```

Send a link, which beats typing an address on a phone:

```sh
goshare-cli send -to Phone -text "https://example.com/a-very-long-address"
```

Leave out `-to` and it sends to the only device it finds. If there are several, it stops and asks you to choose. It waits a minute for the phone to appear, and `-wait 3m` gives you more time.

The command ends with an error code when the transfer fails or is declined, so it works in scripts:

```sh
make && goshare-cli send -to Phone build/app.apk || echo "Not sent"
```

## With adb, no questions asked

Developers often have this set up already. With USB debugging on:

```sh
adb push report.pdf /sdcard/Download/
```

There is nothing to accept on the phone, which makes it the better choice for automation. The phone has to be connected by cable, or paired for wireless debugging.

## With KDE Connect

Once a phone is paired, this sends a file from a terminal:

```sh
kdeconnect-cli --name "Phone" --share report.pdf
```

## Which one?

| | Quick Share | adb | KDE Connect |
| --- | --- | --- | --- |
| App on the phone | No | No | Yes |
| Works for a visitor's phone | Yes | No | No |
| Accept every time | Yes | No | No |
| Needs a cable | No | Usually | No |

## The phone isn't in the list

Phones hide when nobody is looking for them. Keep the Quick Share page open on the phone, keep Bluetooth on, and make sure both are on the same Wi-Fi. If it still doesn't show, work through the [help page](/en/help).
