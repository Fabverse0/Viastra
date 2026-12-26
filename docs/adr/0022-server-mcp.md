# ADR 0022: Server MCP untuk AI Milik Pengguna

- **Status**: Diterima
- **Tanggal**: 2026-12-26

## Konteks

Pengguna ingin program AI yang sudah ia pakai (Claude Code dan Codex) bisa membaca sebagian data Viastra dan mengusulkan perubahan. Data di sini sangat pribadi, dan apa pun yang dibaca AI ikut terkirim ke penyedia AI itu. Karena itu keamanan didahulukan daripada kenyamanan: kalau ragu, datanya ditutup.

## Yang dijaga dan dari siapa

| Ancaman | Penjagaannya |
| --- | --- |
| Token dicuri | Token hanya bisa membaca yang diizinkan dan mengusulkan. Tidak ada tool yang mengubah, menyelesaikan, mengarsipkan, atau menghapus. Token punya batas waktu dan pencabutan menolak permintaan baru. Hasil dan penyimpanan usulan memakai pemeriksaan izin tambahan. API biasa memerlukan sesi. Setiap pemakaian terlihat di log. |
| Teks jahat di dalam catatan yang menyuruh AI | Jawaban menandai teks pengguna sebagai data. Jika AI mengikuti instruksi dalam data, ia bisa meneruskan apa yang sudah dibaca lewat alat lainnya, misalnya alat untuk mengirim pesan. Persetujuan usulan hanya melindungi perubahan di Viastra. |
| Akun kedua yang penasaran | Setiap query menyaring `user_id`. Token, usulan, dan log milik orang lain dijawab sama seperti yang tidak ada. |
| Permintaan yang diulang | Usulan yang persis sama dan masih menunggu tidak dibuat dua kali. Menyetujui dua kali hanya membuat satu data. Membaca berulang tidak mengubah apa pun selain log. |
| Halaman web jahat di browser | Endpoint MCP mengabaikan cookie dan menolak semua permintaan yang membawa `Origin` atau `Sec-Fetch-Site`, juga dari alamat aplikasi sendiri. |
| Log bocor | Log server tidak memuat token, kata pencarian, atau teks. Log aktivitas hanya memuat nama tool, jenis data, dan jumlah hasil. |
| Token ditebak atau server dibanjiri | Token memuat 130 bit acak. Percobaan yang salah dibatasi per alamat, pemakaian dibatasi per token, dan ukuran serta lama permintaan dibatasi. |

## Keputusan

### Token

1. **Token dibuat pengguna di aplikasi dan hanya tampil sekali.** Bentuknya `viastra_ai_` diikuti 26 huruf dan angka acak. Awalannya membuat token mudah dikenali kalau tidak sengaja ikut ke repo. Database hanya menyimpan hash SHA-256-nya. Hash biasa cukup karena isinya acak dan panjang.
2. **Masa berlakunya 1 sampai 90 hari** dan wajib dipilih. Tidak ada token tanpa batas waktu. Masa berlaku tidak bisa diperpanjang, jadi token yang bocor pasti mati. Paling banyak 10 token aktif per pengguna.
3. **Token diperiksa di setiap permintaan**, termasuk apakah akunnya masih boleh masuk (`ALLOWED_EMAILS`). Sebelum hasil dikirim, server memeriksa kembali token dan lingkup izin yang dipakai saat panggilan dimulai. Penyimpanan usulan memeriksa izin itu lagi di dalam transaksi yang mengunci token. Baris token yang dicabut atau kedaluwarsa tetap ada untuk nama di log dan usulan.
4. **Nama dan izin bisa diubah** selama tokennya aktif, supaya pengguna bisa menutup sesuatu tanpa memasang ulang tokennya.

### Izin

