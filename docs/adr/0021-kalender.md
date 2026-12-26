# ADR 0021: Kalender

- **Status**: Diterima
- **Tanggal**: 2026-12-26

## Konteks

Halaman Kalender menampilkan kegiatan berjam, tugas yang sudah diberi jam, tugas berulang, dan tenggat. Sebagian datanya sudah ada di modul tugas dan goal. Yang belum ada: kegiatan, jam pengerjaan tugas, dan cara memindahkan satu kemunculan tugas berulang.

Yang sudah diputuskan pengguna:

- Tenggat dan rencana pengerjaan adalah dua hal. Memindahkan rencana tidak mengubah tenggat.
- Memindahkan satu kemunculan hanya mengubah kemunculan itu, dan ia tetap milik tanggal aslinya.
- Hari berganti pukul 03.00. Jumat pukul 01.00 adalah bagian dari Kamis.
- Sinkron Google Calendar dan hari libur nasional menyusul.

## Keputusan

### Pembagian modul

1. **`calendar` memiliki kegiatan** di tabel `calendar_events`, dan menyusun `GET /api/calendar`.
2. **`tasks` menyimpan rencana.** Rencana tugas sekali ada di tabel `tasks`. Rencana dan perpindahan satu kemunculan ada di `task_occurrences`, karena tabel itu memang berisi kemunculan yang sudah disentuh pengguna (ADR 0002).
3. **`goals` hanya memberi daftar tenggat** goal dan milestone lewat satu fungsi. Tidak ada salinan yang disimpan.
4. **Kalender membaca semuanya dalam satu snapshot.** Modul lain menerima transaksinya. Jumlah query tetap, berapa pun panjang rentang dan banyaknya data. Rentangnya paling panjang 62 hari.
5. **Hari libur** nanti cukup menjadi satu daftar baru di jawaban yang sama.

### Hari dan jam

6. **Semua tanggal adalah hari pengguna**, yang mulai pukul 03.00, sama seperti tenggat dan fokus. Tanggal Kamis dengan jam 01.00 berarti Jumat dini hari. Klien mengirim dan menerima tanggal serta jam lokal, jadi tidak perlu menghitung zona waktu. Kegiatan dan tugas berjam juga membawa `startsAt` dan `endsAt` dalam UTC.
7. **Kegiatan sekali disimpan sebagai waktu UTC** (`starts_at`, `ends_at`). Rapat dengan orang lain tetap terjadi pada saat yang sama walaupun pengguna pindah zona waktu.
8. **Rencana tugas disimpan sebagai tanggal dan jam lokal.** Ini pengecualian dari aturan waktu UTC, dengan alasan yang sama seperti tenggat, fokus, dan jam check-in: "Kamis pukul 19.00" adalah niat di hari pengguna. Kalau disimpan sebagai UTC, pindah zona waktu bisa menggeser tanggalnya, dan dua kemunculan tugas yang sama bisa jatuh di hari yang sama.
9. **Kegiatan seharian dan kegiatan berulang juga memakai tanggal dan jam lokal.** Kuliah pukul 08.00 tetap pukul 08.00 setelah jam zona berubah.
10. **Pergantian jam zona.** Jam yang dilompati berarti saat jamnya melompat. Jam yang muncul dua kali berarti yang pertama. Kalau seluruh kegiatan berada di jam yang dilompati, lamanya dipertahankan mulai dari saat lompatan. Jadi setiap kegiatan tetap ada tepat satu kali dan tidak pernah berdurasi nol.
11. **Yang melewati pukul 03.00** muncul di kedua harinya. Yang berakhir tepat pukul 03.00 hanya milik hari sebelumnya.

### Kegiatan

12. Kegiatan punya judul, catatan Markdown (paling banyak 10.000 karakter), dan area opsional. Bentuknya salah satu dari dua: berjam (mulai dan selesai), atau seharian (tanggal pertama sampai terakhir). Constraint di database menolak campuran keduanya. Lamanya paling banyak 366 hari.
13. **Mengarsipkan** menyembunyikan kegiatan dari kalender dan pencarian. Tidak ada penghapusan. Kegiatan yang areanya diarsipkan tetap tampil, dan mengeluarkannya dari arsip membutuhkan area yang aktif, sama seperti tugas.
14. **Tidak masuk Timeline.** Timeline mencatat yang dikerjakan pengguna. Kegiatan yang dijadwalkan belum tentu dihadiri.

