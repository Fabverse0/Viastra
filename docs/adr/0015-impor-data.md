# ADR 0015: Impor untuk Memulihkan Data

- **Status**: Diterima
- **Tanggal**: 2026-12-23

## Konteks

Ekspor (ADR 0010) menghasilkan `data.json` yang lengkap, tetapi belum ada jalan balik. Kalau laptop rusak atau databasenya pindah, data harus bisa kembali seperti semula. File yang diunggah tidak bisa dipercaya: bisa rusak, diedit, atau sengaja dibuat jahat. Database yang sama juga bisa berisi data pengguna lain.

## Keputusan

### Cara pakai

1. **`POST /api/import` menerima filenya langsung sebagai body**, berupa zip hasil ekspor atau `data.json` saja. Di dalam zip hanya `data.json` yang dibaca. Tidak ada yang ditulis ke disk, jadi nama file di dalam zip tidak berpengaruh.
2. **Bawaannya pratinjau.** Hanya `?dryRun=false` yang menyimpan. Pratinjau menjalankan langkah yang sama persis lalu membatalkan transaksinya, jadi jawabannya bisa dipegang. Karena itu pratinjau juga mengunci (lihat nomor 9).
3. **Hanya ke akun yang masih kosong.** Penggabungan butuh banyak keputusan yang belum ada, misalnya untuk dua log di tanggal yang sama. Akun berisi mendapat `409 account_not_empty`.
4. **Kosong berarti tidak punya satu baris pun**, termasuk yang diarsipkan dan riwayat timeline. Setiap modul memeriksa tabelnya sendiri. Ada dua pengecualian:
   - Tujuh area bawaan, karena dibuat otomatis saat daftar area dibuka. Syaratnya masih persis seperti saat dibuat dan belum dipakai apa pun. Baris ini dihapus, bukan diarsipkan, karena bukan buatan pengguna.
   - Zona waktu, bahasa, dan pengaturan notifikasi. Semuanya diganti dengan isi file.

   Sesi login dan sambungan ke layanan lain (`integrations`) tidak dihitung dan tidak disentuh, karena milik server ini dan tidak ada di file.

### Isi yang dipulihkan

5. **Semua ID diganti.** Kalau ID asli dipertahankan, file yang sama tidak bisa masuk ke akun kedua di database yang sama, dan penolakannya membocorkan bahwa ID itu ada. ID baru dibuat dengan XOR 62 bit terakhir memakai angka acak yang berbeda di setiap impor. Hasilnya:
   - ID yang sama selalu menjadi ID baru yang sama, jadi rujukan cukup diubah dengan cara yang sama tanpa tabel pemetaan.
   - 64 bit pertama UUIDv7 berisi waktu dan tidak berubah, jadi urutan data tetap.
   - ID di tautan `[[goal:<id>|teks]]` ikut diganti di semua teks Markdown. Tautan di fokus berikutnya pada review dan di nilai frontmatter catatan juga ikut. Nama kolom frontmatter tidak diubah, karena dua nama yang hanya beda huruf besar dan kecil di ID-nya akan menjadi kembar. Yang ada di dalam kode dibiarkan, sama seperti saat ekspor.
6. **Riwayat masuk apa adanya**, termasuk semua waktu, arsip, dan pencapaian yang ditarik. Impor tidak menambah peristiwa timeline. Nomor urut peristiwa dibuat ulang oleh database, jadi barisnya ditulis menurut urutan lama. Satu-satunya data yang dibuat baru adalah pencapaian otomatis, dan hanya kalau file berasal dari sebelum tabel `achievements` ada. Goal yang selesai dan milestone yang dirayakan mendapat pencapaiannya, sama seperti yang dilakukan migration 00013 untuk data di database. File yang punya tabelnya dipakai apa adanya.
7. **Tabel `links` dan kolom pencarian dihitung ulang** dari teksnya.
8. **Identitas dari file diabaikan.** Pemilik semua baris adalah pengguna yang login. ID, email, dan nama di `profile` tidak dipakai.

### Keamanan

