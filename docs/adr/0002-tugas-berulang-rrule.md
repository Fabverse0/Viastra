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

Kemunculannya dihitung saat dibutuhkan, misalnya saat halaman Hari ini dibuka. Tabel `task_occurrences` menyimpan kemunculan yang sudah dicentang, dilewati, atau dibuka kembali oleh pengguna. Tanggal kemunculannya tetap tercatat saat aturan pengulangan berubah.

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

- **Perhitungan RRULE dibuat sendiri** di `internal/recurrence` (2026-12-20). `rrule-go` tidak dipakai karena bisa mencari tanpa henti pada aturan yang tidak pernah cocok, menerima jam dan `DTSTART`, dan keliru saat `BYDAY` mencampur hari biasa dengan hari bernomor seperti `FR,-2FR`. Di luar campuran itu, hasil keduanya sama pada perbandingan dengan sekitar 19.000 aturan acak.
- Yang didukung: `DAILY`, `WEEKLY`, `MONTHLY`, dan `YEARLY` dengan `INTERVAL`, `BYDAY`, `BYMONTHDAY`, `BYMONTH`, `COUNT`, dan `UNTIL` berupa tanggal. Minggu dimulai hari Senin.
- Tanggal mulai yang tidak cocok dengan aturannya dilewati dan tidak mengurangi `COUNT`.
- Saat aturan diubah tanpa tanggal mulai baru, hitungan dimulai dari tanggal yang lebih akhir antara hari ini dan tanggal mulai lama. `COUNT` dihitung ulang dari titik mulai itu. Semua kemunculan yang sudah disimpan tetap menjadi riwayat, dan yang berstatus selesai tetap tampil pada tanggal kemunculannya.

## Fokus selesai per hari

`GET /api/focus?from=&to=` menghitung jumlah fokus dan yang selesai untuk tiap hari, dipakai untuk cap tanggal. Tidak ada yang disimpan. Aturan "selesai" sama dengan tampilan hari:

- tugas berulang: kemunculan **pada tanggal fokus itu** berstatus selesai. Yang dilewati tidak dihitung.
- tugas sekali: punya `completed_at`, **kapan pun** diselesaikan. Fokus hari Senin yang baru dicentang hari Jumat membuat Senin mendapat cap belakangan.
- tugas yang diarsipkan tidak dihitung, sama seperti di daftar fokus.

## Belum diputuskan

- Aturan dari Google Calendar yang memakai `WKST` atau `BYSETPOS` masih ditolak. Ditinjau saat sinkronisasi di Fase 2.
