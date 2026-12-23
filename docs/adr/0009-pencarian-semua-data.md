# ADR 0009: Pencarian Semua Data

- **Status**: Diterima
- **Tanggal**: 2026-12-22

## Keputusan

1. **Setiap modul mencari di tabelnya sendiri.** Modul `search` tidak punya tabel. Ia menerima satu fungsi pencarian per tipe hasil, menjalankannya berurutan, lalu menggabungkan hasilnya. Menambah tipe baru cukup dengan menulis fungsi di modul pemiliknya dan mendaftarkannya di `main.go`.
2. **Teks pencarian diolah sekali di `platform/fulltext`.** Aturannya sama dengan pencarian catatan: konfigurasi `simple`, semua kata harus cocok, tanda kutip untuk frasa, `or` untuk pilihan, dan tanda minus untuk pengecualian. Pencarian semua data menambahkan satu aturan: kata terakhir cocok sebagai awalan, kecuali kalau kata itu berada di dalam kutipan yang sudah ditutup. Untuk kata majemuk seperti "jalan-jalan", setiap potongannya menjadi awalan. Kata terakhir yang dikecualikan juga berlaku sebagai awalan, jadi `resep -go` ikut membuang "goreng". Pencarian di daftar catatan tetap mencocokkan kata utuh.
3. **Urutan hasil**: judul yang memenuhi seluruh pencarian, lalu relevansi (`ts_rank`), lalu waktu perubahan terakhir, lalu id. Item Inbox, log harian, review, dan afirmasi tidak punya judul, jadi selalu berada di bawah kecocokan judul.
4. **Jumlah hasil dibatasi `limit`** (bawaan 30, maksimal 100), baik per tipe maupun totalnya. `hasMore` memberi tahu bahwa masih ada hasil lain. Tidak ada cursor, karena pengguna bisa mempersempit kata atau memilih tipe.
5. **Yang tidak dicari**: data yang diarsipkan, milestone dari goal yang diarsipkan, dan item Inbox yang sudah dipilah, karena isinya sudah menjadi tugas, catatan, pencapaian, atau wishlist. Pencapaian otomatis yang sedang ditarik juga tidak dicari (ADR 0011). Data yang sudah selesai tetap muncul dengan penanda `completed`.
6. **Cuplikan berupa teks biasa**, paling panjang 200 karakter, dan bisa memuat tanda Markdown. Tampilan harus merendernya sebagai teks, bukan HTML. `ts_headline` membuang bagian yang mirip tag, misalnya pada `List<int>`, jadi query menukar `<` dengan karakter kontrol dan `fulltext.Snippet` mengembalikannya. Tautan antar data ditampilkan dan dicari sebagai teksnya saja (ADR 0013).
7. **Vektor disimpan untuk teks yang panjang.** `daily_logs`, `tasks`, dan `reviews` punya kolom `tsvector` tersimpan seperti `notes`. Vektor catatan, log harian, dan review dibuat setelah penanda tautannya dibuang oleh fungsi `strip_link_markers` (ADR 0013). Untuk `goals`, `milestones`, dan `inbox_items` vektornya dihitung saat mencari, karena masing-masing hanya memakan 9 sampai 24 ms pada data uji. `achievements`, `vision_items`, `wishlist_items`, dan `affirmations` mengikuti cara yang sama, karena batas teksnya sama dengan `goals` atau lebih kecil. Waktunya belum diukur.
8. **Indeks GIN hanya dipasang di `daily_logs`**, dengan `fastupdate = off`. Pada `tasks` dan `reviews`, memindai vektor tersimpan sudah secepat memakai indeks atau hanya berbeda beberapa milidetik.
9. **Query di luar pencarian menyebut kolomnya satu per satu**, supaya vektor tidak ikut dimuat. `SELECT *` dan `RETURNING *` tidak dipakai lagi pada ketiga tabel itu.

## Kenapa bukan indeks ekspresi

Indeks GIN pada ekspresi `to_tsvector(...)` tidak menambah kolom, tetapi hanya membantu kata langka. Menghitung relevansi butuh vektor utuh dari setiap baris yang cocok, jadi untuk kata umum vektornya dihitung ulang. Pada 1.000 log harian berisi sekitar 440 kata:

| Cara | Kata langka | Kata umum |
| --- | --- | --- |
| Tanpa indeks | 1.478 ms | 2.858 ms |
| Indeks ekspresi | 16 ms | 2.546 ms |
| Kolom tersimpan | 65 ms | 137 ms |
| Kolom tersimpan dan GIN | 4 ms | 175 ms |

Angka ini waktu terbaik dari empat kali jalan pada database yang dipakai bersama, jadi yang berarti adalah perbandingannya.

## Konsekuensi

- Dengan 5.000 tugas, 2.000 catatan, dan 1.000 log harian, pencarian kata langka turun dari sekitar 1.050 ms menjadi 47 ms, dan kata umum dari sekitar 1.390 ms menjadi 291 ms. Isi hasilnya tidak berubah.
- Selama tabelnya masih kecil, PostgreSQL bisa tetap memilih memindai tabel, karena biaya membuka vektor yang besar tidak ikut ditaksir. Pada data uji batasnya antara 1.000 dan 2.000 log, dan pemindaian 1.000 log memakan 50 sampai 100 ms.
- Tanpa `fastupdate = off`, entri indeks yang belum dibersihkan vacuum membuat PostgreSQL tetap memindai tabel. Pada dua pengguna dengan 1.000 log masing-masing, itu memakan sekitar 600 ms.
- Vektor menambah ukuran tabel dan dihitung ulang setiap kali teksnya diubah.
- Menjalankan semua modul secara paralel tidak dipakai, karena memakai sampai sebelas koneksi database untuk satu pencarian.
- Konfigurasi `simple` tidak mengenal kata dasar: "lari" menemukan "larinya", tetapi tidak menemukan "berlari".
- Alamat email dan tautan disimpan PostgreSQL sebagai satu kata, jadi hanya ditemukan dari bagian depannya.
