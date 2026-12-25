# Referensi Desain

Hasil mempelajari 27 situs UI pada 25 Desember 2026. Satu situs tidak ditemukan dan satu lagi sudah pindah alamat, lihat bagian terakhir. File ini catatan riset, bukan keputusan. Arahnya sudah dipilih dan ditulis di `DESIGN.md`. Dari sini diambil cap tanggal, centang yang ditahan sebentar, dan ikon per area. Tiga arah di bawah disimpan sebagai catatan saja.

Tiga prototipe pertama halaman Hari ini (Tenang, Jurnal, Panel) sudah ditolak karena terasa generik. Hampir semua situs di sini punya gaya yang sama dengan prototipe itu: latar hampir hitam atau putih, kartu abu-abu membulat, garis tipis, satu warna aksen. Jadi yang diambil adalah ide per bagian, bukan gaya situsnya.

## Aturan pakai

- Semua komponen dibuat ulang di Svelte. Kode dari situs lain tidak disalin, karena repo ini publik dan sebagian lisensinya melarang itu.
- Satu gerakan khas per halaman. Gerakan yang menarik di demo bisa jadi mengganggu kalau dilihat setiap hari.
- Setiap ide harus tetap jelas tanpa animasi, tanpa warna, dan di lebar 320px.

## Tiga arah yang mungkin

Kontras warna ketiganya belum diuji. Semua font yang disebut berlisensi OFL.

### A. Loket tiket (disarankan dicoba lebih dulu)

Setiap hari adalah selembar tiket yang dicap setelah dijalani.

- **Ciri khas**: cap pos bundar berisi tanggal. Pagi hari capnya kosong, lalu terisi sepertiga setiap satu fokus selesai. Halaman Jejak menjadi gulungan sobekan tiket.
- **Huruf**: Barlow Condensed untuk judul dan angka besar, karena muat untuk kata Indonesia yang panjang. Barlow untuk teks biasa.
- **Warna**: warna area menjadi warna kertas tiket, dengan tinta hampir hitam di atas abu-abu pucat.
- **Bentuk**: sudut siku, takik, dan garis sobek. Tanpa bayangan. Satu tiket besar per halaman, sisanya baris biasa.
- **Alasan**: paling murah dibuat, sembilan warna area punya fungsi, dan cocok untuk layar sempit.

### B. Instrumen hari

Hari dibaca seperti alat ukur.

- **Ciri khas**: piringan 24 jam yang mulai dan berakhir di 03.00, sama dengan batas hari Viastra. Bentuknya dipakai lagi untuk progres goal, pemilih mood lima posisi, dan tampilan minggu.
- **Huruf**: B612 dan B612 Mono, yang dirancang untuk layar kokpit sehingga angka kecil tetap terbaca.
- **Warna**: badan abu-abu hangat, piringan putih gading, satu jarum oranye.
- **Alasan**: paling berbeda dari aplikasi lain, tapi paling sulit di layar HP.

### C. Pemandangan dua warna

Hari digambar sebagai pemandangan.

- **Ciri khas**: cakrawala dari pola titik. Mood mengubah cuacanya, goal menjadi bukit.
- **Huruf**: Pixelify Sans hanya untuk tanggal dan angka besar, Atkinson Hyperlegible Next untuk sisanya.
- **Warna**: dua tinta setiap saat, berganti menurut waktu.
- **Alasan**: paling berkarakter, tapi butuh ilustrasi sungguhan.

## Ide per bagian

