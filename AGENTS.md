# Aturan Agent Viastra

Viastra adalah ruang kerja kehidupan pribadi: tempat menyusun goal, mengatur tugas harian, mencatat kegiatan, dan melihat progres. Aplikasi ini dipakai sendiri setiap hari mulai 2027, sekaligus menjadi project portofolio backend. Penggunanya sekarang satu, tapi rancangannya harus siap untuk banyak pengguna.

**Baca `PLAN.md` sampai habis sebelum mulai bekerja.** `PLAN.md` adalah sumber kebenaran dan file ini hanya ringkasannya. Kalau keduanya bertentangan, ikuti `PLAN.md` dan beri tahu pengguna.

Agent yang dipakai hanya Claude Code dan Codex.

## Stack

- **Backend**: Go 1.27, Chi, pgx, sqlc, goose
- **Database**: PostgreSQL
- **Real-time**: Server-Sent Events (SSE)
- **Frontend**: Svelte 5, SvelteKit sebagai SPA (adapter-static), Tailwind CSS, shadcn-svelte, PWA
- **i18n**: Indonesia (bawaan) dan Inggris
- **Infrastruktur**: Docker Compose, GitHub Actions

## Port lokal

| Layanan | Port | Alasan |
| --- | --- | --- |
| PostgreSQL (Docker) | 5434 | 5432 dan 5433 sudah dipakai di laptop pengguna |
| Backend | 8081 | 8080 dipakai project lain |
| Frontend (Vite) | 5173 | Bawaan Vite |

## Struktur folder

```
backend/
  cmd/api/          entry point server
  internal/         satu modul per domain
    auth/ areas/ goals/ tasks/ inbox/ dailylog/ notes/ timeline/
    achievements/   Fase 3
    integrations/   Fase 2 ke atas, satu subfolder per provider
    mcp/            Fase 4
    platform/       config, db, http, logging, i18n
  migrations/       migration goose
  queries/          file SQL untuk sqlc
frontend/
  src/
  messages/         file terjemahan id dan en
docs/
  adr/              catatan keputusan arsitektur
go.work             supaya gopls mengenali backend dari root
```

Browser mengakses frontend dan API dari satu alamat. Semua endpoint API ada di bawah `/api`, dan Vite meneruskannya ke backend saat di lokal.

Backend adalah modular monolith. Satu modul tidak boleh langsung mengakses tabel milik modul lain. Kalau butuh datanya, panggil fungsi yang disediakan modul pemiliknya.

## Prinsip data

- Primary key memakai UUID.
- Setiap tabel data punya `user_id`, dan setiap query menyaring berdasarkan `user_id`. Pengecualiannya tabel `users` sendiri.
- Waktu disimpan dalam UTC (`timestamptz`). Zona waktu disimpan per pengguna.
- Data pengguna tidak dihapus langsung, cukup ditandai `archived_at`.
- Teks panjang disimpan sebagai Markdown.

## Aturan bisnis

- Hari berganti jam **03.00 waktu lokal pengguna**. Kegiatan sebelum jam itu masuk ke hari sebelumnya.
- Maksimal 3 fokus per hari.
- Tugas berulang disimpan sebagai RRULE dan kemunculannya dihitung saat dibutuhkan. Yang disimpan hanya kemunculan yang dicentang atau dilewati.
- Progres goal dihitung, tidak disimpan. Untuk tipe manual, yang disimpan adalah nilai yang diisi pengguna.
- `timeline_events` hanya ditambah, tidak pernah diubah.
- Tugas boleh berdiri sendiri tanpa goal.

## Dua bahasa

Semua teks tampilan wajib lewat file terjemahan di `frontend/messages/`. Jangan menulis teks langsung di komponen. Teks baru harus ada di kedua bahasa. `frontend/src/lib/paraglide/` adalah hasil generate, jangan diubah manual.

## Kualitas

- Logika inti wajib punya test, terutama progres goal, tugas berulang, dan batas hari.
- Test yang butuh database memakai `dbtest.New`, yang membuat schema sementara di `TEST_DATABASE_URL`.
- Jalankan test dan lint sebelum menyatakan pekerjaan selesai. Laporkan hasilnya apa adanya, termasuk yang gagal.
- **Kode Svelte**: jalankan `svelte-autofixer` sampai tidak ada lagi masalah atau saran.
- **Kode Go**: cek diagnostik gopls dan jalankan `go test` untuk paket yang berubah.
- Jangan mengubah hasil `sqlc generate` secara manual. Ubah SQL-nya, lalu generate ulang.

## Keamanan dan biaya

- Jangan commit rahasia: `.env`, token, kunci API, atau kredensial.
- Semua konfigurasi lewat environment variable, dan dicatat di `.env.example` tanpa nilai rahasia.
- Endpoint yang membaca atau mengubah data pengguna wajib berada di dalam `RequireUser`.
- Token integrasi dienkripsi sebelum disimpan di database.
- Hanya memakai layanan gratis. Layanan yang otomatis menagih saat kuota habis tidak boleh dipakai.

## Cara kerja

- Satu fitur satu branch. Jangan bekerja langsung di `main`.
- Commit kecil dengan format Conventional Commits.
- Kode, nama file, dan pesan commit memakai bahasa Inggris. Penjelasan ke pengguna memakai bahasa Indonesia.
- Jelaskan rencana sebelum menulis kode besar.
- Setelah selesai, jelaskan alur kodenya. Pengguna adalah backend developer yang baru belajar Go.
- Minta izin sebelum memasang tool global, push, atau membuat pull request.
- Pengguna memakai Windows. Pastikan perintahnya cocok.

## Dokumentasi keputusan

- Keputusan arsitektur ditulis di `docs/adr/`, satu file per keputusan dengan nomor urut.
- Perubahan rencana dicatat di Log Keputusan `PLAN.md`.
- Ide baru ditulis di `docs/ideas.md`, tidak langsung dikerjakan.
