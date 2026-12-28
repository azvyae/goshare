---
title: Quick Share on Ubuntu: set it up in five minutes
h1: How to use Quick Share on Ubuntu
label: Quick Share on Ubuntu
description: Ubuntu has no Quick Share of its own, but a small app adds it. Install it on Ubuntu 26.04, open the firewall, and send files both ways with your phone.
short: Google makes no Quick Share for Linux. Install an app that speaks the same protocol, keep both devices on one Wi-Fi network, and your Ubuntu computer appears in the phone's share sheet.
pair: quick-share-ubuntu
next: transfer-files-android-to-linux rquickshare-alternatives is-quick-share-safe
---
## Which Ubuntu do you have?

Run `lsb_release -d` in a terminal, or look in Settings under About.

| Ubuntu | What to install |
| --- | --- |
| 26.04 and later | [GoShare](/en/install), as a .deb |
| 24.04 | [Packet](https://flathub.org/apps/io.github.nozwock.Packet), from Flathub |
| 22.04 | Packet from Flathub, or the legacy build of rquickshare |

GoShare needs libadwaita 1.6, and Ubuntu 24.04 stopped at 1.5. A Flatpak brings its own libraries, which is why Packet runs on the older releases.

## Install it on Ubuntu 26.04

Download the .deb from the [install page](/en/install), open a terminal in that folder and run:

```sh
sudo apt install ./goshare_*_amd64.deb
```

The `./` matters. Without it, apt looks for a package of that name in its own archive and finds nothing.

Open GoShare from the app menu. The row at the top shows the name your phone will see and says that phones nearby can find this computer.

## Send a photo from the phone

1. Open the photo and tap Share, then Quick Share.
2. Wait for your computer's name and tap it.
3. Compare the four digits on both screens and click Accept.

The file goes to your Downloads folder. You can pick another folder in Preferences.

## Send a file to the phone

Drop the file on the GoShare window. On the phone, open the Quick Share page and choose Receive, which makes it visible for as long as that page is open. Pick the phone in the list and accept on its screen.

## If Ubuntu's firewall is on

Ubuntu installs `ufw` but leaves it off. Check with:

```sh
sudo ufw status
```

If it says active, give GoShare a fixed port. Quit the app, add `"port": 53601` to `~/.config/goshare/config.json`, start it again and run:

```sh
sudo ufw allow 53601/tcp
```

## Start it with the computer

Turn on Start at Login in Preferences. GoShare then waits in the tray and only shows a notification when somebody sends you something. If you work in cafés, switch to Hidden there, or to For 10 minutes when you need it.

## Questions

### Does Samsung's Quick Share work too?

Samsung and Google merged their two apps under the Quick Share name, so Galaxy phones show up in the same list. Samsung adds settings of its own, and the names in its menus can differ from the ones here.

### Do I need a Google account on Ubuntu?

No. GoShare never signs in anywhere. That also means the phone's "Your devices" setting does not include your computer, so you accept each transfer by hand.
