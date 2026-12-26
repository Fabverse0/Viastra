# ADR 0026: Deploy Gratis di Cloudflare Pages, Railway, dan Neon

- **Status**: Diterima
- **Tanggal**: 2026-12-26

## Konteks

Viastra akan dipakai setiap hari, dengan syarat semuanya gratis dan tidak ada kartu pembayaran di layanan mana pun. Rencana awalnya memakai Koyeb untuk backend, tetapi Koyeb tidak lagi punya paket gratis. Penggantinya, Render, meminta kartu saat layanan gratisnya dibuat. Browser harus tetap melihat satu alamat (ADR 0003), dan job berkala dipicu dari luar (ADR 0014).

## Keputusan

### Layanan

| Bagian | Layanan |
| --- | --- |
| Frontend | Cloudflare Pages, project `viastra`, direct upload, branch production `main`, di `https://viastra.pages.dev` |
| Backend | Railway, paket Free dengan Docker dari `backend/` |
| Database | Neon gratis, PostgreSQL 19, Singapore |
| Pemicu job dan pembangun server | cron-job.org, zona waktu Asia/Jakarta |
| Pipeline | GitHub Actions, `.github/workflows/deploy.yml` |

### Satu alamat

1. **Pages Function meneruskan `/api` ke backend.** Alamat backend ada di rahasia `BACKEND_URL` milik Pages. Request dan jawaban diteruskan apa adanya, redirect tidak diikuti, dan tidak ada yang di-cache.
2. **Halaman tunggu dari hosting menjadi `503 server_starting`.** Backend menaruh `X-Request-Id` di setiap jawaban. Error gateway atau halaman HTML tanpa header itu berasal dari hosting di depannya, bukan dari aplikasi.

### Database

3. **Aplikasi memakai alamat pooled, migration memakai alamat direct.** Pooler cocok untuk aplikasi, sedangkan migration butuh satu sesi yang utuh. Workflow menolak alamat pooled untuk migration.

### Pipeline

4. **Deploy jalan setelah CI lulus di `main`, atau dijalankan manual dari `main`.** Deploy otomatis milik Railway dimatikan.
5. **Urutannya: build frontend, migration, deploy backend, tunggu, deploy frontend, cek.** Build yang gagal berhenti sebelum production disentuh. Backend baru dikenali dari `version` di `GET /api/live`, yang berisi commit yang di-build Railway (`RAILWAY_GIT_COMMIT_SHA`).
6. **Commit yang sudah tertinggal dari `main` tidak di-deploy**, supaya menjalankan ulang CI lama tidak menurunkan versi.
7. **Satu deploy pada satu waktu dan tidak dibatalkan di tengah jalan.** Antreannya dipasang di job, bukan di workflow, supaya run yang dilewati tidak menggeser deploy yang menunggu.
8. **Rahasia ada di GitHub environment `production`** yang dibatasi ke branch `main`. Run dari fork tidak pernah sampai ke job deploy. Selama rahasianya belum lengkap, workflow selesai dengan pemberitahuan, bukan gagal.
9. **Token Cloudflare hanya punya izin Account > Cloudflare Pages > Edit.** Railway dipicu dengan project token, yang hanya berlaku untuk satu environment di satu project, bukan untuk seluruh akun.

### Server tidur

10. **Health check Railway memakai `/api/live`, yang tidak menyentuh database.** Alamat yang sama dipanggil terus untuk menjaga server bangun. Kalau memakai `/health`, Neon tidak pernah tidur dan jatah komputasinya habis di tengah bulan. Dengan alasan yang sama, `/health` dan `/api/health` tidak ada di production, dan token sesi serta token AI ditandatangani dengan kunci turunan `GOOGLE_CLIENT_SECRET`. Token palsu jadi ditolak tanpa bertanya ke database. Akibatnya, mengganti client secret mengeluarkan semua perangkat dan mematikan semua token AI.
11. **cron-job.org memanggil alamat Railway langsung**, bukan `viastra.pages.dev`:
    - `POST /api/internal/jobs/run` setiap 30 menit di menit 00 dan 30 (ADR 0020), dari pukul 05.00 sampai 23.30.
    - `GET /api/live` setiap 5 menit dari pukul 05.00 sampai 24.00, supaya server tidak tidur di jam pemakaian.

    Lewat Pages tidak ada untungnya: panggilan tanpa browser tidak butuh satu alamat, setiap panggilan memakan jatah Functions, dan deploy frontend yang rusak akan ikut menghentikan pengingat.

## Alternatif yang tidak dipilih

- **Koyeb**: tidak ada paket gratis lagi.
- **Render**: meminta kartu, walaupun paket yang dipilih gratis.
- **Back4app Containers**: hanya 256 MB memori dan server di Amerika.
- **Hugging Face Spaces**: koneksi keluar ke port 5432 dilaporkan diblokir.
- **Deploy otomatis Railway**: tidak bisa menunggu migration, dan frontend-nya akan berjalan sendiri.
- **Migration saat server menyala**: server gratis sering bangun dari tidur, dan alamat yang dipakai aplikasi adalah alamat pooled.
- **Frontend dan backend di dua alamat**: cookie menjadi cookie pihak ketiga (ADR 0003).
- **GitHub Actions sebagai cron**: jadwalnya sering terlambat.

## Konsekuensi

- Migration harus tetap cocok dengan versi backend sebelumnya, karena server lama masih melayani sampai yang baru siap. Kalau deploy gagal setelah migration, struktur database sudah baru sementara aplikasinya masih lama.
- Mengembalikan versi lewat dashboard tidak mengembalikan database.
- Railway menidurkan layanan 5 sampai 10 menit setelah lalu lintas keluar berhenti, dan permintaan pertama ke server yang tidur bisa dijawab 502. Karena itu job tidak dipanggil antara tengah malam dan pukul 05.00, dan panggilan pertama pukul 05.00 bisa tercatat gagal. Pengingat dan sinkronisasi berhenti di jam itu.
- Jatahnya $5 pemakaian per bulan, menurut Railway cukup untuk 500 MB memori menyala terus. Kalau habis, layanan berhenti sampai bulan berikutnya.
- **Region hanya bisa dipilih selama 30 hari pertama (Trial).** Di paket Free, Railway yang memilih region untuk layanan tanpa volume. Kalau server dipindah jauh dari Neon di Singapore, setiap query jadi lebih lambat. Ini harus dicek setelah Trial berakhir, sekitar akhir Januari 2027.
- `MCP_TRUSTED_PROXIES` dikosongkan, karena alamat proxy di depan server tidak tetap. Batas percobaan MCP jadi berlaku bersama untuk semua pemanggil.
- Menjalankan workflow lagi untuk commit yang sama tidak bisa menunggu versi baru, karena nomornya tidak berubah. Langkah frontend bisa berjalan selagi Railway masih men-deploy ulang.