| Bagian | Ide | Sumber | Catatan |
| --- | --- | --- | --- |
| Tugas selesai | Kotak menjawab dulu, lalu garis mencoret judulnya sekitar 240 ms. Tugas selesai turun ke bawah setelah jeda, supaya tidak bergeser di bawah jari | [Bencho Checklist](https://bencho.dev/blocks/checklist), [Hairline Task card](https://hairlineui.com/ui/task-card) | Judul yang lebih dari satu baris butuh coretan per baris. Lewati animasinya kalau dicentang lewat keyboard |
| Tiga fokus | Tiga tempat dengan siku di keempat sudut, jadi batasnya terlihat. Sikunya berpindah dalam 110 ms | [Sakuga Sortable](https://sakuga-vfx.vercel.app/sortable/) | Selalu sediakan tombol, bukan hanya geser |
| Hari tuntas | Stempel saat fokus ketiga selesai | [Hairline Stamp](https://hairlineui.com/ui/stamp), [devl.dev Ink stamp](https://devl.dev/motion/ink-stamp) | Status selesai tetap ditulis sebagai teks |
| Mood | Pilihan yang ditekan membesar dan tetangganya bergeser | [Jelly Radio](https://reactbits.dev/micro/jelly-radio) | Di 320px gesernya cukup 3px |
| Riwayat mood | Satu batang per hari, beda tinggi dan warna | [Status Bars](https://www.obsidianui.dev/docs/status-bars) | Di HP cukup 14 sampai 30 hari |
| Goal dengan angka | Garis target, penanda hari ini, dan perkiraan kapan tercapai | [Hairline Pace](https://hairlineui.com/ui/pace) | Nada tetap netral kalau tertinggal |
| Daftar goal | 40 titik per goal yang terisi menurut progres | [Hairline Dot meter](https://hairlineui.com/ui/dot-meter) | Maksimal tiga berjajar di HP |
| Target antara (milestone) | Sobekan tiket yang lepas saat tercapai | [Tear Ticket](https://reactbits.dev/micro/tear-ticket), [Access Pass](https://devl.dev/components/access-pass) | Hanya untuk milestone |
| Menutup goal | Tahan tombol sekitar 700 ms | [Hold Button](https://reactbits.dev/micro/hold-button) | Harus ada cara biasa juga, karena menahan tombol sulit untuk sebagian orang |
| Inbox | Putuskan satu kartu setiap kali, bisa dibatalkan | [Arc Card stack](https://uiarc.dev/components/card-stack) | Tujuannya empat, jadi utamakan empat tombol berlabel. Geser hanya jalan pintas |
| Review tahunan | Pita berlapis per area sepanjang tahun | [Arc Streamgraph](https://uiarc.dev/components/streamgraph) | Nama area ditulis langsung di pitanya |

## Ikon

[Phosphor](https://phosphoricons.com) (MIT) lebih cocok daripada Lucide, karena ketebalannya bisa membawa arti.

- Navigasi: regular untuk yang tidak aktif, fill untuk halaman yang sedang dibuka.
- Area: duotone mulai 24px, fill atau bold kalau lebih kecil. Kedelapan ikon area punya padanan di Phosphor.
- Cukup salin SVG yang dipakai dari [phosphor-icons/core](https://github.com/phosphor-icons/core) beserta teks lisensinya. Tidak perlu paket tambahan.

## Yang dihindari

- Deretan kartu angka dan bento grid. Itu untuk data bisnis, bukan hari seseorang.
- Aurora, kaca buram, garis tepi menyala, dan latar kisi. Ini ciri halaman AI.
- Efek yang mengikuti kursor. Di HP tidak ada gunanya.
- Teks yang muncul huruf demi huruf dan angka yang menghitung naik saat halaman dibuka.
- Konfeti, papan peringkat, dan hitung mundur streak.
- Animasi saat halaman dibuka, saat berpindah halaman, pada tugas yang terlewat, dan pada aksi keyboard.

## Lisensi

| Lisensi | Situs | Artinya untuk Viastra |
| --- | --- | --- |
| MIT | Bencho (blok gratis), Sakuga VFX, lucide-animated, movingicons, Cult UI, Chamaac UI, Componentry, ObsidianUI, Phosphor, komponen gratis Hairline, BoardUI, Arc UI, dan affectUI | Boleh dipakai dengan mencantumkan lisensinya |
| MIT + Commons Clause | React Bits, Svelte Bits, Animate UI | Boleh dipakai di aplikasi, tidak boleh dibagikan ulang, termasuk hasil ubahannya |
| Lisensi sendiri | Aceternity UI, template Hairline | Jangan salin kodenya |
| AGPL-3.0 | Bagian dari coss ui yang dipakai devl.dev | Jangan salin kodenya |
| Tidak jelas atau berbayar | Kobra, Skiper UI, sebagian karya Ali Imam | Jangan dipakai sebelum lisensinya dibaca |

## Yang belum dicek

- Sebagian besar animasi dibaca dari kode sumbernya, belum dilihat bergerak.
- Belum ada yang dicoba di HP sungguhan, dengan pembaca layar, atau diukur performanya.
- "UI Components, Blocks & Pages" tidak ditemukan. "Browse 73…" ditebak sebagai Skiper UI. Blockus sekarang mengarah ke shadcnblocks.com, jadi isi aslinya tidak terlihat.
- Shadcn Studio dan Shadcn Space hanya dilihat halaman depannya. Eldora UI dan UI Layouts hanya dilihat daftarnya.
