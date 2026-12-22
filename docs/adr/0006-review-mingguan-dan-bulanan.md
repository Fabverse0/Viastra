# ADR 0006: Review Mingguan dan Bulanan

- **Status**: Diterima
- **Tanggal**: 2026-12-22

## Keputusan

1. **Satu review per pengguna dan periode.** Minggu dimulai Senin. Bulan dimulai tanggal 1. Keduanya mengikuti batas hari pukul 03.00 waktu lokal pengguna. Tanggal pada URL memilih periode yang memuat tanggal tersebut. Pengguna bisa menyelesaikan review saat periodenya masih berjalan.
2. **Review menyimpan isian pengguna.** Membaca review atau mengirim perubahan kosong tidak membuat baris. Perubahan hanya menimpa kolom yang dikirim. Status selesai menyimpan waktu pertama kali ditandai selesai sampai pengguna membukanya kembali.
3. **Ringkasan dihitung saat diminta.** Nilai `summary.areas[].goals[].progress` adalah progres terkini, termasuk saat membaca review lama. Aktivitas mengikuti status terakhir di Timeline (ADR 0005), dengan hitungan lengkap dan paling banyak 20 judul terbaru untuk masing-masing daftar goal dan milestone selesai. Mood dirata-ratakan dari hari yang memiliki mood, berdasarkan tanggal log. Skor konsistensi mencakup periode review sampai hari ini (ADR 0007). `summary.achievements` memuat jumlah lengkap dan paling banyak 20 pencapaian terbaru, berdasarkan tanggal tercapainya (ADR 0011). Area aktif tanpa goal terbuka tidak ditampilkan di `summary.areas`.
4. **Fokus berlaku untuk satu periode.** Fokus minggu atau bulan ini berasal dari isian fokus berikutnya pada periode tepat sebelumnya, meski review sebelumnya belum selesai. Jika review sebelumnya kosong atau belum ada, fokus periode ini kosong. `periodStart` pada respons fokus adalah awal periode yang sedang berjalan, bukan awal periode review sumbernya.

## Konsekuensi

- Review lama dapat menampilkan ringkasan berbeda setelah aktivitas dibuka kembali, mood diubah, kemunculan tugas berulang diubah, pencapaian dicatat atau diubah, atau progres goal berubah.
- Modul review membaca area, goal, aktivitas, mood, skor konsistensi, dan pencapaian melalui modul pemilik data. Penulisan review tidak menambah peristiwa Timeline.
- Review tahunan menyusul pada Fase 4.
