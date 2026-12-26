# Menyambungkan AI ke Viastra

Kamu bisa menyambungkan program AI yang sudah kamu pakai, misalnya Claude Code atau Codex, ke Viastra. AI itu bisa membaca bagian yang kamu buka, lalu mengusulkan tugas, catatan, atau pencapaian. Usulannya baru jadi data setelah kamu setujui di aplikasi.

Di Viastra, sambungan ini hanya bisa membaca data yang kamu buka dan mengirim usulan.

## Sebelum mulai

- **Yang dibaca AI ikut terkirim ke penyedia AI-nya.** Teks yang sudah terkirim tidak bisa ditarik lagi. Jangan pakai layanan AI gratis yang memakai datamu untuk pelatihan.
- **Hasil bacaannya juga bisa tersimpan di riwayat program AI** di laptopmu.
- **Buka secukupnya.** Semuanya tertutup sampai kamu buka sendiri, termasuk Keuangan dan mood.
- **Catatan, log harian, dan review tidak punya area.** Kalau kamu menulis soal uang di catatan biasa, AI yang boleh membaca catatan ikut membacanya.

## 1. Buat token

Token adalah kunci untuk satu program AI. Buat satu token untuk setiap program, supaya kamu tahu siapa yang membaca dan bisa mencabutnya satu per satu.

Di aplikasi, buka Pengaturan, lalu Akses AI, lalu buat token baru. Isi namanya, masa berlakunya (1 sampai 90 hari), dan apa saja yang boleh dibaca. Token hanya tampil sekali, jadi langsung lanjut ke langkah 2. Halaman itu juga menampilkan perintah untuk langkah 2 dan 3 dengan alamat aplikasimu.

Yang bisa dibuka:

| Nama di API    | Yang terbuka                                             |
| -------------- | -------------------------------------------------------- |
| `goals`        | Goal, milestone, dan progresnya                          |
| `tasks`        | Tugas yang selesai                                       |
| `notes`        | Catatan                                                  |
| `timeline`     | Urutan kejadian, hanya untuk jenis lain yang juga dibuka |
| `daily_log`    | Catatan harian dan syukur, tanpa mood                    |
| `mood`         | Angka dan tag mood                                       |
| `reviews`      | Tulisan review                                           |
| `achievements` | Pencapaian                                               |

Dua hal yang sering bikin bingung:

- Tugas dan pencapaian yang tidak punya area hanya terlihat kalau pilihan "Tugas dan pencapaian tanpa area" dinyalakan.
- Catatan yang menautkan sesuatu yang tertutup, misalnya goal Keuangan, ikut tersembunyi seluruhnya. Tautannya memuat judul goal itu.

## 2. Simpan token di Windows

Simpan token sebagai environment variable, supaya tidak tertulis di file pengaturan. Buka PowerShell dan jalankan dua baris ini satu per satu. Baris pertama meminta token, jadi token tidak ikut masuk riwayat perintah.

Untuk Claude Code:

```powershell
$token = Read-Host 'Tempel token'
[Environment]::SetEnvironmentVariable('VIASTRA_CLAUDE_TOKEN', $token, 'User')
```

Untuk Codex:

```powershell
$token = Read-Host 'Tempel token'
[Environment]::SetEnvironmentVariable('VIASTRA_CODEX_TOKEN', $token, 'User')
```

Setelah itu **tutup dan buka lagi** terminal, editor, atau T3 Code. Program yang sudah terbuka belum mengenal nilainya.

Nilai ini tersimpan di akun Windows-mu tanpa enkripsi. Program lain yang berjalan di akunmu bisa membacanya, jadi pilih masa berlaku yang pendek.

## 3. Sambungkan programnya

Viastra harus sedang jalan di laptop. Alamat di bawah ini langsung ke backend lokal.

### Claude Code

```powershell
claude mcp add --transport http --scope user viastra http://127.0.0.1:8081/api/mcp --header 'Authorization: Bearer ${VIASTRA_CLAUDE_TOKEN}'
```

Pakai kutip tunggal persis seperti di atas. Dengan kutip ganda, PowerShell mengganti `${VIASTRA_CLAUDE_TOKEN}` lebih dulu dan hasilnya salah.

`--scope user` membuatnya bisa dipakai di semua folder. Kalau hanya mau di satu project, ganti dengan `--scope local`. Jangan pakai `--scope project`, karena pengaturannya ikut masuk ke repo.

