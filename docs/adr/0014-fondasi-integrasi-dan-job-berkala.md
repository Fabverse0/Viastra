# ADR 0014: Fondasi Integrasi dan Job Berkala

- **Status**: Diterima
- **Tanggal**: 2026-12-23

## Konteks

Telegram, Google Calendar, GitHub, WakaTime, dan Web Push butuh dua hal yang sama: tempat aman untuk menyimpan token, dan cara menjalankan pekerjaan rutin walaupun server gratisnya bisa tidur. Keduanya dibuat dulu supaya setiap integrasi tidak membuat versinya sendiri. Integrasinya belum dibuat.

## Keputusan

### Token integrasi

1. **Satu tabel `integrations`**, satu baris per pengguna dan provider. Isinya access token, refresh token, waktu habisnya, versi token, scope, serta waktu tersambung, terputus, dan mulai tidak terbaca. Nama provider tidak dibatasi daftar di database, jadi provider baru tidak butuh migration.
2. **Token dienkripsi dengan AES-256-GCM** dari pustaka standar Go, lewat paket `platform/secret`. Nonce acak dibuat oleh pustakanya sendiri setiap kali mengenkripsi.
3. **Token terikat ke pemiliknya.** ID pengguna, nama provider, dan nama kolom ikut diperiksa saat dekripsi. Token yang disalin ke baris atau kolom lain gagal dibuka.
4. **Kunci ada di `INTEGRATION_ENCRYPTION_KEYS`**, berupa 32 byte dalam base64. Variabelnya boleh kosong. Server tetap menyala, tetapi menyimpan token gagal dengan `secret.ErrNoKey` dan tidak pernah tersimpan tanpa enkripsi. Kunci yang salah format membuat server menolak menyala, tanpa mencetak nilainya.
5. **Kunci bisa diganti tanpa memutus sambungan.** Variabelnya boleh berisi beberapa kunci yang dipisah koma. Kunci pertama dipakai untuk menulis, semuanya bisa membaca. Setiap token menyimpan ID kuncinya, yang dihitung dari kunci itu sendiri. Job `reencrypt_integration_tokens` memindahkan token lama ke kunci pertama.
6. **Memutus sambungan menghapus tokennya.** Ini pengecualian dari aturan "data tidak dihapus langsung". Token adalah izin masuk ke akun lain, bukan catatan pengguna. Menyimpannya setelah pengguna memutus sambungan hanya menambah risiko, dan menyambung lagi selalu menghasilkan token baru. Barisnya tetap ada supaya waktu terputusnya terlihat. Constraint di database menolak baris terputus yang masih punya token.
7. **Pembaruan token yang terlambat ditolak.** Versi token naik setiap kali pengguna menyambung, memutus, atau tokennya diperbarui. Pembaruan hanya disimpan kalau versinya masih sama dengan saat dibaca. Yang kalah cepat mendapat `ErrTokensChanged`, lalu cukup membaca ulang sambungannya. Kalau layanan tidak mengirim refresh token baru, yang tersimpan dipertahankan. Enkripsi ulang tidak menaikkan versi, karena tokennya tetap sama.
8. **Token di memori memakai tipe `secret.Text`.** Kalau tidak sengaja masuk log atau JSON, yang tampil hanya `[redacted]`. Isinya hanya bisa dibaca lewat `Reveal`.
9. **Token yang tidak bisa dibuka ditandai**, dan pengguna melihat status `needs_reconnect`. Job enkripsi ulang melaporkannya sebagai kegagalan hanya saat pertama ditandai, supaya satu token rusak tidak membuat peringatan cron berbunyi terus. Setiap kali berjalan, job mencobanya lagi. Tandanya hilang kalau tokennya terbaca lagi, misalnya karena kunci lama dikembalikan, atau saat pengguna menyambung ulang atau memutus. Status yang sama dipakai untuk token yang ditolak layanannya, dan `reason` membedakan keduanya (ADR 0023).
10. **Tabel ini tidak ikut ekspor** (ADR 0010). Tanpa token, barisnya tidak bisa dipakai di tempat lain. Setelah pemulihan, pengguna menyambungkan ulang.

### Job berkala

