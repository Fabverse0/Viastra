# ADR 0014: Fondasi Integrasi dan Job Berkala

- **Status**: Diterima
- **Tanggal**: 2026-12-23

## Konteks

Telegram, Google Calendar, GitHub, WakaTime, dan Web Push butuh dua hal yang sama: tempat aman untuk menyimpan token, dan cara menjalankan pekerjaan rutin walaupun server gratisnya bisa tidur. Keduanya dibuat dulu supaya setiap integrasi tidak membuat versinya sendiri. Integrasinya belum dibuat.

## Keputusan

### Token integrasi

1. **Satu tabel `integrations`**, satu baris per pengguna dan provider. Isinya access token, refresh token, waktu habisnya, scope, serta waktu tersambung dan terputus. Nama provider tidak dibatasi daftar di database, jadi provider baru tidak butuh migration.
2. **Token dienkripsi dengan AES-256-GCM** dari pustaka standar Go, lewat paket `platform/secret`. Nonce acak dibuat oleh pustakanya sendiri setiap kali mengenkripsi.
3. **Token terikat ke pemiliknya.** ID pengguna, nama provider, dan nama kolom ikut diperiksa saat dekripsi. Token yang disalin ke baris atau kolom lain gagal dibuka.
4. **Kunci ada di `INTEGRATION_ENCRYPTION_KEYS`**, berupa 32 byte dalam base64. Variabelnya boleh kosong. Server tetap menyala, tetapi menyimpan token gagal dengan `secret.ErrNoKey` dan tidak pernah tersimpan tanpa enkripsi. Kunci yang salah format membuat server menolak menyala, tanpa mencetak nilainya.
5. **Kunci bisa diganti tanpa memutus sambungan.** Variabelnya boleh berisi beberapa kunci yang dipisah koma. Kunci pertama dipakai untuk menulis, semuanya bisa membaca. Setiap token menyimpan ID kuncinya, yang dihitung dari kunci itu sendiri. Job `reencrypt_integration_tokens` memindahkan token lama ke kunci pertama.
6. **Memutus sambungan menghapus tokennya.** Ini pengecualian dari aturan "data tidak dihapus langsung". Token adalah izin masuk ke akun lain, bukan catatan pengguna. Menyimpannya setelah pengguna memutus sambungan hanya menambah risiko, dan menyambung lagi selalu menghasilkan token baru. Barisnya tetap ada supaya waktu terputusnya terlihat. Constraint di database menolak baris terputus yang masih punya token.
7. **Pembaruan token yang terlambat ditolak.** Kalau pengguna memutus atau menyambung ulang saat token sedang diperbarui, hasil pembaruan itu tidak disimpan.
8. **Token di memori memakai tipe `secret.Text`.** Kalau tidak sengaja masuk log atau JSON, yang tampil hanya `[redacted]`. Isinya hanya bisa dibaca lewat `Reveal`.
9. **Tabel ini tidak ikut ekspor** (ADR 0010). Tanpa token, barisnya tidak bisa dipakai di tempat lain. Setelah pemulihan, pengguna menyambungkan ulang.

### Job berkala

10. **`POST /api/internal/jobs/run` menjalankan semua job** yang didaftarkan di `main.go`. Pemanggilnya cron-job.org atau GitHub Actions, dengan header `Authorization: Bearer` berisi `JOBS_TOKEN`. Token minimal 32 karakter dan dibandingkan dengan waktu konstan. Kalau variabelnya kosong, endpoint-nya tidak didaftarkan, jadi jawabannya 404 biasa.
11. **Perlindungan lintas-origin tidak dilonggarkan.** Pemanggil tanpa browser tidak mengirim `Origin` maupun `Sec-Fetch-Site`, jadi sudah lolos. Browser dari situs lain tetap ditolak, walaupun tokennya benar.
12. **Job berjalan satu per satu**, masing-masing paling lama 1 menit. Error dan panic di satu job tidak menghentikan yang lain. Jawabannya berisi status dan lama setiap job. Penyebab gagalnya hanya ada di log. Status HTTP-nya 500 kalau ada job yang gagal, supaya layanan cron bisa memberi peringatan.
13. **Job yang sama tidak berjalan dua kali bersamaan.** Setiap job memegang advisory lock PostgreSQL, jadi ini berlaku juga saat servernya lebih dari satu. Lock-nya terikat ke transaksi, bukan sesi, karena pooler Neon bisa memindahkan sesi ke koneksi lain. Panggilan yang kalah cepat mendapat status `skipped`.
14. **Koneksi database dihemat.** Job yang berjalan memakai dua koneksi: satu untuk lock, satu untuk pekerjaannya. Karena itu satu proses hanya melayani satu panggilan pada satu waktu.
15. **Job tetap berjalan walaupun pemanggilnya berhenti menunggu**, karena layanan cron punya batas waktu sendiri. Job baru dihentikan saat servernya dimatikan.
16. **Job pertama membersihkan sesi login yang sudah kedaluwarsa**, 1.000 baris sekali hapus. Sesi yang dicabut ikut terhapus setelah masa berlakunya lewat.

## Mengganti kunci

1. Buat kunci baru, taruh di depan: `INTEGRATION_ENCRYPTION_KEYS=<baru>,<lama>`. Nyalakan ulang server.
2. Panggil endpoint job sampai `reencrypt_integration_tokens` berstatus `ok`.
3. Hapus kunci lama, lalu nyalakan ulang server.

## Alternatif yang tidak dipilih

- **Enkripsi di PostgreSQL dengan `pgcrypto`** membuat kunci ikut dikirim di dalam query, dan bisa tercatat di log database.
- **Nomor versi kunci yang diisi pengguna** bisa salah atau tertukar. ID dari hash kunci tidak bisa.
- **Penjadwal di dalam server** berhenti saat servernya tidur.
- **Mutex saja** tidak melindungi kalau servernya lebih dari satu.

## Konsekuensi

- Kunci yang hilang tidak bisa dipulihkan. Pengguna harus menyambungkan ulang semua integrasi. Simpan salinannya di tempat yang terpisah dari backup database.
- Backup lama masih memuat token terenkripsi dari sambungan yang sudah diputus. Karena itu token juga perlu dicabut di layanannya. Endpoint pemutusan belum melakukannya, jadi setiap integrasi harus menambahkannya.
- Koneksi database yang putus di tengah job ikut melepas lock-nya, jadi setiap job harus aman kalau diulang.
- Job yang mengabaikan batas waktu tidak bisa dihentikan paksa. Job itu dilaporkan `timed_out`, tetap memegang lock dan koneksinya sampai selesai, dan dilewati di panggilan berikutnya.
- Error dari job ditulis ke log. Error `net/http` memuat URL lengkap, dan URL bot Telegram berisi token. Integrasi Telegram harus membuang URL itu sebelum mengembalikan error.
