# ADR 0020: Notifikasi Web Push

- **Status**: Diterima
- **Tanggal**: 2026-12-23

## Konteks

Pengguna ingin diingatkan untuk check-in malam dan menerima rangkuman pagi serta mingguan (ADR 0017) tanpa membuka aplikasi. Web Push adalah jalur pertama. Telegram menyusul dan akan memakai aturan yang sama.

Ada empat hal yang membuatnya tidak sederhana. Servernya memanggil alamat yang dikirim klien. Isi notifikasi bersifat pribadi, padahal komputernya bisa dipakai bersama. Penjadwalnya di luar server dan bisa terlambat atau memanggil dua kali (ADR 0014). Databasenya sebaiknya tidur saat tidak dipakai.

## Keputusan

### Perangkat

1. **Satu baris `push_subscriptions` per browser**, terikat ke sesi yang mendaftarkannya. Mendaftarkan endpoint yang sama lagi memperbarui barisnya. Kalau endpoint-nya milik akun lain, barisnya pindah dengan ID baru, supaya kedua akun tidak bisa dihubungkan. Syaratnya kedua kunci browser sama persis. Kalau berbeda, jawabannya `invalid_keys`, jadi orang yang hanya tahu endpoint-nya tidak bisa merebut perangkat itu.
2. **Perangkat berhenti menerima notifikasi begitu sesinya berakhir**: keluar, keluar dari semua perangkat, kedaluwarsa, email dicabut, atau akun diarsipkan. Modul ini bertanya ke `auth.ActiveUsers` setiap kali akan mengirim, dengan aturan yang sama seperti `RequireUser`, dan sekali lagi tepat sebelum pesannya keluar. Setelah masuk lagi, pengguna menyalakan notifikasi lagi di perangkat itu. Ada dua batas yang perlu diketahui:
   - Perangkat seperti itu tidak menerima apa pun, tetapi barisnya baru hilang pada pengiriman berikutnya, atau paling lambat bersama baris sesinya.
   - Pesan yang sudah diserahkan ke push service tidak bisa ditarik. HP atau laptop yang mati saat pengguna keluar masih bisa menampilkannya sampai TTL habis, paling lama 3 jam. Saat keluar, frontend membatalkan langganan dan menutup notifikasi yang masih tampil di browser itu sendiri.
