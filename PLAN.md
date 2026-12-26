# Viastra

> *Per aspera ad astra.* Melewati kesulitan, menuju bintang.

Viastra adalah ruang kerja kehidupan pribadi: satu tempat untuk menyusun goal, mengatur tugas harian, mencatat apa yang sudah dikerjakan, dan melihat progres dari waktu ke waktu. Namanya dari *via* (jalan) dan *astra* (bintang). Sisi *via* adalah langkah harian: tugas, log, dan jejak kegiatan. Sisi *astra* adalah tujuan: goal, visi, dan wishlist.

Dokumen ini adalah sumber rencana utama. Semua agent (Claude Code dan Codex) wajib membacanya sebelum mengerjakan apa pun. Isinya boleh berubah, tapi perubahan dicatat di bagian Log Keputusan.

---

## 1. Masalah dan Tujuan

**Masalah yang mau diselesaikan**
1. Belum punya arah hidup yang detail. Goal besar dan kegiatan sehari-hari tidak saling nyambung.
2. Sering lupa sudah mengerjakan apa saja, sehingga progres tidak kelihatan dan bahan untuk CV atau portofolio tercecer.

**Tujuan project**
- Dipakai sendiri setiap hari mulai 2027, dalam jangka panjang.
- Menjadi project portofolio backend yang kuat.
- Siap dibuka untuk banyak pengguna di masa depan, walaupun sekarang penggunanya baru satu.
- Seluruhnya gratis: hosting, database, dan integrasi.

---

## 2. Prinsip Produk

1. **Ringan dipakai setiap hari.** Mencatat sesuatu harus cepat dan tidak perlu mikir harus ditaruh di mana.
2. **Semua saling terhubung.** Tugas tersambung ke milestone, milestone ke goal, goal ke area. Catatan, repo, dan pencapaian bisa saling ditautkan.
3. **Memaafkan, bukan menghukum.** Konsistensi diukur dengan skor (misalnya 5 dari 6 kemunculan tugas), bukan streak yang kembali ke nol.
4. **Data milik pengguna.** Bisa diekspor kapan saja ke Markdown dan JSON, dan ada backup otomatis.
5. **AI membantu, pengguna memutuskan.** AI boleh membaca dan mengusulkan, tapi setiap perubahan dari AI perlu konfirmasi.

---

## 3. Konsep Inti

### 3.1 Hierarki

```
Area hidup → Goal → Milestone → Tugas
```

- **Area hidup bawaan**: Kuliah, Karier, Kesehatan, Keuangan, Organisasi (KSM Veterantech), Hobi, Relasi. Pengguna bisa menambah, mengubah, dan mengarsipkan area.
- **Goal** punya periode (misalnya tahun 2027), status, dan tipe progres.
- **Milestone** adalah titik antara di dalam goal, dengan tenggat.
- **Tugas** boleh terikat ke milestone, ke area saja, atau berdiri sendiri (tugas lepas).

### 3.2 Tipe Progres Goal

Dipilih per goal:
- **Otomatis**: dihitung dari milestone dan tugas yang selesai. Bobot milestone sama dulu, bobot berbeda menyusul.
- **Target angka**: misalnya "lari 500 km". Progres bertambah dari catatan angka yang dimasukkan.
- **Manual**: pengguna menilai sendiri, untuk goal yang sulit diukur.

Progres **dihitung, tidak disimpan**, supaya angkanya tidak pernah selisih dengan data aslinya.

### 3.3 Halaman Hari ini (beranda)

- **3 fokus hari ini**, dipilih pagi hari atau malam sebelumnya. Tugas lain diciutkan.
- Tugas hari ini, termasuk tugas berulang.
- Jadwal hari ini: kegiatan, dan tugas yang sudah diberi jam.
- Event Google Calendar (mulai Fase 2).
- Fokus minggu ini dan afirmasi.
- Tombol mood satu ketukan.

### 3.4 Inbox

Satu kolom untuk menumpahkan apa saja dengan cepat. Isinya nanti dipilah jadi tugas, catatan, pencapaian, atau wishlist.
- Fase 1: pemilahan manual.
- Fase 2: bisa diisi lewat bot Telegram.
- Fase 4: AI lewat MCP bisa mengusulkan pemilahan.

### 3.5 Log Harian

- Tugas yang selesai tercatat otomatis.
- **Mood**: 5 pilihan emoji, ditambah tag opsional (misalnya capek, produktif, stres, senang).
- Catatan bebas dalam Markdown.
- Jurnal syukur.
- Ajakan check-in muncul malam hari.

### 3.6 Timeline (Jejak)

Satu halaman kronologis berisi semua kegiatan: tugas selesai, catatan, mood, pencapaian, dan nanti commit GitHub serta waktu ngoding dari WakaTime. Ini jawaban langsung untuk pertanyaan "kemarin aku ngapain aja?".

### 3.7 Review

