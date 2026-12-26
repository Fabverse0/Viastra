# ADR 0005: Timeline Menyimpan Peristiwa Aktivitas

- **Status**: Diterima
- **Tanggal**: 2026-12-20

## Konteks

Timeline menjawab pertanyaan "kemarin aku ngapain aja?" dengan menyatukan tugas yang selesai, milestone dan goal yang selesai, catatan dan pencapaian manual yang dibuat, wishlist yang terpenuhi, serta mood. Integrasi seperti GitHub dan WakaTime nantinya menulis ke tabel yang sama.

## Keputusan

1. **Modul pemilik menulis peristiwa bersama perubahan datanya.** Tugas, goal, catatan, log harian, pencapaian, dan wishlist memanggil `timeline.Append` dengan transaksi yang sama. Kegagalan salah satu penulisan membatalkan keduanya. Catatan hasil pemilahan inbox mengikuti jalur pembuatan catatan yang sama. Pencapaian otomatis tidak menulis peristiwa, karena goal atau milestone asalnya sudah tercatat (ADR 0011).
2. **Peristiwa menyimpan ringkasan.** Payload berisi judul atau nilai mood. Isi catatan, detail tugas, tag mood, teks log, jurnal syukur, deskripsi dan bukti pencapaian, serta deskripsi, tautan, dan harga wishlist tetap berada di modul pemilik. Trigger menjaga baris yang sudah ditulis. Penghapusan akun menghapus peristiwa miliknya lewat foreign key.
3. **Status yang bisa dibalik mengikuti peristiwa terakhir.** Pencarian memakai tipe entitas, ID, dan tanggal entitas jika ada. Peristiwa pembukaan kembali, pengosongan mood, dan pembatalan wishlist yang terpenuhi menyembunyikan status lama meski terjadi di luar rentang tanggal yang sedang dibaca. Peristiwa pembuatan catatan dan pencapaian tidak punya pasangan pembatal, jadi tetap tampil setelah datanya diarsipkan.
4. **Waktu aksi menentukan hari aktivitas.** Batas hari adalah pukul 03.00 pada zona waktu pengguna saat membaca. Penyelesaian tugas berulang muncul pada hari saat pengguna mencentangnya. Tanggal kemunculan tetap tersedia di `entityDate`. Pencapaian manual muncul pada hari saat dicatat, dan `entityDate` berisi tanggal tercapainya.
5. **Urutan tulis memecahkan timestamp yang sama.** PostgreSQL mencatat waktu aksi dan nomor urut internal. Nomor urut menentukan peristiwa terakhir untuk entitas yang sama dan memecahkan seri pada pengurutan kronologis. Cursor memakai timestamp dan UUID peristiwa. Query mencari nomor urut hanya di dalam akun pengguna yang meminta halaman.
6. **ID goal untuk peristiwa milestone dicari saat membaca.** Halaman goal butuh ID goal supaya peristiwa milestone bisa diklik, tapi baris di `timeline_events` tidak boleh diubah. Jadi timeline memanggil `goals.MilestoneGoals` sekali per halaman, hanya kalau ada peristiwa milestone, dan menyaringnya per pengguna. Fungsinya dipasang di `main.go`, karena modul goal sudah mengimpor modul timeline (kalau sebaliknya jadi impor melingkar). Milestone tidak bisa pindah goal, jadi hasilnya sama kapan pun dibaca.
7. **Angka harian yang masih berubah** (commit dan waktu ngoding, ADR 0023) mengikuti aturan nomor 3: setiap perubahan menjadi peristiwa baru dan yang terakhir tampil. Penulisnya memakai `timeline.AppendDays`, yang tidak menulis apa pun kalau peristiwa terakhirnya sudah sama. Berbeda dari nomor 4, waktunya adalah saat kegiatannya terjadi, bukan saat dicatat.

## Alternatif yang tidak dipilih

- **Menggabungkan tabel antarmodul saat membaca** membuat timeline bergantung pada skema setiap modul dan pada nilai terkini dari entitas.
- **Menulis peristiwa setelah commit perubahan** memungkinkan aktivitas hilang ketika penulisan kedua gagal.

## Konsekuensi

- Penulisan baru mulai tercatat setelah migration dan aplikasi yang memanggil `timeline.Append` dipasang. Data lama dapat dibaca lewat API modul asalnya.
- Perubahan judul selanjutnya, begitu juga perubahan tanggal pencapaian, tidak mengubah peristiwa yang sudah tercatat.
- Integrasi baru perlu menambahkan nilai sumber yang diterima sebelum dapat mengisi tabel. Sejauh ini ada `app`, `github`, dan `wakatime`.
