# Changelog

## Unreleased

- GoShare for Windows 10 and 11: files, folders, links and text both ways with Android phones, a tray icon, notifications with buttons, and "Send to" in Explorer. It does not have AirDrop yet, and says which Wi-Fi card the computer has and whether that could do it.
- On laptops with the Intel AX211 `8086:51f1`, Wi-Fi stays connected while AirDrop is on.
- Building from source makes the same packages as the ones to download, with AirDrop's radio service in them, and takes only Go.
- When the receiver cancels, the sender now says so. Often it said that the other device had disconnected.

## 0.2.0

- Shares files, folders and links with iPhone, iPad and Mac over AirDrop, both ways, on [Wi-Fi cards that can](https://github.com/t4t5/owly#supported-hardware). Many cannot do both at once: there, Wi-Fi pauses while AirDrop is on.
- The packages bring the radio service of [Owly](https://github.com/t4t5/owly), version 0.5.0, which AirDrop needs. They replace Owly's own package.
- `goshare-cli` has `-airdrop` for the same.
- Names from other devices can no longer hide their file type with characters that reverse the text.

## 0.1.0

First release.

- Receives and sends files, folders, links and text between Linux and Android phones, over the same protocol as Quick Share. It receives Wi-Fi passwords too.
- Finds phones over Wi-Fi, and is found over Bluetooth.
- A notification asks before anything is saved, with the same four-digit PIN as on the phone.
- A window, a tray icon, starting at login, and `goshare-cli` for a terminal.
- Packages for Debian, Ubuntu, Fedora and Arch, on 64-bit Intel and AMD computers.
