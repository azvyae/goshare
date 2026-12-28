---
title: Cara kirim foto tanpa mengurangi kualitas, WA termasuk
h1: Kirim foto tanpa mengurangi kualitas
label: Kirim foto tanpa pecah
description: Foto pecah setelah dikirim lewat WhatsApp? Kirim sebagai dokumen, pakai Quick Share, atau bagikan link. Ini bedanya, dan cara mengecek file-nya masih asli.
short: Lewat WhatsApp, kirim sebagai dokumen, bukan sebagai foto. Kalau orangnya ada di dekat lu, pakai Quick Share. File-nya sampai persis sama.
next: memindahkan-foto-dari-hp-ke-laptop cara-kirim-file-besar quick-share-adalah
---
## Kenapa fotonya pecah?

Aplikasi chat mengecilkan foto supaya cepat terkirim dan hemat kuota. Foto 4 MB bisa jadi beberapa ratus KB. Di layar HP nggak kelihatan. Begitu dicetak atau di-zoom, baru ketahuan.

Mengirim ulang foto yang sudah dikecilkan nggak mengembalikannya. Mulai lagi dari file asli.

## Lewat WhatsApp

1. Buka chat-nya, ketuk ikon klip.
2. Pilih Dokumen, bukan Galeri.
3. Cari fotonya dan kirim.

Foto sampai sebagai file biasa, tanpa pratinjau besar, dan ukurannya nggak berubah. Batasnya 2 GB per file.

Tombol HD di layar kirim foto itu beda. Hasilnya lebih tajam daripada kiriman biasa, tapi tetap dikecilkan. Cukup buat Instagram, kurang buat cetak besar.

## Orangnya ada di dekat lu

Pakai Quick Share. Pilih fotonya, Bagikan, Quick Share, ketuk nama HP-nya. File disalin apa adanya, lengkap dengan tanggal dan lokasinya, dan nggak makan kuota.

Ke laptop juga bisa. Di Linux, laptop lu butuh [GoShare](/unduh). Di Windows, [aplikasi dari Google](/quick-share-di-laptop).

## Orangnya jauh dan fotonya banyak

| Cara | Kualitas |
| --- | --- |
| Google Drive, bagikan link | Asli |
| Google Foto, bagikan album | Asli, kalau setelan cadangan lu "Kualitas asli" |
| Telegram, kirim sebagai file | Asli |
| Email | Asli, tapi total lampiran biasanya mentok di 25 MB |
| Instagram, Messenger | Dikecilkan |

Buat satu album, masukkan ke file ZIP dulu. Penerimanya cukup mengunduh sekali.

## Cara mengecek masih asli atau nggak

Buka detail fotonya di dua perangkat, lalu bandingkan:

- **Ukuran file.** Harus sama persis, bukan mirip.
- **Resolusi.** Foto kamera 12 MP berukuran sekitar 4000 x 3000. Kalau yang sampai 1600 x 1200, sudah dikecilkan.

Di laptop Linux bisa lebih pasti. Dua file yang identik menghasilkan kode yang sama:

```sh
sha256sum foto-asli.jpg foto-kiriman.jpg
```

## Sebelum mengirim yang asli

File asli sering menyimpan lokasi tempat foto diambil. Kalau dikirim ke orang yang nggak lu kenal, hapus dulu lokasinya. Di Google Foto, geser foto ke atas dan ketuk hapus di bagian lokasi.
