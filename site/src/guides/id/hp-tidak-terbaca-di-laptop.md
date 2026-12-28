---
title: HP tidak terbaca di laptop padahal mengecas? Ini solusinya
h1: HP tidak terbaca di laptop
label: HP tidak terbaca di laptop
description: HP mengecas tapi tidak terbaca di laptop Windows atau Linux? Cek mode USB, kabel, port, dan driver, urut dari yang paling gampang. Ada juga cara tanpa kabel.
short: Buka kunci HP, geser notifikasi, dan ubah mode USB ke Transfer file. Kalau pilihan itu nggak pernah muncul, ganti kabelnya.
next: memindahkan-foto-dari-hp-ke-laptop cara-kirim-file-dari-hp-ke-laptop quick-share-di-laptop
---
## 1. Ubah mode USB di HP

Android cuma mengecas waktu pertama disambungkan. File-nya sengaja disembunyikan sampai lu izinkan.

1. Buka kunci layar.
2. Geser notifikasi dari atas dan ketuk tulisan soal USB.
3. Pilih Transfer file. Di sebagian HP namanya MTP.

HP lupa pilihan ini tiap kali dicabut. Kalau capek mengulang, nyalakan Opsi developer dan ubah Konfigurasi USB default.

## 2. Ganti kabel

Banyak kabel bawaan charger murah cuma punya jalur listrik, tanpa jalur data. Tandanya: HP mengecas, tapi nggak ada notifikasi USB sama sekali.

Coba kabel lain yang pernah dipakai buat memindahkan file. Ini langkah yang paling sering menyelesaikan masalah, jadi jangan dilewati.

## 3. Ganti port

Colok langsung ke laptop, jangan lewat hub. Coba sisi yang lain juga. Bersihkan lubang di HP dengan tusuk gigi kayu kalau kabelnya terasa longgar, pelan-pelan dan dalam keadaan mati.

## 4. Di Windows

1. Klik kanan tombol Start, buka Device Manager.
2. Cari nama HP lu atau "MTP" dengan tanda seru kuning.
3. Klik kanan, pilih Uninstall device, cabut HP, lalu colok lagi.

Windows memasang ulang driver-nya sendiri. Kalau lu memakai Windows edisi N, pasang dulu Media Feature Pack dari Optional features, karena edisi itu nggak punya dukungan MTP.

## 5. Di Linux

Jalankan ini, lalu colok HP-nya:

```sh
sudo dmesg --follow
```

Kalau nggak ada baris baru, masalahnya di kabel atau port. Kalau ada, pasang dukungan MTP:

```sh
# Ubuntu, Debian, Mint
sudo apt install gvfs-backends mtp-tools

# Fedora
sudo dnf install gvfs-mtp
```

Muncul tulisan "Unable to open MTP device"? Ada program lain yang sedang memegang HP lu, biasanya aplikasi foto yang terbuka sendiri. Tutup, cabut, lalu colok lagi.

## 6. Mulai ulang dua-duanya

Kedengarannya basi, tapi layanan MTP di HP memang bisa macet, dan cuma mulai ulang yang membereskannya.

## Tetap nggak terbaca?

Bisa jadi jalur data di port HP rusak, dan itu urusan tukang servis. Tanda paling jelas: kabel yang sama jalan di HP lain.

File-nya tetap bisa diselamatkan tanpa kabel. Pakai [Quick Share di laptop](/quick-share-di-laptop) atau cara lain di [kirim file dari HP ke laptop](/cara-kirim-file-dari-hp-ke-laptop).

## Kalau yang nggak terbaca hotspot-nya

Itu masalah lain. Di setelan hotspot HP, ubah pita 5 GHz ke 2,4 GHz, karena sebagian laptop lama nggak bisa melihat yang 5 GHz.
