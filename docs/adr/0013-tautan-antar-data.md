# ADR 0013: Tautan antar Data

- **Status**: Diterima
- **Tanggal**: 2026-12-23

## Konteks

Seperti di Obsidian, catatan bisa menyebut data lain, dan setiap halaman menampilkan apa saja yang menautkan ke sana (backlink). Tautan `[[Judul]]` milik Obsidian putus saat judulnya diganti. Selain itu, datanya tersebar di banyak modul yang tidak boleh saling membaca tabel.

## Keputusan

### Bentuk tautan

1. **Tautan memuat tipe dan ID**, misalnya `[[goal:01900000-0000-7000-8000-000000000001|Lari 5 km]]`. Mengganti judul tidak memutusnya. Teks setelah `|` boleh dikosongkan. Di dalam tabel Markdown, `|` ditulis `\|` seperti di Obsidian. Tautan `[[Judul]]` biasa dibiarkan apa adanya.
2. **Teks tautan tidak boleh memuat kurung siku atau baris baru.** Dengan begitu tautan yang lupa ditutup tidak menelan tautan berikutnya. Fungsi `linkMarkdown` di frontend mengganti karakter itu.
3. **Tautan di dalam kode diabaikan**, baik di blok kode maupun kode sebaris. Kode sebaris dianggap selesai di akhir baris. Blok kode yang hanya ditandai indentasi tidak dikenali, karena bentuknya sama dengan isi daftar yang menjorok.
4. **Pengurainya satu**, di `platform/wikilink`, dan dipakai untuk menyimpan tautan maupun untuk ekspor. Teks dibaca satu kali jalan, jadi waktunya sebanding dengan panjang teks. Tidak ada library Markdown yang ditambahkan.

### Penyimpanan

5. **Tabel `links` hanya indeks dari isi teks.** `links.Save` mengganti semua baris milik satu data di transaksi yang sama dengan penyimpanan teksnya, jadi keduanya tersimpan bersama atau gagal bersama. Menghapus sebutan ikut menghapus barisnya, karena baris itu bukan data pengguna. Tautan yang berulang disimpan sekali, dan tautan ke diri sendiri tidak disimpan.
6. **Asal tautan adalah catatan, log harian, dan review.** Di sanalah pengguna bercerita. Untuk log harian yang dibaca adalah catatan dan jurnal syukurnya, dan untuk review isinya. Deskripsi goal, tugas, pencapaian, dan manifesting belum ikut. Data itu dibuat lewat banyak jalur, termasuk impor, inbox, dan promosi wishlist, dan berkas ekspornya ditulis sebelum berkas catatan yang mungkin ditautkannya.
7. **Tujuan tautan** adalah catatan, goal, milestone, tugas, pencapaian, item visi, wishlist, log harian, dan review. Inbox dan afirmasi tidak ikut karena tidak punya halaman sendiri. Repo GitHub menyusul bersama integrasinya.
8. **Tujuan yang tidak dikenal tetap disimpan**, tanpa error. Memeriksanya saat menyimpan akan membuat catatan gagal disimpan, atau memberi tahu bahwa sebuah ID dipakai orang lain. Tautannya mulai berfungsi begitu tujuannya ada, misalnya saat pencapaian yang ditarik kembali lagi.
9. **Paling banyak 200 tujuan berbeda per data.** Selebihnya diabaikan, supaya satu catatan 200 KB tidak membuat ribuan baris. Tujuan yang tidak dikenal ikut dihitung, karena saat menyimpan memang tidak diperiksa.

### Membaca