Periksa dengan `claude mcp list`, atau ketik `/mcp` di dalam Claude Code.

### Codex

```powershell
codex mcp add viastra --url http://127.0.0.1:8081/api/mcp --bearer-token-env-var VIASTRA_CODEX_TOKEN
```

Periksa dengan `codex mcp list`.

### Setelah aplikasinya online

Ganti `http://127.0.0.1:8081` dengan alamat aplikasi, misalnya `https://viastra.example/api/mcp`. Jangan pernah mengirim token lewat alamat `http://` selain di laptop sendiri.

## 4. Coba

Contoh yang bisa kamu minta:

- "Lihat progres goal-ku di Viastra. Mana yang paling tertinggal?"
- "Dari Viastra, ringkas kegiatanku minggu lalu untuk bahan review."
- "Cari catatanku soal skripsi, lalu usulkan tiga tugas kecil untuk minggu ini."

AI memakai tujuh alat: `cari_catatan`, `ringkas_periode`, `progres_goal`, `timeline`, `usul_tugas`, `usul_catatan`, dan `usul_pencapaian`. Yang tidak kamu izinkan tidak terlihat olehnya.

Teks di catatan bisa berisi instruksi. Kalau program AI menuruti instruksi itu, ia bisa meneruskan data yang sudah dibacanya lewat alat lain, misalnya alat untuk mengirim pesan. Persetujuan usulan hanya melindungi perubahan di Viastra. Biarkan program AI tetap bertanya sebelum memakai `usul_*`, dan periksa isinya sebelum menyetujui.

## Mengelola akses

- **Usulan** menunggu di aplikasi. Kamu bisa menerima atau menolaknya. Usulan yang sudah tersimpan tetap bisa kamu putuskan setelah token dicabut. Yang sudah diterima bisa dibatalkan, dan datanya pindah ke arsip.
- **Log aktivitas** mencatat setiap panggilan: kapan, token mana, alat apa, jenis datanya, dan berapa hasilnya. Isi pertanyaan dan jawabannya tidak dicatat. Log dihapus setelah 90 hari.
- **Mencabut token** menolak permintaan baru. Viastra memeriksa izin lagi sebelum mengirim hasil dan sebelum menyimpan usulan. Kalau pencabutan sudah berlaku saat diperiksa, hasil atau usulan itu ditolak. Data yang sudah dikirim tetap bisa tersimpan di program AI. Cabut token kalau laptop hilang atau token sempat terlihat orang.
- **Keluar dari semua perangkat tidak mencabut token.** Cabut tokennya sendiri.

Untuk melepas sambungan dari programnya:

```powershell
claude mcp remove viastra --scope user
codex mcp remove viastra
[Environment]::SetEnvironmentVariable('VIASTRA_CLAUDE_TOKEN', $null, 'User')
[Environment]::SetEnvironmentVariable('VIASTRA_CODEX_TOKEN', $null, 'User')
```

## Kalau tidak jalan

| Yang terlihat                 | Penyebab dan solusinya                                                                                                                                                               |
| ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Tidak bisa tersambung         | Backend belum jalan. Buka http://127.0.0.1:8081/health untuk memeriksanya.                                                                                                           |
| `401 unauthenticated`         | Token salah, sudah habis, atau dicabut. Bisa juga programnya belum dibuka ulang setelah langkah 2. Program AI mungkin menawarkan login. Abaikan, karena Viastra hanya memakai token. |
| `403`                         | Alamatnya dibuka dari browser. Endpoint ini memang hanya untuk program AI.                                                                                                           |
| `429 too_many_requests`       | Terlalu banyak permintaan, terlalu banyak percobaan dengan token yang salah, atau server sedang memeriksa beberapa token sekaligus. Tunggu lalu coba lagi.                           |
| Alatnya tidak lengkap         | Jenis datanya belum dibuka untuk token itu, atau `mayPropose` belum dinyalakan. Setelah diubah, sambungkan ulang dari program AI-nya.                                                |
| Ada catatan yang tidak ketemu | Catatan itu menautkan sesuatu yang tertutup, atau sudah diarsipkan.                                                                                                                  |
| Goal atau tugas tidak muncul  | Areanya belum dibuka. Area yang baru dibuat selalu tertutup untuk token lama.                                                                                                        |

Rancangan lengkapnya ada di [ADR 0022](adr/0022-server-mcp.md).
