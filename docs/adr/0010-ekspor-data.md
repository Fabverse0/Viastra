# ADR 0010: Ekspor Semua Data

- **Status**: Diterima
- **Tanggal**: 2026-12-23

## Konteks

Data di Viastra milik pengguna, jadi harus bisa dibawa keluar kapan saja. Ekspor punya dua pembaca yang berbeda: program yang nanti memulihkan data, dan manusia yang ingin membacanya di Obsidian. Datanya tersebar di banyak modul, terus bertambah, dan servernya bermemori kecil.

## Keputusan

1. **Satu zip berisi dua format.** `GET /api/export` mengirim `data.json` sebagai salinan lengkap dan folder `markdown/` sebagai vault Obsidian. Kalau keduanya berbeda, `data.json` yang benar.
2. **JSON mengikuti tabel.** Setiap tabel menjadi satu daftar dengan nama kolom dalam camelCase, termasuk baris yang diarsipkan. `format` berisi `viastra-export/v1` dan versinya naik kalau pembaca lama tidak bisa lagi membacanya. Setiap baris tabel ditulis dalam satu baris teks tanpa indentasi, karena JSON bersarang milik pengguna bisa membengkak ratusan kali lipat kalau diberi indentasi. Angka desimal ditulis persis seperti di database, waktu dalam UTC. Progres dan ringkasan review tidak disertakan karena dihitung dari data lain.
3. **Setiap modul mengekspor datanya sendiri** lewat fungsi `Export` yang menerima transaksi, `user_id`, dan arsip. Modul `export` hanya memegang daftarnya di `export.Sources`. Modul baru menambah satu baris, setelah modul yang datanya ia sebut di Markdown.
4. **Satu snapshot.** Semua modul membaca dalam satu transaksi `REPEATABLE READ` yang hanya bisa membaca. Tabel yang bisa besar dibaca per 200 baris, jadi memori tetap kecil dan tidak ada query per goal atau per tugas.
5. **Arsip selesai dulu, baru dikirim.** Isinya ditulis ke file sementara, bukan ke memori. Selama belum selesai, kegagalan tetap menjadi respons error biasa. Setelah itu `Content-Length` membuat unduhan yang terputus dianggap gagal oleh browser. File sementara dihapus di semua jalur, termasuk saat klien terputus atau terjadi panic.
6. **Satu ekspor per pengguna pada satu waktu.** Permintaan kedua mendapat `409 export_in_progress`. Penandanya ada di memori proses, cukup selama servernya satu.
7. **Rahasia tidak ikut.** Tabel `sessions`, `integrations`, dan `users.google_id` tidak diekspor. Permintaan yang dipicu situs lain ditolak dengan `403 cross_site_request`, supaya halaman luar tidak bisa menjalankan ekspor berulang kali.
8. **Kelengkapan dijaga test.** Test membandingkan semua tabel dan kolom di database dengan isi ekspor. Migration yang menambah tabel atau kolom membuatnya gagal sampai data itu diekspor atau dikecualikan dengan alasan. Di sebagian besar tabel, kolom baru juga menggagalkan kompilasi, karena baris sqlc dikonversi langsung ke struct ekspor.

### Markdown

- **Nama file** berasal dari judul. Karakter yang ditolak Windows, macOS, Linux, atau tautan Obsidian diganti `-`, nama perangkat Windows diberi awalan `_`, dan panjangnya dibatasi 120 byte. Kalau judulnya sama, termasuk yang hanya beda huruf besar, baris yang lebih baru mendapat 8 digit terakhir ID-nya. Data baru tidak mengubah nama file lama.
- **Frontmatter** ditulis sebagai `kunci: nilai JSON` per baris. JSON adalah bagian dari YAML, jadi judul apa pun tetap valid tanpa library YAML.
- **Catatan** mempertahankan frontmatter dan isinya persis, kecuali tautan ID di bawah ini. Properti tambahan memakai awalan `viastra_`, dan milik pengguna menang kalau namanya sama.
- **Tautan antar data** (ADR 0013) seperti `[[goal:<id>|teks]]` di catatan, log harian, dan review diubah menjadi `[[goals/Nama berkas|teks]]`, supaya bisa dibuka di Obsidian. Yang tanpa teks mendapat judul tujuannya. Tautan di dalam kode dan tautan ke data yang tidak punya berkas ditulis apa adanya. Lokasi berkas catatan, log harian, dan review dicatat sebelum isinya ditulis, karena ketiganya bisa saling menautkan. Teks aslinya tetap ada di `data.json`.
- **Teks pengguna tidak bisa merusak bagian lain.** Blok kode atau komentar HTML yang tidak ditutup akan menelan sisa file. Karena itu teks pengguna ditaruh di akhir file, di dalam kutipan (`>`), atau di dalam item daftar.
- **Yang diarsipkan** masuk ke folder `archived`, atau diberi tanggal arsip kalau berada di dalam daftar.
- **Log harian dan review** memakai nama bawaan Obsidian: `2026-12-20`, `2026-W53`, `2026-12`, dan `2026`.
- Nama folder dan judul bagian selalu bahasa Inggris, supaya tidak berubah saat pengguna mengganti bahasa.

## Alternatif yang tidak dipilih

- **Mengirim zip sambil dibuat** lebih hemat disk, tetapi kegagalan di tengah jalan sudah telanjur berstatus 200.
- **`to_jsonb` di SQL** otomatis menyertakan kolom baru, termasuk kolom rahasia.
- **File goal yang bisa diimpor ulang** tidak mungkin digabung dengan properti Obsidian, karena format `viastra-goals/v1` hanya menerima dua kunci di frontmatter. Pemulihan memakai `data.json` (ADR 0015).
- **ID di setiap nama file** selalu unik, tetapi membuat tautan `[[Judul]]` yang ditulis pengguna tidak berfungsi.

## Konsekuensi

- Server butuh ruang disk sementara sebesar `data.json` ditambah zip-nya.
- Mengarsipkan atau mengganti judul mengubah lokasi file Markdown-nya. ID di frontmatter tetap sama. Kalau ada judul kembar, nama file kembarannya juga bisa berubah, misalnya `Same (b2668f5c).md` menjadi `Same.md`.
- Timeline, fokus harian, dan pengaturan hanya ada di JSON.
- Struct yang menulis `data.json` juga dipakai untuk membacanya kembali. Aturan menambah tabel dan kolom ada di ADR 0015.
