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
4. **Menyimpan tautan dan ekspor memakai satu pengurai**, di `platform/wikilink`. Teks dibaca satu kali jalan, jadi waktunya sebanding dengan panjang teks. Pencarian dan cuplikan memakai pengurai kedua di database (butir 18), karena vektor pencarian dihitung PostgreSQL. Tidak ada library Markdown yang ditambahkan.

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
18. **Pencarian hanya membaca teks tautannya.** Fungsi database `strip_link_markers` (migration 00018) mengganti penanda di kedua sisi teks tautan dengan karakter kontrol U+0004, dan tautan tanpa teks menjadi satu karakter itu. Dengan begitu teks tautan selalu menjadi kata tersendiri, apa pun yang menempel padanya. Tanpa pemisah, `[[…|Lari]]/[[…|Baca]]` terbaca sebagai satu path dan `<[[…|Lari]]>` sebagai tag HTML, sehingga keduanya tidak bisa ditemukan. Fungsi yang sama dipakai untuk vektor pencarian catatan, log harian, dan review, untuk cuplikannya, dan untuk ringkasan di daftar catatan. Pemisahnya dibuang sebelum sampai ke respons, oleh `fulltext.Snippet` untuk cuplikan dan oleh query untuk ringkasan. Judul catatan dan deskripsi lain, seperti catatan tugas, bukan asal tautan dan dicari apa adanya.

## Alternatif yang tidak dipilih

- **Mencari tautan di semua teks saat halaman dibuka** tidak butuh tabel, tetapi membaca ulang semua catatan setiap kali.
- **Menyimpan judul di tabel `links`** mengharuskan setiap perubahan judul ikut memperbaruinya.
- **Memakai URL aplikasi sebagai tautan** ikut rusak saat alamat halaman berubah, dan tidak dikenali Obsidian.
- **Menyembunyikan catatan yang diarsipkan dari backlink** membuat jumlahnya berubah tanpa penjelasan.
- **Mengapit teks tautan dengan spasi** ikut tampil di cuplikan, misalnya `( lari )`.
- **Memecah teks di setiap `[[` di dalam SQL** lalu memeriksa tiap potongan tidak lebih cepat, dan jauh lebih lambat pada teks berisi banyak kurung.
- **Menulis kolom pencarian dari Go** bisa mengenali blok kode persis seperti penyimpanan tautan, tetapi setiap jalur yang menulis teks harus mengisinya, termasuk impor.

## Konsekuensi

- Tautan ke data yang tidak ada tidak dilaporkan. Tampilan bisa mengenalinya karena tautan itu ada di teks tetapi tidak ada di `links`.
- Mencari `goal` tidak lagi menemukan setiap catatan yang menautkan ke sebuah goal. Mencari ID juga tidak. Daftar penaut ada di `GET /api/links/{type}/{id}`.
- Tautan tanpa teks tidak bisa dicari, termasuk dengan judul tujuannya.
- Teks tautan yang menempel pada kata lain tetap dicari terpisah, walaupun di cuplikan menempel. `[[…|lari]]pagi` tampil sebagai "laripagi" dan ditemukan dengan "lari" atau "pagi", tetapi tidak dengan "laripagi".
- `strip_link_markers` tidak mengenali kode. Tautan yang ditulis sebagai contoh di blok kode juga dibuang tipe dan ID-nya, begitu juga `\[[…]]` yang oleh pengurai Go tidak dianggap tautan.
- Ada dua pengurai, di Go dan di database. Perubahan bentuk tautan harus sampai ke keduanya. Test membandingkan hasilnya pada tabel contoh dan pada 5.000 teks acak dengan benih tetap, di luar kode dan `\[[`. Kesamaan pada teks di luar itu tidak dibuktikan. Mengubah fungsi database tidak memperbarui vektor yang sudah tersimpan, jadi migration-nya harus menulis ulang ekspresi ketiga kolom.
- Menyimpan teks jadi lebih lambat kalau isinya banyak tautan. Pada 200 KB berisi 3.600 tautan, waktunya naik dari sekitar 30 ms menjadi 120 sampai 190 ms. Teks biasa, atau teks jahat seperti kurung atau `[[goal:` berulang, bertambah paling banyak beberapa puluh milidetik.
- Migration 00018 menulis ulang ketiga tabel dan menahan baca tulisnya selama berjalan. Dengan 2.000 catatan, 730 log, dan 60 review butuh sekitar 2 detik. Ditambah 20 catatan berisi 200 KB tautan, 7 sampai 16 detik pada database yang dipakai bersama.
- Teks yang disimpan langsung ke database, tanpa lewat modulnya, tidak punya tautan sampai disimpan ulang. Hal yang sama berlaku setelah migration 00016 dibatalkan lalu dijalankan lagi.
- Mencari frasa dalam tanda kutip bisa melewati tautan. Untuk `ingin lihat [[goal:…|lari pagi]]`, `"lihat lari"` ketemu.
- Merapikan cuplikan pencarian memakan sekitar 0,03 sampai 0,06 ms per tautan, seperempat sampai sepertiga dari sebelumnya. Catatan biasa tidak terasa, tetapi 20 catatan yang masing-masing berisi 200 KB tautan butuh 2 sampai 4 detik.
- Impor `data.json` (ADR 0015) mengisi ulang tabel `links` lewat `links.Batch`, dengan aturan yang sama seperti `links.Save`.

Pengurainya sengaja sederhana. Akibatnya:

- Blok kode yang dibuka di dalam item daftar dan lupa ditutup dianggap berlanjut sampai akhir teks, jadi tautan setelahnya diabaikan.
- Tautan di dalam komentar HTML dan blok rumus `$$` tetap dihitung.
- Ekspor mencari tujuan dari ID-nya saja. Tautan yang tipenya salah tidak tampil di aplikasi, tetapi di ekspor tetap mengarah ke berkas yang benar.
- Ekspor mengenali tabel dari `|` di awal baris. Di tabel tanpa `|` di awal, tautan tanpa teks menambah satu kolom.