9. **Satu transaksi dengan dua kunci.** Impor memegang kunci per pengguna milik area dan goal, lalu mengunci baris `users` dengan `FOR UPDATE`. Setiap baris data merujuk ke `users`, sehingga penulisan dari modul mana pun menunggu sampai impor selesai. Dua hal yang perlu diperhatikan:
   - **Menunggu saja tidak cukup kalau kuncinya unik.** PostgreSQL memasukkan baris ke indeks unik dulu, baru memeriksa rujukan ke `users`. Penulis log harian, misalnya, sudah memegang tanggalnya saat mulai menunggu impor. Begitu impor menulis tanggal yang sama, impor menunggu penulis itu juga, dan database membatalkan salah satunya. Karena itu log harian, review, dan pengaturan notifikasi memanggil `auth.HoldOffImport` di awal transaksinya, sebelum menyentuh indeks apa pun.
   - **Aturan untuk modul baru:** transaksi yang menambah baris dengan kunci unik yang bisa juga ada di file ekspor, seperti tanggal, harus memanggil `auth.HoldOffImport` lebih dulu atau memakai kunci area. Kunci unik yang berisi ID aman, karena impor selalu membuat ID baru. Tabel yang tidak diimpor, seperti `sessions` dan `integrations`, juga aman.
10. **Setiap modul memeriksa dan menulis tabelnya sendiri** lewat fungsi `Import`, pasangan dari `Export`. Fungsi ini membaca dan memeriksa barisnya tanpa database, lalu mengembalikan fungsi kedua yang menulis. Semua modul selesai memeriksa sebelum kunci diambil, jadi file yang salah tidak menahan siapa pun. Pemeriksaannya memakai fungsi validasi yang sama dengan API. Aturan yang biasanya hanya dijaga database, seperti rujukan dan tanggal ganda, diperiksa lebih dulu supaya letak kesalahannya bisa disebutkan.
11. **Kesalahan disebutkan letaknya**: nama tabel, nomor baris, ID, dan kolom, paling banyak 100. Isi data tidak pernah ikut, baik di jawaban maupun di log.
12. **Ada batas ukuran supaya memori dan disk terjaga**: unggahan 64 MB, `data.json` 64 MB setelah diekstrak, 50.000 entri zip, 300.000 baris, 2 MB per baris, 64 anggota tingkat atas, dan 100.000 tautan. Ukuran yang tertulis di dalam zip tidak dipercaya.
    - 64 MB masih longgar: 100.000 peristiwa timeline hanya sekitar 27 MB. Batas 300.000 baris baru tercapai kalau rata-rata barisnya di bawah 220 byte, padahal satu peristiwa timeline sekitar 280 byte.
    - Nama kembar tidak diperiksa oleh pembaca JSON untuk seluruh file, karena ia harus mengingat semua nama. File 40 MB berisi jutaan nama pendek pernah memakai 1,3 GB. Sekarang nama di tingkat atas dibatasi jumlahnya, dan nama kolom diperiksa per baris setelah ukuran barisnya diketahui.
    - Nilai `format` dibandingkan apa adanya tanpa diurai. Nilai sebesar 40 MB yang berisi jutaan nama pendek pernah memakai 440 MB hanya untuk ditolak.
    - Tautan dihitung dari semua modul saat file diperiksa, sebelum kunci diambil. Baris yang melewati batas dilaporkan dengan kode `too_many_links`. Batas ini ada karena satu tautan memakan tempat jauh lebih besar di tabel `links` daripada di teksnya.
    - Paling banyak dua impor berjalan di seluruh server, dari pengguna mana pun. Yang ketiga mendapat `503 server_busy`. Satu impor sah berukuran hampir 64 MB memakai sekitar 280 MB.
    - Menerima file dibatasi 10 menit dan memprosesnya 5 menit. Kalau pemrosesannya habis waktu, jawabannya `503 import_timeout`.
13. **Tanggal harus masuk akal.** Waktu yang dicatat server harus antara tahun 2000 dan besok. Tanggal yang tidak boleh di masa depan dibandingkan dengan tanggal terjauh di seluruh dunia saat itu, karena pengguna bisa saja sudah pindah zona waktu.
14. **Data ditulis dengan `COPY`**, bukan satu query per baris.

### Format yang terus berkembang

15. **Hanya `viastra-export/v1` yang diterima.** Tabel atau kolom yang tidak dikenal juga ditolak. File seperti itu berasal dari versi yang lebih baru, dan mengabaikannya berarti kehilangan data diam-diam.
16. **File lama harus tetap bisa dibaca.** Aturannya:
    - **Kolom baru** didaftarkan di `Added` pada `archive.Table`, bersama nilai bawaan untuk file yang belum memilikinya.
    - **Tabel baru** diberi `Optional: true`. Pencapaian, afirmasi, vision board, dan wishlist sudah begitu, karena ekspor lebih dulu ada.
    - **Kolom yang diganti nama, dihapus, atau berubah arti** membutuhkan versi format baru.
