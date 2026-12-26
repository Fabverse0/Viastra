# ADR 0023: GitHub dan WakaTime

- **Status**: Diterima
- **Tanggal**: 2026-12-26

## Konteks

Pengguna ingin commit dan waktu ngodingnya masuk ke Jejak tanpa dicatat sendiri, dan ingin melihat daftar repo untuk memilih kandidat portofolio. Keduanya memakai fondasi di ADR 0014.

Yang membuatnya tidak sederhana: timeline hanya bisa ditambah (ADR 0005), padahal jumlah commit dan waktu ngoding hari ini masih naik. Job-nya bisa terlambat, dobel, atau terputus. Token pengguna membuka repo privat. Paket gratis WakaTime hanya memperlihatkan riwayat yang pendek.

Aturan API di bawah diambil dari dokumentasi resmi pada 2026-12-26: [versi API](https://docs.github.com/en/rest/about-the-rest-api/api-versions), [batas permintaan](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api), [praktik terbaik](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api), dan [WakaTime](https://wakatime.com/developers).

## Keputusan

### Menyambungkan

1. **Pengguna menempel tokennya sendiri**, tanpa aplikasi OAuth. Tokennya dicoba sekali ke layanannya. Kalau diterima, ia disimpan terenkripsi lewat modul `integrations`.
2. **GitHub hanya menerima fine-grained personal access token** (`github_pat_`). Token classic ditolak dengan `classic_token`, karena izinnya tidak bisa dibuat hanya baca untuk repo privat. Izin yang dibutuhkan: `Metadata: Read` dan `Contents: Read`. GitHub tidak memberi tahu izin sebuah token, jadi token yang izinnya berlebihan tidak ketahuan. Halamannya nanti harus menyebut izin yang benar.
3. **WakaTime memakai access token, bukan API key.** Dokumentasinya kini menyatakan API key hanya untuk mengirim data. Untuk akun sendiri, tokennya diambil di `https://wakatime.com/oauth`. API key ditolak dengan `api_key_not_supported`. Izinnya `read_heartbeats` (lihat nomor 13).
4. **Token yang ditolak membuat status `needs_reconnect`**, dan `reason` menyebut sebabnya:

   | `reason` | Arti |
   | --- | --- |
   | `token_unreadable` | Kunci enkripsi di server berubah (ADR 0014) |
   | `token_refused` | Token dicabut, salah, atau kedaluwarsa (401) |
   | `missing_permission` | Token sah tetapi izinnya kurang (GitHub 403, atau 404 untuk repo privat yang ada di daftar; WakaTime 402 atau 403 untuk tanggal terbaru) |
   | `service_blocked` | Layanannya menolak semua permintaan karena batas selama lebih dari sehari |

   Token yang ditolak dicoba lagi sekali sehari. Kalau penolakannya cuma gangguan di sana, sambungannya pulih sendiri. Ini tidak dihitung sebagai job gagal, karena yang harus bertindak adalah pengguna. Token yang rusak di database ditandai saat pertama kali gagal dibuka.

### Memanggil layanan luar

5. **Hanya `https://api.github.com` dan `https://api.wakatime.com`**, lewat pustaka standar. Pengalihan tidak diikuti sama sekali. Setiap permintaan paling lama 10 detik, dan jawabannya dibatasi ukurannya. Alamat halaman berikutnya dari header `Link` hanya dipakai kalau host-nya sama.
6. **Error hanya menyebut host dan status.** Alamat, isi jawaban, dan nama repo tidak pernah masuk log, karena nama repo privat juga rahasia.
7. **Batas permintaan dihormati.** Permintaan dikirim satu per satu. Jawaban 403 atau 429 karena batas membuat sambungan itu menunggu sampai `retry-after` atau `x-ratelimit-reset`, dan paling sebentar 1 menit. WakaTime kadang menjawab 302 sebagai pengganti 429, jadi 302 diperlakukan sama.

### Job

8. **Dua job, `sync_github` dan `sync_wakatime`**, dipicu seperti job lain. Setiap sambungan menyimpan `next_sync_at`: GitHub sekitar sejam sekali, WakaTime sekitar tiga jam sekali. Panggilan cron di antaranya tidak menghubungi siapa pun.
9. **Satu job berhenti mengambil pekerjaan baru setelah 40 detik**, supaya selesai sebelum batas 1 menit. Sisanya dilanjutkan panggilan berikutnya, dimulai dari sambungan yang paling lama menunggu.
10. **Setiap bagian disimpan dalam transaksinya sendiri** (satu repo, atau satu hari). Transaksinya memeriksa versi token, jadi hasil yang datang setelah pengguna memutus atau mengganti sambungan dibuang.
11. **Perubahan data disiarkan** lewat SSE (ADR 0018), hanya kalau memang ada yang berubah.

### GitHub

12. **Daftar repo dan commit:**
    - Daftar repo dibaca dengan `ETag`. Jawaban 304 tidak mengurangi jatah. `ETag` hanya disimpan kalau daftarnya muat satu halaman (100 repo), karena halaman pertama yang sama tidak menjamin halaman lain sama. Paling banyak 1.000 repo.
    - Commit hanya diminta untuk repo yang `pushed_at`-nya berubah sejak terakhir dihitung, atau yang dihitung dengan zona waktu lain. Penandanya ada di `github_counts`, satu baris per repo, jadi job yang terputus melanjutkan dari repo berikutnya. Tabel itu tidak ikut ekspor. Setelah pindah zona waktu, hari yang lebih lama dari 30 hari tidak dihitung ulang.
    - **Masalah satu repo tidak menghentikan yang lain.** Hanya 401 dan batas permintaan yang dianggap masalah sambungan. Repo yang commit-nya gagal diambil ditunda: sekitar sejam kalau gangguan, sehari kalau ditolak. Status `missing_permission` baru dilaporkan setelah repo lain dihitung, dan sambungannya tetap jalan. Repo yang ditolak ditandai `commitsRefused`. Mengeluarkannya dari Jejak langsung membuat sambungannya dicoba lagi.
    - Setiap kali dihitung, **30 hari terakhir dihitung ulang penuh** dan angkanya diganti, tidak ditambahkan. Karena itu mengulang job tidak pernah menggandakan. Kalau commit-nya lebih dari 1.000, angka lama hanya boleh naik.
    - Hanya commit di branch utama yang terbaca. Pekerjaan di branch lain muncul setelah digabung, pada hari commit itu dibuat, asal belum lewat 30 hari.
    - Harinya memakai tanggal penulisan (author date), karena rebase mengubah tanggal commit.
    - **Repo publik masuk Jejak, repo privat tidak**, sampai pengguna menyalakannya sendiri. Repo privat tetap ada di daftar supaya bisa dipilih, tetapi commit-nya tidak diminta. Pilihan pengguna selalu menang atas bawaan ini.
    - **Fork juga tidak masuk** sampai dinyalakan, karena commit yang sama biasanya ada di repo aslinya dan akan terhitung dua kali. Kalau pengguna menyalakan keduanya, keduanya dihitung.
    - **Bawaan ini berlaku terus, bukan hanya saat repo pertama terlihat.** Repo publik yang menjadi privat langsung disembunyikan dari Jejak, termasuk peristiwa lamanya, kecuali pengguna pernah memilih sendiri. Kalau menjadi publik lagi, peristiwanya kembali dan commit-nya dihitung ulang. Repo yang ganti nama tampil dengan nama barunya, juga di hari-hari lama.
    - Mengeluarkan repo dari Jejak juga menyembunyikan peristiwa lamanya. Menyalakannya lagi mengembalikannya dari hitungan yang tersimpan.
    - Repo yang hilang dari daftar ditandai `missing_since`, tidak dihapus. Riwayatnya tetap.

### WakaTime

13. **Yang dibaca adalah `durations`, bukan `summaries`.** `summaries` dipotong tengah malam, sedangkan hari di Viastra berganti pukul 03.00. `durations` memberi waktu mulai dan lama setiap sesi, jadi bisa dipotong tepat. Akibatnya izinnya lebih luas (`read_heartbeats`). Yang disimpan hanya nama project dan detiknya.
14. **Setiap kali jalan, hari ini dan 5 hari sebelumnya dihitung ulang** dan angkanya diganti. Heartbeat dari laptop yang lama tidak tersambung ikut terhitung. Dengan batas pukul 03.00, itu paling banyak 7 tanggal, masih di dalam riwayat seminggu milik paket gratis. Kalau job tidak jalan lebih lama dari itu, hari yang terlewat tidak bisa diambil lagi. Tanggal terbaru diminta dulu, dan setiap hari disimpan begitu tanggalnya sendiri dan tanggal berikutnya diketahui. Tanggal yang gagal dilewati, jadi layanan yang lambat tetap menghasilkan sesuatu.
15. **Jawaban kosong baru dipercaya kalau tanggal yang lebih lama masih ada isinya.** Kalau tidak, kosongnya bisa berarti tanggal itu sudah di luar riwayat paketnya, dan angka yang tersimpan dipertahankan. Tanggal lama yang ditolak karena paketnya juga dilewati.

### Angka harian di timeline yang hanya bisa ditambah

16. **Setiap perubahan angka menjadi peristiwa baru, dan yang terakhir menang.** Aturannya sama seperti mood di ADR 0005 nomor 3. Entitasnya satu repo atau satu hari ngoding, dan `entityDate` adalah harinya:

    | Tipe | Entitas | Payload |
    | --- | --- | --- |
    | `commits.recorded` | `github_repo` | `title` (nama repo), `commits` |
    | `commits.cleared` | `github_repo` | kosong |
    | `coding.recorded` | `coding_day` | `seconds` (dibulatkan ke menit), `projects` (paling banyak 3 nama) |
    | `coding.cleared` | `coding_day` | kosong |

    Tipe `cleared` menyembunyikan hari yang angkanya ternyata nol, misalnya setelah pindah zona waktu.
17. **Peristiwa yang sama persis dengan yang terakhir tidak ditulis.** Pemeriksaannya di database, di dalam transaksi yang sama dengan angkanya. Job yang diulang tidak menambah baris.
18. **Waktunya adalah commit terakhir atau akhir sesi terakhir hari itu**, bukan waktu job berjalan. Kalau tidak, hari yang disusulkan akan muncul di hari ini.
19. **Jumlah barisnya terbatas.** Karena jarak antarsinkronisasi, satu hari menghasilkan paling banyak sekitar 24 baris per repo dan 8 baris untuk ngoding. Yang tampil selalu satu. Angka yang benar ada di tabel modulnya, timeline hanya menampilkannya.

### Ekspor, impor, dan review

20. **Empat tabel ikut ekspor dan impor**: `github_repos`, `github_commit_days`, `coding_days`, dan `coding_times`, hanya di `data.json`. Token tidak ikut. Setelah pemulihan, sambungkan akun **sesudah** impor, karena impor hanya menerima akun kosong.
21. **Jumlah waktu ngoding untuk review** tersedia di `GET /api/integrations/wakatime/coding-time`, per hari dan per project. Ringkasan review belum memuatnya.

## Alternatif yang tidak dipilih

- **Menulis peristiwa setelah harinya selesai** cukup satu baris, tetapi hari ini selalu kosong di Jejak, dan branch yang digabung belakangan tetap mengubah angkanya.
- **Mengizinkan perubahan baris timeline** menghapus jaminan ADR 0005 demi menghemat beberapa baris.
- **Timeline membaca tabel GitHub dan WakaTime langsung** melanggar batas modul dan menyulitkan halaman demi halaman.
- **Menyimpan setiap commit** membuat hitungan lebih mudah diperiksa, tetapi menyimpan pesan dan hash dari repo privat tanpa ada yang memakainya.
- **Search API** bisa mencari commit di semua repo sekaligus, tetapi jatahnya jauh lebih kecil.
- **Meminta `summaries` dengan zona waktu yang digeser 3 jam** tidak berlaku untuk semua zona dan bergantung pada perilaku yang tidak didokumentasikan.

## Konsekuensi

- Tanpa cron dan `JOBS_TOKEN`, tidak ada yang tersinkron.
- Satu fine-grained token hanya mencakup satu pemilik. Repo organisasi tidak ikut kalau tokennya milik akun pribadi.
- Memutus sambungan di Viastra tidak mencabut token di GitHub atau WakaTime. Pengguna mencabutnya di sana. Daftar repo dan angkanya tetap ada.
- Peristiwa milik repo yang disembunyikan tetap tersimpan dan ikut ekspor, karena timeline tidak bisa dihapus.
- Versi API GitHub yang dipakai (`2026-03-10`) didukung paling sedikit 24 bulan setelah versi berikutnya terbit.
