# ADR 0007: Skor Konsistensi

- **Status**: Diterima
- **Tanggal**: 2026-12-22

## Konteks

Viastra memaafkan, bukan menghukum. Konsistensi tampil sebagai "5 dari 6", bukan streak yang kembali ke nol. Skor ini perlu aturan yang jelas untuk kemunculan yang dilewati, hari yang masih berjalan, aturan pengulangan yang berubah, dan tugas yang diarsipkan.

## Keputusan

1. **Skor adalah kemunculan selesai dibagi kemunculan terjadwal.** Hanya tugas berulang yang dihitung. Rentang bawaannya 7 hari terakhir termasuk hari ini, dengan batas hari pukul 03.00 waktu lokal pengguna. Persentase dibulatkan ke bawah.
2. **Kemunculan yang dilewati keluar dari kedua angka.** Tugas harian dengan 5 selesai, 1 dilewati, dan 1 terlewat menghasilkan 5 dari 6.
3. **Hari ini hanya dihitung setelah selesai.** Dengan begitu skor tidak turun di pagi hari. Hari mendatang tidak pernah dihitung.
4. **Tanpa kemunculan terjadwal, skornya `null`,** bukan 0.
5. **Skor cocok dengan tampilan hari.** Kemunculan selesai tetap dihitung setelah aturan diubah atau dihapus, juga sebelum `recurrence_start`. Kemunculan terlewat hanya dihitung kalau aturan yang berlaku sekarang menghasilkan tanggalnya, karena tanggal lain tidak lagi tampil dan tidak bisa diperbaiki pengguna. Baris `open` diperlakukan sama seperti kemunculan yang belum disentuh. Satu tanggal untuk satu tugas dihitung paling banyak satu kali.
6. **Tugas yang diarsipkan dihitung sampai sehari sebelum diarsipkan.** Mulai hari pengarsipan, hanya kemunculan selesai yang dihitung.
7. **Skor dihitung saat diminta dan tidak disimpan.** Modul tugas membaca tugas dan kemunculannya dengan dua query dalam satu snapshot, berapa pun jumlah tugasnya, lalu menghitung di fungsi tanpa akses database. `GET /api/tasks/consistency` menerima `days` dari 1 sampai 366.
8. **Review memakai perhitungan yang sama.** `summary.consistency` mencakup periode review sampai hari ini. Modul review memintanya ke modul tugas dan tidak membaca tabel tugas.

## Alternatif yang tidak dipilih

- **Streak** kembali ke nol karena satu hari yang terlewat.
- **Menyimpan skor harian** membuat angkanya bisa selisih saat pengguna mencentang hari yang sudah lewat.

## Konsekuensi

- Skor periode lama dapat berubah setelah kemunculan dicentang, dilewati, atau dibuka kembali.
- Aturan baru berlaku mulai hari ini, jadi kemunculan yang terlewat sebelum perubahan tidak lagi dihitung. Kalau pengguna ikut mengirim `recurrenceStart` yang lama, hari sejak tanggal itu dihitung dengan aturan baru.
- Tanggal mulai yang diisi mundur membuat hari sejak tanggal itu dihitung terjadwal, walaupun tugasnya baru dibuat.
- Saat tugas dikeluarkan dari arsip, tanggal pengarsipannya hilang. Hari selama tugas berada di arsip ikut dihitung terjadwal selama aturannya mencakup hari itu. Memperbaikinya butuh riwayat pengarsipan.
- Skor memakai tanggal kemunculan, sedangkan `summary.activity.tasksCompleted` memakai waktu pengguna mencentang. Kedua angka itu bisa berbeda.
