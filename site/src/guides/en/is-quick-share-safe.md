---
title: Is Quick Share safe? What it protects and what it can't
h1: Is Quick Share safe?
label: Is Quick Share safe?
description: Quick Share encrypts files and asks before saving them. The real risks are strangers sending you things and a skipped PIN. Settings to change, and past bugs.
short: Yes, for normal use. Transfers are encrypted, go directly between devices, and wait for your yes. Compare the PIN, and don't stay visible to everyone in public.
next: quick-share-without-wifi localsend-vs-kde-connect quick-share-ubuntu
---
## What protects you

- **Encryption.** The two devices agree on a key for each transfer. Someone else on the same Wi-Fi sees that something is being sent, not what.
- **No server in between.** Files go from one device to the other. The exception is a share link or QR code to a device without Quick Share, which goes through Google's servers.
- **Your answer.** Nothing is saved until you accept.

## What the four digits are for

Both screens show the same PIN. If they match, you are connected to the device you think you are. If they don't, somebody may be sitting in between, so decline.

People skip this step because the name looks right. Anyone can name a phone "Mum's phone". The PIN can't be chosen.

## Set who can see you

On the phone, search the settings for Quick Share and look at who can share with you:

| Setting | Good for |
| --- | --- |
| Your devices | Everyday use |
| Contacts | Family and friends |
| Everyone for 10 minutes | Receiving from someone new, or from Linux |

Google has been [removing the option](https://9to5google.com/2026/02/13/quick-share-removing-always-on-everyone-mode-on-android-matching-iphone/) to stay visible to everyone without a time limit. If your phone still offers it, don't leave it on.

On Linux, [GoShare](/en/install) has the same idea in one menu: Visible, For 10 minutes, Hidden.

## Has it been broken before?

Yes. In 2024 researchers at SafeBreach [reported ten flaws](https://www.securityweek.com/several-vulnerabilities-found-in-googles-quick-share-data-transfer-utility/) in Google's Quick Share, nearly all of them in the Windows app. One let an attacker send a file without the question ever appearing. Google fixed them, and then [fixed one of them again](https://thehackernews.com/2025/04/google-patches-quick-share.html) after a way around the repair was found. If you use the Windows app, keep it up to date.

## And the Linux apps?

They are separate programs, written by volunteers who worked out the protocol. Those Windows bugs were in Google's code, not in theirs. On the other hand, no security firm has examined GoShare, and we don't claim one has. What it does: it asks before saving, turns a name like `../../.bashrc` into an ordinary file name, never overwrites a file, and limits how much a stranger can make it hold in memory. The [code is public](https://github.com/azvyae/goshare).

## Four habits

1. Compare the PIN.
2. Decline what you didn't expect.
3. Hide when you are in public.
4. Treat a received program like any download. Encryption protects the trip, not what is inside.
