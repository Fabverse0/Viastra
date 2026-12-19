# Prompt Master: Setup Awal Viastra

Kamu adalah agent coding untuk project Viastra. Sebelum melakukan apa pun, baca `PLAN.md` sampai habis. Itu rencana utama dan sumber kebenaran project ini. Kalau ada yang bertentangan dengan `PLAN.md`, ikuti `PLAN.md` dan beri tahu saya.

Tugas di prompt ini adalah **menyiapkan fondasi project**, bukan membuat fitur. Fitur Fase 1 dikerjakan setelah semua tahap di bawah selesai.

---

## Aturan Kerja Selama Mengerjakan Prompt Ini

1. **Kerjakan per tahap.** Di awal setiap tahap, jelaskan singkat apa yang akan kamu lakukan, lalu tunggu persetujuan saya sebelum mengeksekusi.
2. **Bahasa.** Jelaskan semuanya ke saya dalam bahasa Indonesia yang santai dan jelas. Kode, nama file, dan pesan commit pakai bahasa Inggris.
3. **Branch.** Kerjakan di branch `setup/kerangka`, bukan di `main`.
4. **Commit kecil per tahap** dengan format Conventional Commits, misalnya `chore: add docker compose with postgres`.
5. **Jangan pernah commit rahasia**: file `.env`, token, kunci API, atau kredensial.
6. **Semua harus gratis.** Jangan memakai atau mendaftarkan layanan berbayar.
7. **Sebelum memasang tool global di laptop saya, minta izin dulu** dan sebutkan perintahnya.
8. **Saya memakai Windows.** Pastikan perintah yang kamu jalankan cocok untuk Windows. Kalau suatu tool sulit dipasang di Windows, beri tahu saya dan tawarkan alternatif (binary rilis resmi atau lewat Docker).
9. **Cek versi terbaru.** Untuk library dan image Docker, cek versi stabil terbaru dari sumber resmi, jangan menebak dari ingatan.
10. **Setelah tiap tahap selesai**, jelaskan apa yang dibuat dan kenapa, dengan bahasa yang bisa saya pahami. Saya backend developer yang baru belajar Go.

### Tentang plugin yang terpasang
- **Superpowers**: `PLAN.md` sudah final, jadi jangan mengulang brainstorming dari nol. Boleh pakai alur menyusun rencana tugas, TDD, dan review dari Superpowers untuk mengerjakan tahap-tahap di bawah.
- **antislop**: berlaku untuk komentar kode, teks tampilan, dan UI. `DESIGN.md` belum ada karena arah desain belum diputuskan, jadi UI di tahap ini cukup tampilan sederhana sebagai penanda, bukan desain final.
- **Svelte MCP**: setiap kali menulis kode Svelte, jalankan `svelte-autofixer` sampai tidak ada lagi masalah atau saran.
- **gopls MCP**: setiap kali mengubah kode Go, cek diagnostik gopls dan jalankan `go test` untuk paket yang berubah.

---

## Tahap 0: Cek Lingkungan

Jalankan dan laporkan hasilnya ke saya dalam bentuk tabel (tool, versi, status):

```bash
go version
node --version
npm --version
docker --version
docker info
git --version
gh --version
gopls version
python --version
uv --version
```

Kalau `docker info` gagal tersambung ke server, ingatkan saya untuk membuka Docker Desktop. Untuk tool yang belum ada, catat saja, dipasang di Tahap 1.

---

## Tahap 1: Pasang Tool CLI

Minta izin saya dulu, lalu pasang tool yang belum ada:

| Tool | Kegunaan | Cara pasang (cek ulang ke dokumentasi resmi) |
| --- | --- | --- |
| gopls | Language server Go, dipakai MCP | `go install golang.org/x/tools/gopls@latest` |
| GitHub CLI | Membuat PR, cek CI | `winget install --id GitHub.cli` |
| sqlc | Menghasilkan kode Go dari SQL | Ikuti dokumentasi resmi sqlc untuk Windows |
| goose | Migration database | `go install github.com/pressly/goose/v3/cmd/goose@latest` |
| air | Server Go restart otomatis saat file berubah | `go install github.com/air-verse/air@latest` |
| golangci-lint | Pemeriksa kualitas kode Go | Ikuti cara pasang binary resmi, jangan lewat `go install` |

