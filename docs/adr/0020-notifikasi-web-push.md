# ADR 0020: Notifikasi Web Push

- **Status**: Diterima
- **Tanggal**: 2026-12-23

## Konteks

Pengguna ingin diingatkan untuk check-in malam dan menerima rangkuman pagi serta mingguan (ADR 0017) tanpa membuka aplikasi. Web Push adalah jalur pertama. Telegram menyusul dan akan memakai aturan yang sama.

Ada empat hal yang membuatnya tidak sederhana. Servernya memanggil alamat yang dikirim klien. Isi notifikasi bersifat pribadi, padahal komputernya bisa dipakai bersama. Penjadwalnya di luar server dan bisa terlambat atau memanggil dua kali (ADR 0014). Databasenya sebaiknya tidur saat tidak dipakai.

## Keputusan

### Perangkat

1. **Satu baris `push_subscriptions` per browser**, terikat ke sesi yang mendaftarkannya. Mendaftarkan endpoint yang sama lagi memperbarui barisnya. Kalau yang masuk di browser itu sekarang akun lain, barisnya pindah ke akun itu dengan ID baru, supaya kedua akun tidak bisa dihubungkan.
2. **Perangkat berhenti menerima notifikasi begitu sesinya berakhir**: keluar, keluar dari semua perangkat, kedaluwarsa, email dicabut, atau akun diarsipkan. Modul ini bertanya ke `auth.ActiveUsers` setiap kali akan mengirim, dengan aturan yang sama seperti `RequireUser`. Barisnya lalu dihapus. Setelah masuk lagi, pengguna menyalakan notifikasi lagi di perangkat itu.
3. **Endpoint hanya boleh milik push service yang dikenal.** Ini pelindung utama terhadap SSRF. Syaratnya `https`, port bawaan, tanpa info pengguna, dan host berikut sesuai dokumentasi pembuatnya:

   | Browser | Host | Sumber |
   | --- | --- | --- |
   | Chrome dan turunannya | `fcm.googleapis.com` | [Firebase](https://firebase.google.com/docs/cloud-messaging/network-configuration) |
   | Firefox | `updates.push.services.mozilla.com` | [Mozilla autopush](https://mozilla-services.github.io/autopush-rs/http.html) |
   | Safari | `*.push.apple.com` | [Apple](https://developer.apple.com/documentation/usernotifications/sending-web-push-notifications-in-web-apps-and-browsers) |
   | Edge | `*.notify.windows.com` | [Microsoft WNS](https://learn.microsoft.com/windows/apps/develop/notifications/push-notifications/wns-overview) |

   Endpoint diperiksa saat didaftarkan dan sekali lagi saat dipanggil. Pengalihan tidak diikuti, satu permintaan paling lama 10 detik, dan jawaban yang dibaca paling banyak 4 KB. Kunci browser harus titik P-256 yang sah, dan rahasianya tepat 16 byte.
4. **Paling banyak 10 perangkat per pengguna.** Perangkat dari sesi yang sudah berakhir tidak dihitung. Pendaftaran satu pengguna bergantian lewat advisory lock, supaya dua permintaan bersamaan tidak melewati batas.
5. **Yang disimpan hanya nama browser dan sistem operasinya**, misalnya `chrome` dan `windows`. Itu cukup untuk membedakan perangkat. User agent lengkap tidak disimpan. iPad terlihat sebagai macOS, karena Safari di iPad memang menyamar begitu.
6. **Endpoint adalah rahasia.** Tidak ada log, error, atau jawaban API yang memuatnya. Error `net/http` memuat URL lengkap, jadi URL-nya dibuang dan hanya host yang tersisa. Di database ia tersimpan apa adanya, karena tanpa `VAPID_PRIVATE_KEY` endpoint tidak bisa dipakai mengirim, dan kunci itu tidak pernah masuk database.
7. **Perangkat dihapus sungguhan** saat dilepas, saat sesinya berakhir, atau saat push service menjawab 404 atau 410. Ini pengecualian ketiga dari aturan "data tidak dihapus langsung", dengan alasan yang sama seperti token di ADR 0014. Perangkat dan catatan pengiriman tidak ikut ekspor (ADR 0010) maupun impor (ADR 0015).

### Mengirim

8. **Hanya pustaka standar Go.** `platform/webpush` mengenkripsi menurut RFC 8291 dan menandatangani menurut RFC 8292. Test mencocokkannya dengan contoh di RFC 8291 Lampiran A. Header tanda tangan berlaku 12 jam dan dipakai ulang 6 jam, karena Apple meminta token tidak dibuat ulang lebih dari sekali per jam.
9. **`VAPID_PRIVATE_KEY` boleh kosong.** Server tetap berjalan, API menjawab `available: false`, dan job-nya langsung selesai tanpa mengirim apa pun. Nilai yang salah menghentikan server tanpa mencetaknya. Kunci publik dihitung dari kunci ini. `VAPID_SUBJECT` bawaannya `APP_BASE_URL` kalau alamat itu https.
10. **Kegagalan dibagi tiga:**

    | Jawaban push service | Yang dilakukan |
    | --- | --- |
    | 404, 410 | Perangkat dihapus |
    | 429, 5xx, error jaringan | Boleh dicoba lagi pada panggilan berikutnya |
    | 3xx dan 4xx lain | Perangkat ditandai `rejected`, dilaporkan sekali, lalu dilewati |

    Tanda `rejected` hilang kalau perangkatnya mendaftar lagi atau notifikasi percobaan sampai. Job dinyatakan gagal hanya pada laporan pertama, supaya peringatan cron tidak berbunyi terus.
11. **Notifikasi lama tidak muncul belakangan.** `TTL` berakhir saat jendela kirimnya berakhir. `Topic` berisi jenisnya, jadi pesan baru mengganti pesan lama yang belum sampai. `Urgency` tinggi hanya untuk check-in dan percobaan. Rangkuman boleh menunggu sampai HP dipakai.

### Kapan dikirim

12. **Tiga jenis**, semuanya mengikuti jam dinding di zona waktu pengguna:

    | Jenis | Waktu | Tidak dikirim kalau |
    | --- | --- | --- |
    | `check_in` | `checkInTime` | check-in hari itu sudah ditulis |
    | `morning_summary` | `morningSummaryTime` | `empty`, atau waktunya kosong |
    | `weekly_summary` | Senin, bersama rangkuman pagi | `empty`, atau rangkuman pagi mati |

    Waktu sebelum 03.00 milik hari pengguna yang sama, jadi jatuh di tanggal berikutnya. Kalau jam dimajukan dan waktunya terlewati, dipakai saat pertama sesudahnya. Kalau jam dimundurkan, dipakai yang pertama dari dua.
13. **Terlambat paling lama 3 jam.** Itu cukup untuk beberapa panggilan cron yang gagal berturut-turut, dan isinya masih berguna. Jendelanya berakhir lebih awal saat hari pengguna berganti pukul 03.00 atau saat jam tenang mulai. Kalau sisanya kurang dari 1 menit, tidak dikirim.
14. **Jam tenang selalu menang.** Awalnya termasuk, akhirnya tidak. Rangkuman pagi yang jatuh di jam tenang dikirim setelah jam tenang selesai, asal masih di dalam jendela 3 jam. Check-in yang diatur di tengah jam tenang malam tidak pernah terkirim. Halaman pengaturan nanti perlu memberi tahu soal ini.
15. **Paling banyak sekali per pengguna, hari, jenis, dan jalur.** `notification_deliveries` punya kunci unik untuk keempatnya. Barisnya ditulis sebelum mengirim, jadi server atau panggilan kedua kalah di database.
16. **Lebih baik hilang daripada berulang.** Satu perangkat yang menerima sudah cukup. Kalau semua perangkat gagal karena sebab sementara, barisnya dihapus dan panggilan berikutnya mencoba lagi. Kalau server mati atau waktu job habis di tengah pengiriman, barisnya dibiarkan, karena tidak ada yang tahu apa yang sudah sampai. Notifikasi hari itu hilang.
17. **"Tidak ada yang perlu disampaikan" berlaku untuk sehari.** Tugas yang ditambahkan pukul 07.00 tidak memunculkan rangkuman pagi yang pukul 06.30 masih kosong.
18. **Giliran afirmasi dicatat setelah terkirim**, dan hanya kalau teks notifikasinya memang afirmasi itu. Ini menutup celah di ADR 0017 untuk pengiriman lewat Web Push.
19. **Satu pengguna bermasalah tidak menghentikan yang lain.** Zona waktu yang tidak dikenal dicatat di log lalu dilewati. Rangkuman yang gagal disusun dilaporkan dan dicoba lagi pada panggilan berikutnya.
20. **Pekerjaan per panggilan dibatasi.** Pengguna diproses 20 orang per halaman. Setelah 20 detik tidak ada halaman baru. Pengiriman satu halaman paling lama 25 detik, dan paling banyak 10 permintaan berjalan bersamaan di seluruh server. Yang belum sempat ditangani menunggu panggilan berikutnya.

### API dan frontend

21. **Mendaftarkan perangkat tidak menyalakan `webPushEnabled`.** Keduanya terpisah: satu untuk perangkat ini, satu untuk akun.
22. **Notifikasi percobaan mengabaikan jam tenang dan `webPushEnabled`**, karena pengguna sendiri yang menekan tombolnya.
23. **Kliknya hanya membuka halaman Viastra.** Service worker menolak alamat dari situs lain dan alamat di bawah `/api`, lalu membuka halaman awal. Jendela yang sudah terbuka diberi pesan supaya berpindah halaman sendiri, tanpa memuat ulang aplikasinya.
24. **Setiap push selalu menampilkan sesuatu**, juga kalau isinya rusak. Safari mencabut izin situs yang diam saja.
25. **Langganan yang berubah diperiksa saat aplikasi dibuka** lewat `refreshPush`, bukan lewat `pushsubscriptionchange`, yang belum didukung merata. Fungsi ini belum dipanggil dari mana pun karena halamannya belum ada.

## Seberapa sering cron memanggil

**Setiap 30 menit, di menit 00 dan 30.** Waktu bawaan 06.30 dan 21.00 jatuh tepat di situ, dan jendela 3 jam memberi beberapa kesempatan. Check-in pukul 21.00 punya dua, karena jam tenang bawaan mulai 22.00.

`PLAN.md` tidak memuat angka batas Neon, jadi angkanya diambil dari [dokumentasi Neon](https://neon.com/docs/introduction/plans) pada 2026-12-23: 100 CU-jam per bulan, komputasi terkecil 0,25 CU, dan tidur setelah 5 menit tanpa kegiatan. Setiap panggilan membuatnya menyala sekitar 5,2 menit.

| Jarak panggilan | Jam menyala per bulan | CU-jam | Sisa dari 100 |
| --- | --- | --- | --- |
| 5 menit | 730 (tidak pernah tidur) | 182 | habis |
| 15 menit | 253 | 63 | 37 |
| **30 menit** | **126** | **32** | **68, sekitar 270 jam pemakaian** |
| 60 menit | 63 | 16 | 84 |

15 menit masih muat kalau ketepatan waktunya terasa kurang. Hitungan ini berlaku juga saat `VAPID_PRIVATE_KEY` kosong, karena job lain dan lock-nya tetap memakai database.

## Alternatif yang tidak dipilih

- **Pustaka Web Push** menambah dependensi untuk sekitar 200 baris kode yang bisa diuji dengan contoh resmi RFC.
- **Menerima semua host https lalu menolak IP privat** rawan DNS yang berubah di antara pemeriksaan dan panggilan. Daftar host tidak punya celah itu.
- **Mengikat perangkat ke pengguna saja** membuat judul tugas tetap muncul di komputer bersama setelah pengguna keluar.
- **Mencatat pengiriman sesudahnya** membuat notifikasi berulang kalau server mati di antara keduanya.
- **Jadwal yang disimpan di tabel antrean** harus disesuaikan setiap kali pengaturan atau zona waktu berubah. Menghitungnya saat dibutuhkan tidak.

## Konsekuensi

- Mengganti `VAPID_PRIVATE_KEY` mematikan semua langganan. Browser mendaftar lagi saat aplikasi dibuka, setelah `refreshPush` dipasang.
- Push service baru, atau host yang berubah, harus ditambahkan di kode.
- Di iPhone, notifikasi hanya bisa dinyalakan setelah aplikasi ditambahkan ke layar utama.
- Kalau satu push service macet lama dan penggunanya sudah banyak, pengguna di urutan belakang bisa tertunda, karena setiap panggilan mulai dari awal. Dengan jumlah sekarang ini tidak terjadi.
- `notification_deliveries` tidak dibersihkan. Paling banyak sekitar 780 baris kecil per pengguna per tahun.
- Pengguna yang berpindah zona waktu di tengah hari bisa menerima atau melewatkan satu notifikasi, karena harinya ikut berubah. Hari yang sama tetap tidak dikirim dua kali.