Empat ritme yang saling merangkum:
- **Harian**: log otomatis, catatan, syukur.
- **Mingguan**: progres per area, lalu memilih fokus minggu depan.
- **Bulanan**: rangkuman pencapaian, pengingat update CV dan portofolio, memilih pencapaian untuk diposting ke LinkedIn.
- **Tahunan**: evaluasi semua goal dan menyusun goal tahun berikutnya.

### 3.8 Pencapaian

- **Otomatis**: tercatat saat goal selesai, dan saat milestone yang ditandai "layak dirayakan" selesai.
- **Manual**: misalnya menang lomba atau dapat sertifikat.
- Setiap pencapaian bisa ditandai sudah masuk CV, sudah masuk portofolio, dan sudah diposting ke LinkedIn.

### 3.9 Manifesting

Halaman visi, afirmasi harian, vision board, jurnal syukur, dan **wishlist**. Wishlist bisa:
- Ditautkan ke goal sebagai hadiah (misalnya "beli keyboard" terbuka kalau goal lari tercapai).
- Dinaikkan jadi goal (misalnya "liburan ke Jepang" jadi goal Keuangan dengan target tabungan).

### 3.10 Tautan antar Data

Seperti di Obsidian, catatan bisa menyebut goal, tugas, repo, atau pencapaian, dan setiap halaman menampilkan apa saja yang menautkan ke sana (backlink). Catatan disimpan dalam Markdown dengan frontmatter sejak Fase 1.

---

## 4. Alur Pemakaian Harian

| Waktu | Yang dilakukan |
| --- | --- |
| Pagi | Buka halaman Hari ini: 3 fokus, tugas, event, afirmasi. Bot Telegram mengirim rangkuman pagi sebagai pelengkap. |
| Siang | Lempar apa pun yang terpikir ke Inbox, lewat aplikasi atau Telegram. Pengingat datang dari Google Calendar. |
| Sore | Centang tugas selesai. Commit GitHub dan waktu ngoding masuk Timeline otomatis. |
| Malam | Check-in: mood, catatan bebas, syukur. Rapikan Inbox. |
| Minggu malam | Review mingguan, bisa minta AI lewat MCP membuat draft-nya. |
| Akhir bulan | Review bulanan, update CV dan portofolio, pilih pencapaian untuk LinkedIn. |

---

## 5. Fase dan Jadwal

15 Januari 2027 adalah patokan, bukan deadline mati. **Hanya Fase 1 yang wajib tepat waktu**, karena aplikasi mulai dipakai di awal 2027. Fase lain boleh bergeser.

### Fase 1: Inti harian (19 sampai 31 Desember 2026)
- Setup monorepo, Docker Compose, CI dasar.
- Login dengan Google (izin dasar saja: nama dan email).
- Dukungan dua bahasa (Indonesia sebagai bawaan, Inggris).
- Area, goal, milestone, tugas, tugas lepas, tugas berulang (RRULE).
- Progres goal otomatis dan manual.
- Halaman Hari ini dengan 3 fokus.
- Inbox dengan pemilahan manual.
- Log harian: mood, tag, catatan, syukur.
- Timeline.
- Catatan dalam Markdown dengan frontmatter.
- Import goal 2027 dari file Markdown.
- PWA dasar: bisa di-install di HP.

**Definisi selesai Fase 1**: satu hari penuh bisa dijalani di Viastra, dari melihat fokus pagi sampai check-in malam, tanpa bug yang menghalangi. Setelah itu dipakai seminggu sambil diperbaiki.

### Fase 2: Ritme dan pengingat (1 sampai 6 Januari 2027)
- Goal bertipe target angka.
- Review mingguan dan bulanan.
- Sinkron Google Calendar satu arah (aplikasi ke Calendar).
- Bot Telegram: tangkap cepat ke Inbox, rangkuman pagi, rangkuman mingguan.
- Web Push.
- Pengaturan notifikasi: jam tenang, jam check-in, pilihan saluran.
- Skor konsistensi.

### Fase 3: Pencapaian dan karier (7 sampai 11 Januari 2027)
- Modul pencapaian (otomatis dan manual).
- Integrasi GitHub: daftar repo, commit ke Timeline, kandidat portofolio.
- Integrasi WakaTime (data ditarik harian dan disimpan sendiri).
- Google Drive: lampiran bukti dan tautan dokumen CV.
- LinkedIn: draft dan posting pencapaian.
- Modul manifesting dan wishlist.
- Backlink antar data.
- Export ke vault Obsidian lewat repo GitHub private.

### Fase 4: AI dan perluasan (12 sampai 15 Januari 2027)
- Server MCP (baca dan usulkan tulis).
- Review tahunan.
- Google Contacts (ulang tahun), iCal kampus, import CSV keuangan.
- Export dan import Notion.
- Export semua data (Markdown dan JSON).

---

## 6. Aturan Bisnis yang Sudah Diputuskan

