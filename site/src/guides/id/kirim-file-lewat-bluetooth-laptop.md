---
title: Cara kirim file lewat Bluetooth di laptop dan HP
h1: Kirim file lewat Bluetooth di laptop
label: Kirim file lewat Bluetooth
description: Cara kirim dan terima file lewat Bluetooth antara HP dan laptop Windows atau Linux, di mana file-nya tersimpan, dan kenapa sering gagal atau lambat.
short: Sambungkan dulu HP dan laptop, lalu buka jendela terima file di laptop sebelum mengirim. Langkah kedua inilah yang paling sering terlewat.
next: cara-kirim-file-dari-hp-ke-laptop cara-kirim-file-besar quick-share-adalah
---
## Dari HP ke laptop Windows

1. Di laptop, buka Setelan, Bluetooth & perangkat, lalu sambungkan HP lu.
2. Masih di laptop, klik kanan ikon Bluetooth di pojok kanan bawah dan pilih Receive a File. Biarkan jendelanya terbuka.
3. Di HP, pilih file, Bagikan, Bluetooth, lalu nama laptop.
4. Setelah selesai, klik Finish dan pilih folder tujuannya.

Tanpa langkah kedua, Windows menolak kiriman dan HP cuma bilang gagal.

## Dari HP ke laptop Linux

Di Ubuntu dan Fedora dengan GNOME, buka Settings, lalu Bluetooth, dan biarkan halaman itu terbuka. Laptop hanya menerima file selama lu ada di sana. HP yang sudah tersambung bisa langsung mengirim.

Di KDE Plasma, klik kanan ikon Bluetooth, buka setelannya, dan atur bagian menerima file.

## Dari laptop ke HP

- **Windows:** klik kanan ikon Bluetooth, pilih Send a File, lalu pilih HP lu.
- **GNOME:** buka Settings, Bluetooth, ketuk nama HP, lalu Send Files.

Terima di notifikasi HP.

## File-nya tersimpan di mana?

| Perangkat | Tempat |
| --- | --- |
| Windows | Folder yang lu pilih di langkah terakhir. Kalau terlewat, cari di Documents |
| GNOME | Folder Downloads |
| HP Android | Folder `Download` atau `Bluetooth`, tergantung merek |

## Kenapa lambat banget?

Bluetooth yang dipakai buat kirim file cuma sanggup sekitar 2 megabit per detik dalam keadaan terbaik. Hitungannya kira-kira begini:

| Ukuran | Bluetooth |
| --- | --- |
| Foto 4 MB | 16 detik |
| PDF 20 MB | 1 menit lebih |
| Video 1 GB | Lebih dari 1 jam |

Angka Bluetooth 5 yang besar di kotak HP nggak berlaku di sini, karena kirim file masih memakai jalur yang lama.

## Kalau gagal terus

1. Hapus pasangannya di dua perangkat, lalu sambungkan ulang.
2. Dekatkan sampai satu meter dan jauhkan dari earphone yang lagi dipakai.
3. Kirim satu file dulu, jangan sepuluh.
4. File `.apk` dan `.zip` ditolak sebagian HP. Ganti cara buat yang ini.

iPhone nggak bisa kirim file ke laptop lewat Bluetooth sama sekali. Pakai kabel atau LocalSend. Di Linux ada juga AirDrop lewat [GoShare](/unduh), kalau kartu Wi-Fi-nya mendukung.

## Yang lebih cepat dan tetap tanpa kabel

Quick Share memakai Bluetooth cuma buat saling menemukan, lalu mengirim lewat Wi-Fi. Video 1 GB yang tadi selesai dalam hitungan menit. Di Windows pakai [aplikasi Google](/quick-share-di-laptop), di Linux pakai [GoShare](/unduh).
