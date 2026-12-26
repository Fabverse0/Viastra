# Notion dan Viastra

## Memindahkan catatan dari Notion ke Viastra

1. Di Notion versi web atau desktop, buka **Settings → General → Export all workspace content**. Untuk satu halaman saja, buka halamannya, klik **•••**, lalu **Export**.
2. Pilih format **Markdown & CSV** dan nyalakan **Include subpages**. Tanpa subpages, isi database tidak ikut.
3. Kalau ada pilihan untuk tidak menyertakan gambar dan berkas, pakai itu. Viastra belum bisa menyimpannya, dan filenya jadi jauh lebih kecil. Batasnya 100 MB.
4. Unduh ZIP-nya. Ekspor besar dikirim lewat email, dan tautannya berlaku 7 hari. Jangan diekstrak.
5. Di Viastra, buka **Pengaturan → Impor dari Notion**, pilih ZIP-nya, lalu klik **Periksa file**. Belum ada yang disimpan di langkah ini.
6. Baca hasilnya: berapa catatan baru, apa yang dilewati, dan apa yang tidak ikut. Kalau sudah cocok, klik tombol impornya.

File yang sama boleh diimpor lagi. Halaman yang sudah pernah masuk dilewati, dan catatan yang sudah kamu ubah di Viastra tidak ditimpa.

## Memindahkan catatan dari Viastra ke Notion

Tidak butuh fitur khusus, karena Notion bisa mengimpor Markdown.

1. Di Viastra, buka **Pengaturan → Unduh semua data**.
2. Ekstrak ZIP-nya. Di dalamnya ada folder `markdown`.
3. Jadikan folder `markdown` itu ZIP baru. Di Windows: klik kanan foldernya, lalu **Compress to → ZIP File**. Pilih foldernya, bukan isinya, supaya susunannya tetap.
4. Di Notion versi web atau desktop, buka **Settings → Import**, lalu pilih ZIP (**Convert Zip to pages**).

Kalau hanya beberapa catatan, pilih **Text & Markdown** dan ambil file `.md`-nya langsung.

Yang perlu diketahui:

- Menurut Notion, impor dengan lebih dari 10.000 berkas sering gagal atau hanya masuk sebagian. Bagi menjadi beberapa ZIP.
- Notion menyebut Markdown di luar yang standar mungkin tidak terbaca. Tautan seperti `[[notes/Judul|teks]]` dan properti di awal berkas termasuk di situ, jadi kemungkinan muncul sebagai teks biasa. Ini belum dicoba di akun Notion sungguhan.

Sumber: [Export your content](https://www.notion.com/help/export-your-content) dan [Import data into Notion](https://www.notion.com/help/import-data-into-notion), dibaca 26 Desember 2026.
