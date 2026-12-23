# ADR 0015: Impor untuk Memulihkan Data

- **Status**: Diterima
- **Tanggal**: 2026-12-23

## Konteks

Ekspor (ADR 0010) menghasilkan `data.json` yang lengkap, tetapi belum ada jalan balik. Kalau laptop rusak atau databasenya pindah, data harus bisa kembali seperti semula. File yang diunggah tidak bisa dipercaya: bisa rusak, diedit, atau sengaja dibuat jahat. Database yang sama juga bisa berisi data pengguna lain.

## Keputusan

### Cara pakai

1. **`POST /api/import` menerima filenya langsung sebagai body**, berupa zip hasil ekspor atau `data.json` saja. Di dalam zip hanya `data.json` yang dibaca. Tidak ada yang ditulis ke disk, jadi nama file di dalam zip tidak berpengaruh.
2. **Bawaannya pratinjau.** Hanya `?dryRun=false` yang menyimpan. Pratinjau menjalankan langkah yang sama persis lalu membatalkan transaksinya, jadi jawabannya bisa dipegang.
3. **Hanya ke akun yang masih kosong.** Penggabungan butuh banyak keputusan yang belum ada, misalnya untuk dua log di tanggal yang sama. Akun berisi mendapat `409 account_not_empty`.
4. **Kosong berarti tidak punya satu baris pun**, termasuk yang diarsipkan dan riwayat timeline. Setiap modul memeriksa tabelnya sendiri. Ada dua pengecualian:
   - Tujuh area bawaan, karena dibuat otomatis saat daftar area dibuka. Syaratnya masih persis seperti saat dibuat dan belum dipakai apa pun. Baris ini dihapus, bukan diarsipkan, karena bukan buatan pengguna.
   - Zona waktu, bahasa, dan pengaturan notifikasi. Semuanya diganti dengan isi file.

### Isi yang dipulihkan

5. **Semua ID diganti.** Kalau ID asli dipertahankan, file yang sama tidak bisa masuk ke akun kedua di database yang sama, dan penolakannya membocorkan bahwa ID itu ada. ID baru dibuat dengan XOR 62 bit terakhir memakai angka acak yang berbeda di setiap impor. Hasilnya:
   - ID yang sama selalu menjadi ID baru yang sama, jadi rujukan cukup diubah dengan cara yang sama tanpa tabel pemetaan.
   - 64 bit pertama UUIDv7 berisi waktu dan tidak berubah, jadi urutan data tetap.
   - ID di tautan `[[goal:<id>|teks]]` ikut diganti di semua teks Markdown. Yang ada di dalam kode dibiarkan, sama seperti saat ekspor.
6. **Riwayat masuk apa adanya**, termasuk semua waktu, arsip, dan pencapaian yang ditarik. Impor tidak menambah peristiwa timeline. Nomor urut peristiwa dibuat ulang oleh database, jadi barisnya ditulis menurut urutan lama.
7. **Tabel `links` dan kolom pencarian dihitung ulang** dari teksnya.
8. **Identitas dari file diabaikan.** Pemilik semua baris adalah pengguna yang login. ID, email, dan nama di `profile` tidak dipakai.

### Keamanan

9. **Satu transaksi.** Impor memegang kunci per pengguna milik area dan goal, lalu mengunci baris `users` dengan `FOR UPDATE`. Setiap baris data merujuk ke `users`, sehingga penulisan dari modul mana pun menunggu sampai impor selesai, termasuk modul yang tidak memakai kunci area.
10. **Setiap modul memeriksa dan menulis tabelnya sendiri** lewat fungsi `Import`, pasangan dari `Export`. Pemeriksaannya memakai fungsi validasi yang sama dengan API. Aturan yang biasanya hanya dijaga database, seperti rujukan dan tanggal ganda, diperiksa lebih dulu supaya letak kesalahannya bisa disebutkan.
11. **Kesalahan disebutkan letaknya**: nama tabel, nomor baris, ID, dan kolom, paling banyak 100. Isi data tidak pernah ikut, baik di jawaban maupun di log.
12. **Ada batas ukuran**: unggahan 64 MB, `data.json` 256 MB setelah diekstrak, 200.000 entri zip, 500.000 baris, dan 2 MB per baris. Ukuran yang tertulis di dalam zip tidak dipercaya.
13. **Tanggal harus masuk akal.** Waktu yang dicatat server harus antara tahun 2000 dan besok. Tanggal yang tidak boleh di masa depan dibandingkan dengan tanggal terjauh di seluruh dunia saat itu, karena pengguna bisa saja sudah pindah zona waktu.
14. **Data ditulis dengan `COPY`**, bukan satu query per baris.

### Format yang terus berkembang

15. **Hanya `viastra-export/v1` yang diterima.** Tabel atau kolom yang tidak dikenal juga ditolak. File seperti itu berasal dari versi yang lebih baru, dan mengabaikannya berarti kehilangan data diam-diam.
16. **File lama harus tetap bisa dibaca.** Aturannya:
    - **Kolom baru** didaftarkan di `Added` pada `archive.Table`, bersama nilai bawaan untuk file yang belum memilikinya.
    - **Tabel baru** diberi `Optional: true`. Pencapaian, afirmasi, vision board, dan wishlist sudah begitu, karena ekspor lebih dulu ada.
    - **Kolom yang diganti nama, dihapus, atau berubah arti** membutuhkan versi format baru.
17. **Kelengkapan dijaga test.** Tabel yang diekspor tetapi tidak diimpor membuat filenya sendiri ditolak, jadi test putaran penuh gagal. Test yang sama membandingkan semua kolom di database, dan menolak kolom yang belum punya contoh isi.

## Alternatif yang tidak dipilih

- **Mempertahankan ID asli** lebih sederhana dan menjaga tautan dari luar, tetapi bentrok dan membocorkan keberadaan data seperti dijelaskan di atas.
- **ID baru lewat tabel pemetaan** hasilnya sama, tetapi semua ID harus dikumpulkan sebelum teks pertama bisa diubah.
- **Menonaktifkan pemeriksaan untuk file asli** tidak mungkin, karena file asli tidak bisa dibedakan dari file yang diedit.
- **Memulihkan lewat fungsi buat dan ubah milik service** akan mengubah semua waktu dan menambah peristiwa timeline.

## Konsekuensi

- Yang berbeda setelah pemulihan: semua ID, nomor urut peristiwa (urutannya sama), serta identitas akun. Sesi login dan akun Google tidak ada di file.
- Alamat halaman yang disimpan di luar aplikasi, dan ID yang ditulis sebagai teks biasa atau di dalam kode, tidak lagi menuju data yang benar.
- Isi file ditahan di memori selama impor. Satu pengguna hanya bisa menjalankan satu impor pada satu waktu. Penandanya ada di memori proses, seperti di ekspor.
- Ekspor tidak punya batas ukuran. Kalau suatu saat hasilnya melewati batas impor, konstanta di `archive/read.go` perlu dinaikkan.
- Zona waktu di file harus dikenal oleh server yang baru.
- Aturan validasi yang diperketat nanti juga berlaku untuk file lama. Sebelum memperketatnya, pikirkan apakah data yang sudah tersimpan masih lolos.