### Rencana tugas

15. **Rencana berisi tanggal, jam mulai, dan jam selesai.** Selesai adalah saat pertama jam itu muncul setelah mulai, jadi 23.00 sampai 01.00 melewati tengah malam dan lamanya selalu kurang dari 24 jam.
16. Rencana dikirim lewat `plan` saat membuat atau mengubah tugas, dan `null` menghapusnya. Tenggat tidak pernah ikut berubah.
17. **Menyelesaikan tugas tidak mengubah rencananya**, baik sebelum maupun sesudah jamnya. Tugas itu tetap di tempatnya di kalender sebagai yang sudah selesai.
18. **Tugas yang belum dijadwalkan** ada di `GET /api/tasks?unscheduled=true`: tugas sekali yang belum selesai dan tidak punya rencana untuk hari ini atau setelahnya. Tugas yang hari rencananya sudah lewat ikut muncul supaya tidak hilang, dengan rencana lamanya masih terisi.
19. **Hari ini** mendapat daftar `plannedTasks`: tugas yang direncanakan hari itu dan belum ada di daftar tenggat atau terlambat. Rangkuman pagi ikut menyebutnya.
20. **Tugas yang diarsipkan** hilang dari kalender, kecuali kemunculan yang sudah selesai, sama seperti di tampilan hari. Rencananya tetap tersimpan dan kembali saat arsipnya dibuka. Selama diarsipkan, kemunculannya tidak bisa dipindah.

### Kemunculan tugas berulang

21. **Kunci sebuah kemunculan adalah tanggal aslinya**, yang tidak pernah berubah. Statusnya melekat di sana. `planned_date` menyimpan hari tempat ia berada sekarang, dan jamnya opsional. Mengembalikannya berarti mengosongkan rencananya.
22. **Kemunculan yang dipindah hanya ada di hari barunya.** Aturan ini dipakai di tampilan hari, fokus, skor konsistensi, review, dan rangkuman, lewat satu fungsi yang sama:
    - Hari ini menampilkannya di hari barunya, dengan `date` tetap tanggal asli supaya tombol centangnya bekerja.
    - Skor konsistensi menghitungnya sekali, di hari barunya. Latihan Senin yang dipindah ke Rabu tidak dianggap terlewat sebelum Rabu selesai. Ini melengkapi ADR 0007.
    - Fokus menerima kemunculan yang dipindah ke hari itu. Fokus yang sudah dipilih tetap ada saat kemunculannya dipindah pergi, sama seperti saat aturannya berubah.
23. **Hari tujuan harus kosong dari kemunculan tugas yang sama**, termasuk yang sudah selesai atau dilewati. Kalau tidak, jawabannya `409 occurrence_exists`. Mengembalikan kemunculan mengikuti aturan yang sama. Dua kemunculan bisa ditukar dengan mengosongkan salah satu harinya lebih dulu.
24. **Boleh dicentang mulai hari barunya**, jamnya tidak berpengaruh. Kemunculan hari Jumat yang dipindah ke Kamis bisa diselesaikan hari Kamis. Yang sudah selesai tidak bisa dipindah ke hari depan (`date_in_future`).
25. **Mengubah aturan atau tanggal mulai.** Aturan baru menentukan hari mulai hari ini, dan yang sudah selesai tidak berubah. Perpindahan yang belum selesai dipertahankan kalau keduanya benar:
    - tanggal aslinya masih dihasilkan aturan baru, atau tanggal aslinya sudah lewat dan hari barunya hari ini atau setelahnya;
    - hari barunya tidak ditempati kemunculan lain menurut aturan baru.

    Selain itu perpindahannya dibatalkan, dan kemunculannya kembali mengikuti aturan. Contohnya, latihan Senin yang terlewat dan dipindah ke Rabu tetap ada walaupun aturannya diganti hari Selasa.
    Syarat yang sama diperiksa saat kemunculan yang sudah selesai dibuka kembali, supaya perpindahan yang tidak cocok lagi tidak menahan hari yang terlihat kosong. Kemunculan yang tanggal aslinya tidak lagi dihasilkan aturan tidak bisa dikembalikan (`invalid_occurrence`), karena di sana ia akan hilang. Ia masih bisa dipindah ke hari lain.
