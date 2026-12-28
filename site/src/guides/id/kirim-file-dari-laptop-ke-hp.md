---
title: Cara kirim file dari laptop ke HP tanpa kabel dan tanpa WA
h1: Kirim file dari laptop ke HP
label: Kirim file laptop ke HP
description: Kirim dokumen, foto, link, atau APK dari laptop Windows atau Linux ke HP Android tanpa kabel dan tanpa WhatsApp. Plus letak file-nya setelah sampai di HP.
short: Buka Quick Share di HP dan pilih Terima, lalu tarik file ke aplikasi Quick Share di laptop. HP cuma kelihatan selama halaman Terima itu terbuka.
next: quick-share-di-laptop cara-kirim-file-besar kirim-file-lewat-bluetooth-laptop
---
## Pakai Quick Share

1. **Di HP:** geser dari atas, ketuk Quick Share, pilih Terima.
2. **Di laptop Windows:** buka aplikasi Quick Share, tarik file ke jendelanya, pilih HP lu.
3. **Di laptop Linux:** buka [GoShare](/unduh), tarik file atau folder ke jendelanya, pilih HP lu.
4. Cocokkan PIN dan terima di HP.

Orang sering berhenti di langkah pertama. Dari laptop, HP memang nggak kelihatan sampai halaman Terima dibuka.

## Sudah sampai, file-nya di mana?

Buka aplikasi Files, lalu Download, lalu Quick Share. Foto juga muncul di Galeri, kadang setelah beberapa menit.

## Kirim link atau teks

Mengetik alamat panjang di HP itu menyebalkan. Di GoShare, klik Send Text, tempel link-nya, dan HP langsung menawarkan buat membukanya. Cocok juga buat alamat rumah atau nomor resi.

Yang ini jangan dipakai buat password. Teks yang diterima bisa tersimpan di papan klip HP.

## Kirim dari terminal Linux

```sh
goshare-cli list
goshare-cli send -to Phone laporan.pdf
```

Ganti `Phone` dengan nama HP lu, seperti yang muncul di perintah pertama.

## Tanpa install apa-apa di laptop

- **Google Drive:** unggah lewat browser, buka di HP.
- **Telegram Web:** kirim ke Pesan Tersimpan, sampai 2 GB per file.
- **Kabel data:** sambungkan, pilih Transfer file di HP, lalu salin ke folder Download.

## Mengirim APK

File APK sampai seperti file lain, tapi Android menahan pemasangannya. Waktu dibuka, HP meminta izin memasang aplikasi dari sumber itu. Izinkan hanya kalau lu tahu asal file-nya, lalu matikan lagi izinnya.

## HP nggak muncul di laptop?

| Cek | Kenapa |
| --- | --- |
| Halaman Terima masih terbuka | HP bersembunyi begitu halaman itu ditutup |
| Bluetooth HP menyala | HP mendengarkan lewat Bluetooth dulu |
| Satu Wi-Fi yang sama | Wajib buat laptop Linux |
| Hemat baterai mati | Mode ini bisa menghentikan pencarian |

Masih belum muncul juga? Coba pakai hotspot dari HP itu, atau lanjut ke [halaman bantuan](/bantuan).
