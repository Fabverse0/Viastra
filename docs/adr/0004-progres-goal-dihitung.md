# ADR 0004: Progres Goal Dihitung Saat Dibaca

- **Status**: Diterima
- **Tanggal**: 2026-12-20

## Konteks

Fase 1 mendukung goal dengan progres otomatis dan manual. Progres otomatis perlu mengikuti perubahan milestone, termasuk saat milestone diarsipkan atau dipulihkan. Target angka memakai riwayat entri yang dapat dikoreksi dan diarsipkan.

## Keputusan

1. **Progres otomatis memakai bobot milestone yang sama.** Milestone yang selesai menyumbang 100. Untuk milestone lain, bagi jumlah tugas satu kali yang selesai dengan jumlah tugas satu kali yang tidak diarsipkan, lalu kalikan 100 dan bulatkan ke bawah. Jika tidak ada tugas yang dihitung, kontribusinya 0. Rata-rata kontribusi milestone yang tidak diarsipkan juga dibulatkan ke bawah. Goal tanpa milestone tersebut mengembalikan `null`.
2. **Progres manual memakai nilai yang diisi pengguna.** Nilai ini disimpan di `manual_progress`. Saat membaca daftar goal, kontribusi milestone dibaca sekaligus untuk goal otomatis yang masuk filter.
3. **Status selesai ditetapkan pengguna.** `completed_at` diisi saat status menjadi `completed` dan dikosongkan saat status berubah dari `completed`. Progres 100 tidak mengubah status.
4. **Goal terbuka memerlukan area aktif.** Pengarsipan area dan perubahan goal yang memerlukan area aktif memakai kunci transaksi per pengguna yang sama. Modul pemilik tabel menjalankan pemeriksaan masing-masing di transaksi tersebut.
5. **Progres target dihitung dari entri aktif.** Jumlahkan nilai entri yang belum diarsipkan, kalikan 100, bagi dengan target, lalu bulatkan ke bawah dan batasi hingga 100. API juga mengembalikan jumlah persis sebelum pembatasan. Jika belum ada entri, jumlah dan progresnya 0. Nilai target dan entri disimpan sebagai `numeric` dan dibatasi pada angka positif hingga `999999999999.99` dengan maksimal dua angka desimal.
6. **Pergantian tipe menyimpan riwayat.** Nilai target, satuan, dan entri disimpan saat tipe goal berubah. Saat tipe dikembalikan ke `target`, data itu langsung dipakai lagi. Peralihan pertama ke `target` memerlukan nilai target. Pada tipe lain, respons goal mengirimkan nilai target dan jumlah entri sebagai `null`, serta satuan sebagai string kosong.
7. **Tanggal entri memakai hari pengguna.** Hari mulai pukul 03.00 waktu lokal. Tanggal otomatis mengikuti hari tersebut, dan tanggal setelahnya ditolak. Pengguna bisa menambah entri pada goal target aktif atau dijeda yang belum diarsipkan. Entri lama tetap dapat dilihat, dikoreksi, diarsipkan, atau dipulihkan setelah tipe atau status goal berubah.

## Alternatif yang tidak dipilih

- **Menyimpan persentase otomatis** menambah state yang harus disinkronkan dengan perubahan milestone dan tugas.
- **Menandai goal selesai pada progres 100** menghilangkan keputusan pengguna saat menutup goal.

## Konsekuensi

- Mengarsipkan atau memulihkan milestone langsung memengaruhi progres otomatis.
- Modul tugas menghitung kontribusi tugas untuk semua milestone yang diperlukan dalam satu query. Modul goal memakai hasil itu dalam transaksi yang sama dengan pembacaan milestone.
- Setelah area diarsipkan, goal lama tetap dapat dibaca. Membuka kembali atau memulihkan goal memerlukan area aktif.
- Daftar goal mengambil total entri sekaligus untuk goal target yang masuk filter, dalam transaksi pembacaan yang sama. Mutasi entri memakai kunci transaksi goal per pengguna sehingga penambahan entri dan penutupan goal memiliki urutan yang konsisten.
- Jika migrasi 00009 dikembalikan, goal target menjadi manual dengan persentase terakhir. Kolom target, satuan, dan tabel entri dihapus.

## Waktu kemajuan terakhir

Halaman goal ingin memberi tanda kalau sebuah goal tidak maju selama 14 hari. API memberi `lastProgressAt`, dihitung saat dibaca seperti progres:

- milestone diselesaikan;
- tugas milik milestone diselesaikan, termasuk satu kemunculan tugas berulang;
- entri angka ditambahkan (waktu dicatatnya, bukan tanggal entrinya).

Yang dihitung hanya yang masih berlaku. Yang dibuka lagi, dilewati, atau diarsipkan tidak ikut, begitu juga semua isi milestone yang diarsipkan, sama seperti cara progres dihitung.

Yang perlu diingat:

- **Perubahan persentase manual tidak dihitung.** Waktunya tidak disimpan di mana pun (`updated_at` berubah untuk perubahan apa pun). Goal manual tanpa milestone selalu `null`, jadi tampilan jangan langsung menganggapnya mandek. Kalau ingin ikut dihitung, perlu kolom baru yang mencatat waktunya.
- Mengarsipkan tugas yang sudah selesai, misalnya untuk merapikan daftar, bisa membuat waktunya mundur.
- Jumlah query daftar goal tetap, berapa pun goalnya. Hitungan tugas per milestone sekarang sekalian membawa waktu selesai terakhir, dan ada satu query tambahan untuk entri. Tidak perlu indeks baru.

