# Membaca Viastra di Obsidian

Viastra menulis bagian yang kamu pilih sebagai file Markdown ke repositori GitHub privat, lalu Obsidian menariknya. Arahnya satu: **yang kamu ubah di Obsidian tidak pernah kembali ke Viastra**, dan di dalam folder Viastra akan ditimpa. Rancangannya ada di [ADR 0025](adr/0025-sinkron-obsidian.md).

Nama menu GitHub dan plugin di bawah bisa sedikit berbeda kalau tampilannya sudah berubah. Langkah di perangkat belum dicoba di perangkat sungguhan.

## Yang perlu kamu tahu dulu

- Isi repositori **tidak dienkripsi**. GitHub bisa membacanya, begitu juga siapa pun yang memegang tokenmu.
- Git menyimpan riwayat. Mematikan sebuah bagian, menghapus, atau mengarsipkan data menghilangkan filenya pada sinkron berikutnya, **tetapi versi lamanya tetap ada di riwayat**. Untuk benar-benar menghapusnya, hapus repositorinya.
- Goal dan tugas dari semua area ikut, termasuk keuangan.
- Mood hanya ikut kalau kamu memilihnya. Teks yang kamu tulis sendiri di catatan atau review dikirim apa adanya.
- Butuh job berkala yang berjalan (`JOBS_TOKEN` dan cron) dan `INTEGRATION_ENCRYPTION_KEYS` di server.

## 1. Buat repositori

Di GitHub: **New repository**, pilih **Private**. Boleh kosong. Jangan dipakai untuk hal lain yang penting.

Repositori yang publik ditolak. Kalau suatu hari kamu membuatnya publik, sinkron berhenti, tetapi yang sudah terkirim langsung bisa dibaca orang.

## 2. Buat token untuk Viastra

GitHub: **Settings > Developer settings > Personal access tokens > Fine-grained tokens > Generate new token**.

- **Repository access**: *Only select repositories*, pilih repositori tadi saja.
- **Permissions > Repository**: `Contents: Read and write`. `Metadata: Read` ikut otomatis.
- Beri masa berlaku, dan catat tanggalnya. Kalau habis, sambungkan lagi dengan token baru.

Tempel token ini di Viastra bersama nama repositorinya (`pemilik/nama`), pilih nama folder (bawaan `Viastra`), lalu centang bagian yang ingin dikirim. Semuanya mati sampai kamu mencentangnya. Selama kartu di halaman Pengaturan belum ada, sambungan ini hanya bisa dipakai lewat API (`docs/api/openapi.yaml`).

Jangan pilih folder yang sudah berisi catatanmu. Viastra menolaknya, karena isinya akan terhapus.

## 3. Buat token kedua untuk perangkatmu

Perangkat hanya perlu menarik, jadi buat token lain dengan repositori yang sama dan `Contents: Read-only`. Dengan begitu perangkat tidak bisa mengubah repositori, dan token Viastra tidak pernah tersimpan di HP.

## 4. Laptop (Windows)

1. Pasang [Git](https://git-scm.com/download/win).
2. Di folder yang kamu mau: `git clone https://github.com/<pemilik>/<nama>.git`. Kalau diminta login, pakai nama penggunamu dan token kedua sebagai kata sandi.
3. Buka folder hasil clone sebagai vault di Obsidian.
4. **Settings > Community plugins**: aktifkan, cari **Git** (oleh Vinzent), pasang, lalu aktifkan.
5. Di pengaturan plugin, nyalakan **pull saat Obsidian dibuka** dan isi jeda pull otomatis, misalnya 60 menit. **Biarkan commit dan push otomatis mati.**

## 5. Android

Pembuat plugin Git menulis bahwa plugin itu di HP **sangat tidak stabil** dan menyarankan cara lain. Pilih salah satu.

**Cara yang disarankan pembuat plugin: [GitSync](https://github.com/ViscousPot/GitSync)** (aplikasi terpisah, bukan buatan mereka). Pasang, masukkan token kedua, clone repositori ke sebuah folder, lalu buka folder itu sebagai vault di Obsidian. Atur supaya hanya menarik.

**Lewat plugin, kalau vaultnya kecil:**

1. Buat vault baru yang kosong di Obsidian.
2. Pasang dan aktifkan plugin **Git**.
3. Di pengaturan plugin, bagian *Identity*, isi nama pengguna GitHub dan token kedua.
4. Dari command palette pilih **Git: Clone an existing remote repo**, isi `https://github.com/<pemilik>/<nama>.git`, lalu tunggu sampai diminta memulai ulang Obsidian.
5. Untuk memperbarui, jalankan **Git: Pull**.

## Catatanmu sendiri

Taruh di luar folder Viastra. Viastra tidak pernah membaca atau mengubahnya. Kalau kamu ingin catatan itu juga tersimpan di GitHub, itu urusan plugin Git dengan token yang bisa menulis, dan Viastra tidak ikut campur.

## Memutus sambungan

Memutus di Viastra menghapus tokennya dari server. Repositori dan isinya dibiarkan. Cabut tokennya di GitHub supaya benar-benar mati.

## Kalau berhenti

| `reason` | Artinya | Yang dilakukan |
| --- | --- | --- |
| `token_refused` | Token salah, dicabut, atau kedaluwarsa | Sambungkan dengan token baru |
| `missing_permission` | Token tidak boleh menulis | Beri `Contents: Read and write` |
| `repository_public` | Repositori bisa dibaca orang lain | Jadikan privat |
| `repository_not_found` | Dihapus, diganti nama, atau token tidak mencakupnya | Sambungkan lagi |
| `folder_taken` | Folder berisi file yang bukan buatan Viastra | Pilih nama folder lain, atau pindahkan file itu |
| `folder_too_large` | GitHub tidak bisa mendaftar isinya dengan lengkap | Pakai repositori khusus |
| `branch_refused` | Branch utama dilindungi | Lepas perlindungannya |