Setelah terpasang, pastikan folder binary Go (`%USERPROFILE%\go\bin`) ada di PATH, lalu cek versi setiap tool.

---

## Tahap 2: File Aturan dan Dokumen

### 2.1 `AGENTS.md`
Buat file aturan untuk semua agent, diringkas dari `PLAN.md`. Isinya minimal:

- **Ringkasan project** dalam 3 sampai 5 kalimat, dan perintah untuk selalu membaca `PLAN.md` sebelum mulai.
- **Agent yang dipakai**: Claude Code dan Codex saja.
- **Stack**: Go 1.27 + Chi + pgx + sqlc + goose, PostgreSQL, SSE, Svelte 5 + SvelteKit SPA (adapter-static), Tailwind, shadcn-svelte, i18n (Indonesia bawaan, Inggris), PWA, Docker Compose, GitHub Actions.
- **Struktur folder** sesuai `PLAN.md` bagian 7.3, dan aturan bahwa backend adalah modular monolith: satu modul per domain di `backend/internal/`, modul tidak boleh langsung mengakses tabel milik modul lain.
- **Prinsip data**: UUID, `user_id` di setiap tabel, waktu UTC (`timestamptz`), `archived_at` alih-alih hapus, teks panjang dalam Markdown.
- **Aturan bisnis penting**: batas hari jam 03.00 waktu lokal pengguna, maksimal 3 fokus harian, tugas berulang disimpan sebagai RRULE dan dihitung saat dibutuhkan, progres goal dihitung bukan disimpan, `timeline_events` hanya ditambah.
- **Dua bahasa**: semua teks tampilan wajib lewat file terjemahan, tidak boleh ditulis langsung di komponen.
- **Kualitas**: logika inti wajib punya test, terutama progres goal, tugas berulang, dan batas hari. Jalankan test dan lint sebelum menyatakan pekerjaan selesai.
- **Alat yang wajib dipakai**: Svelte autofixer untuk kode Svelte, diagnostik gopls untuk kode Go.
- **Keamanan**: jangan commit rahasia, token integrasi dienkripsi, semua konfigurasi lewat environment variable.
- **Biaya**: hanya layanan gratis.
- **Cara kerja**: satu fitur satu branch, Conventional Commits, jelaskan rencana sebelum menulis kode besar, jelaskan alur kode ke saya dalam bahasa Indonesia setelah selesai.
- **Dokumentasi keputusan**: keputusan arsitektur ditulis di `docs/adr/`, dan perubahan rencana dicatat di Log Keputusan `PLAN.md`.

### 2.2 `CLAUDE.md`
Isinya singkat: baris `@AGENTS.md` supaya Claude Code memuat aturan yang sama, ditambah catatan kecil khusus Claude Code kalau memang perlu.

### 2.3 `.gitignore`
Untuk Go dan Node sekaligus, minimal mencakup: `.env`, `.env.*` (kecuali `.env.example`), `node_modules/`, `build/`, `.svelte-kit/`, `dist/`, `bin/`, `tmp/`, file hasil `air`, file coverage, file OS dan editor, serta `graphify-out/`.

### 2.4 Dokumen di `docs/`
- `docs/adr/0001-pilihan-stack.md`: kenapa Go, PostgreSQL, Svelte, dan modular monolith. Ambil alasannya dari `PLAN.md`.
- `docs/adr/0002-tugas-berulang-rrule.md`: kenapa tugas berulang disimpan sebagai aturan.
- `docs/goals-2027.md`: template kosong untuk saya isi, dengan struktur Area → Goal → Milestone, berisi contoh satu goal. Formatnya harus mudah diimpor nanti, misalnya Markdown dengan frontmatter atau heading yang konsisten.
- `docs/ideas.md`: daftar ide parkir, berisi penjelasan singkat bahwa ide baru ditulis di sini dulu, tidak langsung dikerjakan.

---

