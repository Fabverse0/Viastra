# ADR 0025: Sinkron Satu Arah ke Obsidian

- **Status**: Diterima
- **Tanggal**: 2026-12-26

## Konteks

Pengguna ingin membaca datanya di Obsidian, di laptop dan HP, tanpa mengunduh ekspor sendiri. Arahnya satu: Viastra ke Obsidian. Yang diubah di Obsidian tidak pernah kembali. Obsidian tidak punya API dari luar, tetapi plugin Git bisa menarik isi repositori GitHub.

Yang membuatnya tidak sederhana: repositorinya bisa berisi file milik pengguna sendiri, datanya pribadi (termasuk mood), Git menyimpan semua versi lama, dan server bisa dihentikan di tengah jalan.

Endpoint dan aturan GitHub diambil dari dokumentasi resmi pada 2026-12-26: [Git Database](https://docs.github.com/en/rest/guides/using-the-rest-api-to-interact-with-your-git-database), [tree](https://docs.github.com/en/rest/git/trees), [ref](https://docs.github.com/en/rest/git/refs), dan [contents](https://docs.github.com/en/rest/repos/contents).

## Keputusan

### Sambungan

1. **Sambungan sendiri, provider `obsidian`**, terpisah dari `github` yang hanya membaca commit. Tokennya fine-grained untuk satu repositori, dengan `Contents: Read and write` dan `Metadata: Read`, disimpan terenkripsi seperti di ADR 0014. GitHub tidak memberi tahu cakupan sebuah token, jadi token yang terlalu lebar tidak ketahuan.
2. **Repositori harus privat.** Diperiksa saat menyambung dan di setiap jalan, sebelum apa pun ditulis. Yang publik (atau `internal`) ditolak, dan sambungan yang repositorinya berubah publik berhenti dengan alasan `repository_public`.
3. **Menyambungkan juga mencoba menulis**, dengan membuat satu blob yang tidak dipakai. Repositori kosong tidak menerima Git Data API, jadi file pertamanya dibuat lewat contents API.

### Folder

4. **Semua ada di satu folder** (bawaan `Viastra`), tidak boleh akar repositori. Nama folder diperiksa ketat: tanpa `..`, tanpa jalur absolut, tanpa nama yang ditolak Windows. File di luar folder tidak pernah dibaca, diubah, atau dihapus. Daftar isinya pun hanya diminta untuk folder itu dan folder di atasnya.
5. **Isi folder milik Viastra.** Yang diubah ditimpa, yang ditambahkan dihapus. Riwayat Git menyimpan versi lamanya. `README.md` di folder itu mengatakannya.
6. **Folder yang sudah berisi file lain ditolak** (`folder_taken`) sebelum sinkron pertama, kecuali ada penanda Viastra di `README.md`-nya. Tanpa ini, mengetik nama folder catatan sendiri akan menghapusnya.
7. **Mengganti nama folder tidak memindahkan yang lama.** Folder lama tidak disentuh lagi.

### Isi

8. **File-nya adalah Markdown dari ekspor** (ADR 0010), ditulis oleh kode yang sama. `export` diberi tujuan selain zip, dan pilihan bagian yang dilewati. Nama file berasal dari judul dengan aturan ekspor, jadi stabil antarjalan.
9. **Bagian yang bisa dipilih**: `goals` (goal dan tugas), `notes`, `dailyLog`, `mood`, `reviews`, `achievements`, `vision` (vision board dan wishlist), dan `calendar`. Semuanya mati sampai dipilih. Inbox, afirmasi, timeline, dan data GitHub serta WakaTime tidak pernah ikut.
10. **Mood berdiri sendiri.** Tanpa `mood`, tidak ada file yang memuat mood atau tagnya, dan hari yang hanya berisi mood tidak punya file. Dengan `mood` tanpa `dailyLog`, file harian hanya berisi mood. Kalau salah satunya mati, waktu dibuat dan diubah tidak ditulis, supaya kegiatan di bagian yang mati tidak terlihat. Teks yang ditulis pengguna sendiri di catatan atau review tidak disaring.
11. **Tautan ke bagian yang mati** menjadi judul biasa. Judulnya masih bisa terlihat di file lain yang menyebutnya.
12. **Goal dan tugas dari semua area ikut**, termasuk keuangan. Memilih area tidak dibuat: nama goal sebuah area juga muncul di pencapaian, wishlist, dan tautan, jadi penyaringan yang setengah jadi memberi rasa aman yang palsu.

### Menulis ke GitHub

13. **Satu commit per jalan, hanya kalau ada yang berubah.** Hash blob setiap file dibandingkan dengan tree commit terakhir. File yang berubah dikirim sebagai isi di dalam `POST git/trees`, berkelompok. Pesannya hanya `Viastra sync` dan waktunya, tanpa judul.
14. **Tanpa force push.** Kalau branch sudah maju, semuanya diulang dari head yang baru, paling banyak tiga kali. Kalau ditolak padahal head-nya sama, branch-nya dilindungi (`branch_refused`).
15. **Kalau waktunya habis**, yang sudah terkirim di-commit dan sisanya dilanjutkan jalan berikutnya. Penghapusan dikirim paling akhir, jadi commit sebagian tidak menghilangkan file yang belum ada penggantinya.
16. **Sambungan diperiksa tepat sebelum branch digeser.** Kalau pengguna memutus sambungan atau mengubah pilihan bagian selama jalan, hasilnya dibuang. Ini penting karena Git tidak melupakan.

### Kapan jalan

17. **Job `sync_obsidian`** (ADR 0014), paling sering sekitar sejam sekali. Selain itu langsung setelah menyambung dan lewat permintaan "Kirim sekarang". Satu pengguna satu sinkron pada satu waktu.
18. **Batas permintaan dan token yang ditolak** diperlakukan seperti di ADR 0023. Alasan baru: `repository_public`, `repository_not_found`, `folder_taken`, `folder_too_large`, dan `branch_refused`.
19. **Error tidak memuat alamat**, jadi nama repositori dan nama file tidak masuk log.

### Data

20. **Pengaturan sinkron** (repositori, folder, bagian) ada di `obsidian_settings`. Tabelnya tidak ikut ekspor, sama seperti sambungannya. Memutus sambungan menghapus token, membiarkan repositorinya, dan menyimpan pengaturannya untuk menyambung lagi.

## Alternatif yang tidak dipilih

- **Plugin Obsidian sendiri** yang menarik dari API Viastra: tanpa GitHub, tetapi harus dibuat, dirawat, dan dipasang di dua perangkat, dengan token baru ke data.
- **`git` di server**: butuh salinan repositori di disk yang hilang setiap server tidur.
- **Contents API per file**: satu commit per file, dan batas permintaan cepat habis.
- **Dua arah**: butuh aturan bentrok, dan Markdown ekspor sengaja tidak bisa diimpor.

## Konsekuensi

- Mematikan bagian, menghapus, atau mengarsipkan data menghilangkan atau memindahkan file di commit berikutnya, **tetapi versi lamanya tetap ada di riwayat Git**. Menghilangkannya berarti menghapus repositorinya.
- Batas permintaan GitHub di tengah unggahan membuang unggahan yang belum di-commit. Jalan berikutnya mengulanginya.
- Isi repositori tidak terenkripsi. GitHub bisa membacanya.
- Menulis ulang daftar tugas atau acara mengubah seluruh file daftarnya, karena ekspor menyatukannya.
- Menghapus atau mengganti judul salah satu dari dua data berjudul sama bisa mengganti nama file yang lain (ADR 0010).
- Zona waktu yang berubah menulis ulang file, karena waktu di Markdown memakai zona pengguna.
