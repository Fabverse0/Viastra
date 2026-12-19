# ADR 0001: Pilihan Stack

- **Status**: Diterima
- **Tanggal**: 2026-12-19

## Konteks

Viastra dikerjakan satu developer dengan bantuan agent AI, dan dipakai setiap hari dalam jangka panjang. Ada empat batasan yang memengaruhi pilihan stack:

- Semua layanan harus gratis, sehingga spesifikasi hosting kecil.
- Project ini menjadi portofolio backend.
- Kodenya harus mudah dipahami, termasuk yang ditulis agent.
- Nanti akan ada bot Telegram, server MCP, dan mungkin aplikasi mobile native.

## Keputusan

| Bagian | Pilihan | Alasan |
| --- | --- | --- |
| Backend | Go | Hemat memori untuk hosting gratis, banyak dipakai di lowongan backend Indonesia, dan sintaksnya sederhana |
| Database | PostgreSQL | Punya full-text search bawaan untuk pencarian dan JSONB untuk payload timeline, serta bisa di-host gratis di Neon |
| Akses database | pgx dan sqlc | SQL ditulis sendiri, kode Go-nya dihasilkan |
| Frontend | Svelte 5 dan SvelteKit SPA | Bundle kecil dan cepat dibuka di HP |
| Arsitektur | Modular monolith | Lebih mudah dirawat satu developer, dan masih bisa dipecah nanti |

Backend dan frontend dipisah supaya bot, MCP, dan aplikasi mobile bisa memakai backend yang sama.

## Alternatif yang tidak dipilih

- **Microservices**: terlalu banyak yang harus dirawat untuk satu developer.
- **Rust dan Convex**: sudah dipertimbangkan dan tidak dipakai, sesuai Log Keputusan di `PLAN.md`.

## Konsekuensi

- Batas antar modul harus dijaga sendiri. Satu modul tidak boleh langsung mengakses tabel milik modul lain.
- Ada dua bahasa pemrograman yang dirawat, yaitu Go dan TypeScript.
- Setiap perubahan query perlu menjalankan `sqlc generate`.
- Frontend tidak memakai server-side rendering. Ini bisa diterima karena aplikasinya dipakai setelah login dan tidak perlu muncul di mesin pencari.