17. **Kelengkapan dijaga test.** Tabel yang diekspor tetapi tidak diimpor membuat filenya sendiri ditolak, jadi test putaran penuh gagal. Test yang sama membandingkan semua kolom di database, dan menolak kolom yang contoh isinya kosong atau sama dengan nilai bawaannya. Satu file ekspor lama disimpan di `backend/internal/dataimport/testdata/` dan tidak pernah diubah, supaya kolom baru yang lupa didaftarkan di `Added` langsung ketahuan.
18. **Data yang bisa ditulis aplikasi harus bisa dipulihkan.** Satu test mengirim ribuan permintaan acak ke API, lalu memindahkan hasilnya ke schema lain dan membandingkan semuanya. Dengan begitu aturan impor yang lebih ketat daripada API langsung ketahuan, bukan baru saat pindah server.
19. **Pengguna diberi tahu apa yang tidak ikut**, sebelum mengunduh, saat pratinjau, dan setelah pemulihan. Tabel yang tidak diekspor harus disebut di pesan `data_left_out` dan `data_set_up` kalau pengguna perlu mengaturnya lagi.

## Alternatif yang tidak dipilih

- **Mempertahankan ID asli** lebih sederhana dan menjaga tautan dari luar, tetapi bentrok dan membocorkan keberadaan data seperti dijelaskan di atas.
- **ID baru lewat tabel pemetaan** hasilnya sama, tetapi semua ID harus dikumpulkan sebelum teks pertama bisa diubah.
- **Menonaktifkan pemeriksaan untuk file asli** tidak mungkin, karena file asli tidak bisa dibedakan dari file yang diedit.
- **Pratinjau tanpa menulis dan tanpa kunci** lebih cepat, tetapi tidak bisa menjamin database menerima datanya. Kuncinya hanya menahan akun yang sedang diimpor, yang memang harus kosong.
- **Memulihkan lewat fungsi buat dan ubah milik service** akan mengubah semua waktu dan menambah peristiwa timeline.

## Konsekuensi

- Yang berbeda setelah pemulihan: semua ID, nomor urut peristiwa (urutannya sama), serta identitas akun. Sesi login dan akun Google tidak ada di file.
- Alamat halaman yang disimpan di luar aplikasi, dan ID yang ditulis sebagai teks biasa atau di dalam kode, tidak lagi menuju data yang benar.
- Di server gratis (512 MB, ADR 0026) batasnya cukup: `data.json` 61 MB memakai paling banyak 332 MB saat diukur di laptop. Cloudflare membatasi unggahan 100 MB, jadi batas 64 MB di sini yang lebih dulu tercapai.
- Isi file ditahan di memori selama impor. Satu pengguna hanya bisa menjalankan satu impor pada satu waktu. Penanda itu dan batas dua impor ada di memori proses, jadi berlaku per server.
- Selama kunci ditahan, penulisan lain dari pengguna yang sama menunggu, dan masing-masing memakai satu koneksi database. Untuk 50.000 baris lamanya sekitar 5 detik, hampir semuanya waktu menulis. Kasus terburuknya sekitar 300.000 baris, yang menahan kunci 47 sampai 76 detik di laptop yang sedang sibuk. Pengguna yang mengirim banyak permintaan selama itu masih bisa menghabiskan koneksi untuk pengguna lain.
- Tempat impor sudah terpakai sejak file mulai diunggah. Dua unggahan yang sangat lambat membuat pengguna lain mendapat `server_busy` sampai 10 menit. Dua akun yang terus mengulanginya bisa menahan kedua tempat tanpa batas waktu, dan belum ada yang mencegahnya. Ini diterima selama penggunanya masih satu. Sebelum pendaftaran dibuka untuk umum, perlu ada pembatasan per akun.
- Impor memakai disk beberapa kali ukuran filenya: sekitar 5 kali untuk teks biasa dan 9 kali untuk teks yang isinya hanya tautan, diukur dengan file 1 MB. **Pratinjau memakainya juga**, karena datanya ditulis dulu lalu dibatalkan. PostgreSQL baru bisa memakai ulang tempat itu setelah vacuum, jadi pratinjau yang diulang cepat akan menumpuk.
- Akun dengan lebih dari 100.000 tautan bisa diekspor, tetapi hasilnya tidak bisa diimpor sebelum batasnya dinaikkan.
- Kalau `import_timeout` terjadi tepat saat transaksi disimpan, hasilnya bisa saja sudah masuk. Mencoba lagi aman, karena akun yang sudah berisi ditolak.
- Ekspor tidak punya batas ukuran. Kalau suatu saat hasilnya melewati batas ukuran impor, konstanta di `archive/read.go` perlu dinaikkan.
- Zona waktu di file harus dikenal oleh server yang baru.
- Aturan validasi yang diperketat nanti juga berlaku untuk file lama. Sebelum memperketatnya, pikirkan apakah data yang sudah tersimpan masih lolos.