| Topik | Keputusan |
| --- | --- |
| Tugas lepas | Boleh. Tugas tidak wajib terikat ke goal. |
| Batas hari | Hari berganti jam **03.00** waktu lokal pengguna, bukan tengah malam. Kegiatan sebelum jam 03.00 masuk ke hari sebelumnya. |
| Bobot progres | Semua milestone berbobot sama. Bobot berbeda menyusul. |
| Pencapaian otomatis | Hanya saat goal selesai, plus milestone yang ditandai layak dirayakan. |
| Sinkron Calendar | Satu arah dulu: dari Viastra ke Google Calendar. |
| Bahasa | Indonesia (bawaan) dan Inggris. Semua teks tampilan disimpan di file terjemahan, tidak ditulis langsung di komponen. |
| Fokus harian | Maksimal 3 fokus per hari. |
| Tugas berulang | Disimpan sebagai aturan RRULE. Kemunculan dihitung saat dibutuhkan. Tanggal kemunculan yang dicentang, dilewati, atau dibuka kembali tetap tercatat saat aturan berubah. |
| Login | Google saja. Izin Calendar dan Drive diminta bertahap saat integrasinya diaktifkan. |
| Biaya | Semua harus gratis. Layanan yang otomatis menagih saat kuota habis tidak dipakai. |

---

## 7. Arsitektur dan Stack

### 7.1 Ringkasan

| Bagian | Pilihan |
| --- | --- |
| Backend | Go, modular monolith |
| Router | Chi |
| Database | PostgreSQL |
| Akses database | pgx + sqlc (SQL ditulis sendiri, kode Go dihasilkan) |
| Migration | goose |
| Real-time | Server-Sent Events (SSE) |
| Frontend | Svelte 5 + SvelteKit sebagai SPA (adapter-static) |
| Tampilan | Tailwind CSS + shadcn-svelte |
| i18n frontend | Paraglide |
| Mobile | PWA |
| Container | Docker dan Docker Compose |
| CI | GitHub Actions |

### 7.2 Kenapa begini
- **Go**: ringan, cepat, hemat memori sehingga cocok di hosting gratis berspesifikasi kecil, banyak dipakai di lowongan backend Indonesia, dan sintaksnya sederhana sehingga kode buatan agent mudah dipahami.
- **Modular monolith**: satu aplikasi dengan modul terpisah rapi. Untuk satu developer jauh lebih mudah dirawat daripada microservices, dan tetap bisa dipecah nanti.
- **Backend terpisah dari frontend**: memudahkan menambah aplikasi mobile native, bot, atau MCP di masa depan.
- **Svelte**: bundle kecil dan cepat dibuka di HP.

### 7.3 Struktur folder (usulan)

```
viastra/
├── PLAN.md
├── AGENTS.md / CLAUDE.md             (menyusul)
├── docker-compose.yml
├── backend/
│   ├── cmd/api/                 entry point server
│   ├── internal/
│   │   ├── auth/
│   │   ├── areas/
│   │   ├── goals/
│   │   ├── tasks/
│   │   ├── inbox/
│   │   ├── calendar/
│   │   ├── dailylog/
│   │   ├── notes/
│   │   ├── timeline/
│   │   ├── reviews/
│   │   ├── summaries/
│   │   ├── notifications/
│   │   ├── search/
│   │   ├── export/
│   │   ├── manifesting/
│   │   ├── links/
│   │   ├── live/                SSE
│   │   ├── achievements/        (Fase 3)
│   │   ├── integrations/        (Fase 2 ke atas, satu subfolder per provider)
│   │   ├── mcp/                 (Fase 4)
│   │   └── platform/            config, db, http, logging, i18n
│   ├── migrations/
│   └── queries/                 file SQL untuk sqlc
├── frontend/
│   ├── src/
│   └── messages/                file terjemahan id dan en
└── docs/
    ├── adr/                     catatan keputusan arsitektur
    └── goals-2027.md
```

### 7.4 Pola integrasi

Setiap integrasi adalah modul dengan pola yang sama: menarik data dari luar, menerjemahkannya jadi peristiwa, lalu menulis ke `timeline_events`. Menambah integrasi baru cukup menulis satu modul baru tanpa mengubah tabel lain.

### 7.5 Job berkala tanpa server yang hidup terus

Karena hosting gratis bisa tidur saat sepi, sistem dirancang supaya tetap jalan:
1. **Notifikasi diserahkan ke Google Calendar** untuk tugas yang punya jadwal.
2. **Tugas berulang dihitung saat dibutuhkan**, bukan dibuat oleh cron.
3. **Job berkala dipicu dari luar** oleh cron-job.org atau GitHub Actions yang memanggil endpoint internal (dilindungi token rahasia). Panggilan ini sekaligus membangunkan server.
4. **SSE hanya aktif saat aplikasi dibuka.**

---

## 8. Rancangan Data Awal

Rancangan ini bisa berubah dan bertambah.

