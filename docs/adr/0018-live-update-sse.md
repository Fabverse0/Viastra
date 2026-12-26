# ADR 0018: Live Update lewat SSE

- **Status**: Diterima
- **Tanggal**: 2026-12-23

## Konteks

Viastra bisa terbuka di laptop dan HP sekaligus. Perubahan di satu tempat harus segera terlihat di tempat lain. Servernya satu proses di hosting gratis, dan databasenya Neon dengan pooler, yang tidak mendukung `LISTEN/NOTIFY`.

## Keputusan

### Protokol

1. **`GET /api/events` mengirim pemberitahuan, bukan data.** Hanya ada satu peristiwa, dan isinya selalu sama:

   ```
   event: changed
   data: {}
   ```

   Artinya "data bisa jadi berubah, muat ulang yang sedang tampil". Tidak ada ID, judul, atau nama modul.
2. **Setiap sambungan diawali `changed`.** Aliran didaftarkan dulu, baru peristiwa pertama dikirim. Jadi perubahan yang terlewat sebelum tersambung, termasuk selama sambungan putus, selalu tertutup tanpa menyimpan riwayat dan tanpa aturan khusus di klien. Akibatnya halaman dimuat ulang sekali tepat setelah dibuka.
3. **Nama sumber daya tidak dikirim.** Satu perubahan menyentuh banyak modul: mencentang tugas mengubah progres goal, timeline, dan review. Server hanya tahu rutenya, bukan semua yang ikut berubah, jadi daftar dari rute akan membuat klien melewatkan sesuatu. Klien cukup memuat ulang halaman yang sedang tampil. Kalau nanti perlu, isinya bisa ditambah di `data`.
4. **Halaman pengirim tidak diberi tahu.** Setiap halaman punya ID acak yang berlaku sampai halamannya dimuat ulang. ID itu dikirim di header `X-Client-Id` saat mengubah data, dan di `?client=` saat membuka aliran, karena `EventSource` tidak bisa mengirim header. Bentuknya 16 sampai 64 karakter dari `A-Z a-z 0-9 _ -`. ID yang salah bentuk ditolak saat membuka aliran. Di header, ID seperti itu tidak cocok dengan aliran mana pun, jadi semua halaman diberi tahu. ID ini hanya dibandingkan di antara halaman milik pengguna yang sama.

| Status | Kode | Arti |
| --- | --- | --- |
| 400 | `invalid_client_id` | ID klien salah bentuk |
| 401 | `unauthenticated` | Tidak ada sesi |
| 403 | `cross_site_request` | Dibuka oleh situs lain |
| 429 | `too_many_streams` | Pengguna sudah punya 10 aliran |
| 503 | `live_unavailable` | Server sudah punya 200 aliran, atau sedang dimatikan |

### Menerbitkan

5. **Penerbitnya dipasang di `RequireUser`**, bukan di tiap modul, jadi rute baru otomatis tercakup. Kalau dipasang setelah ada rute yang didaftarkan, server menolak menyala, karena rute itu tidak akan menerbitkan apa pun. Setiap permintaan selain GET, HEAD, dan OPTIONS yang dijawab 2xx menerbitkan satu perubahan. Test di `cmd/api` memeriksa semua rute program yang sebenarnya. Rute yang mengubah data di luar `RequireUser` membuat test itu gagal sampai dicatat sebagai pengecualian.
6. **Handler yang panic** tidak menerbitkan apa pun, kecuali kalau jawaban 2xx sudah telanjur dikirim.
7. **Pratinjau impor tidak menerbitkan.** Handler impor menandainya dengan `live.Unchanged`. Selain itu, permintaan yang ternyata tidak mengubah apa-apa tetap menerbitkan, karena muat ulang yang percuma tidak merugikan.
8. **Yang tidak diterbitkan:**
   - Job berkala. Tiga job pertama mengurus notifikasi, sesi, dan enkripsi token. Job notifikasi bisa mengubah status perangkat (ADR 0020). Itu tidak disiarkan, karena halaman pengaturan membacanya saat dibuka. Job atau integrasi yang mengubah data tampilan harus memanggil `live.Handler.Publish` sendiri. Job GitHub dan WakaTime melakukannya kalau ada yang berubah (ADR 0023).
   - Tujuh area bawaan yang dibuat saat daftar area pertama kali dibaca, serta nama dan email yang diperbarui saat login. Keduanya terbaca saat halaman dibuka.
   - Perubahan yang tersimpan tetapi jawabannya gagal. Perangkat lain baru melihatnya pada perubahan berikutnya atau saat tersambung lagi.

### Aliran

