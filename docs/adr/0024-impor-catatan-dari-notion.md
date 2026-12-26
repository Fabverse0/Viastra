# ADR 0024: Impor Catatan dari Notion

- **Status**: Diterima
- **Tanggal**: 2026-12-26

## Konteks

Catatan lama ada di Notion. Notion bisa mengekspor satu halaman atau seluruh workspace sebagai "Markdown & CSV" dalam satu ZIP. File itu harus bisa menjadi catatan Viastra tanpa menyalin satu per satu. Filenya datang dari luar, jadi tidak bisa dipercaya, dan servernya bermemori kecil.

### Bentuk ekspornya

Notion hanya mendokumentasikan garis besarnya. Sisanya dibaca dari satu ekspor asli bertanggal Agustus 2025 (281 berkas, dipakai sebagai contoh di test Obsidian Importer), dari susunan satu ekspor lain bertanggal November 2025, dan dari beberapa alat lain yang membacanya.

| Hal | Sumber |
| --- | --- |
| Halaman menjadi `.md`, database menjadi `.csv` ditambah satu `.md` per baris, callout menjadi HTML | Dokumentasi Notion |
| Folder untuk subhalaman bisa dimatikan (`Create folders for subpages`), dan path panjang bisa gagal dibuka di Windows | Dokumentasi Notion |
| ZIP di dalam ZIP, bernama `Export-…-Part-1.zip` atau `ExportBlock-…-Part-1.zip`, juga untuk ekspor kecil | Kedua ekspor asli |
| Nama berkas diakhiri spasi dan 32 digit heksadesimal | Ekspor asli |
| `Nama.csv` berisi kolom di tampilannya, `Nama_all.csv` berisi semua kolom. Keduanya diawali BOM | Ekspor asli |
| Baris pertama `# Judul`, lalu `Nama: nilai` per properti untuk baris database | Ekspor asli |
| Tautan antar halaman berupa path relatif dengan `%20`, termasuk ID-nya | Ekspor asli |
| Tidak ada tanggal halaman. Waktu berkas di ZIP adalah waktu ekspornya | Ekspor asli |
| Folder subhalaman sekarang bisa tanpa ID | Satu alat lain, belum pernah dilihat langsung |
| Toggle bisa menjadi `<details>`, dan gambar bisa menjadi tautan bertanda tangan yang mati setelah sekitar satu jam | Satu alat lain, belum pernah dilihat langsung |

**Yang belum bisa dipastikan**: panjang judul saat nama berkasnya dipotong, bentuk tanggal untuk setiap pengaturan tanggal, zona waktu di properti tanggal, bentuk relasi di properti, dan bagaimana nilai properti yang berisi baris kosong ditulis. Semuanya dibuat supaya salah tebak tidak menghilangkan isi: teks yang tidak dikenali tetap tinggal di catatan.

## Keputusan

### Cara pakai

1. **`POST /api/import/notion` menerima ZIP langsung sebagai body.** Bawaannya pratinjau, dan hanya `?dryRun=false` yang menyimpan, sama seperti ADR 0015.
2. **Pratinjau mengubah semua halaman tanpa menulis ke database.** Berbeda dengan ADR 0015, yang menulis dulu lalu membatalkan. Catatan baru tidak punya aturan yang hanya diketahui database, jadi pratinjau tidak perlu mengunci atau memakai disk database.
3. **Semua masuk atau tidak sama sekali**, dalam satu transaksi.

### Isi catatan

4. **Satu halaman menjadi satu catatan**, begitu juga satu baris database. Judulnya dari baris `# Judul`, karena nama berkas bisa terpotong. Judul yang lebih dari 200 karakter dipotong, dan judul lengkapnya menjadi baris pertama catatan.
5. **Properti masuk ke frontmatter** sebagai teks, persis seperti ditulis Notion. Baris `Nama: nilai` hanya dianggap properti kalau halamannya baris database dan namanya ada di CSV-nya. Tanpa syarat itu, kalimat biasa seperti `Catatan: beli susu` ikut hilang dari isi. `notion_database` menyimpan nama database-nya. Kalau propertinya melebihi 16 KB, semuanya tetap di isi catatan.
6. **Tautan antar halaman menjadi `[[note:<id>|teks]]`**, dicari dari ID halaman di alamatnya, bukan dari foldernya. Jadi susunan folder apa pun tetap jalan. Alamat `notion.so` ke halaman yang ikut diimpor juga diubah. Tautan ke halaman yang tidak ada di file, atau yang tidak jadi catatan, menjadi teks biasa dan dihitung di pratinjau. Karena itu halaman yang tidak muat dicari dulu, sebelum ada tautan yang ditulis.
7. **Tanggal hanya dipakai kalau ada propertinya**, yaitu `Created time` dan `Last edited time` atau nama yang mirip. Dibaca dalam zona waktu pengguna. Tanggal yang bisa berarti dua hari (`04/12/2024`), di masa depan, atau sebelum tahun 2000 diabaikan. Tanpa properti itu, tanggalnya hari impor.
8. **Gambar dan berkas tidak disimpan**, karena belum ada tempat menyimpannya. Di tempatnya ditulis `(gambar … tidak ikut diimpor)`. Tautan bertanda tangan milik Notion juga diganti, karena siapa pun yang memegangnya bisa membuka berkasnya. Selain gambar, alamat relatif hanya dianggap berkas kalau berkasnya ada di ZIP, sebab teks biasa seperti `handlers[0](event.target)` terlihat seperti tautan.
9. **Callout menjadi kutipan dan `<details>` menjadi teks biasa**, karena tampilan catatan tidak menjalankan HTML.
10. **Yang dilewati disebutkan namanya**: halaman kosong (Notion membuatnya untuk database di dalam halaman), halaman di atas 200 KB, yang rusak, yang ID-nya sama dengan halaman lain tetapi isinya berbeda, dan database yang datang tanpa halamannya.
11. **Tidak ada peristiwa di Timeline.** Catatannya tidak ditulis hari ini, dan ribuan peristiwa sekaligus akan menutupi kegiatan hari itu.