### 8.1 Prinsip
- Primary key UUID.
- Setiap tabel punya `user_id`, walaupun penggunanya baru satu.
- Waktu disimpan dalam UTC (`timestamptz`). Zona waktu disimpan per pengguna.
- Data tidak dihapus langsung, cukup ditandai `archived_at`.
- Teks panjang disimpan sebagai Markdown.

### 8.2 Tabel

**Akun**
- `users`: id Google, email, nama, zona waktu, bahasa pilihan.
- `sessions`: sesi login (cookie HttpOnly).
- `notification_settings`: jam tenang, jam check-in, jam rangkuman pagi, saluran Telegram dan Web Push.
- `integrations`: provider, token terenkripsi, scope yang diizinkan.

**Struktur goal**
- `areas`: nama, warna, ikon, urutan.
- `goals`: area, judul, deskripsi, periode, status, tipe progres (`auto`, `target`, `manual`), nilai target, satuan, nilai manual.
- `milestones`: goal, judul, tenggat, status, urutan, penanda layak dirayakan.
- `goal_progress_entries`: goal, nilai, catatan, waktu.

**Tugas**
- `tasks`: judul, catatan, tenggat, status, kaitan opsional ke milestone atau area, aturan RRULE, rencana pengerjaan (tanggal, jam mulai, jam selesai) yang terpisah dari tenggat, id event Calendar.
- `task_occurrences`: kemunculan tugas berulang yang sudah dicentang, dilewati, dibuka kembali, dipindah, atau diberi jam oleh pengguna. Tanggal aslinya tetap tercatat saat kemunculannya dipindah atau aturan pengulangannya berubah.
- `daily_focus`: tanggal, maksimal 3 tugas fokus.

**Kalender**
- `calendar_events`: judul, catatan Markdown, area opsional, waktu mulai dan selesai atau tanggal pertama dan terakhir untuk kegiatan seharian, aturan RRULE. Kegiatan sekali yang berjam disimpan dalam UTC, sedangkan yang seharian dan berulang memakai tanggal dan jam lokal.
- `calendar_event_occurrences`: satu kemunculan kegiatan berulang yang dipindah atau dibatalkan, dengan tanggal aslinya. Lihat ADR 0021.

**Harian**
- `inbox_items`: teks mentah, sumber (`app`, `telegram`, `mcp`), status, hasil pemilahan.
- `daily_logs`: tanggal (unik per pengguna), mood 1 sampai 5, tag mood, catatan, syukur.
- `notes`: judul, isi Markdown, frontmatter, sumber (`app`, `obsidian`, `notion`), `external_id`, `content_hash`.

**Refleksi dan karier**
- `achievements`: judul, deskripsi, tanggal, area opsional, sumber (`auto`, `manual`), goal dan milestone asal untuk yang otomatis, bukti (paling banyak 10 tautan berlabel), penanda CV, penanda portofolio, tanggal posting LinkedIn, penanda kolom yang sudah diubah pengguna, dan waktu ditarik. Satu pencapaian otomatis per goal atau milestone.
- `reviews`: pengguna, tipe (`weekly`, `monthly`, atau `yearly`), tanggal awal periode, isi Markdown, fokus berikutnya, waktu selesai, waktu dibuat, dan waktu diperbarui. Satu baris per pengguna, tipe, dan tanggal awal periode.

**Manifesting**
- `affirmations`, `vision_items`, `wishlist_items` (dengan tautan opsional ke goal sebagai hadiah, atau ke goal hasil kenaikan).

**Penghubung**
- `links`: tipe dan id asal, tipe dan id tujuan. Validasi relasi dilakukan di kode Go karena tidak bisa memakai foreign key biasa.
- `timeline_events`: waktu, tipe, sumber, entitas terkait, payload JSONB. Hanya ditambah, tidak pernah diubah.

**Integrasi dan AI**
- `github_repos`: nama, bahasa, terakhir di-push, penanda kandidat portofolio, dan pilihan tampil di Jejak. Jumlah commit per repo dan hari serta waktu ngoding per hari disimpan di tabel sendiri. Lihat ADR 0023.
- `obsidian_settings`: repo, folder, dan bagian yang dikirim. File yang berubah dikenali dari hash Git di repo, jadi tidak perlu tabel pemetaan. Lihat ADR 0025.
- `ai_tokens` dan `ai_token_areas`: token MCP (disimpan dalam bentuk hash), masa berlaku, serta izin per jenis dan per area.
- `ai_proposals`: usulan dari AI yang menunggu konfirmasi.
- `ai_activity`: catatan setiap panggilan AI dan hasilnya, disimpan 90 hari. Ini menggantikan rencana `audit_logs`. Lihat ADR 0022.

---

## 9. Integrasi (semuanya gratis)