9. **Hub ada di memori**, dipisah per pengguna. Setiap aliran hanya menyimpan satu tanda "ada perubahan". Penerbit tidak pernah menunggu, dan perubahan yang menumpuk menjadi satu. Jarak antarperistiwa minimal 1 detik, dihitung sejak peristiwa pertama, supaya halaman yang baru tersambung tidak dimuat dua kali. Perubahan selama jeda dikirim begitu jedanya selesai.
10. **Sesi diperiksa sebelum setiap peristiwa dikirim.** Sesi yang dicabut, dihapus, atau kedaluwarsa tidak pernah menerima peristiwa lagi, dan alirannya ditutup. Aliran yang sepi diperiksa setiap 30 menit. Lebih sering dari itu akan membuat Neon terus menyala. Kalau databasenya tidak bisa ditanya, aliran juga ditutup. Pemeriksaan ini tidak memperpanjang sesi, karena cookie-nya tidak bisa ikut diperpanjang.
11. **Koneksi database tidak dipegang** selama aliran terbuka, hanya selama satu query pemeriksaan.
12. **Heartbeat** berupa komentar SSE setiap 25 detik. Cloudflare memutus koneksi yang diam 100 detik. Setiap penulisan dibatasi 3 detik, jadi klien yang tidak membaca akan dilepas. Batas itu dihapus lagi setelah peristiwa terkirim, karena batas yang lewat saat aliran sedang sepi akan memutus aliran HTTP/2.
13. **Saat server dimatikan**, aliran ditutup begitu sinyal berhenti diterima. `http.Server.Shutdown` tidak akan pernah selesai kalau menunggu aliran berakhir sendiri. Paling lama 3 detik, kalau ada penulisan yang sedang tertahan.
14. **Situs lain ditolak** lewat `Sec-Fetch-Site`, seperti pada ekspor (ADR 0010). Mereka memang tidak bisa membaca aliran karena tidak ada CORS, tetapi bisa menghabiskan jatah aliran pengguna.
15. **Header** `Cache-Control: no-store, no-transform` dan `X-Accel-Buffering: no` mencegah proxy menahan atau mengompres aliran.
16. **Log** mencatat aliran sebagai `event stream closed` dengan `open_ms`, supaya durasi berjam-jam tidak dikira permintaan yang lambat. ID klien tidak ikut tercatat.

17. **Saat pengguna sudah punya 10 aliran**, halaman yang membuka aliran baru menggantikan alirannya sendiri yang paling lama, yaitu yang ID kliennya sama. HP dengan jaringan buruk bisa meninggalkan beberapa koneksi mati, dan tanpa aturan ini ia ditolak karena sisanya sendiri. Halaman lain, termasuk yang tanpa ID, tetap mendapat 429. Aturan ini hanya berlaku di batas itu. Kalau selalu berlaku, dua `connectLive` di satu halaman akan saling memutus tanpa henti.

### Klien

18. **`connectLive` hanya tersambung selama halamannya terlihat.** Ini sesuai aturan "SSE hanya aktif saat aplikasi dibuka", jadi tab yang terlupakan tidak menahan server tetap hidup. Saat terlihat lagi, halaman tersambung ulang dan otomatis dimuat ulang.
19. **Sambungan yang ditolak diperiksa lewat `/api/me`**, karena `EventSource` tidak memberi tahu status HTTP. Kalau jawabannya 401, klien berhenti dan memanggil `onSignedOut`. Selain itu klien mencoba lagi dengan jeda 5 detik yang terus berlipat sampai 5 menit.

## Batas koneksi browser

Lewat HTTP/1.1, browser hanya membuka 6 koneksi per alamat untuk semua tab. Enam aliran akan membuat permintaan lain menunggu selamanya. HTTP/2, yang dipakai Cloudflare, tidak punya batas sekecil itu. Di lokal, Vite memakai HTTP/1.1. Karena hanya halaman yang terlihat yang tersambung, batas ini baru terasa kalau enam jendela terlihat sekaligus.

## Kalau servernya lebih dari satu

Hub di memori hanya mengenal aliran di prosesnya sendiri. Dengan dua server, perubahan di server A tidak sampai ke perangkat yang tersambung ke server B. Yang harus berubah:

- `Hub.Publish` juga meneruskan pesan ke server lain, misalnya lewat Redis Pub/Sub, NATS, atau `LISTEN/NOTIFY` dengan koneksi langsung tanpa pooler.
- Kalau jalur antarserver itu putus lalu tersambung lagi, server mengirim `changed` ke semua alirannya, dengan alasan yang sama seperti nomor 2.
- Batas aliran per pengguna menjadi batas per server.

Saat deploy, server lama dan baru bisa hidup bersamaan sebentar. Perangkat yang masih tersambung ke server lama akan tersambung ulang begitu server itu mati, jadi datanya tetap menyusul.

## Alternatif yang tidak dipilih

- **WebSocket** dua arah, padahal pemberitahuannya hanya dari server. Butuh library dan penanganan koneksi sendiri.
- **Polling** membuat server dan Neon terus menyala.
- **Membatasi umur koneksi** untuk memeriksa sesi memang sederhana, tetapi setiap sambungan ulang memuat ulang seluruh halaman.
- **Mengirim ID klien di peristiwa** memaksa klien menyaring sendiri, dan peristiwa gabungan harus membawa daftar ID.

## Konsekuensi

- Logout di satu tab menutup aliran lain dari sesi yang sama pada peristiwa berikutnya, atau paling lama sekitar 30 menit. Selama itu alirannya tidak menerima apa pun. Keluar dari semua perangkat langsung menutup semua aliran, kecuali milik halaman yang menekannya kalau halaman itu tidak menutupnya sendiri.
- Halaman yang sedang dipakai mengetik juga menerima `changed`. Tampilan harus menjaga isian yang belum disimpan saat memuat ulang.
- Kalau jawaban sebuah perubahan hilang di jaringan, halaman pengirim tidak akan diberi tahu bahwa perubahannya tersimpan. Setelah gagal menyimpan, tampilan sebaiknya memuat ulang.
- Perangkat yang mati mendadak tetap dihitung sebagai aliran sampai sistem operasi menyadari koneksinya putus, yang bisa memakan beberapa menit. Halaman yang sama bisa menggantikan sisa alirannya sendiri (nomor 17), tetapi halaman yang dimuat ulang punya ID baru, jadi tidak bisa.
- Penerus `/api` di Cloudflare Pages Functions harus mengalirkan jawaban apa adanya. Ini baru bisa dicoba saat deploy.