### Mengenali catatan yang sudah pernah diimpor

12. **ID halaman Notion disimpan di frontmatter sebagai `notion_id`.** Halaman yang ID-nya sudah ada di akun itu dilewati, termasuk kalau catatannya sudah diedit atau diarsipkan. Impor tidak pernah menimpa tulisan pengguna. Dengan begitu file yang sama, atau ekspor baru dengan beberapa halaman tambahan, aman diimpor lagi, dan halaman baru bisa menautkan ke catatan lama.
13. **Tidak perlu migration.** `notion_id` ikut terbawa saat ekspor dan pemulihan Viastra. Halaman tanpa ID di namanya dikenali dari nama berkas dan isinya, jadi versi yang sudah berubah dianggap halaman baru.
14. **Dua impor bersamaan saling menunggu** lewat kunci per pengguna di database, setelah `auth.HoldOffImport` (ADR 0015).

### Keamanan

15. **File ditulis ke file sementara, dan halaman dibaca satu per satu.** Semua ZIP di dalamnya masuk ke satu file sementara. Yang ada di memori hanya daftar nama, paling banyak 50.000 judul baris dan nama kolom dari semua CSV, dan paling banyak 200 catatan. File sementara dihapus di semua jalur.
16. **Batasnya**: unggahan 100 MB, ZIP di dalamnya 100 MB setelah dibuka, seluruh teks 256 MB, 50.000 entri, 100.000 tautan, dan dua impor sekaligus di seluruh server. Ukuran yang tertulis di dalam ZIP tidak dipercaya. ZIP hanya dibuka satu tingkat, dan hanya kalau di luarnya tidak ada halaman, karena ZIP lain adalah lampiran.
17. **Nama di dalam ZIP tidak pernah dipakai sebagai lokasi berkas.** Entri dengan path keluar folder, symbolic link, dan sejenisnya tetap dilewati dan disebutkan, karena ekspor asli tidak memilikinya.
18. **Semua query menyaring berdasarkan pengguna yang login**, dan pemiliknya tidak pernah dibaca dari file.

## Alternatif yang tidak dipilih

- **API Notion** memberi tanggal dan tipe properti yang pasti, tetapi butuh token, izin per halaman, dan ribuan permintaan untuk pemindahan yang hanya dilakukan sekali.
- **Ekspor HTML** memuat tipe properti, tetapi harus diubah ke Markdown lagi dan butuh pengurai HTML.
- **Kolom `notion_id` di tabel `notes`** lebih cepat dicari, tetapi menambah kolom untuk sesuatu yang dipakai sesekali. Frontmatter sudah cukup.
- **Memperbarui catatan yang sudah ada** bisa menimpa tulisan pengguna di Viastra.
- **Satu catatan per database** berisi daftar barisnya. Tautannya hanya menjadi teks, dan barisnya bisa dikenali dari `notion_database`.

## Konsekuensi

- Halaman catatan belum menampilkan frontmatter. Propertinya tersimpan dan ikut diekspor, tetapi belum terlihat di aplikasi.
- Yang hilang: gambar dan berkas, komentar, tampilan database, rumus yang hidup, dan hubungan induk-anak selain tautannya. Isi folder tidak disimpan.
- Membatalkan impor berarti mengarsipkan catatannya satu per satu. Karena itu pratinjau menampilkan beberapa judul pertama.
- Mengubah atau menghapus `notion_id` membuat halamannya dianggap baru pada impor berikutnya.
- Catatan lama yang tautannya dulu menjadi teks biasa tidak diperbarui saat halaman tujuannya diimpor belakangan.
