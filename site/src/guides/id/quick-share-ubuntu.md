---
title: Quick Share di Ubuntu: cara install dan pakainya
h1: Cara pakai Quick Share di Ubuntu
label: Quick Share di Ubuntu
description: Ubuntu nggak punya Quick Share bawaan, tapi bisa ditambah. Ini cara install di Ubuntu 26.04 dan 24.04, membuka firewall, dan mengirim file dua arah.
short: Google nggak membuat Quick Share buat Linux. Install aplikasi yang memakai protokol yang sama, sambungkan HP dan laptop ke satu Wi-Fi, dan laptop Ubuntu lu langsung muncul di HP.
pair: quick-share-ubuntu
next: quick-share-di-laptop kirim-file-dari-laptop-ke-hp hp-tidak-terbaca-di-laptop
---
## Cek versi Ubuntu lu

Jalankan `lsb_release -d` di terminal.

| Ubuntu | Yang diinstal |
| --- | --- |
| 26.04 ke atas | [GoShare](/unduh), paket .deb |
| 24.04 dan 22.04 | [Packet](https://flathub.org/apps/io.github.nozwock.Packet), dari Flathub |

GoShare butuh libadwaita 1.6, sedangkan Ubuntu 24.04 berhenti di 1.5. Packet membawa pustakanya sendiri lewat Flatpak, jadi tetap jalan di versi lama.

## Install di Ubuntu 26.04

[Unduh file .deb-nya](/unduh), buka terminal di folder unduhan, lalu jalankan:

```sh
sudo apt install ./goshare_*_amd64.deb
```

Jangan lupa `./` di depan nama file. Tanpa itu, apt mencari di servernya sendiri dan bilang paketnya nggak ada.

## Install di Ubuntu 24.04

```sh
sudo apt install flatpak
flatpak install https://flathub.org/repo/appstream/io.github.nozwock.Packet.flatpakref
```

Keluar lalu login lagi supaya ikonnya muncul di menu.

## Terima file dari HP

1. Buka aplikasinya di laptop.
2. Di HP, pilih file, Bagikan, lalu Quick Share.
3. Ketuk nama laptop lu.
4. Cocokkan empat angka di dua layar, lalu klik Accept.

File-nya masuk ke folder Downloads.

## Kirim file ke HP

Tarik file ke jendela GoShare. Di HP, buka Quick Share dan pilih Terima supaya HP-nya kelihatan. Pilih HP itu di laptop, lalu terima di layar HP.

## Kalau firewall-nya nyala

Ubuntu memasang `ufw` dalam keadaan mati. Cek dulu:

```sh
sudo ufw status
```

Kalau tertulis active, tutup GoShare, tambahkan `"port": 53601` ke `~/.config/goshare/config.json`, buka lagi, lalu izinkan port-nya:

```sh
sudo ufw allow 53601/tcp
```

## Biar selalu siap

Di Preferences, nyalakan Start at Login. GoShare menunggu di tray dan baru muncul waktu ada kiriman. Kalau lagi di kafe, ganti ke Hidden, atau For 10 minutes waktu perlu.

## Yang sering ditanya

### Perlu akun Google?

Nggak. GoShare nggak login ke mana pun. Karena itu, tiap kiriman harus lu terima sendiri.

### HP Samsung, Xiaomi, Oppo, dan Vivo bisa?

Quick Share ada di HP Android 6 ke atas dengan layanan Google, apa pun mereknya. Nama menunya bisa sedikit beda. Kalau HP lu nggak ketemu, [kasih tahu gw modelnya](https://github.com/azvyae/goshare/issues/new).