| Integrasi | Fase | Kegunaan |
| --- | --- | --- |
| Google Calendar | 2 | Tugas terjadwal jadi event dengan pengingat |
| Bot Telegram | 2 | Tangkap cepat ke Inbox, rangkuman pagi dan mingguan |
| Web Push | 2 | Notifikasi dari PWA |
| GitHub | 3 | Daftar repo, commit ke Timeline, kandidat portofolio |
| WakaTime | 3 | Waktu ngoding per project |
| Google Drive | 3 | Bukti pencapaian, tautan CV |
| LinkedIn (Share on LinkedIn) | 3 | Posting pencapaian |
| Obsidian (lewat repo GitHub private) | 3 | Export catatan ke vault |
| Google Contacts | 4 | Pengingat ulang tahun |
| iCal kampus | 4 | Jadwal kuliah dan deadline, jika tersedia |
| Import CSV keuangan | 4 | Catatan keuangan tanpa login ke bank |
| Notion | 4 | Export dan import sekali jalan |

**Yang dicoret**
- **Strava**: developer baru sekarang wajib berlangganan, dan data API-nya dilarang dipakai untuk AI. Gantinya input manual atau import GPX.
- **WhatsApp**: WhatsApp Business API berpotensi berbayar. Telegram dipakai sebagai gantinya.
- **Email rangkuman**: diganti pesan Telegram.
- **Membaca atau mengubah profil LinkedIn**: butuh persetujuan Partner Program. Cukup posting.

---

## 10. AI lewat MCP

- Server MCP ditulis di Go, menjadi bagian dari backend yang sama.
- AI yang dipakai adalah langganan yang sudah dimiliki pengguna (Claude, Codex, dan lainnya), jadi tidak ada biaya API tambahan.
- **Tools baca**: `cari_catatan`, `ringkas_periode`, `progres_goal`, `timeline`.
- **Tools tulis (usulan)**: `usul_tugas`, `usul_catatan`, `usul_pencapaian`. Semua masuk ke `ai_proposals` dan menunggu konfirmasi.
- **Pengaman**: token pribadi yang bisa dicabut, izin per area (Keuangan dan mood tertutup secara default), dan log aktivitas AI yang bisa di-undo.
- Data sensitif tidak dikirim ke layanan AI dengan kuota gratis yang memakai data untuk pelatihan.

---

## 11. Deploy (gratis)

| Bagian | Layanan |
| --- | --- |
| Development | Docker Compose di laptop |
| Frontend | Cloudflare Pages, yang juga meneruskan `/api` ke backend |
| Backend | Railway (paket gratis, Docker) |
| Database | Neon (PostgreSQL 19, Singapore) |
| Deploy | GitHub Actions, setelah CI lulus di `main` |
| Pemicu job | cron-job.org |
| Jangka panjang (opsional) | Oracle Cloud Always Free atau VPS |

Karena semuanya dibungkus Docker, pindah penyedia cukup dengan deploy ulang. Koyeb tidak dipakai karena tidak lagi punya paket gratis. Tidak ada kartu pembayaran di layanan mana pun. Langkahnya ada di `docs/deploy.md`, alasannya di ADR 0026.

---

## 12. Keamanan, Backup, dan Hal Non-fungsional

- **Token integrasi** dienkripsi di database. Kunci enkripsi disimpan di environment variable.
- **Sesi** memakai cookie HttpOnly, dan logout bisa mencabut semua sesi.
- **Backup harian**: `pg_dump` terenkripsi ke repo GitHub private atau Google Drive, ditambah export Markdown ke vault Obsidian.
- **Offline ringan**: halaman Hari ini tetap bisa dibuka dari cache, dan isian Inbox serta check-in disimpan dulu lalu dikirim saat online.
- **Pencarian**: full-text search bawaan PostgreSQL.
- **Notifikasi**: jam tenang, jam check-in bisa diatur, saluran bisa dipilih.
- **Multi-user (nanti)**: hapus akun beserta datanya, export data per pengguna, dan kebijakan privasi sederhana.

---

## 13. Cara Kerja Pengembangan

- Dikerjakan dengan vibe coding lewat T3 Code memakai dua agent: Claude Code dan Codex. Antigravity tidak dipakai, karena dengan plan Plus hanya bisa memakai satu model.
- Keputusan arsitektur dipegang pengguna. Setiap fitur selesai, agent menjelaskan alurnya.
- Logika inti wajib punya test, terutama perhitungan progres, tugas berulang, dan batas hari jam 03.00.
- Catatan keputusan arsitektur (ADR) ditulis di `docs/adr/`.
- Aturan kerja dua agent (pembagian tugas, worktree, dan review silang) ditulis di `AGENTS.md`.

---

## 14. Belum Diputuskan atau Menyusul

- Alur onboarding pertama kali.
- Target performa.
- Daftar ide parkir (diisi sambil implementasi).
- Bobot milestone yang berbeda.
- Sinkron dua arah Google Calendar.

---

## 15. Log Keputusan

