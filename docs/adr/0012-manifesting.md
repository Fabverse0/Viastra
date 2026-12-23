# ADR 0012: Manifesting

- **Status**: Diterima
- **Tanggal**: 2026-12-23

## Konteks

Manifesting berisi visi, afirmasi harian, vision board, dan wishlist. Item wishlist bisa menjadi hadiah untuk sebuah goal, dan bisa juga dinaikkan menjadi goal. Jurnal syukur sudah ada di log harian, jadi tidak dibuat ulang di sini.

## Keputusan

### Afirmasi

1. **Afirmasi hari ini adalah yang paling lama tidak tampil.** Waktu tampil terakhir disimpan di `last_shown_at`. Afirmasi baru mulai menunggu sejak dibuat, jadi masuk ke belakang antrean. Dengan cara ini setiap afirmasi mendapat giliran, dan jarak antara dua gilirannya tidak lebih lama daripada jumlah afirmasi, walaupun pengguna terus menambah yang baru.
2. **Pilihannya tidak berubah sepanjang hari.** Afirmasi yang sudah tampil sejak pukul 03.00 waktu lokal pengguna tetap dipakai sampai hari berganti. Menambah, mengarsipkan, atau memulihkan afirmasi lain tidak mengubahnya.
3. **Pengecualiannya satu.** Kalau afirmasi hari ini sendiri yang diarsipkan, giliran pindah ke afirmasi berikutnya. Memulihkannya tidak mengubah pilihan lagi.
4. **Belum punya afirmasi bukan error.** Jawabannya tetap 200 dengan `affirmation: null`.

### Vision board

5. **Visi dan vision board memakai satu data.** Satu item punya judul, deskripsi Markdown, area opsional, dan gambar opsional. Item baru dan item yang dipulihkan masuk ke urutan terakhir. Pengurutan mengirim semua id yang aktif, sama seperti milestone.
6. **Gambar berupa tautan `http` atau `https`** tanpa nama pengguna atau password di dalamnya. Server tidak pernah membuka tautan itu. Berkas menyusul lewat Google Drive.

### Wishlist

7. **Terkunci dihitung dari goal hadiahnya.** Item terkunci selama goal itu belum selesai, dan terkunci lagi kalau goal dibuka kembali. Modul goal menyediakan `goals.References` untuk membaca judul dan status semua goal yang tertaut dalam satu query.
8. **Goal yang dibatalkan tetap mengunci hadiahnya,** karena syaratnya memang belum terpenuhi. Pengguna bisa melepas tautannya atau memilih goal lain.
9. **Mengarsipkan goal tidak mengubah kunci.** Goal selesai yang diarsipkan tetap membuka hadiahnya, dan goal yang belum selesai tetap mengunci. Tautan baru ke goal yang diarsipkan atau dibatalkan ditolak, tetapi tautan lama boleh dikirim ulang.
10. **Item terkunci tidak bisa ditandai terpenuhi.** Jawabannya `409 reward_locked`. Melepas tautan dan menandai terpenuhi boleh dalam satu permintaan. Item yang sudah terpenuhi tetap terpenuhi saat goal-nya dibuka kembali, karena barangnya sudah telanjur dibeli.
11. **Promosi membuat goal dan mencatat `promoted_goal_id` dalam satu transaksi.** Transaksinya memegang kunci per pengguna yang juga dipakai modul goal, jadi permintaan bersamaan menunggu, lalu mendapat `409 already_promoted`. Satu item hanya bisa dinaikkan sekali, termasuk kalau goal-nya kemudian dibatalkan. Item yang diarsipkan atau sudah terpenuhi tidak bisa dinaikkan. Item yang terkunci bisa.
12. **Perkiraan harga menjadi target tabungan.** Goal bertipe `target` memakai harga item kalau `targetValue` tidak dikirim. Harga disimpan sebagai desimal persis dengan batas yang sama dengan target goal, dan tidak punya mata uang.
13. **Timeline hanya mencatat wishlist yang terpenuhi dan pembatalannya** (ADR 0005). Membuat keinginan baru tidak dicatat, supaya Timeline tetap berisi hal yang terjadi.

### Review

14. **Review memuat wishlist yang terwujud di periodenya** (ADR 0006), lewat `summary.fulfilledWishes` yang berisi jumlah lengkap dan paling banyak 20 yang terbaru. Sumbernya `fulfilled_at` di item, bukan Timeline, jadi yang dibatalkan hilang dan yang diarsipkan tidak dihitung, sama seperti pencapaian. Periodenya mengikuti batas hari pukul 03.00. Tanggalnya dihitung dari waktu terwujud dengan zona waktu pengguna saat review dibuka.

### Modul lain

15. **Inbox bisa dipilah menjadi pencapaian dan wishlist.** Pencapaiannya bertanggal hari ini menurut batas hari pengguna, dan menulis peristiwa seperti pencapaian manual lainnya. Karena itu fungsi pembuat di `inbox` menerima pengguna lengkap dengan zona waktunya.
16. **Ketiga jenis data bisa dicari** (ADR 0009). Afirmasi tidak punya judul, dan wishlist yang terpenuhi ditandai `completed`.
17. **Ekspor** menulis afirmasi sebagai satu daftar, serta satu file per item visi dan wishlist. Status terkunci tidak disertakan, karena dihitung dari goal.

## Alternatif yang tidak dipilih

- **Menghitung giliran dari nomor hari dibagi jumlah afirmasi** tidak perlu menyimpan apa pun, dan sempat dibuat. Setiap kali jumlahnya berubah, gilirannya melompat jauh. Dalam simulasi setahun, satu afirmasi tidak tampil selama 202 hari.
- **Tabel berisi afirmasi terpilih per hari** menyimpan riwayat yang tidak dipakai di mana pun.
- **Mengacak afirmasi dengan tanggal sebagai benih** membuat afirmasi yang sama bisa muncul dua hari berturut-turut, dan yang lain lama tidak muncul.
- **Menyimpan status terkunci** mengharuskan setiap perubahan goal ikut memperbarui wishlist.
- **Membuka hadiah saat goal dibatalkan** membuat membatalkan goal menjadi jalan pintas menuju hadiahnya.

## Konsekuensi

- `GET /api/affirmations/today` menulis waktu tampil sekali sehari. Hari saat aplikasi tidak dibuka tidak memakan giliran siapa pun. Pindah zona waktu bisa mengganti hari, sehingga afirmasinya ikut berganti.
- Gambar dimuat browser dari server lain, yang bisa melihat alamat IP pengguna. Tampilan sebaiknya memakai `referrerpolicy="no-referrer"`.
- Goal hasil promosi tidak otomatis menandai item terpenuhi saat selesai. Pengguna menandainya sendiri.
- Review lama bisa berubah setelah item dibatalkan terwujudnya, diarsipkan, atau zona waktu diganti. Item yang dibatalkan lalu ditandai lagi pindah ke periode penandaan yang baru.
- Membatalkan migration 00015 menghapus semua data manifesting. Item Inbox yang sudah menjadi pencapaian atau wishlist kembali menunggu dipilah, walaupun pencapaiannya masih ada. Peristiwa Timeline tetap ada, karena tabelnya hanya bisa ditambah. Versi aplikasi yang lama tidak mengenal peristiwa wishlist, jadi menampilkan yang terpenuhi maupun yang dibatalkan.
