# ADR 0011: Pencapaian

- **Status**: Diterima
- **Tanggal**: 2026-12-23

## Konteks

Pencapaian tercatat otomatis saat goal selesai dan saat milestone yang layak dirayakan selesai, atau ditambahkan sendiri. Pengguna melengkapinya dengan deskripsi, bukti, dan penanda CV, portofolio, serta LinkedIn. Isian itu tidak boleh hilang saat goal dibuka kembali lalu diselesaikan lagi.

## Keputusan

1. **Goal melaporkan keadaannya, bukan kejadiannya.** Modul goal memanggil `achievements.Sync` di transaksi yang sama setiap kali goal atau milestone yang berkaitan dengan pencapaian berubah. Fungsi itu menerima keadaan terkini, lalu mencatat atau menarik pencapaiannya. Penyelesaian, pembukaan kembali, perubahan judul, dan perubahan tanda `celebrate` memakai jalur yang sama. Fungsinya disuntikkan di `main.go`, jadi modul goal tidak mengimpor modul pencapaian. Kegagalan mencatat membatalkan perubahan goal.
2. **Satu pencapaian per asal.** Indeks unik pada pengguna, goal, dan milestone menjaganya di database. Pencapaian dari milestone juga menyimpan id goal-nya, supaya tampilan bisa menautkan ke halaman goal. Sumber dan asal tidak bisa diubah lewat API.
3. **Ditarik berbeda dengan diarsipkan.** `withdrawn_at` diisi sistem saat asalnya tidak lagi selesai atau `celebrate` dimatikan. `archived_at` hanya diisi pengguna. Pencapaian yang ditarik tidak muncul di daftar mana pun, tidak bisa dibuka atau diubah lewat API, dan kembali sebagai baris yang sama. Pencapaian yang diarsipkan pengguna tetap diarsipkan setelah asalnya diselesaikan lagi.
4. **Mengarsipkan goal atau milestone tidak menarik pencapaiannya,** karena pencapaiannya tetap terjadi.
5. **Judul, area, dan tanggal mengikuti asalnya sampai diubah pengguna.** Perubahan judul goal dan perpindahan area ikut mengubah pencapaiannya, termasuk area pencapaian milestone. Setelah pengguna mengubah salah satunya di pencapaian, kolom itu tidak lagi mengikuti. Mengirim nilai yang sama tidak dihitung sebagai perubahan.
6. **Tanggalnya adalah hari penyelesaian pada batas hari pengguna.** Menyalakan `celebrate` belakangan tetap memakai hari milestone itu selesai. Tanggal yang belum diubah pengguna dihitung ulang hanya saat pencapaiannya kembali setelah ditarik, jadi mengganti judul atau zona waktu saja tidak menggesernya. Tanggal pencapaian dan tanggal posting LinkedIn tidak boleh setelah hari ini, kecuali tanggal yang memang sudah tersimpan sebelum pengguna pindah zona waktu.
7. **Bukti disimpan sebagai daftar JSON di baris yang sama,** paling banyak 10 tautan berlabel. Hanya `http` dan `https` yang diterima, karena tampilan menjadikannya tautan. Alamat yang memuat nama pengguna atau password ditolak. Berkas menyusul lewat Google Drive.
8. **Area bersifat opsional.** Area baru harus aktif. Pencapaian boleh tetap berada di area yang kemudian diarsipkan.
9. **Hanya pencapaian manual yang menulis ke Timeline,** saat dibuat. Yang otomatis sudah tampil sebagai goal atau milestone selesai. Mengubah atau mengarsipkannya tidak menulis peristiwa (ADR 0005).
10. **Migration mengisi pencapaian dari data lama,** yaitu goal dan milestone layak dirayakan yang sudah selesai, termasuk yang diarsipkan.

## Alternatif yang tidak dipilih

- **Menghitung pencapaian otomatis dari goal saat dibaca** tidak menyediakan tempat untuk deskripsi, bukti, dan penanda.
- **Memakai `archived_at` untuk menarik pencapaian** membuat pilihan pengguna tidak bisa dibedakan dari penarikan oleh sistem.
- **Tabel terpisah untuk bukti** belum diperlukan, karena daftarnya pendek dan selalu dibaca bersama pencapaiannya.

## Konsekuensi

- Pencapaian yang sedang ditarik tetap ada di `data.json` hasil ekspor, tetapi tidak mendapat file Markdown.
- Goal dan milestone baru, termasuk hasil impor, selalu dibuat dalam keadaan belum selesai. Jalur pembuatan yang nanti menerima status selesai harus ikut memanggil `achievements.Sync`.
- Kolom yang sudah diubah pengguna tidak punya cara untuk kembali mengikuti asalnya.
- Pencarian bisa menampilkan goal dan pencapaiannya sekaligus, karena judulnya sama.
- Pengisian data lama menghitung hari dengan mengurangi 3 jam dari waktu lokal. Hasilnya sama dengan `platform/day`, kecuali di sekitar pergantian jam yang memundurkan waktu melewati pukul 03.00.
- Membatalkan migration 00013 menghapus semua pencapaian. Menjalankannya lagi hanya mengembalikan yang otomatis tanpa isian pengguna. Peristiwa Timeline dari pencapaian manual tetap ada, karena tabelnya hanya bisa ditambah.