| Tanggal | Keputusan |
| --- | --- |
| 2026-12-19 | Nama aplikasi: Viastra. |
| 2026-12-19 | Stack: Go + PostgreSQL + Svelte 5 PWA. Rust dan Convex tidak dipakai. |
| 2026-12-19 | Semua layanan harus gratis. |
| 2026-12-19 | AI lewat MCP dengan langganan yang sudah ada. |
| 2026-12-19 | Batas hari jam 03.00, dua bahasa, maksimal 3 fokus harian. |
| 2026-12-19 | Patokan selesai semua fase: 15 Januari 2027. Fase 1 wajib selesai 31 Desember 2026. |
| 2026-12-19 | Agent yang dipakai hanya Claude Code dan Codex. Antigravity tidak dipakai (plan Plus hanya satu model). File instruksi agent cukup AGENTS.md dan CLAUDE.md. |
| 2026-12-19 | goose dan Paraglide resmi dipakai. PostgreSQL memakai versi 19, yang juga didukung Neon. Port lokal: 5434 untuk database, 8081 untuk backend. |
| 2026-12-19 | Frontend dan API memakai satu alamat, dengan API di bawah `/api`. Login Google memakai sesi di database selama 30 hari dan dibatasi lewat `ALLOWED_EMAILS`. Lihat ADR 0003. |
| 2026-12-20 | Claude Code dan Codex boleh berbagi tugas dengan worktree terpisah, dan saling me-review kode. Plugin superpowers tidak dipakai, hanya dua kebiasaannya yang diambil: test lebih dulu untuk logika inti, dan review sebelum merge. |
| 2026-12-20 | Tujuh area bawaan dibuat saat daftar area pertama kali dibuka, memakai bahasa pengguna. "Organisasi" memakai nama umum. Area tidak bisa diarsipkan selama masih punya goal aktif atau ditunda (dipasang bersama modul goal). |
| 2026-12-20 | Status goal: aktif, ditunda, selesai, dibatalkan. Pengguna sendiri yang menandai goal selesai, dan aplikasi hanya menawarkan saat progresnya 100%. |
| 2026-12-20 | Agent tambahan memakai model termurah yang cukup untuk tugasnya. Rinciannya di `AGENTS.md`. |
| 2026-12-20 | Tujuh skill desain dari `emilkowalski/skills` disimpan di repo supaya semua agent memakainya. `DESIGN.md` menjadi penentu kalau sarannya bertentangan. |
| 2026-12-20 | Perhitungan RRULE dibuat sendiri di `internal/recurrence`, tanpa library. Lihat ADR 0002. |
| 2026-12-20 | Progres goal otomatis adalah rata-rata milestone yang tidak diarsipkan, dibulatkan ke bawah. Goal tanpa milestone belum punya persentase. Lihat ADR 0004. |
| 2026-12-20 | Aturan tugas: perubahan jadwal berulang berlaku mulai hari ini dan riwayat lama tetap tersimpan. Fokus hanya bisa diatur untuk hari ini dan besok. Tugas berulang yang terlewat tidak dihitung terlambat. Area boleh diarsipkan walaupun masih punya tugas. |
| 2026-12-20 | Timeline menyimpan peristiwa lewat modul pemilik datanya dan hanya menampilkan status terakhir. Rinciannya di ADR 0005. |
| 2026-12-20 | Impor goal punya mode pratinjau, dibatasi 500 goal dan milestone per file, dan tidak mengubah goal yang sudah ada. Goal bertipe `target` disimpan sebagai `manual` sampai Fase 2. |
| 2026-12-21 | Offline untuk data (halaman Hari ini dari cache, Inbox dan check-in disimpan dulu lalu dikirim saat online) ditunda sampai tampilan Hari ini jadi. Fase 1 cukup kerangka aplikasi yang bisa dibuka tanpa internet. |
| 2026-12-22 | Goal bertipe `target` memakai jumlah entri aktif dan menyimpan riwayat saat tipe berubah. Impor Markdown membuat goal target langsung. Lihat ADR 0004. |
| 2026-12-22 | Review mingguan dan bulanan mengikuti batas hari pengguna. Ringkasan dihitung saat dibaca, dan fokus berlaku dari review periode tepat sebelumnya. Lihat ADR 0006. |
| 2026-12-22 | Pengguna bisa mengubah zona waktu dan bahasa. Pengaturan notifikasi bawaan: jam tenang 22.00 sampai 06.00, check-in 21.00, rangkuman pagi 06.30, Telegram dan Web Push mati. Pengiriman notifikasi belum dibuat. Lihat ADR 0008. |
| 2026-12-22 | Skor konsistensi adalah kemunculan tugas berulang yang selesai dibagi yang terjadwal, bawaannya 7 hari terakhir. Yang dilewati tidak dihitung, dan hari ini baru dihitung setelah selesai. Skor dihitung saat dibaca dan ikut tampil di review. Lihat ADR 0007. |
| 2026-12-23 | Pencarian semua data lewat `GET /api/search`. Setiap modul mencari di tabelnya sendiri, kata terakhir cocok sebagai awalan, dan data yang diarsipkan tidak ikut. Vektor pencarian disimpan di log harian, tugas, dan review seperti pada catatan, dengan indeks GIN di log harian. Lihat ADR 0009. |
| 2026-12-23 | Pengguna bisa mengunduh semua datanya sebagai satu zip berisi data.json (salinan lengkap) dan folder Markdown untuk Obsidian. Setiap modul mengekspor datanya sendiri dalam satu snapshot, dan test menjaga supaya tabel baru tidak terlewat. Dikerjakan lebih awal dari Fase 4. Impornya menyusul, lihat ADR 0015. Lihat ADR 0010. |
| 2026-12-23 | Pencapaian otomatis ditarik saat goal atau milestone dibuka kembali, lalu kembali dengan isian pengguna saat diselesaikan lagi. Judul, area, dan tanggalnya mengikuti goal sampai diubah pengguna. Bukti berupa tautan dulu, berkas menyusul lewat Google Drive. Lihat ADR 0011. |
| 2026-12-23 | Review tahunan dikerjakan lebih awal dari Fase 4. Periodenya 1 Januari sampai 31 Desember, berisi semua goal tahun itu, goal tahun berikutnya, dan rangkuman per bulan yang dihitung saat dibaca. Goal yang diarsipkan hanya dihitung jumlahnya. Lihat ADR 0006. |
| 2026-12-23 | Afirmasi harian adalah yang paling lama tidak tampil, sehingga semuanya mendapat giliran. Hadiah wishlist terkunci mengikuti status goal, termasuk saat goal dibatalkan. Item wishlist bisa dinaikkan jadi goal satu kali. Inbox bisa dipilah menjadi pencapaian dan wishlist. Lihat ADR 0012. |
| 2026-12-23 | Catatan, log harian, dan review bisa menautkan data lain dengan tipe dan ID, misalnya `[[goal:<id>\|teks]]`, jadi mengganti judul tidak memutusnya. Tabel `links` adalah indeks yang diperbarui bersama teksnya. Tautan ke data yang tidak dikenal disimpan tanpa error dan tidak ditampilkan. Yang diarsipkan tampil dengan penanda. Lihat ADR 0013. |
| 2026-12-23 | Token integrasi disimpan terenkripsi (AES-256-GCM) di tabel `integrations`, dengan kunci di environment variable yang bisa diganti. Memutus sambungan menghapus tokennya, dan tabel ini tidak ikut ekspor. Job berkala dipicu lewat `POST /api/internal/jobs/run` yang dilindungi token. Job pertamanya membersihkan sesi kedaluwarsa dan memindahkan token ke kunci baru. Lihat ADR 0014. |
| 2026-12-23 | Backup database lewat `backup.ps1`: `pg_dump` dienkripsi dengan passphrase (format age), diperiksa setiap selesai, dan 14 terakhir disimpan di `backups/` di laptop. Pemulihan hanya ke database baru atau kosong. Pengiriman ke luar laptop belum dibuat. Lihat ADR 0016. |
| 2026-12-23 | Review mingguan, bulanan, dan tahunan memuat wishlist yang terwujud di periodenya. Yang diarsipkan atau dibatalkan terwujudnya tidak dihitung. Lihat ADR 0006 dan 0012. |
| 2026-12-23 | Pencarian dan cuplikan hanya membaca teks tautan, bukan tipe dan ID-nya, dan teks itu selalu dicari sebagai kata tersendiri. Fungsi database `strip_link_markers` dipakai untuk vektor, cuplikan, dan ringkasan catatan. Lihat ADR 0013. |
| 2026-12-23 | Hasil ekspor bisa dipulihkan ke akun yang masih kosong lewat `POST /api/import`, dengan pratinjau sebagai bawaan. Semua ID diganti dan rujukannya ikut disesuaikan. Setiap modul memeriksa dan menulis tabelnya sendiri dalam satu transaksi, dan test menjaga supaya tabel yang diekspor selalu bisa diimpor. Dibatasi 100.000 tautan per file, karena tabel tautan memakan disk beberapa kali ukuran teksnya, juga saat pratinjau. Lihat ADR 0015. |
| 2026-12-23 | Isi rangkuman pagi dan mingguan disusun modul `summaries` sebagai teks polos dua bahasa, dengan pratinjau di `GET /api/summaries/morning` dan `/api/summaries/weekly`. Membacanya tidak mengubah data, dan pengirimannya belum dibuat. Rangkuman mingguan untuk minggu yang sudah selesai, jadi baru bisa dikirim Senin mulai pukul 03.00. Lihat ADR 0017. |
| 2026-12-23 | Perubahan di satu perangkat memberi tahu perangkat lain lewat `GET /api/events` (SSE). Pesannya hanya "ada yang berubah", tanpa isi data, dan setiap sambungan diawali pesan itu supaya tidak ada yang terlewat. Penerbitnya dipasang di `RequireUser`, sesi diperiksa sebelum setiap pesan, dan hub-nya di memori karena servernya satu. Lihat ADR 0018. |
| 2026-12-23 | API didokumentasikan di `docs/api/openapi.yaml` (OpenAPI 3.1, ditulis tangan). Test mencocokkannya dengan rute dan jawaban server yang sebenarnya, jadi endpoint baru yang belum ditulis membuat CI gagal. Lihat ADR 0019. |
| 2026-12-23 | Notifikasi dikirim lewat Web Push dengan pustaka standar Go: pengingat check-in, rangkuman pagi, dan rangkuman mingguan setiap Senin. Perangkat terikat ke sesi login dan berhenti menerima saat sesinya berakhir. Setiap jenis dikirim paling banyak sekali per hari, paling lambat 3 jam, dan tidak pernah di jam tenang. Kalau tidak pasti sudah sampai, notifikasinya tidak diulang. Cron disarankan setiap 30 menit supaya Neon tetap bisa tidur. Halaman pengaturannya belum dibuat. Lihat ADR 0020. |
| 2026-12-25 | Arah desain ditulis di `DESIGN.md`: kertas abu, tinta hitam, sedikit warna yang punya arti, dan HP lebih dulu. Tema terang dikerjakan dulu. Contohnya ada di `docs/design/`. |
| 2026-12-25 | Aplikasi akan punya halaman Kalender sendiri dengan tampilan Bulan, Pekan, Hari, dan Agenda. Rencana backend-nya (kegiatan berjam, jam pada tugas, dan memindahkan satu tanggal tugas berulang) dibahas dulu sebelum dibuat. Sinkron Google Calendar tetap di Fase 2. |
| 2026-12-26 | Review dan Pencapaian menjadi tab di Jejak. Visi (wishlist, vision board, dan afirmasi) menjadi tab di Goal, supaya menu tidak bertambah. |
| 2026-12-26 | Aturan Kalender disetujui: kegiatan punya jam, jadwal tugas terpisah dari tenggatnya, dan memindahkan satu kemunculan tugas berulang tidak mengubah yang lain. Memindahkan ke hari yang sudah punya kemunculan tugas yang sama ditolak dulu. |
| 2026-12-26 | Sinkron Obsidian satu arah, dari Viastra ke vault. Perubahan di Obsidian tidak dibaca kembali. |
| 2026-12-26 | Hari ini punya kartu jadwal berisi kegiatan dan tugas yang sudah diberi jam. Tugas yang direncanakan untuk hari itu ikut di daftar tugas, dan yang dipindah menyebut hari asalnya. Kalau jadwalnya lebih banyak dari yang muat, yang sudah lewat disembunyikan lebih dulu. |
| 2026-12-26 | Catatan dari Notion dipindahkan lewat file ekspornya, bukan lewat API. ID halamannya disimpan di frontmatter, jadi file yang sama bisa diimpor lagi tanpa menggandakan atau menimpa. Gambar dan berkas belum ikut. Lihat ADR 0024. |
| 2026-12-26 | AI lewat MCP hanya bisa membaca bagian yang dibuka pengguna dan mengusulkan tugas, catatan, atau pencapaian. Semua izin tertutup dari awal, token berlaku paling lama 90 hari, dan item yang menaut ke hal tertutup ikut disembunyikan. Kalender belum dibuka untuk AI. Lihat ADR 0022. |
| 2026-12-26 | GitHub dan WakaTime disambungkan dengan token yang ditempel pengguna. Repo private dan fork tidak tampil di Jejak sampai dinyalakan. Angka harian yang berubah ditulis sebagai kejadian baru, dan yang terakhir yang ditampilkan. Lihat ADR 0023. |
| 2026-12-26 | Kiriman ke Obsidian masuk ke satu folder di repo GitHub yang wajib private. Bagiannya dipilih pengguna dan mood terpisah. Isi yang sudah terkirim tetap ada di riwayat Git. Lihat ADR 0025. |
| 2026-12-26 | Ada tema gelap. Pilihannya mengikuti perangkat, terang, atau gelap, dan disimpan per perangkat, bukan di akun, karena HP dan laptop dipakai di tempat yang cahayanya berbeda. |
| 2026-12-26 | Backend di Render, bukan Koyeb yang tidak lagi punya paket gratis. Frontend di `viastra.pages.dev` dan database di Neon. GitHub Actions menjalankan migration lalu deploy setelah CI lulus, dan cron-job.org memanggil Render langsung. Lihat ADR 0026. |
| 2026-12-26 | Database di Neon di-backup dari laptop dengan `.\backup.ps1 -Source neon`. Kodenya hanya bisa membaca Neon, dan setiap backup dicoba dipulihkan di laptop sebelum disimpan. Lihat ADR 0016. |
| 2026-12-26 | Backend pindah ke Railway sebelum sempat jalan, karena Render ternyata meminta kartu pembayaran saat layanan gratis dibuat. Bagian lain tidak berubah. Lihat ADR 0026. |