10. **`GET /api/links/{type}/{id}` memberi dua daftar**: `links` menurut urutan di teks, dan `backlinks` dari data yang paling baru dibuat. Isinya tipe, ID, judul terkini, dan penanda diarsipkan. Log harian dan review tidak punya judul, jadi disertai tanggal dan jenisnya. Milestone disertai ID goal-nya.
11. **Setiap modul menerangkan datanya sendiri** lewat satu fungsi `links.Lookup`, yang menerima sekumpulan ID dan menyaring berdasarkan pengguna. Fungsinya didaftarkan di `main.go`, sama seperti pencarian. Setiap tipe dibaca dengan paling banyak satu query, berapa pun jumlah tautannya. Menambah tipe baru cukup satu fungsi dan satu baris pendaftaran.
12. **Data milik orang lain dijawab sama dengan data yang tidak ada**: `404 not_found` kalau yang diminta datanya sendiri, dan tidak muncul kalau berada di dalam daftar.
13. **Yang diarsipkan tetap tampil dengan `archived: true`**, baik sebagai asal maupun tujuan, karena tautannya memang masih tertulis. Milestone juga dianggap diarsipkan kalau goal-nya diarsipkan. Pencapaian yang sedang ditarik tidak tampil (ADR 0011).
14. **Setiap daftar paling banyak 100 item**, dan `hasMore` memberi tahu bahwa masih ada yang lain. Tujuan yang tidak tersimpan karena batas 200 tadi tidak ikut diberitahukan.

### Modul lain

15. **Ekspor** tidak menyertakan tabel `links`, karena bisa dihitung ulang dari teksnya. `data.json` memuat teks asli. Di folder Markdown, tautan ID diubah menjadi tautan ke berkasnya (ADR 0010).
16. **Cuplikan pencarian dan ringkasan di daftar catatan** menampilkan teks tautannya saja. Tautan tanpa teks tidak ditampilkan. Tautan yang ditulis di dalam kode juga ikut dirapikan. Ringkasan hanya membaca 1.000 karakter pertama, dan tautan yang terpotong di sana dibuang.
17. **API log harian dan review sekarang memuat `id`**, supaya tautannya bisa diminta. Nilainya `null` selama belum ada yang disimpan.

## Alternatif yang tidak dipilih

- **Mencari tautan di semua teks saat halaman dibuka** tidak butuh tabel, tetapi membaca ulang semua catatan setiap kali.
- **Menyimpan judul di tabel `links`** mengharuskan setiap perubahan judul ikut memperbaruinya.
- **Memakai URL aplikasi sebagai tautan** ikut rusak saat alamat halaman berubah, dan tidak dikenali Obsidian.
- **Menyembunyikan catatan yang diarsipkan dari backlink** membuat jumlahnya berubah tanpa penjelasan.

## Konsekuensi

- Tautan ke data yang tidak ada tidak dilaporkan. Tampilan bisa mengenalinya karena tautan itu ada di teks tetapi tidak ada di `links`.
- Kata dari tautan, seperti `goal`, dan potongan ID-nya ikut masuk vektor pencarian. Mencari "goal" jadi menemukan semua catatan yang menautkan ke sebuah goal.
- Teks yang disimpan langsung ke database, tanpa lewat modulnya, tidak punya tautan sampai disimpan ulang. Hal yang sama berlaku setelah migration 00016 dibatalkan lalu dijalankan lagi.
- Mencari frasa dalam tanda kutip tidak bisa melewati awal tautan, karena tipe dan ID-nya berada di antara kedua kata. Untuk `ingin lihat [[goal:…|lari pagi]]`, `"lari pagi"` ketemu tetapi `"lihat lari"` tidak.
- Merapikan cuplikan pencarian memakan sekitar 0,12 ms per tautan. Catatan biasa tidak terasa, tetapi 20 catatan yang masing-masing berisi 180 KB tautan butuh sekitar 8 detik.
- Impor `data.json` (ADR 0015) mengisi ulang tabel `links` lewat `links.Restore`, dengan aturan yang sama seperti `links.Save`.

Pengurainya sengaja sederhana. Akibatnya:

- Blok kode yang dibuka di dalam item daftar dan lupa ditutup dianggap berlanjut sampai akhir teks, jadi tautan setelahnya diabaikan.
- Tautan di dalam komentar HTML dan blok rumus `$$` tetap dihitung.
- Ekspor mencari tujuan dari ID-nya saja. Tautan yang tipenya salah tidak tampil di aplikasi, tetapi di ekspor tetap mengarah ke berkas yang benar.
- Ekspor mengenali tabel dari `|` di awal baris. Di tabel tanpa `|` di awal, tautan tanpa teks menambah satu kolom.