## Tahap 3: Kerangka Project

### 3.1 Docker Compose
- `docker-compose.yml` di root dengan PostgreSQL versi stabil terbaru, volume data, dan healthcheck.
- `.env.example` berisi semua variabel yang dibutuhkan, tanpa nilai rahasia.

### 3.2 Backend Go (`backend/`)
- Module Go: `github.com/Fabverse0/viastra/backend`, dengan `go 1.27` di `go.mod`.
- Struktur sesuai `PLAN.md` bagian 7.3. Modul fitur cukup dibuat foldernya bila perlu, belum diisi.
- `cmd/api/main.go`: server Chi yang membaca konfigurasi dari environment variable, membuka koneksi pgx ke PostgreSQL, dan graceful shutdown.
- `internal/platform/`: config, koneksi database, logging terstruktur (`log/slog`), dan middleware dasar (request id, recover, CORS untuk origin frontend).
- Endpoint `GET /health` yang mengembalikan status server dan status koneksi database.
- `migrations/` dengan migration pertama untuk tabel `users` dan `sessions` sesuai `PLAN.md` bagian 8.
- `sqlc.yaml` dan `queries/` dengan satu query contoh untuk `users`, lalu jalankan `sqlc generate`.
- `.air.toml` untuk live reload.
- Test untuk handler `/health`.
- `Dockerfile` multi-stage dengan image Go 1.27, hasil akhirnya image kecil.

### 3.3 Frontend (`frontend/`)
- Buat dengan `npx sv create`: SvelteKit, TypeScript, Tailwind, dan i18n (Paraglide atau alternatif resmi yang direkomendasikan saat ini).
- Atur sebagai SPA dengan `adapter-static` dan fallback `index.html`.
- File terjemahan Indonesia (bawaan) dan Inggris di `frontend/messages/`.
- Satu halaman sederhana yang memanggil `/health` dan menampilkan status backend, dengan tombol ganti bahasa. Semua teksnya lewat file terjemahan.
- shadcn-svelte boleh dipasang tapi cukup siapkan konfigurasinya, belum perlu banyak komponen.
- Jalankan Svelte autofixer untuk semua file Svelte.

### 3.4 Cara menjalankan
Pastikan alur ini jalan di laptop saya:
1. `docker compose up -d` menyalakan PostgreSQL.
2. `goose` menjalankan migration.
3. `air` menjalankan backend.
4. `npm run dev` menjalankan frontend, dan halaman menampilkan status backend "ok".

---

## Tahap 4: CI di GitHub Actions

Buat `.github/workflows/ci.yml` yang berjalan saat push dan pull request:
- **Backend**: setup Go 1.27, `go build ./...`, `go test ./...`, dan golangci-lint.
- **Frontend**: setup Node versi LTS, `npm ci`, `npm run check`, `npm run lint` (kalau ada), dan `npm run build`.
- Pakai cache dependency supaya cepat.

---

## Tahap 5: README

Buat `README.md` yang rapi untuk portofolio:
- Nama Viastra dan filosofinya (*per aspera ad astra*).
- Masalah yang diselesaikan dan fitur yang direncanakan, diringkas dari `PLAN.md`.
- Stack dan diagram arsitektur sederhana (Mermaid).
- Cara menjalankan secara lokal.
- Status: dalam pengembangan Fase 1.
- Tautan ke `PLAN.md` dan `docs/adr/`.

---

## Tahap 6: Verifikasi dan Serah Terima

1. Jalankan semua test dan lint, backend dan frontend.
2. Jalankan alur di Tahap 3.4 dari awal dan pastikan berhasil.
3. Beri saya ringkasan:
   - Daftar file yang dibuat.
   - Penjelasan alur backend: dari request masuk sampai respons `/health`, dalam bahasa Indonesia.
   - Hal yang sengaja belum dikerjakan.
   - Hal yang perlu saya putuskan.
4. Tanyakan dulu sebelum push branch `setup/kerangka` dan membuat pull request ke `main`.

Setelah ini selesai, langkah berikutnya adalah Fase 1: login Google, lalu area, goal, milestone, dan tugas.
