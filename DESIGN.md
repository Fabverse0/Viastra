# Desain Viastra

File ini menentukan tampilan Viastra: warna, huruf, ukuran, komponen, gerak, dan gaya bahasa. Semua yang membuat tampilan membacanya dulu. Kalau saran skill atau aturan `antislop` bertentangan dengan file ini, file ini yang diikuti.

Contoh jadinya ada di [docs/design/](docs/design/README.md) dan bisa dibuka langsung di browser. Kalau contoh dan file ini berbeda, ikuti file ini.

**Cara mengubahnya**: sampaikan saja apa yang ingin diganti. Agent mengubah bagian yang bersangkutan di sini, menambah satu baris di [Catatan perubahan](#catatan-perubahan), lalu menyesuaikan kodenya. Karena warna dan ukuran disimpan sebagai token di satu tempat (`frontend/src/routes/layout.css`), sebagian besar perubahan cukup dilakukan di sana.

---

## 1. Arah

> Ruang kerja pribadi yang dipakai satu orang setiap hari, dengan gaya kertas abu hangat, tinta hitam, dan sedikit warna yang punya arti. Dial: ENERGY 2, RHYTHM 2, MOTION 2.

1. **Langsung dimengerti.** Setiap bentuk harus bisa dipahami sekali lihat tanpa penjelasan. Kalau perlu dijelaskan, ganti bentuknya.
2. **Tenang.** Permukaannya abu, putih, dan hitam. Warna hanya muncul di tanda kecil: ikon area, kotak centang, dan blok waktu.
3. **Warna bertambah karena dikerjakan.** Hari yang masih kosong tampak hampir hitam putih. Kotak centang terisi warna areanya saat tugas selesai.
4. **HP lebih dulu.** HP Android lebih sering dipakai daripada laptop. Laptop boleh tampil sebagai dashboard penuh. HP harus enak dibuka dan tidak monoton: sapaan yang berubah mengikuti waktu, satu fokus besar, dan cap saat semua fokus selesai.
5. **Jujur.** Tidak ada angka hiasan. Kalau datanya belum ada, tulis apa adanya.
6. **Tidak menghakimi.** Tugas yang terlewat ditampilkan tanpa hitungan mundur, peringkat, atau streak yang bisa putus.

**Ciri khas yang tidak boleh hilang**: kartu Fokus hitam, garis hari 03.00 sampai 03.00, cap tanggal, centang berwarna area, dan langit di kartu sapaan. Kalau logonya ditutup, kelima hal ini yang membuat Viastra tetap dikenali.

Ada tema terang dan gelap. Komponen memakai token, bukan kode warna langsung, supaya keduanya ikut berubah.

---

## 2. Warna

### Dasar

| Token | Nilai | Dipakai untuk |
| --- | --- | --- |
| `ink` | `#111111` | teks utama, kartu hitam, tombol utama |
| `ink-soft` | `#4a4a48` | teks pendamping |
| `ink-faint` | `#6a6a66` | tanggal di luar bulan yang sedang dibuka |
| `ground` | `#efefed` | latar halaman |
| `paper` | `#fcfcfbb8` | kartu |
| `paper-strong` | `#fcfcfbd9` | kartu area dan kartu tugas |
| `sheet` | `#fbfbf9` | dialog, lembar bawah, form |
| `line` | `#8a8a86` | garis tepi input |
| `on-ink` | `#ffffff` | teks di atas hitam |
| `on-ink-soft` | `#c9c9c4` | teks pendamping di atas hitam |
| `ink-field` | `#232321` | input di dalam kartu hitam |
| `signal` | `#b8431c` | hanya untuk **sekarang** dan angka hitungan |
| `late` | `#8c1f2b` | teks terlambat, di atas `late-soft` |
| `holiday` | `#8f2430` | Minggu dan tanggal merah |
| `late-soft` | `#f3e3e2` | latar chip terlambat dan tanggal merah |
| `focus-ring` | `#4a6b90` | penanda fokus keyboard, `#e0e7ee` di atas hitam |

Oranye tidak dipakai untuk hiasan atau tombol. Ia menandai garis jam sekarang, hari ini di kalender, bagian goal yang sedang dikerjakan, dan jumlah tugas di menu.

### Area

Backend punya sembilan warna area. Setiap warna punya versi kuat dan lembut.

| Warna di backend | Kuat | Lembut | Area bawaan |
| --- | --- | --- | --- |
| `blue` | `#4a6b90` | `#e0e7ee` | Kuliah |
| `purple` | `#745d8d` | `#e8e3ee` | Karier |
| `green` | `#4a755b` | `#e0e9e2` | Kesehatan |
| `teal` | `#1f6a72` | `#d9e8ea` | Keuangan |
| `orange` | `#8f5330` | `#efe1da` | Organisasi |
| `pink` | `#8a4576` | `#ede0e8` | Hobi |
| `yellow` | `#86692a` | `#eee7d6` | Relasi |
| `red` | `#a35c6d` | `#f0e0e3` | bebas |
| `gray` | `#6b6b67` | `#e7e7e4` | tanpa area |

- Warna kuat hanya untuk ikon, kotak centang yang sudah terisi, dan tanda kecil. Warna lembut hanya untuk blok waktu dan chip di kalender.
- Teks di atas warna lembut tetap `ink`. Warna kuat tidak dipakai sebagai warna teks.
- Warna area selalu ditemani nama atau ikonnya. Beberapa warna memang berdekatan, jadi warna saja tidak cukup untuk membedakan.
- Daftar tugas tetap putih. Yang diberi warna hanya blok yang menunjukkan durasi.

### Latar

Latar abu dengan empat bercak terang dan gelap yang lembut, diam di tempat saat halaman digulir. Digambar dengan `radial-gradient`, tanpa gambar dan tanpa blur.

- Warna bercak: `#d9d9d5` kiri atas, `#e0e0dd` kanan, `#fcfcfb` tengah, `#dcdcd8` bawah.
- Posisi di laptop: `12% -4%`, `74% 4%`, `46% 34%`, `100% 100%`.
- Posisi di HP: `-6% 2%`, `108% 26%`, `60% 52%`, `4% 104%`.

### Langit

Kartu sapaan di Hari ini berubah mengikuti waktu pengguna. Ini satu-satunya gradien berwarna.

| Waktu | Gradien |
| --- | --- |
| Pagi, 03.00 sampai 10.59 | `linear-gradient(165deg, #f1dccd 0, #f1e9dc 46%, #f1f0ec 100%)` |
| Siang, 11.00 sampai 17.59 | `linear-gradient(165deg, #d3deea 0, #e4e9ec 48%, #f2f1ec 100%)` |
| Malam, 18.00 sampai 02.59 | `linear-gradient(165deg, #d5d0e3 0, #dfdce8 45%, #eeebec 100%)` |

### Tema gelap

Pilihannya Ikuti perangkat (bawaan), Terang, atau Gelap, di Pengaturan, dan tersimpan per perangkat. Nilainya ada di `:root[data-theme='dark']` dalam `layout.css`.

- Rasanya arang hangat, bukan hitam pekat: latar `#171716`, kartu `#272725`, dialog `#242422`, teks `#ededea`.
- Tinta dan kertas bertukar tempat: tombol utama dan pilihan aktif menjadi terang dengan teks gelap.
- Kartu hitam, dok, dan pesan singkat tidak ikut bertukar. Warnanya `panel` (`#3a3a36`), sedikit lebih terang dari kartu, dengan teks putih seperti di tema terang.
- Warna area versi kuat menjadi lebih terang, versi lembut menjadi gelap. Teks di atasnya tetap `ink`.
- `signal` menjadi `#e98154` supaya garis jam sekarang tetap jelas.
- Langit sapaan tetap berubah menurut waktu, dengan warna yang diredupkan.
- Bayangan hampir tidak terlihat di latar gelap, jadi kartu dibedakan lewat warnanya.
- Warna putih atau hitam transparan ditulis lewat `raise`, `edge`, atau `ink`, bukan `#ffffff` atau `#111111`.

### Kaca

Efek kaca (`backdrop-filter: blur(14px) saturate(1.6)`) hanya untuk dua elemen yang melayang di atas isi: menu pil di laptop dan bar bawah di HP. Kartu tidak memakai blur. Kalau browser tidak mendukung, latarnya memakai `sheet` yang tidak tembus pandang.

---

## 3. Huruf

**Plus Jakarta Sans** (variable, lewat `@fontsource-variable/plus-jakarta-sans`). Dipilih karena hangat, angkanya jelas, dan enak untuk bahasa Indonesia. Cadangannya `system-ui`. Hanya satu keluarga huruf, dibedakan lewat ukuran dan ketebalan.

| Peran | Laptop | HP | Tebal | Jarak huruf |
| --- | --- | --- | --- | --- |
| Judul halaman (h1) | 50, kalender 28 sampai 44 | 38 | 750 | -0.035em |
| Sapaan | 36 | 36 | 720 | -0.03em |
| Fokus utama | 27 | 25 | 680 | -0.02em |
| Judul kartu goal | 29 | 24 | 720 | -0.02em |
| Judul kelompok tanggal | 21 | 21 | 700 | -0.02em |
| Judul kartu (h2) | 19 | 19 | 700 | -0.02em |
| Nama area (h3) | 16 | 16 | 700 | normal |
| Teks tugas | 17 | 16 | 550 | normal |
| Isi | 15 sampai 16 | 16 | 450 sampai 550 | normal |
| Label form | 14 | 14 | 600 | normal |
| Keterangan kecil | 13 sampai 14 | 13 sampai 14 | 550 | normal |

- Teks terkecil 13px. Input selalu 16px supaya halaman tidak membesar sendiri di HP.
- Jam, tanggal, dan jumlah memakai `font-variant-numeric: tabular-nums`.
- Tidak memakai huruf kapital semua, huruf mesin ketik, atau jarak huruf yang dilebarkan.
- Judul yang panjang turun baris. Nama dan judul buatan pengguna memakai `overflow-wrap: anywhere`.

---

## 4. Ukuran dan bentuk

| Bagian | Nilai |
| --- | --- |
| Sudut kartu | 28 di laptop, 24 di HP |
| Sudut dialog | 28 |
| Sudut blok waktu | 14 |
| Sudut input | 14, tinggi 48 |
| Sudut kotak centang | 12, ukuran 36, area sentuh 48 |
| Sudut chip kalender | 9 |
| Tombol | pil, tinggi 48 |
| Tombol bulat | 48, panah 44 |
| Jarak antar kartu | 14 |
| Isi kartu | 22 sampai 26 di laptop, 18 sampai 20 di HP |

Sudutnya sengaja berbeda-beda: makin kecil bendanya, makin kecil sudutnya. Bentuk pil hanya untuk tombol, menu, dan tab.

Kartu memakai garis dalam `inset 0 0 0 1px #ffffffe6` dan satu bayangan pendek `0 22px 40px -34px #00000066`. Tidak ada kartu di dalam kartu. Isi kartu dipisahkan dengan jarak.

**Susunan laptop**: 12 kolom, jarak kiri 112 (tempat dok) dan kanan 32. **Susunan HP**: satu kolom, tepi 16, dan ruang bawah cukup supaya isi terakhir tidak tertutup bar. Semua halaman harus tetap utuh di lebar 320px.

---

## 5. Menu

### Laptop
- **Menu pil** di tengah atas: Hari ini, Kalender, Tugas, Goal, Jejak, Catatan. Halaman yang aktif berwarna hitam. Jumlah tugas yang belum selesai hari ini tampil sebagai angka oranye di Tugas.
- **Kanan atas**: tombol "Perlu dilihat" (lonceng) dan akun.
- **Dok hitam** melayang di kiri, lebar 64: Cari (Ctrl+K), Tambah tugas, Catat cepat ke Inbox, Pengaturan.
- **Baris judul halaman**: judul besar, tab di bawahnya kalau perlu, dan maksimal dua tombol di kanan.

### HP
- **Bar bawah** berisi lima tempat: Hari ini, Kalender, tombol tambah bulat, Tugas dengan angkanya, dan Lainnya (Goal, Jejak, Catatan, Inbox, Pengaturan).
- Tinggi bar 70, jarak dari tepi 12, dari bawah 14 ditambah `safe-area-inset-bottom`. Tombol tambah 50.
- Cari dan "Perlu dilihat" ada di kanan atas halaman.

Halaman yang satu keluarga memakai tab (`SectionTabs`), bukan tempat baru di menu: Jejak berisi Kegiatan, Review, dan Pencapaian, sedangkan Goal berisi Goal dan Visi.

Menu hanya memuat halaman yang sudah ada.

---

## 6. Komponen

Komponen bersama ada di `frontend/src/lib/components/ui/`. Halaman memakai yang ini dan tidak membuat versi sendiri.

| Nama | Isi |
| --- | --- |
| `.card`, `.card-ink` | kartu kertas dan kartu hitam |
| `.button`, `.button-solid`, `.button-quiet`, `.icon-button` | tombol biasa, utama, teks saja, dan bulat |
| `.field`, `.choice` | input dan pilihan |
| `.chip`, `.chip-late`, `.chip-attention` | status |
| `AreaIcon`, `AreaLabel` | ikon area, dan ikon dengan namanya |
| `Tick` | kotak centang |
| `Tabs` | tab berbentuk pil |
| `Dialog` | dialog di laptop, lembar bawah di HP |
| `toast` | pesan singkat dengan Batalkan |
| `Ring` | cincin progres goal |
| `Stamp` | cap tanggal |
| `Sky` | latar kartu sapaan |
| `EmptyState` | keadaan kosong |

**Centang.** Kotak di sisi kanan baris supaya terjangkau jempol. Saat dicentang, kotak terisi warna area, teksnya dicoret, lalu setelah 800ms barisnya turun ke kelompok selesai. Muncul pesan "[nama tugas] selesai" dengan tombol Batalkan selama 7 detik. Ctrl+Z juga membatalkan.

**Kartu Fokus.** Kartu hitam berisi maksimal tiga fokus. Fokus pertama yang belum selesai tampil besar, sisanya kecil. Tingginya tetap (minimal 362 di laptop) supaya halaman tidak bergeser saat cap muncul.

**Garis hari.** Garis dari 03.00 sampai 03.00 berikutnya dengan tanda jam sekarang berwarna oranye dan titik untuk kegiatan yang punya jam.

**Cap.** Muncul saat semua fokus hari itu selesai. Dihitung dari data dan tidak disimpan, jadi hilang kalau salah satu fokus dibuka lagi. Cap yang terkumpul terlihat di Jejak dan di tanggal kalender. Hari tanpa fokus tidak punya cap dan tidak ditandai gagal.

**Status goal.**

| Status | Syarat | Tampilan |
| --- | --- | --- |
| Tertinggal | tanggal akhirnya sudah lewat, atau progres lebih dari 10 poin di belakang waktu yang sudah berjalan | chip merah |
| Perlu dilirik | 14 hari tidak ada kemajuan, dihitung sejak kemajuan terakhir atau sejak goal dimulai | chip hitam |
| Sesuai rencana | selain itu | chip abu |

Goal yang progresnya sudah 100% tidak pernah disebut tertinggal, karena tinggal ditandai tercapai. Goal tanpa milestone baru punya status setelah tanggal akhirnya lewat, karena belum ada yang bisa diukur. Goal dengan persentase yang diisi sendiri tidak pernah disebut perlu dilirik, karena aplikasi tidak mencatat kapan persentasenya diubah. Status selalu ditulis dengan kata. Goal berupa angka juga menampilkan perkiraan tanggal selesai, dihitung dari rata-rata per hari sejauh ini dan ditulis sebagai perkiraan.

**Cincin goal.** Dibagi menurut milestone. Bagian yang selesai berwarna hitam. Bagian yang sedang dikerjakan terisi oranye sejauh kemajuannya. Persentasenya ditulis dengan angka di tengah.

**Tugas selesai 7 hari terakhir.** Satu batang per hari dengan angkanya. Judulnya menyebut isinya, tidak cukup "7 hari terakhir".

**Mood.** Lima pilihan dengan kata: Berat, Kurang, Biasa, Baik, Senang. Tandanya batang dengan tinggi berbeda, tanpa emoji.

**Kosong, memuat, gagal.** Setiap halaman yang mengambil data punya ketiganya. Keadaan kosong berisi satu kalimat dan satu tombol. Saat memuat, tempatnya sudah disediakan supaya isi tidak melompat. Pesan gagal menyebut apa yang gagal dan memberi tombol "Coba lagi".

### Kalender

- Judulnya menyebut yang sedang dilihat, misalnya "21 sampai 27 Desember", "Jumat, 25 Desember", atau "Desember 2026".
- Urutan kontrol tetap: judul, panah kiri, Hari ini, panah kanan, pilihan Bulan, Pekan, Hari, Agenda, lalu Kegiatan baru.
- Bawaannya Pekan di laptop dan Bulan di HP. Pilihan terakhir diingat di perangkat.
- Bulan menampilkan isi hari yang dipilih di samping atau di bawah kisi, dengan tombol "Lihat per jam".
- Tanggal akhir goal memakai chip hitam. Tanggal merah memakai chip merah lembut.
- Tugas tanpa jam ada di "Belum dijadwalkan". Di laptop tugasnya bisa digeser ke jam, di HP diketuk lalu dipilih jamnya. Semua yang bisa digeser juga bisa diatur lewat form dan keyboard.
- Memindahkan satu tanggal dari tugas berulang tidak mengubah tanggal lainnya.
- Hari kalender mengikuti batas 03.00. Jam 00.00 sampai 02.59 tampil di bagian bawah hari sebelumnya.

---

## 7. Ikon

**Phosphor** (`phosphor-svelte`, impor satu per satu): gaya `fill` untuk area dan `bold` untuk tombol dan menu. Ikon tombol tanpa teks wajib punya `aria-label`.

| Nama di backend | Phosphor |
| --- | --- |
| `graduation-cap` | GraduationCap |
| `briefcase` | Briefcase |
| `heart-pulse` | Heartbeat |
| `wallet` | Wallet |
| `users` | UsersThree |
| `palette` | Palette |
| `handshake` | Handshake |
| `circle` | Circle |

---

## 8. Gerak

Gerak dipakai untuk memberi tahu bahwa sesuatu berhasil atau pindah tempat. Tidak ada animasi saat halaman dibuka.

| Kejadian | Gerak |
| --- | --- |
| Tombol ditekan | mengecil ke 0.97, 120ms |
| Kotak centang terisi | 150ms |
| Coretan judul | 220ms, mulai setelah 80ms |
| Baris turun setelah selesai | tunggu 800ms, geser 260ms |
| Cap mendarat | skala 1.45 ke 1, 340ms, sekali sehari, HP bergetar 14ms |
| Dialog di laptop | skala 0.97 ke 1, 200ms |
| Lembar bawah di HP | naik 280ms |
| Pesan singkat | naik 220ms |

- Kurva: masuk `cubic-bezier(.23,1,.32,1)`, pindah `cubic-bezier(.77,0,.175,1)`, lembar bawah `cubic-bezier(.32,.72,0,1)`.
- Hanya `transform` dan `opacity`. Cukup dengan CSS, transisi Svelte, atau WAAPI, tanpa library animasi.
- Aksi lewat keyboard tidak dianimasikan.
- Kalau pengguna memilih gerak minimal di perangkatnya, semua perpindahan dihilangkan dan hasil akhirnya langsung tampil.

---

## 9. Bahasa di tampilan

- Bahasa Indonesia santai dan jelas. Versi Inggrisnya wajib ada.
- Tombol menyebut aksinya: "Simpan catatan", "Tambah milestone", "Lihat per jam".
- Pesan gagal menjelaskan yang terjadi dan langkah berikutnya, tanpa menyalahkan pengguna.
- Jam ditulis `14.20`, tanggal `Jumat, 25 Desember`, rentang memakai "sampai".
- Tidak memakai tanda pisah panjang, kata promosi, tanda seru, atau emoji.

---

## 10. Bisa dipakai semua orang

- Kontras teks minimal 4,5:1, ikon dan garis input minimal 3:1. Hasil ukur di latar `ground`: `ink` 16,4, `ink-soft` 7,7, `signal` di kartu 5,1, `late` di chip 7,2, garis input 3,5, penanda fokus 4,8. Putih di atas kesembilan warna area 4,9 sampai 6,6.
- Penanda fokus 3px dengan jarak 2px, selalu terlihat, dan tidak tertutup bar bawah.
- Area sentuh minimal 44px.
- Semua bisa dilakukan dengan keyboard. Escape menutup dialog, dan fokus kembali ke tombol yang membukanya.
- Arti tidak pernah disampaikan lewat warna saja.

---

## 11. Yang disetujui dan yang ditolak

**Disetujui walaupun biasanya dicurigai `antislop`**, beserta alasannya:

| Elemen | Alasan |
| --- | --- |
| Menu berbentuk pil di tengah | menjadi pusat navigasi laptop dan memberi tempat untuk jumlah tugas |
| Kaca di menu pil dan bar bawah | isi yang lewat di belakangnya memberi tahu bahwa halaman masih berlanjut |
| Gradien langit | menunjukkan waktu, hanya di satu kartu |
| Warna pastel di blok kalender | menunjukkan area dan durasi, teksnya tetap hitam |

**Ditolak, jangan dipakai lagi**:

- Kain bergaris sebagai gambar progres, karena tidak bisa dimengerti sekali lihat.
- Ketiga prototype pertama (Tenang, Jurnal, Panel), karena terasa umum.
- Warna terang yang banyak di satu layar.
- Confetti, hitungan mundur streak, papan peringkat, angka yang berputar naik, animasi saat halaman dibuka, cahaya di pinggir kartu, dan kaca di semua kartu.

---

## 12. Referensi dan lisensi

Cadra, Corbel, Welvy, dan sebuah dashboard HR dipakai sebagai inspirasi susunan. Cadra dan Welvy adalah template berbayar, jadi kode dan gambarnya tidak disalin. Ciri khas Viastra ada di bagian 1.

| Bahan | Lisensi |
| --- | --- |
| Plus Jakarta Sans | OFL 1.1 |
| Phosphor Icons | MIT, Copyright (c) 2023 Phosphor Icons |

---

## 13. Belum diputuskan

- Ikon area tambahan (buku, kode, rumah). Butuh perubahan kecil di backend.
- Rasa di HP Android sungguhan: kelancaran, getaran, dan jangkauan jempol belum dicoba.

---

## Catatan perubahan

| Tanggal | Perubahan |
| --- | --- |
| 2026-12-25 | Versi pertama, dari konsep yang disetujui. |
| 2026-12-25 | Tempat Kalender di bar HP dipakai Goal dulu sampai halaman Kalender jadi. |
| 2026-12-25 | Status Perlu dilirik tidak berlaku untuk goal dengan persentase yang diisi sendiri. Cincin mengisi milestone yang sedang dikerjakan sejauh kemajuannya. |
| 2026-12-26 | Review dan Pencapaian masuk Jejak, Visi masuk Goal. |
| 2026-12-26 | Tema gelap ditambahkan, dengan pilihan di Pengaturan. |