5. **Semuanya tertutup sampai dibuka.** Token menyimpan daftar yang dibuka, bukan daftar yang ditutup. Jenis dan area yang tidak disebut tertutup, termasuk Keuangan, mood, area yang dibuat belakangan, dan jenis data yang baru ada di versi berikutnya.
6. **Jenis data** ada delapan: `goals` (goal dan milestone), `tasks`, `notes`, `timeline`, `daily_log` (catatan dan syukur), `mood` (angka dan tag), `reviews`, dan `achievements`. Pencapaian dipisah supaya tidak ikut terbuka diam-diam lewat Timeline. Inbox, wishlist, papan visi, afirmasi, kegiatan Kalender, dan pengaturan tidak punya jenis, jadi tidak pernah bisa dibuka.
7. **Area** berlaku untuk goal, milestone, tugas, dan pencapaian. Milestone mengikuti goal-nya, dan tugas milik milestone mengikuti goal dari milestone itu. Yang dilihat adalah area saat ini, jadi memindahkan goal ke Keuangan langsung menyembunyikan jejak lamanya juga.
8. **Tugas dan pencapaian tanpa area** hanya terbuka kalau `withoutArea` dinyalakan. Bawaannya mati.
9. **Catatan, log harian, mood, dan review tidak punya area**, jadi hanya jenisnya yang menentukan. Teks bebas bisa saja bercerita soal keuangan. Aplikasi tidak bisa mengenalinya, jadi halaman pembuatan token harus memperingatkannya.
10. **Teks yang menautkan sesuatu yang tertutup ikut tertutup.** Tautan seperti `[[goal:<id>|Dana darurat]]` memuat judul goal-nya. Kalau tujuannya tertutup, tidak dikenal, atau tidak punya jenis, seluruh catatan, log, atau review itu dianggap tidak ada. Aturan ini berantai: catatan yang menautkan catatan tertutup juga tertutup. Penyaring MCP membaca rujukan dari teks tersimpan, termasuk judul catatan dan fokus berikutnya pada review. MCP menyembunyikan item dengan 200 tujuan tautan atau lebih. Indeks tautan aplikasi tetap mengikuti ADR 0013.
11. **Yang paling ketat menang.** Sebuah peristiwa di `timeline` hanya tampil kalau jenis `timeline`, jenis datanya, dan areanya terbuka. Pencapaian otomatis memuat judul goal, jadi goal-nya juga harus terbuka. Judul pada hasil Timeline diambil dari data saat ini. Jumlah di `ringkas_periode` hanya butuh jenis datanya sendiri, karena jenis `timeline` menjaga urutan dan jam kejadiannya.
12. **Yang tertutup tidak disebut.** Hasil pencarian, jumlah, halaman berikutnya, dan pesan error dihitung setelah disaring. Tidak ada kalimat seperti "3 hasil disembunyikan". ID yang tertutup, milik orang lain, dan tidak ada dijawab sama. Tool yang izinnya tertutup tidak muncul di daftar tool.
13. **Persentase progres goal dihitung dari semua milestone dan tugasnya**, walaupun jenis `tasks` tertutup. Angka itu milik goal. Judul tugasnya tidak ikut.

### Letak penyaring

14. **Penyaring ada di paket sendiri, `internal/mcp/gate`.** Hanya paket ini yang memegang fungsi baca milik modul lain. Paket `mcp`, tempat tool ditulis, hanya menerima `gate.View` yang sudah terikat ke satu izin. Tool baru tidak punya jalan lain untuk membaca, jadi penyaringnya tidak bisa terlupa.
15. **`View` menyusun daftar ID yang boleh dilihat, lalu modul pemilik data menyaring di SQL dengan daftar itu.** Daftar yang diizinkan lebih aman daripada daftar yang dilarang: data yang lupa dihitung menjadi tidak terlihat, bukan bocor. Batas halaman juga tetap benar karena penyaringannya sebelum `LIMIT`.
16. **Data untuk satu panggilan dibaca dalam satu snapshot `REPEATABLE READ`.** Izin berasal dari token yang diperiksa saat permintaan masuk dan diperiksa lagi sebelum jawaban keluar.
17. **Test mencoba setiap tool dengan setiap jenis dan area**, dengan penanda unik di setiap data dan akun kedua. Tool yang tidak terdaftar di test membuatnya gagal.

### Tool

18. **Baca**: `cari_catatan` (mencari, atau membaca satu catatan), `ringkas_periode`, `progres_goal`, `timeline`. **Usul**: `usul_tugas`, `usul_catatan`, `usul_pencapaian`, yang hanya ada kalau `mayPropose` dinyalakan. Bawaannya mati.
19. **Nama tool mengikuti `PLAN.md`, keterangannya bahasa Inggris.** Model paling banyak dilatih memakai keterangan tool berbahasa Inggris, dan istilah protokolnya juga Inggris. Nama Indonesia dijelaskan artinya di keterangannya. AI tetap menjawab dalam bahasa pengguna.
20. **Setiap jawaban diawali `notice`** yang mengatakan bahwa isi `data` ditulis pengguna atau disalin dari tempat lain, dan bukan perintah. Isinya JSON, jadi teks pengguna tidak bisa menutup atau meniru penanda itu.
21. **Deskripsi goal, catatan tugas, deskripsi pencapaian, dan frontmatter tidak ikut.** Tautan di dalamnya tidak diindeks, jadi butir 10 tidak bisa menjaganya.
22. **Skor konsistensi tidak ikut** di `ringkas_periode`, karena dihitung dari tugas semua area.

