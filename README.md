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

Yang dibutuhkan: Go 1.27, Node.js 22.19 atau lebih baru, Docker, [goose](https://github.com/pressly/goose), dan [air](https://github.com/air-verse/air).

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

## Backup dan pemulihan

Backup adalah `pg_dump` dari database di laptop atau di Neon yang dienkripsi dengan passphrase, dalam format [age](https://age-encryption.org). File-nya disimpan di folder `backups/`, yang diabaikan git. Pengiriman ke luar laptop belum dibuat, jadi salin sendiri file-nya ke tempat lain secara berkala.

**Simpan passphrase di luar laptop juga, misalnya di password manager.** Tanpa passphrase, backup tidak bisa dibuka oleh siapa pun. Kalau laptopnya rusak, `.env` ikut hilang.

### Menyiapkan

Isi `BACKUP_PASSPHRASE` di `.env`, minimal 16 karakter. Pakai huruf, angka, spasi, atau `-`, karena `$`, `#`, dan tanda kutip ditafsirkan khusus oleh Docker Compose. Nilainya dipakai persis seperti tertulis. Komentar di akhir baris dan tanda kutip yang tidak ditutup ditolak, supaya passphrase yang dipakai sama dengan yang kamu simpan.

Kalau passphrase diganti, backup lama tetap hanya bisa dibuka dengan passphrase lama. Simpan keduanya selama backup lamanya masih ada.

| Variabel | Isi | Bawaan |
| --- | --- | --- |
| `BACKUP_PASSPHRASE` | Passphrase enkripsi | wajib diisi |
| `BACKUP_DIR` | Folder tujuan, relatif terhadap folder project atau absolut | `backups` |
| `BACKUP_KEEP` | Jumlah backup yang disimpan per sumber, minimal 2 | `14` |
| `BACKUP_NEON_URL` | Alamat langsung database Neon, tanpa `-pooler` dan dengan `sslmode=require` | wajib untuk `-Source neon` |

Environment variable menang atas isi `.env`. Tanpa `-Source`, database yang di-backup adalah yang ada di `DATABASE_URL`, dan harus database Docker Compose di laptop. Dengan `-Source neon`, yang di-backup adalah `BACKUP_NEON_URL`. Server tidak membaca keempat variabel di atas.

Folder di dalam project hanya diterima kalau git memastikan isinya diabaikan. Kalau git tidak bisa dijalankan, pilih folder di luar project.

### Memakai

Database harus menyala (`docker compose up -d --wait postgres`, atau sudah dinyalakan `dev.ps1`).

```powershell
.\backup.ps1 create                                   # buat backup, lalu periksa
.\backup.ps1 check                                    # periksa backup terbaru
.\backup.ps1 check backups\<file>.dump.age            # periksa file tertentu
.\backup.ps1 restore backups\<file>.dump.age viastra_pulih
.\backup.ps1 -Source neon                             # backup database di Neon
.\backup.ps1 -Source neon check                       # periksa backup Neon terbaru
```

Di macOS dan Linux, jalankan dari folder `backend`: `go run ./cmd/backup create`.

Setiap backup baru langsung diperiksa: bisa didekripsi sampai byte terakhir dan seluruh isinya terbaca `pg_restore`. Backup lama baru dihapus setelah itu, dan hanya file bernama `viastra-<waktu UTC>-<kode>.dump.age`, atau `viastra-neon-<waktu UTC>-<kode>.dump.age` untuk Neon. Backup Neon juga dicoba dipulihkan ke database sementara di laptop sebelum disimpan. Yang dihitung jumlah file, bukan jumlah hari. Kalau ada backup yang mau disimpan selamanya, ganti namanya atau salin ke folder lain.

Dua hal membuat perintahnya melapor, bukan diam:

- **Database belum punya pengguna**, misalnya baru dibuat ulang. Backupnya tetap disimpan, tetapi tidak ada backup lama yang dihapus, dan perintahnya gagal supaya kamu memeriksanya.
- **Ada file bertanggal masa depan**, biasanya karena jam laptop pernah salah. File itu tidak dihapus dan tidak dihitung, tetapi `check` tanpa nama file akan memilihnya. Ganti namanya atau hapus.

### Memulihkan lalu pindah ke hasilnya

Pemulihan tidak pernah menimpa data. Tujuannya harus database baru, atau database yang belum punya tabel, view, atau sequence. Tipe, fungsi, dan schema yang sudah ada tidak diperiksa dan tidak ditimpa: kalau namanya bentrok, seluruh pemulihan dibatalkan. Nama `postgres`, `template0`, dan `template1` ditolak.

1. Hentikan backend dan frontend (`Ctrl+C` di `dev.ps1`). Database tetap menyala.
2. Pulihkan ke database baru: `.\backup.ps1 restore backups\<file>.dump.age viastra_pulih`.
3. Di `.env`, ganti nama database di akhir `DATABASE_URL` dan `GOOSE_DBSTRING` menjadi `viastra_pulih`.
4. Jalankan `.\dev.ps1`. Migration yang lebih baru daripada backup dijalankan di sini.

Database lama tidak disentuh, jadi kamu bisa kembali dengan mengembalikan `.env`.

`Ctrl+C` membereskan file dan database setengah jadi. Kecuali kalau output dialihkan ke file (`*> log.txt`) di Windows PowerShell 5.1: programnya dimatikan sebelum sempat beres-beres. Yang bisa tertinggal adalah file `.partial`, yang boleh dihapus (backup berhasil berikutnya juga menghapusnya kalau sudah lebih dari 24 jam), atau database kosong dari `restore`, yang bisa langsung dipakai lagi dengan menjalankan perintah yang sama.

Di laptop baru, database `viastra` masih kosong. Isi `.env` dengan passphrase yang sama, nyalakan database, lalu pulihkan langsung ke `viastra` **sebelum** menjalankan `dev.ps1`, karena `dev.ps1` membuat tabel lewat migration.

### Membuka tanpa Viastra

File-nya bisa dibuka dengan program [age](https://github.com/FiloSottile/age) biasa, lalu dipulihkan dengan `pg_restore` versi 19:

```powershell
age -d -o viastra.dump backups\<file>.dump.age
```

`viastra.dump` tidak terenkripsi, jadi hapus setelah dipakai.

### Jadwal otomatis (opsional)

Viastra tidak memasang jadwal apa pun. Kalau mau backup harian, buat tugas di Task Scheduler Windows:

1. Pilih **Create Basic Task**, lalu pemicu **Daily**.
2. Aksinya **Start a program**: isi program `powershell.exe` dan argumen `-NoProfile -ExecutionPolicy Bypass -File "C:\path\ke\Viastra\backup.ps1" create`. Kalau datamu di Neon, ganti `create` dengan `-Source neon`.
3. Di pengaturan tugas, centang **Run task as soon as possible after a scheduled start is missed**.
4. Di tab **Conditions**, hapus centang **Start the task only if the computer is on AC power**. Secara bawaan tugas tidak jalan saat laptop memakai baterai.

Docker Desktop dan database harus menyala pada jam itu. Lihat kolom **Last Run Result** sesekali: `0x0` artinya berhasil.

## Dokumen

- [PLAN.md](PLAN.md): rencana produk, arsitektur, dan log keputusan
- [docs/api/openapi.yaml](docs/api/openapi.yaml): dokumentasi semua endpoint API (OpenAPI 3.1). Untuk membacanya sebagai halaman web tanpa memasang apa pun secara global, jalankan `npx @redocly/cli build-docs docs/api/openapi.yaml -o build/api.html`, lalu buka `build/api.html` di browser
- [docs/adr](docs/adr/): catatan keputusan arsitektur
- [AGENTS.md](AGENTS.md): aturan kerja untuk agent AI
