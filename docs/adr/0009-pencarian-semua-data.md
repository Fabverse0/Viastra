# ADR 0009: Pencarian Semua Data

- **Status**: Diterima
- **Tanggal**: 2026-12-22

## Keputusan

1. **Setiap modul mencari di tabelnya sendiri.** Modul `search` tidak punya tabel. Ia menerima satu fungsi pencarian per tipe hasil, menjalankannya berurutan, lalu menggabungkan hasilnya. Menambah tipe baru cukup dengan menulis fungsi di modul pemiliknya dan mendaftarkannya di `main.go`.
2. **Teks pencarian diolah sekali di `platform/fulltext`.** Aturannya sama dengan pencarian catatan: konfigurasi `simple`, semua kata harus cocok, tanda kutip untuk frasa, `or` untuk pilihan, dan tanda minus untuk pengecualian. Pencarian semua data menambahkan satu aturan: kata terakhir cocok sebagai awalan, kecuali kalau teksnya berakhir dengan tanda kutip. Untuk kata majemuk seperti "jalan-jalan", setiap potongannya menjadi awalan. Pencarian di daftar catatan tetap mencocokkan kata utuh.
3. **Urutan hasil**: judul yang memenuhi seluruh pencarian, lalu relevansi (`ts_rank`), lalu waktu perubahan terakhir, lalu id. Item Inbox, log harian, dan review tidak punya judul, jadi selalu berada di bawah kecocokan judul.
4. **Jumlah hasil dibatasi `limit`** (bawaan 30, maksimal 100), baik per tipe maupun totalnya. `hasMore` memberi tahu bahwa masih ada hasil lain. Tidak ada cursor, karena pengguna bisa mempersempit kata atau memilih tipe.
5. **Yang tidak dicari**: data yang diarsipkan, milestone dari goal yang diarsipkan, dan item Inbox yang sudah dipilah, karena isinya sudah menjadi tugas atau catatan. Data yang sudah selesai tetap muncul dengan penanda `completed`.
6. **Cuplikan berupa teks biasa**, paling panjang 200 karakter, dan bisa memuat tanda Markdown. Tampilan harus merendernya sebagai teks, bukan HTML.
7. **Vektor dihitung saat mencari**, kecuali untuk catatan yang sudah punya kolom tersimpan.

## Konsekuensi

- Waktu pencarian tumbuh bersama jumlah teks. Dengan 5.000 tugas, 2.000 catatan, dan 1.000 log harian berisi sekitar 440 kata, satu pencarian memakan kira-kira 1 detik di laptop. Lebih dari separuhnya untuk log harian.
- Kalau mulai terasa lambat, langkah pertamanya adalah kolom `tsvector` tersimpan dengan indeks GIN di `daily_logs`, seperti di `notes`. Pada data uji, pencocokannya turun dari 615 ms menjadi 2 ms. Berikutnya `tasks`, lalu `reviews`.
- Menjalankan semua modul secara paralel hanya menghemat sekitar seperempat waktu tetapi memakai sampai tujuh koneksi database, jadi tidak dipakai.
- Konfigurasi `simple` tidak mengenal kata dasar: "lari" menemukan "larinya", tetapi tidak menemukan "berlari".
- Alamat email dan tautan disimpan PostgreSQL sebagai satu kata, jadi hanya ditemukan dari bagian depannya.