### Usulan

23. **Usulan disimpan di `ai_proposals`, terpisah dari data asli.** Isinya tidak pernah berubah setelah dibuat, jadi yang dilihat pengguna sama persis dengan yang disimpan saat disetujui. Usulan yang sudah tersimpan tetap menunggu keputusan pengguna walaupun token dicabut. AI tidak bisa membaca atau mengubah usulan.
24. **Usulan menolak pembalik arah teks dan spasi tanpa lebar.** Judul memerlukan setidaknya satu karakter yang terlihat. Joiner tetap dibolehkan untuk emoji dan tulisan yang memerlukannya. Isi dibatasi paling banyak dua baris kosong berturut-turut. Halaman harus menampilkan isinya sebagai teks biasa, bukan Markdown yang dirender, supaya komentar HTML terlihat dan gambar dari luar tidak dimuat.
25. **Menyetujui membuat datanya dan menandai usulannya dalam satu transaksi**, lewat fungsi modul pemiliknya. Area yang sudah diarsipkan menolak dengan `area_archived`.
26. **Persetujuan bisa dibatalkan.** Data yang dibuatnya diarsipkan, bukan dihapus, jadi suntingan pengguna setelahnya tidak hilang. Peristiwa di Timeline tetap ada, sama seperti mengarsipkan data biasa, karena `timeline_events` tidak pernah diubah.
27. **Paling banyak 30 usulan menunggu per token**, supaya tidak menenggelamkan pengguna.

### Log

28. **Setiap panggilan tool dicatat di `ai_activity`**: waktu, token, tool, jenis data, jumlah hasil, dan akibatnya. Kata pencarian dan isi tidak dicatat. Hasil baru bisa dikirim setelah log tersimpan. Log merekam hasil pemrosesan, lalu pemeriksaan izin terakhir menentukan apakah server boleh mengirim hasil itu.
29. **Panggilan yang ditolak karena terlalu cepat dicatat sekali per menit**, supaya lognya sendiri tidak bisa dipakai membanjiri database.
30. **Log dihapus setelah 90 hari** oleh job berkala. Ini pengecualian dari aturan "data tidak dihapus langsung", seperti sesi kedaluwarsa (ADR 0014): isinya jejak teknis, bukan tulisan pengguna, dan databasenya kecil.

### Teknis

31. **SDK Go resmi** `github.com/modelcontextprotocol/go-sdk` v1.9.1. Lisensinya Apache-2.0, dengan sebagian kode lama MIT. Dirawat aktif dan mendukung protokol sampai 2026-07-28.
32. **Streamable HTTP di `POST /api/mcp`, tanpa sesi**, dengan jawaban JSON biasa. Server gratis boleh tidur atau diganti di antara dua permintaan. `GET` dan `DELETE` dijawab 405, seperti yang diizinkan protokol. Hanya metode yang dibutuhkan tool yang dilayani. Langganan (`subscriptions/listen`) ditolak, karena menahan permintaan tanpa batas dan server ini tidak punya kabar untuk dikirim.
33. **Server MCP dibuat per permintaan** untuk satu token, dengan skema tool yang disimpan di memori. Tidak ada keadaan yang bisa tertukar antar token.
34. **Hanya `Authorization: Bearer`.** Hash token dicari lewat indeks unik, lalu dibandingkan sekali lagi dengan waktu konstan. `RequireUser` hanya membaca cookie, jadi token tidak bisa membuka API biasa.
35. **Batas**: isi permintaan 128 KiB, 10 detik untuk mengirimnya, 15 detik per panggilan, dua panggilan berjalan bersamaan di seluruh server, 60 panggilan dan 120 permintaan HTTP per menit per token. Satu POST memuat satu pesan JSON-RPC. Array batch ditolak sebelum diproses SDK, termasuk dari klien versi lama. Lihat [spesifikasi Streamable HTTP](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http).
36. **Setelah 10 token salah dalam semenit, percobaan berikutnya dengan token salah dari alamat itu mendapat 429.** Token sah tetap bisa dipakai dari alamat yang sama, termasuk pada pemakaian pertama. Server membatasi pemeriksaan token yang sedang berjalan. Bawaannya alamat berasal dari koneksi langsung. Jika `MCP_TRUSTED_PROXIES` berisi daftar CIDR proxy, server memakai hop pertama yang tidak dipercaya dari kanan di `X-Forwarded-For`. Proxy yang dipercaya harus menambahkan alamat peer yang benar. Penghitung berada di memori proses.
37. **Panic di dalam tool ditangkap sendiri**, karena SDK menjalankannya di goroutine lain yang tidak dijaga middleware router.