26. **Tugas sekali yang menjadi berulang**: rencananya pindah ke kemunculan di hari yang sama. Kalau aturannya tidak punya hari itu, rencananya dilepas, karena tugasnya sekarang punya hari sendiri. Sebaliknya, saat aturan dihapus, perpindahan yang belum selesai ikut hilang.

### Kegiatan berulang

27. Aturannya memakai `internal/recurrence`, dihitung dalam hari pengguna. Tanggal mulai harus cocok dengan aturannya, supaya kegiatan pertama tidak diam-diam terlewat.
28. **Satu kemunculan bisa dipindah atau dibatalkan** di tabel `calendar_event_occurrences`, dengan kunci tanggal asli. Judul dan catatannya tetap milik kegiatan induknya. Berbeda dari tugas, kemunculan boleh dipindah ke hari yang sudah punya kemunculan lain, karena kegiatan dibedakan oleh jamnya.
29. **Mengubah kegiatan berlaku untuk seluruh rangkaian**, termasuk yang sudah lewat. Untuk menjaga jadwal lama, akhiri yang lama dengan `UNTIL` dan buat yang baru. Pengecualian yang tanggalnya tidak lagi dihasilkan aturan baru dihapus. Perpindahan juga dihapus saat kegiatan berganti antara berjam dan seharian.

### Endpoint

| Endpoint | Guna |
| --- | --- |
| `GET /api/calendar?from=&to=` | kegiatan, tugas, dan tenggat dalam rentang |
| `GET`, `POST /api/calendar/events` | daftar (termasuk arsip) dan membuat kegiatan |
| `GET`, `PATCH /api/calendar/events/{id}` | membaca, mengubah, mengarsipkan, memulihkan |
| `PATCH /api/calendar/events/{id}/occurrences/{date}` | memindah, membatalkan, atau mengembalikan satu kemunculan |
| `PATCH /api/tasks/{id}/occurrences/{date}` | rencana satu kemunculan tugas, atau `null` untuk mengembalikan |
| `plan` di `POST` dan `PATCH /api/tasks` | rencana tugas sekali |
| `GET /api/tasks?unscheduled=true` | tugas yang belum dijadwalkan |

`/api/events` sudah dipakai live update (ADR 0018), jadi kegiatan ada di bawah `/api/calendar`. Semua perubahan diterbitkan lewat `RequireUser` tanpa kode tambahan.

### Modul lain

30. Kegiatan ikut diekspor, diimpor, dicari (`event`), dan bisa ditautkan dengan `[[event:<id>|teks]]`. Catatan kegiatan belum menjadi asal tautan, sama seperti catatan tugas (ADR 0013).

## Alternatif yang tidak dipilih

- **Tabel terpisah untuk kemunculan yang dipindah** membuat status dan perpindahan satu kemunculan berada di dua baris yang bisa tidak cocok.
- **Mengubah `occurrence_date` saat dipindah** menghilangkan tanggal aslinya. Aturan akan menghasilkannya lagi, jadi kemunculannya berlipat.
- **Menyimpan tenggat sebagai kegiatan** membuat tanggalnya bisa berbeda dari goal atau tugasnya.
- **Membatalkan semua perpindahan saat aturan berubah** lebih sederhana, tetapi membuang rencana yang masih masuk akal.
- **Menyimpan zona waktu per kegiatan** seperti Google Calendar lebih tepat untuk orang yang sering berpindah. Pengguna meminta jam lokalnya sendiri, dan satu zona per pengguna sudah cukup.

## Konsekuensi

- Pindah zona waktu menggeser jam kegiatan sekali, tetapi tidak menggeser rencana tugas dan kegiatan berulang.
- Kemunculan yang terus dipindah maju tidak pernah dianggap terlewat. Ini disengaja (prinsip "memaafkan, bukan menghukum").
- Setelah aturan berubah, satu tugas bisa punya dua kemunculan di hari yang sama, misalnya yang sudah selesai setelah dipindah dan yang baru dari aturan baru. Keduanya dibedakan oleh tanggal aslinya.
- Jam kedua dari jam yang berulang saat jam zona dimundurkan tidak bisa dipilih.
- Tugas berulang tidak punya jam tetap. Jam diberikan per kemunculan.
- Rangkuman pagi belum menyebut kegiatan.
- Membatalkan migration 00020 menghapus semua rencana tugas dan perpindahan kemunculan. Kemunculannya kembali ke tanggal aslinya.
- Membatalkan migration 00022 menghapus kegiatan berulang, karena skema sebelumnya tidak bisa menyimpannya.
