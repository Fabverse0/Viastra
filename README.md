# Viastra

> *Per aspera ad astra.* Melewati kesulitan, menuju bintang.

Viastra adalah ruang kerja kehidupan pribadi untuk menyusun goal, mengatur tugas harian, mencatat kegiatan, dan melihat progres dari waktu ke waktu. Namanya gabungan dari *via* (jalan) dan *astra* (bintang): langkah harian di satu sisi, tujuan di sisi lain.

**Status: dalam pengembangan Fase 1.** Yang sudah ada baru fondasinya: server API, database, login Google, dan halaman status. Fitur di bawah masih berupa rencana.

## Masalah yang diselesaikan

1. Goal besar dan kegiatan sehari-hari tidak saling tersambung.
2. Pekerjaan yang sudah selesai mudah terlupa, sehingga progres tidak terlihat dan bahan untuk CV atau portofolio tercecer.

## Fitur yang direncanakan

| Fase | Isi |
| --- | --- |
| 1. Inti harian | Login Google, area, goal, milestone, tugas berulang, halaman Hari ini dengan 3 fokus, Inbox, log harian, dan Timeline |
| 2. Ritme dan pengingat | Review mingguan dan bulanan, Google Calendar, bot Telegram, dan Web Push |
| 3. Pencapaian dan karier | Catatan pencapaian, GitHub, WakaTime, LinkedIn, dan export ke Obsidian |
| 4. AI dan perluasan | Server MCP yang mengusulkan perubahan, review tahunan, dan export semua data |

Rincian dan jadwalnya ada di [PLAN.md](PLAN.md).

## Arsitektur

```mermaid
flowchart LR
    browser["Browser<br/>SvelteKit SPA"] -->|"/api (JSON)"| api["API Go<br/>modular monolith"]
    api -->|pgx + sqlc| db[("PostgreSQL")]
    goose["Migration goose"] --> db
```

| Bagian | Teknologi |
| --- | --- |
| Backend | Go 1.27, Chi, pgx, sqlc, goose |
| Database | PostgreSQL 19 |
| Frontend | Svelte 5, SvelteKit (SPA), Tailwind CSS, Paraglide (Indonesia dan Inggris) |
| Infrastruktur | Docker Compose, GitHub Actions |

Alasan di balik pilihan ini ditulis di [docs/adr](docs/adr/).

## Menjalankan secara lokal

Yang dibutuhkan: Go 1.27, Node.js 22.17 atau lebih baru, Docker, [goose](https://github.com/pressly/goose), dan [air](https://github.com/air-verse/air).

Salin file konfigurasi, lalu ganti semua `change-me` di `.env` dengan password yang sama. Password ini masuk ke URL, jadi pakai huruf dan angka saja.

```sh
cp .env.example .env
```

Untuk login Google, buat OAuth client bertipe **Web application** di [Google Cloud Console](https://console.cloud.google.com/auth/clients) dengan redirect URI berikut:

```
http://localhost:5173/api/auth/google/callback
```

Isi `GOOGLE_CLIENT_ID` dan `GOOGLE_CLIENT_SECRET` di `.env` dari client itu, lalu isi `ALLOWED_EMAILS` dengan alamat Google yang boleh masuk.

Di Windows, nyalakan semuanya dengan satu perintah:

```powershell
.\dev.ps1
```

Skrip ini menyalakan database, menjalankan migration, lalu menjalankan backend dan frontend. Tekan `Ctrl+C` untuk menghentikan backend dan frontend. Database tetap menyala sampai `docker compose stop` dijalankan.

<details>
<summary>Menjalankan satu per satu (macOS dan Linux)</summary>

Nyalakan database dan jalankan migration:

```sh
docker compose up -d --wait
cd backend
goose -env ../.env up
```

Jalankan backend dari folder `backend`:

```sh
air
```

Jalankan frontend di terminal lain:

```sh
cd frontend
npm ci
npm run dev
```

</details>

Buka <http://localhost:5173>. Setelah masuk dengan Google, halamannya menampilkan status **ok** kalau backend dan database sudah tersambung.

## Pemeriksaan kode

| Folder | Perintah |
| --- | --- |
| `backend` | `go test ./...` dan `golangci-lint run ./...` |
| `frontend` | `npm run check`, `npm run lint`, `npm test`, dan `npm run build` |

Test backend yang butuh database memakai `TEST_DATABASE_URL` dan dilewati kalau variabel itu kosong. Setiap test memakai schema sementara, jadi data lokal tidak tersentuh.

Setelah mengubah file di `backend/queries` atau `backend/migrations`, jalankan `sqlc generate` dari folder `backend`.

## Dokumen

- [PLAN.md](PLAN.md): rencana produk, arsitektur, dan log keputusan
- [docs/adr](docs/adr/): catatan keputusan arsitektur
- [AGENTS.md](AGENTS.md): aturan kerja untuk agent AI
