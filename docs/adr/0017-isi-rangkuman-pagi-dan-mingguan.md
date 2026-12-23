# ADR 0017: Isi Rangkuman Pagi dan Mingguan

- **Status**: Diterima
- **Tanggal**: 2026-12-23

## Konteks

PLAN menyebut rangkuman pagi dan rangkuman mingguan yang nanti dikirim lewat Telegram dan Web Push. Yang dibuat sekarang hanya isinya: data dan teks yang siap dipakai saluran apa pun. Pengirimannya belum ada.

## Keputusan

### Modul

1. **`internal/summaries` menyusun, modul lain yang membaca tabelnya.** Modul ini tidak punya tabel. Ia meminta hari ke modul tugas, goal yang dekat ke modul goal, jumlah Inbox ke modul inbox, afirmasi ke modul manifesting, dan seluruh angka mingguan ke modul review.
2. **Fungsinya menerima pengguna dan waktu:** `Morning(ctx, user, at)` dan `Weekly(ctx, user, at)`. Dari pengguna hanya ID, zona waktu, dan bahasa yang dipakai, jadi job berkala bisa memanggilnya tanpa sesi.
3. **Membaca tidak menulis apa pun.** Tidak ada giliran afirmasi yang tercatat, tidak ada area bawaan yang dibuat, dan tidak ada review yang tersimpan. Test membandingkan `xmin` semua baris sebelum dan sesudahnya.
4. **Pratinjaunya** ada di `GET /api/summaries/morning` dan `GET /api/summaries/weekly`, di dalam `RequireUser`. Keduanya mengembalikan `empty`, `title`, `body`, `short`, dan `data`.

### Rangkuman pagi

5. **Satu hari pengguna**, dengan batas pukul 03.00 waktu lokal. Isinya fokus beserta statusnya, tugas hari itu yang masih terbuka, yang terlambat, goal aktif yang berakhir dalam 14 hari, jumlah Inbox yang belum dipilah, dan afirmasi.
6. **Aturan harinya sama dengan tampilan hari.** Tugas berulang yang dilewati atau sudah selesai tidak ditagih lagi, yang dibuka kembali muncul lagi, dan yang terlewat kemarin tidak dihitung terlambat. Tugas yang menjadi fokus tidak diulang di daftar lain.
7. **Goal yang ditunda tidak diingatkan.** Pengguna sendiri yang menyingkirkannya untuk sementara.

### Rangkuman mingguan

8. **Untuk minggu terakhir yang sudah selesai.** Minggu dimulai Senin, jadi minggu baru selesai pada Senin pukul 03.00. Senin pukul 02.59 masih menghasilkan minggu sebelumnya.
9. **Angkanya adalah ringkasan review minggu itu** (ADR 0006), utuh di `data.summary`. Tidak ada angka yang dihitung ulang dengan aturan lain.
10. **Progres goal ditampilkan sebagai keadaan sekarang,** bukan sebagai perubahan selama seminggu. Progres lama tidak disimpan (ADR 0004), dan goal manual tidak punya riwayat sama sekali. Perubahan yang benar-benar tercatat, yaitu goal dan milestone selesai, ditampilkan sendiri.
11. **Yang dihitung adalah hari dengan mood,** bukan hari check-in. Ringkasan review hanya punya hari dengan mood, jadi hari yang cuma berisi catatan tidak ikut.
12. **Pencapaian otomatis tidak disebut di teks.** Goal atau milestone yang selesai otomatis menjadi pencapaian (ADR 0011), jadi tanpa aturan ini judul yang sama muncul dua kali. `data.summary` tetap memuat semuanya.

### Kosong

