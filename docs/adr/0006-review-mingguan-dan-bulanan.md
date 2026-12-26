# ADR 0006: Review Mingguan, Bulanan, dan Tahunan

- **Status**: Diterima
- **Tanggal**: 2026-12-22, ditambah review tahunan 2026-12-23

## Keputusan

1. **Satu review per pengguna dan periode.** Minggu dimulai Senin. Bulan dimulai tanggal 1. Tahun berjalan dari 1 Januari sampai 31 Desember. Semuanya mengikuti batas hari pukul 03.00 waktu lokal pengguna. Tanggal pada URL memilih periode yang memuat tanggal tersebut. Pengguna bisa menyelesaikan review saat periodenya masih berjalan.
2. **Review menyimpan isian pengguna.** Membaca review atau mengirim perubahan kosong tidak membuat baris. Perubahan hanya menimpa kolom yang dikirim. Status selesai menyimpan waktu pertama kali ditandai selesai sampai pengguna membukanya kembali. Perubahan bisa menyertakan `expectedUpdatedAt`, atau `null` kalau review-nya belum tersimpan. Kalau versi yang tersimpan sudah berbeda, perubahannya ditolak dengan `409 stale_edit`, termasuk saat dua perangkat membuat review yang sama bersamaan.
3. **Ringkasan dihitung saat diminta.** Nilai `summary.areas[].goals[].progress` adalah progres terkini, termasuk saat membaca review lama. Aktivitas mengikuti status terakhir di Timeline (ADR 0005), dengan hitungan lengkap dan paling banyak 20 judul terbaru untuk masing-masing daftar goal dan milestone selesai. Mood dirata-ratakan dari hari yang memiliki mood, berdasarkan tanggal log. Skor konsistensi mencakup periode review sampai hari ini (ADR 0007). `summary.achievements` memuat jumlah lengkap dan paling banyak 20 pencapaian terbaru, berdasarkan tanggal tercapainya (ADR 0011). `summary.fulfilledWishes` berbentuk sama untuk item wishlist yang terwujud di periode itu (ADR 0012). Area aktif tanpa goal terbuka tidak ditampilkan di `summary.areas`.
4. **Fokus berlaku untuk satu periode.** Fokus minggu, bulan, atau tahun ini berasal dari isian fokus berikutnya pada periode tepat sebelumnya, meski review sebelumnya belum selesai. Jika review sebelumnya kosong atau belum ada, fokus periode ini kosong. `periodStart` pada respons fokus adalah awal periode yang sedang berjalan, bukan awal periode review sumbernya.
5. **Review tahunan menambah `summary.year`,** dihitung saat diminta seperti ringkasan lainnya. Field ini tidak ada pada review mingguan dan bulanan.
   - `goals` berisi semua goal yang periodenya beririsan dengan tahun itu, apa pun statusnya, dengan hitungan per status.
   - `nextGoals` berisi goal yang mulai di tahun berikutnya, supaya rencana yang sudah disusun terlihat saat menulis review.
   - Goal yang diarsipkan tidak masuk daftar maupun hitungan status, karena di Viastra mengarsipkan berarti menyingkirkan. Jumlahnya ada di `archivedCount`. Pencapaiannya tetap dihitung (ADR 0011).
   - Tiap daftar memuat paling banyak 200 goal, urut dari yang mulai paling awal. `count` tetap menghitung semuanya, jadi daftar yang terpotong terlihat dari `count` yang lebih besar dari isi `items`.
   - `months` berisi bulan yang sudah berjalan, masing-masing dengan rata-rata mood, tugas selesai, jumlah pencapaian, jumlah wishlist terwujud, dan skor konsistensi. Aturannya sama dengan angka untuk seluruh tahun.

## Konsekuensi

- Review lama dapat menampilkan ringkasan berbeda setelah aktivitas dibuka kembali, mood diubah, kemunculan tugas berulang diubah, pencapaian dicatat atau diubah, wishlist ditandai terpenuhi, dibatalkan, atau diarsipkan, atau progres goal berubah.
- Modul review membaca area, goal, aktivitas, mood, skor konsistensi, pencapaian, dan wishlist terwujud melalui modul pemilik data. Penulisan review tidak menambah peristiwa Timeline.
- `summary.areas` pada review tahunan artinya sama dengan review lain, yaitu goal yang masih terbuka sekarang. Gambaran setahun penuh ada di `summary.year`.
- Bulan di `summary.year.months` mengikuti zona waktu pengguna saat review dibuka, sama seperti review bulanan. Setelah pindah ke zona waktu yang lebih barat, bulan yang baru saja dimulai bisa belum muncul, sehingga jumlah semua bulan untuk sementara lebih kecil daripada angka setahun.
- Mengubah tanggal goal bisa memindahkannya keluar atau masuk ke review tahun yang sudah lewat.