11. **`POST /api/internal/jobs/run` menjalankan semua job** yang didaftarkan di `main.go`. Pemanggilnya cron-job.org atau GitHub Actions, dengan header `Authorization: Bearer` berisi `JOBS_TOKEN`. Token minimal 32 karakter dan dibandingkan dengan waktu konstan. Kalau variabelnya kosong, endpoint-nya tidak didaftarkan, jadi jawabannya 404 biasa.
12. **Perlindungan lintas-origin tidak dilonggarkan.** Pemanggil tanpa browser tidak mengirim `Origin` maupun `Sec-Fetch-Site`, jadi sudah lolos. Browser dari situs lain tetap ditolak, walaupun tokennya benar.
13. **Job berjalan satu per satu**, masing-masing paling lama 1 menit. Error dan panic di satu job tidak menghentikan yang lain. Jawabannya berisi status dan lama setiap job. Penyebab gagalnya hanya ada di log.
14. **Status HTTP-nya 500 kalau ada job yang perlu diperiksa**, supaya layanan cron bisa memberi peringatan:

    | Status job | Arti | HTTP |
    | --- | --- | --- |
    | `ok` | Selesai | 200 |
    | `skipped` | Sedang ditangani panggilan lain | 200 |
    | `failed` | Error atau panic | 500 |
    | `timed_out` | Melewati batas waktu | 500 |
    | `stuck` | Sudah ditinggalkan panggilan sebelumnya, tetapi belum juga selesai | 500 |

15. **Job yang sama tidak berjalan dua kali bersamaan.** Setiap job memegang advisory lock PostgreSQL, jadi ini berlaku juga saat servernya lebih dari satu. Lock-nya terikat ke transaksi, bukan sesi, karena pooler Neon bisa memindahkan sesi ke koneksi lain.
16. **Koneksi database dihemat.** Setiap job yang berjalan memakai dua koneksi: satu untuk lock, satu untuk pekerjaannya. Karena itu satu proses hanya melayani satu panggilan pada satu waktu.
17. **Job tetap berjalan walaupun pemanggilnya berhenti menunggu**, karena layanan cron punya batas waktu sendiri. Job baru dihentikan saat servernya dimatikan.
18. **Job pertama membersihkan sesi login yang sudah kedaluwarsa**, 1.000 baris sekali hapus. Ini pengecualian kedua dari aturan "data tidak dihapus langsung": sesi kedaluwarsa tidak bisa dipakai lagi dan bukan catatan pengguna. Sesi yang dicabut ikut terhapus setelah masa berlakunya lewat.

## Mengganti kunci

1. Buat kunci baru, taruh di depan: `INTEGRATION_ENCRYPTION_KEYS=<baru>,<lama>`. Nyalakan ulang server.
2. Pastikan server lama sudah mati. Selama masih hidup, ia terus menulis dengan kunci lama.
3. Panggil endpoint job sampai `reencrypt_integration_tokens` berstatus `ok`. Kalau job itu sempat berjalan sebelum server lama mati, jalankan sekali lagi.
4. Hapus kunci lama, lalu nyalakan ulang server.

Integrasi yang tetap `needs_reconnect` setelah langkah 3 tidak bisa dibuka dengan kunci mana pun yang terpasang, termasuk yang lama. Hanya menyambungkan ulang yang bisa memperbaikinya.

## Alternatif yang tidak dipilih

- **Enkripsi di PostgreSQL dengan `pgcrypto`** membuat kunci ikut dikirim di dalam query, dan bisa tercatat di log database.
- **Nomor versi kunci yang diisi pengguna** bisa salah atau tertukar. ID dari hash kunci tidak bisa.
- **Penjadwal di dalam server** berhenti saat servernya tidur.
- **Mutex saja** tidak melindungi kalau servernya lebih dari satu.

## Konsekuensi

- Kunci yang hilang tidak bisa dipulihkan. Pengguna harus menyambungkan ulang semua integrasi. Simpan salinannya di tempat yang terpisah dari backup database.
- Backup lama masih memuat token terenkripsi dari sambungan yang sudah diputus. Endpoint pemutusan hanya menghapus token di Viastra. Di layanannya token itu tetap berlaku sampai habis masanya atau dicabut, jadi setiap integrasi perlu menambahkan pencabutannya.
- Koneksi database yang putus di tengah job ikut melepas lock-nya, jadi setiap job harus aman kalau diulang.
- Job yang mengabaikan batas waktu tidak bisa dihentikan paksa. Job itu dan dua koneksinya baru lepas saat ia selesai atau servernya dimatikan. Server yang sama tidak akan menjalankannya lagi selama itu dan melaporkannya sebagai `stuck`.
- Lock job macet tidak selalu bertahan sampai job itu selesai, karena Neon memutus transaksi yang menganggur 5 menit. Setelah itu server lain bisa menjalankan job yang sama. Server lain juga hanya melihat `skipped`, bukan `stuck`, selama lock-nya masih ada.
- Transaksi yang memegang lock menahan `backend_xmin`, jadi `VACUUM` tidak bisa membersihkan baris yang dihapus selama job berjalan. Ini tidak masalah untuk job yang paling lama 1 menit, dan menjadi alasan untuk tidak memanjangkan batasnya.
- Saat dimatikan, server menunggu koneksi database paling lama 5 detik, lalu tetap berhenti.
- Error dari job ditulis ke log. Error `net/http` memuat URL lengkap, dan URL bot Telegram berisi token. Integrasi Telegram harus membuang URL itu sebelum mengembalikan error.