13. **`empty` memberi tahu pemanggil bahwa tidak ada yang perlu dilaporkan,** tetapi teksnya tetap dibuat. Pagi dianggap kosong kalau tidak ada fokus, tugas, goal dekat, Inbox, dan afirmasi. Minggu dianggap kosong kalau tidak ada yang tercatat terjadi. Jadwal yang tidak disentuh dan goal yang masih terbuka tidak dihitung, supaya pengirim tidak mengirim "0 dari 7" kepada orang yang sedang tidak memakai aplikasi. `empty` dan `short` mingguan berasal dari satu daftar yang sama, jadi `short` tidak pernah kosong.
14. **Kalimat kosongnya tidak mengklaim lebih dari yang diperiksa.** "Tidak ada tugas yang masih terbuka" tetap benar kalau semua tugas sudah selesai, dan minggu yang hanya berisi catatan harian tidak disebut tanpa kegiatan.

### Teks

15. **Backend yang menulis teksnya, dalam bahasa pengguna.** Teks ini keluar dari aplikasi, jadi tidak bisa memakai `frontend/messages`. Semua kalimatnya disimpan sebagai pasangan Indonesia dan Inggris (`platform/i18n`), dan test menolak pasangan yang kosong atau beda jumlah isiannya.
16. **Teks polos**, tanpa Markdown dan HTML. Daftar memakai nomor dan tanda `•`.
17. **Tulisan pengguna dirapikan menjadi satu baris.** Baris baru, tab, dan karakter kontrol menjadi spasi, dan karakter pengatur arah teks dibuang. Judul yang tidak bersisa ditulis "(tanpa judul)". `data` tetap berisi aslinya.
18. **Panjang dihitung dalam satuan UTF-16,** seperti Telegram. Judul, baris kosong, dan isi paling banyak 4096. `short` paling banyak 180 untuk notifikasi. Satu judul dipotong di 100 dan afirmasi di 500, tanpa memotong emoji atau huruf beraksen di tengah. Satu daftar memuat paling banyak 5, lalu "dan N lagi".
19. **Isi catatan, log harian, dan review tidak ikut.** Teks pengguna di rangkuman hanya judul dan afirmasi, yang bukan asal tautan (ADR 0013). Kalau nanti ada yang perlu ikut, tautannya harus tampil sebagai teksnya, dan pemisah U+0004 dari `strip_link_markers` harus dibuang. Test menjaga keadaan sekarang.

### Afirmasi

20. **Rangkuman mengintip, tidak mengambil giliran.** Ia memakai query pemilih yang sama dengan `GET /api/affirmations/today` (ADR 0012) tanpa mencatat waktu tampilnya. Karena pilihannya hanya bergantung pada isi database, aplikasi akan memilih afirmasi yang sama di hari itu. Afirmasi yang ditambahkan sesudahnya masuk ke belakang antrean.

## Alternatif yang tidak dipilih

- **Memanggil afirmasi hari ini seperti aplikasi** berarti membaca pratinjau sudah menghabiskan giliran.
- **Menyimpan rangkuman** membuat isinya bisa selisih dengan data, padahal semuanya bisa dihitung saat dibutuhkan.
- **Menghitung perubahan progres** hanya bisa untuk goal target, sehingga goal otomatis dan manual tampak tidak bergerak.
- **Menulis teks di saluran pengirim** membuat Telegram dan Web Push punya kalimat dan aturan potong sendiri-sendiri.

## Konsekuensi

- **Pengirim tidak boleh meminta salurannya membaca markup** (di Telegram: tanpa `parse_mode`), karena teksnya memuat tulisan pengguna apa adanya.
- Ada satu celah pada afirmasi. Kalau pengguna memulihkan afirmasi lama dari arsip setelah pesan pagi terkirim dan sebelum membuka aplikasi, aplikasi menampilkan yang dipulihkan itu. Menutupnya berarti pengirim mencatat giliran setelah pesannya terkirim.
- Rangkuman mingguan baru bisa dikirim mulai Senin pukul 03.00. Mengirimnya Minggu malam butuh aturan lain, karena minggunya belum selesai.
- Progres goal dan skor konsistensi dihitung saat dibaca, jadi pratinjau minggu yang sama bisa berubah kalau datanya diperbaiki.
- Goal dekat diambil dari daftar goal yang periodenya beririsan, yang memuat paling banyak 200 goal menurut tanggal mulai.
- Jam kirim, jam tenang, dan pilihan saluran urusan pengirim. Modul ini tidak membacanya.
