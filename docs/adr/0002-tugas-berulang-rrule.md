# ADR 0002: Tugas Berulang Disimpan sebagai RRULE

- **Status**: Diterima
- **Tanggal**: 2026-12-19

## Konteks

Viastra mendukung tugas berulang, misalnya "olahraga setiap Senin dan Kamis". Cara yang umum adalah menjalankan cron yang membuat baris tugas baru setiap hari. Cara itu kurang cocok di sini, karena server di hosting gratis bisa tidur saat sepi dan cron-nya ikut terlewat.

## Keputusan

Pengulangan disimpan sebagai aturan RRULE, format standar dari iCalendar (RFC 5545), di tabel `tasks`. Contohnya:

```
FREQ=WEEKLY;BYDAY=MO,TH
```

Kemunculannya dihitung saat dibutuhkan, misalnya saat halaman Hari ini dibuka. Tabel `task_occurrences` hanya menyimpan kemunculan yang dicentang atau dilewati.

## Alternatif yang tidak dipilih

- **Cron membuat baris setiap hari**: bergantung pada server yang selalu hidup.
- **Membuat semua kemunculan di awal**: tugas tanpa tanggal akhir tidak punya batas, dan setiap perubahan aturan harus memperbarui banyak baris.

## Konsekuensi

- Tugas berulang tetap muncul walaupun server sempat tidur.
- Database tidak terisi baris yang belum disentuh pengguna.
- RRULE juga dipakai Google Calendar, jadi memudahkan sinkronisasi di Fase 2.
- Daftar tugas harian harus menggabungkan hasil hitungan RRULE dengan isi `task_occurrences`.
- Perhitungannya harus memakai zona waktu pengguna dan batas hari jam 03.00, sehingga wajib punya test.

## Diputuskan saat implementasi

- Library RRULE untuk Go.
- Perlakuan terhadap riwayat saat aturan tugas diubah.