3. **Endpoint hanya boleh milik push service yang dikenal.** Ini pelindung utama terhadap SSRF. Syaratnya `https`, port bawaan, tanpa info pengguna, dan host berikut sesuai dokumentasi pembuatnya:

   | Browser | Host | Sumber |
   | --- | --- | --- |
   | Chrome dan turunannya | `fcm.googleapis.com` | [Firebase](https://firebase.google.com/docs/cloud-messaging/network-configuration) |
   | Firefox | `updates.push.services.mozilla.com` | [Mozilla autopush](https://mozilla-services.github.io/autopush-rs/http.html) |
   | Safari | `*.push.apple.com` | [Apple](https://developer.apple.com/documentation/usernotifications/sending-web-push-notifications-in-web-apps-and-browsers) |
   | Edge | `*.notify.windows.com` | [Microsoft WNS](https://learn.microsoft.com/windows/apps/develop/notifications/push-notifications/wns-overview) |

   Endpoint diperiksa saat didaftarkan dan sekali lagi saat dipanggil. Pengalihan tidak diikuti, satu permintaan paling lama 10 detik, dan jawaban yang dibaca paling banyak 4 KB. Kunci browser harus titik P-256 yang sah, dan rahasianya tepat 16 byte.
4. **Paling banyak 10 perangkat per pengguna.** Perangkat dari sesi yang sudah berakhir tidak dihitung. Semua pendaftaran bergantian lewat satu advisory lock, supaya permintaan bersamaan tidak melewati batas. Lock per pengguna tidak cukup: dua akun yang saling bertukar endpoint pada saat yang sama akan saling menunggu sampai database membatalkan salah satunya. Pendaftaran jarang terjadi, jadi antreannya tidak terasa.
5. **Yang disimpan hanya nama browser dan sistem operasinya**, misalnya `chrome` dan `windows`. Itu cukup untuk membedakan perangkat. User agent lengkap tidak disimpan. iPad terlihat sebagai macOS, karena Safari di iPad memang menyamar begitu.
6. **Endpoint adalah rahasia.** Tidak ada log, error, atau jawaban API yang memuatnya. Error dari `net/http` bisa memuatnya, jadi server memakai `Transport` langsung, bukan `http.Client`, dan hanya menyebut host-nya. Di database ia tersimpan apa adanya, karena tanpa `VAPID_PRIVATE_KEY` endpoint tidak bisa dipakai mengirim, dan kunci itu tidak pernah masuk database.
7. **Perangkat dihapus sungguhan** saat dilepas atau saat sesinya berakhir. Jawaban 404 atau 410 hanya menandainya `gone`, supaya halaman pengaturan bisa menunjukkan perangkat mana yang perlu dinyalakan lagi. Perangkat `gone` tetap dihitung dalam batas 10. Ini pengecualian ketiga dari aturan "data tidak dihapus langsung", dengan alasan yang sama seperti token di ADR 0014. Perangkat dan catatan pengiriman tidak ikut ekspor (ADR 0010) maupun impor (ADR 0015).

### Mengirim

8. **Hanya pustaka standar Go.** `platform/webpush` mengenkripsi menurut RFC 8291 dan menandatangani menurut RFC 8292. Test mencocokkannya dengan contoh di RFC 8291 Lampiran A. Header tanda tangan berlaku 12 jam dan dipakai ulang 6 jam, karena Apple meminta token tidak dibuat ulang lebih dari sekali per jam.
9. **`VAPID_PRIVATE_KEY` boleh kosong.** Server tetap berjalan, API menjawab `available: false`, dan job-nya langsung selesai tanpa mengirim apa pun. Nilai yang salah menghentikan server tanpa mencetaknya. Kunci publik dihitung dari kunci ini. `VAPID_SUBJECT` bawaannya `APP_BASE_URL` kalau alamat itu https.
10. **Kegagalan dibagi empat:**

    | Yang terjadi | Yang dilakukan |
    | --- | --- |
    | 404, 410 | Perangkat ditandai `gone` dan tidak dikirimi lagi |
    | 429, 5xx, atau koneksi gagal sebelum isi pesannya mulai dikirim | Boleh dicoba lagi pada panggilan berikutnya |
    | Isi pesan sudah mulai dikirim, tetapi jawabannya tidak datang | Tidak pasti, jadi tidak diulang |
    | 3xx dan 4xx lain | Perangkat ditandai `rejected` dan dicoba lagi sehari kemudian |

    Penolakan bisa berasal dari kesalahan di server yang lalu diperbaiki, jadi `rejected` tidak berlaku selamanya. Jedanya 20 jam, bukan 24, supaya notifikasi yang dikirim setiap hari di jam yang sama tidak melewatkan satu hari karena selisih beberapa menit. Kedua tanda hilang kalau perangkatnya mendaftar lagi atau sebuah pesan diterima. Job dinyatakan gagal hanya pada penolakan pertama, supaya peringatan cron tidak berbunyi terus.
11. **Notifikasi lama tidak muncul belakangan.** `TTL` berakhir saat jendela kirimnya berakhir, dan dihitung tepat sebelum mengirim. `Topic` berisi jenisnya, jadi pesan baru mengganti pesan lama yang belum sampai. `Urgency` tinggi hanya untuk check-in dan percobaan. Rangkuman boleh menunggu sampai HP dipakai.

### Kapan dikirim

12. **Tiga jenis**, semuanya mengikuti jam dinding di zona waktu pengguna:

    | Jenis | Waktu | Tidak dikirim kalau |
    | --- | --- | --- |
    | `check_in` | `checkInTime` | check-in hari itu sudah ditulis |
    | `morning_summary` | `morningSummaryTime` | `empty`, atau waktunya kosong |
    | `weekly_summary` | Senin, bersama rangkuman pagi | `empty`, atau rangkuman pagi mati |

    Waktu sebelum 03.00 milik hari pengguna yang sama, jadi jatuh di tanggal berikutnya. Kalau jam dimajukan dan waktunya terlewati, dipakai saat pertama sesudahnya. Saat itu bisa jatuh tepat di akhir hari pengguna, misalnya 02.30 di Berlin, dan yang begitu tidak dikirim. Kalau jam dimundurkan, dipakai yang pertama dari dua.
13. **Terlambat paling lama 3 jam.** Itu cukup untuk beberapa panggilan cron yang gagal berturut-turut, dan isinya masih berguna. Jendelanya berakhir lebih awal saat hari pengguna berganti pukul 03.00 atau saat jam tenang mulai. Kalau sisanya kurang dari 1 menit, tidak dikirim.
14. **Jam tenang selalu menang.** Awalnya termasuk, akhirnya tidak. Rangkuman pagi yang jatuh di jam tenang dikirim setelah jam tenang selesai, asal masih di dalam jendela 3 jam. Check-in yang diatur di tengah jam tenang malam tidak pernah terkirim. Kalau jarak antara waktu check-in dan awal jam tenang, atau pukul 03.00, lebih pendek dari jeda cron, bisa saja tidak ada panggilan di dalamnya. Contohnya check-in 21.45, jam tenang 22.00, dan cron di menit 00 dan 30. Halaman pengaturan nanti perlu memberi tahu soal jam tenang dan memperingatkan kalau jaraknya kurang dari 30 menit.
15. **Paling banyak sekali per pengguna, hari, jenis, dan jalur.** `notification_deliveries` punya kunci unik untuk keempatnya. Barisnya ditulis sebelum mengirim, jadi server atau panggilan kedua kalah di database. Tepat sebelum mengirim, sesi, perangkat, dan sisa waktunya diperiksa lagi, karena menyusun isi satu halaman bisa memakan waktu. Kalau ternyata tidak ada lagi yang bisa dikirimi, barisnya dilepas.
16. **Lebih baik hilang daripada berulang.** Hasil semua perangkat digabung menjadi satu, dan yang pertama cocok yang dipakai:

    | Hasil | `outcome` | Dicoba lagi |
    | --- | --- | --- |
    | Ada perangkat yang menerima | `sent` | Tidak |
    | Ada yang tidak pasti | `unconfirmed` | Tidak |
    | Ada yang gagal sementara, atau waktu job habis sebelum permintaannya keluar | Barisnya dihapus | Ya, pada panggilan berikutnya |
    | Semua `gone` atau `rejected` | `undeliverable` | Tidak |

    Kalau job diputus, hasilnya masih punya 3 detik untuk dicatat, dihitung sejak saat diputus. `outcome` yang tetap kosong berarti server mati di tengah pengiriman. Tidak ada yang tahu apa yang sudah sampai, jadi notifikasi hari itu tidak diulang.
17. **"Tidak ada yang perlu disampaikan" berlaku untuk sehari.** Tugas yang ditambahkan pukul 07.00 tidak memunculkan rangkuman pagi yang pukul 06.30 masih kosong.
18. **Giliran afirmasi dicatat setelah terkirim**, dan hanya kalau teks notifikasinya memang afirmasi itu. Ini menutup celah di ADR 0017 untuk pengiriman lewat Web Push.
19. **Satu pengguna bermasalah tidak menghentikan yang lain.** Zona waktu yang tidak dikenal dicatat di log lalu dilewati. Rangkuman yang gagal disusun dilaporkan dan dicoba lagi pada panggilan berikutnya.
20. **Pekerjaan per panggilan dibatasi.** Pengguna diproses 20 orang per halaman. Setelah 20 detik tidak ada halaman baru. Pengiriman satu halaman paling lama 25 detik, dan paling banyak 10 permintaan berjalan bersamaan di seluruh server. Yang belum sempat ditangani menunggu panggilan berikutnya.

### API dan frontend

21. **Mendaftarkan perangkat tidak menyalakan `webPushEnabled`.** Keduanya terpisah: satu untuk perangkat ini, satu untuk akun.
22. **Notifikasi percobaan mengabaikan jam tenang dan `webPushEnabled`**, karena pengguna sendiri yang menekan tombolnya. Satu pengguna hanya bisa menjalankan satu percobaan, dan yang berikutnya 10 detik setelah yang sebelumnya selesai. Selain itu jawabannya 429 dengan `Retry-After`. Batas ini ada di memori, jadi berlaku per server dan hilang saat server dimulai ulang. Hasil yang tidak pasti ditampilkan sebagai `failed`, dan perangkat `gone` ikut tercantum tanpa dikirimi.
23. **Kliknya hanya membuka halaman Viastra.** Service worker menolak alamat dari situs lain dan alamat di bawah `/api`, juga yang disamarkan dengan `%` atau dua garis miring, lalu membuka halaman awal. Jendela yang sudah terbuka diberi pesan supaya berpindah halaman sendiri, tanpa memuat ulang aplikasinya.
24. **Setiap push selalu menampilkan sesuatu**, juga kalau isinya rusak. Safari mencabut izin situs yang diam saja.
25. **Langganan yang berubah diperiksa saat aplikasi dibuka** lewat `refreshPush`, bukan lewat `pushsubscriptionchange`, yang belum didukung merata. Urutannya:
    - Catatan di browser milik pengguna lain, atau server tidak punya perangkat untuk sesi ini: langganannya dibatalkan dan notifikasi tetap mati. Jadi perangkat yang dilepas dari HP tidak menyala lagi sendiri.
    - Perangkatnya `gone` atau `rejected`: langganan lama dibatalkan, lalu berlangganan lagi.
    - Endpoint atau kuncinya berubah, atau pendaftaran terakhir belum pernah dijawab server: didaftarkan lagi.

    Fungsi ini belum dipanggil dari mana pun karena halamannya belum ada.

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