## Tabel

| Tabel | Migration | Isi |
| --- | --- | --- |
| `ai_tokens` | 00023 | Nama, hash, jenis yang dibuka, `without_area`, `may_propose`, waktu habis, terakhir dipakai, dan waktu dicabut |
| `ai_token_areas` | 00023 | Area yang dibuka. Foreign key-nya memuat `user_id`, jadi area orang lain tidak bisa dirujuk |
| `ai_proposals` | 00024 | Isi usulan, status (`pending`, `accepted`, `rejected`, `undone`), dan ID data yang dibuat |
| `ai_activity` | 00025 | Log panggilan. Di `PLAN.md` disebut `audit_logs`, tetapi isinya khusus AI |

**Tidak satu pun ikut ekspor** (ADR 0010):

- **Token** adalah izin masuk, seperti sesi. Hash-nya tidak berguna di tempat lain, dan memulihkannya akan menghidupkan izin lama tanpa sepengetahuan pengguna.
- **Usulan** ditulis AI dan belum menjadi data pengguna. Yang disetujui sudah ikut sebagai tugas, catatan, atau pencapaian biasa.
- **Log** menunjuk ke token yang tidak ikut, dan umurnya hanya 90 hari.

## Alternatif yang tidak dipilih

- **OAuth** adalah cara yang dianjurkan protokol untuk server umum. Untuk satu pemilik dengan dua program di laptopnya, server otorisasi sendiri menambah banyak permukaan serangan. Kedua program mendukung token di header.
- **Memakai cookie sesi** membuat halaman web mana pun yang bisa menipu browser ikut membuka data untuk AI.
- **Menyaring di setiap tool** membuat satu tool yang lupa sudah cukup untuk membocorkan semuanya.
- **Menyamarkan judul di dalam teks**, bukan menyembunyikan teksnya, lebih nyaman. Tetapi kalimat di sekitarnya sering menyebut hal yang sama, dan pencarian tetap memberi tahu bahwa katanya ada.
- **Memakai ringkasan review yang sudah ada** tidak bisa, karena angkanya mencakup semua area dan mood.
- **Server stdio di laptop** tidak bisa dipakai setelah aplikasinya dideploy.

## Konsekuensi

- Catatan yang menautkan goal Keuangan atau wishlist hilang seluruhnya dari pandangan AI, tanpa pemberitahuan. Pengguna yang heran harus membaca penjelasannya di aplikasi.
- Setiap panggilan menyusun daftar ID dari awal. Dengan 10.000 tugas, 3.000 catatan, 1.500 log harian, dan 30.000 tautan, satu panggilan butuh sekitar 100 sampai 460 ms pada database lokal yang dipakai bersama.
- Pencabutan berlaku saat pemeriksaan melihat transaksi pencabutan yang sudah selesai. Data yang sudah dikirim tetap berada di luar kendali Viastra.
- "Keluar dari semua perangkat" tidak mencabut token AI. Orang yang sempat memegang sesi pengguna bisa membuat token yang hidup lebih lama dari sesi itu, jadi halaman token harus mudah ditemukan.
- Tautan yang ditulis di dalam blok kode tidak ada di indeks, jadi dianggap teks biasa.
- Jenis data baru butuh satu entri di `gate` dan constraint di database. Sampai itu ada, datanya tertutup.
- SDK menolak permintaan yang datang lewat alamat loopback dengan `Host` yang bukan loopback. Kalau nanti ada proxy di mesin yang sama saat deploy, header `Host`-nya perlu diperiksa.
