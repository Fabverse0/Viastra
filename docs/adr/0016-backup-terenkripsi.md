# ADR 0016: Backup Terenkripsi

- **Status**: Diterima
- **Tanggal**: 2026-12-23

## Konteks

PLAN bagian 12 meminta backup harian berupa `pg_dump` terenkripsi. Laptop pengguna tidak punya program PostgreSQL, repo ini publik, dan backup berisi seluruh isi hidup pengguna. Backup yang diam-diam rusak sama buruknya dengan tidak punya backup. Tahap ini baru menyimpan ke folder di laptop. Ekspor zip (ADR 0010) tidak menggantikannya, karena belum ada impor untuk `data.json`.

## Keputusan

1. **Perintah terpisah, bukan bagian dari server.** `backend/cmd/backup` punya `create`, `check`, dan `restore`, dibungkus `backup.ps1` di root. Perintahnya membaca environment variable, lalu `.env` project, seperti `air`. Nilai di `.env` yang bisa dibaca dua cara (ada komentar di akhir baris, atau kutip tidak ditutup) ditolak. Server tidak membaca variabel backup.
2. **Program PostgreSQL dijalankan di dalam container.** ID container `postgres` dicari lewat `docker compose ps`, lalu `pg_dump`, `pg_restore`, dan `psql` dijalankan dengan `docker exec`. Versinya pasti cocok dengan server. Sambungannya lewat socket lokal yang dipercaya image resmi, jadi password database tidak pernah dipakai. Pesan error `docker compose` tidak diteruskan, karena bisa mengutip baris `.env` berisi rahasia.
3. **Format `age` dengan passphrase.** Isinya `pg_dump` format custom. File bisa dibuka dengan program `age` biasa tanpa Viastra. Passphrase minimal 16 karakter. Biaya scrypt 2^18, bawaan `age`, dan file yang meminta lebih ditolak supaya tidak memakan memori bergiga-giga.
4. **Data dialirkan dan tidak pernah ada di disk tanpa enkripsi.** File ditulis dengan akhiran `.partial`, disinkronkan ke disk, diperiksa, baru diganti namanya.
5. **Setiap backup langsung diperiksa.** Didekripsi sampai byte terakhir, daftar isinya harus memuat tabel migration Viastra, dan seluruh arsip diubah menjadi SQL ke `/dev/null`. Daftar isi saja tidak cukup, karena ia ada di awal file dan tetap terbaca walaupun datanya terpotong. Kalau database sumbernya belum punya pengguna, backupnya disimpan tetapi tidak ada yang dihapus, supaya database yang baru dibuat ulang tidak menggeser yang berisi.
6. **Retensi berdasarkan jumlah**, bawaannya 14 dan minimal 2. Setelah yang baru lolos, yang dihapus hanya file berpola nama buatan perintah ini yang lebih lama daripada backup yang baru dibuat proses itu. File yang lebih baru tidak disentuh dan tidak dihitung. Karena itu backup yang jalan bersamaan tidak bisa saling menghapus sampai habis, dan file bertanggal masa depan tidak menggeser yang sehat. Kalau lebih dari `BACKUP_KEEP` backup jalan bersamaan, yang tertua di antaranya bisa dihapus oleh yang lain walaupun baru dilaporkan berhasil.
7. **Pemulihan tidak pernah menimpa.** Tujuannya disebut eksplisit, bukan database bawaan PostgreSQL, dan harus baru atau belum punya tabel, view, atau sequence. Isinya masuk dalam satu transaksi, dan database yang dibuat untuk pemulihan yang gagal dihapus lagi. Tidak ada opsi paksa.
8. **Database sumber diambil dari `DATABASE_URL`**, dan hanya diterima kalau menunjuk ke database Compose di laptop. Setelah pindah ke hasil pemulihan, backup otomatis mengikuti database yang dipakai aplikasi.
9. **Folder di dalam project harus dipastikan diabaikan git.** Kalau git bilang tidak, atau tidak bisa menjawab, backup ditolak. `DATABASE_URL` juga ditolak kalau parameternya bisa mengganti host, port, database, atau user.

## Alternatif yang tidak dipilih

- **Format enkripsi sendiri** membuat backup hanya bisa dibuka oleh kode ini.
- **Kunci publik `age`** tidak butuh rahasia saat backup, tetapi file kuncinya harus disimpan dan dipindahkan sendiri. Passphrase di password manager lebih sulit hilang untuk satu pengguna.
- **`docker compose exec -T`** setara, tetapi test tidak bisa menjalankannya tanpa proyek Compose yang menyala. Dengan `docker exec`, test dan produksi memakai jalur yang sama.
- **Menulis dump dulu, baru dienkripsi** meninggalkan salinan polos kalau prosesnya mati.
- **Kunci file supaya hanya satu backup jalan** butuh kode khusus per sistem operasi. Nama file yang unik ditambah aturan retensi di poin 6 sudah mencegah backup bersamaan menghabisi satu sama lain.

## Konsekuensi

- Passphrase yang hilang berarti semua backup hilang.
- Backup masih di laptop yang sama dengan datanya. Pengiriman ke GitHub atau Google Drive belum dibuat.
- Yang di-backup hanya satu database. Role dan pengaturan server tidak ikut, dan pemulihan memberi kepemilikan ke user database yang sekarang.
- Kalau data terhapus tanpa disadari, backup yang masih memuatnya akan tergeser setelah 14 backup berikutnya.
- Perintah ini butuh Go dan Docker di laptop.
