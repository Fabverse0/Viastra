# Panduan deploy Viastra

Panduan ini membawa Viastra dari laptop ke `https://viastra.pages.dev`, semuanya gratis. Ikuti urut dari atas. Semua perintah dijalankan di **PowerShell**, dari folder project.

Tampilan dashboard tiap layanan sering berubah. Kalau nama tombolnya tidak persis sama, cari yang artinya sama.

## Sebelum mulai

**Tiga aturan:**

1. **Jangan pernah menambahkan kartu pembayaran**, di layanan mana pun. Tanpa kartu, kuota yang habis hanya membuat layanannya berhenti sementara. Dengan kartu, kamu bisa ditagih. Kalau ada halaman yang memaksa minta kartu, berhenti dan tanyakan dulu.
2. **Rahasia tidak boleh masuk chat (termasuk chat dengan AI), screenshot, atau file di repo.** Rahasia itu alamat database, client secret Google, kunci, token, dan alamat deploy hook.
3. Simpan salinan rahasia di **password manager**. Jangan di catatan biasa.

**Clipboard Windows** bisa menyimpan riwayat (Win+V) dan menyalinnya ke perangkat lain. Selama setup, matikan dulu di Settings > System > Clipboard. Setelah selesai, kosongkan:

```powershell
Set-Clipboard -Value $null
```

**Yang harus sudah ada:**

- Akun Cloudflare, Render, Neon, dan cron-job.org.
- File deploy (`render.yaml` dan `.github/workflows/deploy.yml`) sudah ada di `main` di GitHub. Setelah digabung, workflow **Deploy** jalan sekali dan langsung selesai dengan tulisan "Deploy skipped". Itu wajar, karena rahasianya belum diisi.
- Node.js 22.19 atau lebih baru. Cek dengan `node -v`.

## Daftar nilai

| Nama | Dari mana | Ditaruh di mana |
| --- | --- | --- |
| `DATABASE_URL` (alamat **pooled**) | Neon | Render |
| `NEON_DIRECT_URL` (alamat **direct**) | Neon | GitHub |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | `.env` di laptop, atau Google Console | Render |
| `ALLOWED_EMAILS` | email Google kamu | Render |
| `INTEGRATION_ENCRYPTION_KEYS` | dibuat di langkah 2 | Render, password manager |
| `JOBS_TOKEN` | dibuat di langkah 2 | Render, cron-job.org, password manager |
| `VAPID_PRIVATE_KEY` | dibuat di langkah 2 | Render, password manager |
| `RENDER_DEPLOY_HOOK_URL` | Render | GitHub |
| `BACKEND_URL` (alamat backend di Render) | Render | Cloudflare Pages, GitHub |
| `CLOUDFLARE_API_TOKEN`, `CLOUDFLARE_ACCOUNT_ID` | Cloudflare | GitHub |

## 1. Neon (database)

1. Di Neon Console, buat project kalau belum ada: **PostgreSQL 19**, region **Singapore**.
2. Buka project itu, klik **Connect**.
3. Ada saklar **Connection pooling**. Ini yang menentukan jenis alamatnya:
   - **Menyala**: alamat **pooled**. Nama host-nya memuat `-pooler`. Dipakai aplikasi (Render).
   - **Mati**: alamat **direct**, tanpa `-pooler`. Dipakai migration (GitHub).
4. Yang disalin cuma **connection string**, yaitu teks yang diawali `postgresql://`. Kalau yang tampil diawali `psql`, ganti formatnya.

Untuk memastikan alamat yang ada di clipboard itu jenis yang mana, tanpa menampilkannya:

```powershell
$a = "$(Get-Clipboard)".Trim()
if ($a -notmatch '^postgres(ql)?://') { 'BUKAN alamat database' } elseif (([uri]$a).Host -like '*-pooler.*') { 'POOLED: untuk DATABASE_URL di Render' } else { 'DIRECT: untuk NEON_DIRECT_URL di GitHub' }
Remove-Variable a
```

Alamatnya tidak perlu disimpan sekarang. Nanti disalin lagi dari halaman yang sama.

## 2. Membuat tiga rahasia

`JOBS_TOKEN`, `INTEGRATION_ENCRYPTION_KEYS`, dan `VAPID_PRIVATE_KEY` dibuat dengan perintah yang sama. Hasilnya langsung ke clipboard dan tidak tampil di layar:

```powershell
$b = New-Object byte[] 32; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); Set-Clipboard ([Convert]::ToBase64String($b)); Remove-Variable b
```

Lakukan tiga kali, satu per rahasia:

1. Jalankan perintahnya.
2. Tempel (Ctrl+V) ke password manager dengan nama rahasianya.

Ketiganya harus **berbeda**, dan jangan pakai nilai yang ada di `.env` laptop. Di langkah 3, salin satu per satu dari password manager.

Kalau `INTEGRATION_ENCRYPTION_KEYS` hilang, sambungan GitHub, WakaTime, dan Obsidian harus dibuat ulang.

## 3. Render (backend)

Client ID dan client secret Google sudah ada di `.env` laptop. Fungsi ini menyalin satu nilai ke clipboard tanpa menampilkannya. Tempel dulu ke PowerShell:

```powershell
function Copy-EnvValue($nama) {
  $baris = Get-Content .env | Where-Object { $_ -like "$nama=*" } | Select-Object -First 1
  $nilai = if ($baris) { $baris.Substring($nama.Length + 1).Trim().Trim('"') }
  if ($nilai) { Set-Clipboard $nilai; "$nama sudah di clipboard" } else { "$nama kosong atau tidak ada di .env" }
}
```

Lalu, setiap kali perlu:

```powershell
Copy-EnvValue GOOGLE_CLIENT_ID
Copy-EnvValue GOOGLE_CLIENT_SECRET
```

Sekarang buat layanannya:

1. Di Render Dashboard, klik **New** lalu **Blueprint**.
2. Sambungkan akun GitHub, beri akses ke repo `viastra` saja, lalu pilih repo itu dan branch `main`.
3. Render membaca `render.yaml` dan meminta nilai-nilai ini:

   | Nama | Isi |
   | --- | --- |
   | `DATABASE_URL` | alamat **pooled** dari Neon |
   | `GOOGLE_CLIENT_ID` | dari `.env` |
   | `GOOGLE_CLIENT_SECRET` | dari `.env` |
   | `ALLOWED_EMAILS` | email Google kamu. Lebih dari satu dipisah koma |
   | `INTEGRATION_ENCRYPTION_KEYS` | dari langkah 2 |
   | `JOBS_TOKEN` | dari langkah 2 |
   | `VAPID_PRIVATE_KEY` | dari langkah 2 |
   | `MCP_TRUSTED_PROXIES` | biarkan kosong |

4. Klik **Apply** atau **Deploy Blueprint**, lalu tunggu sampai statusnya **Live**. Build pertama bisa beberapa menit. Database masih kosong, jadi aplikasinya belum bisa dipakai. Itu wajar.

Render hanya menanyakan nilai-nilai ini **sekali**. Mengubahnya nanti lewat menu **Environment** di layanannya.

Kalau Blueprint minta kartu pembayaran, batalkan. Buat **New > Web Service** dengan isian ini: repo `viastra`, branch `main`, language **Docker**, root directory `backend`, region **Singapore**, plan **Free**, health check path `/api/live`, Auto-Deploy **Off**. Lalu isi environment variable persis seperti di `render.yaml`.

Setelah jadi, catat dua hal dari halaman layanan `viastra-api`:

- **Alamatnya** di bagian atas halaman, bentuknya `https://viastra-api.onrender.com` (bisa ada tambahan huruf acak). Ini `BACKEND_URL`. **Tanpa garis miring di akhir.**
- **Deploy Hook** di **Settings**. Ini rahasia, dipakai di langkah 5.

Pastikan juga di Settings, **Auto-Deploy** berstatus **Off**.

Cek dari laptop (ganti alamatnya dengan punyamu). Jawabannya berisi `status : ok`:

```powershell
Invoke-RestMethod https://viastra-api.onrender.com/api/live
```

## 4. Cloudflare Pages (frontend)

### Siapkan project

Kalau project `viastra` sudah dibuat lewat dashboard, lewati baris terakhir.

```powershell
cd frontend
npm ci
npx wrangler login
npx wrangler pages project create viastra --production-branch main
```

`wrangler login` membuka browser. Klik **Allow**.

Lihat alamat yang dicetak setelah project dibuat. **Harus `https://viastra.pages.dev`.** Kalau ada tambahan huruf, nama itu sudah dipakai orang lain: berhenti di sini, karena `render.yaml`, workflow, dan Google perlu diubah dulu.

### Isi `BACKEND_URL`

Salin alamat backend dari Render, lalu:

```powershell
npx wrangler pages secret put BACKEND_URL --project-name viastra
```

Saat diminta nilainya, tempel alamatnya (tidak tampil di layar) lalu Enter. Lewat dashboard juga bisa: **Workers & Pages** > `viastra` > **Settings** > **Variables and Secrets**, tipe **Secret**.

Rahasia Pages baru berlaku di deploy **sesudahnya**, jadi isi ini sebelum langkah 6.

```powershell
cd ..
```

### Account ID

```powershell
cd frontend; npx wrangler whoami; cd ..
```

Cari tabel yang memuat **Account ID**. Output-nya juga menampilkan email, jadi jangan di-screenshot.

### API token

1. Di dashboard Cloudflare, buka **My Profile** > **API Tokens** > **Create Token**.
2. Pilih **Create Custom Token** (**Get started**).
3. Nama: `viastra-deploy`.
4. **Permissions**: hanya satu baris: **Account** · **Cloudflare Pages** · **Edit**.
5. **Account Resources**: **Include** · akun kamu saja.
6. **Continue to summary** > **Create Token**.

Tokennya hanya tampil sekali. Biarkan halamannya terbuka sampai langkah 5 selesai, atau simpan di password manager.

## 5. GitHub (rahasia untuk deploy)

1. Di repo GitHub: **Settings** > **Environments** > **New environment**, beri nama persis `production`. Kalau sudah ada, buka saja.
2. Di **Deployment branches and tags**, pilih **Selected branches and tags**, lalu tambahkan `main`. Ini membuat rahasianya hanya bisa dipakai dari `main`.
3. Di **Environment secrets**, klik **Add secret** lima kali:

   | Nama (persis) | Isi |
   | --- | --- |
   | `NEON_DIRECT_URL` | alamat **direct** dari Neon (tanpa `-pooler`) |
   | `RENDER_DEPLOY_HOOK_URL` | Deploy Hook dari Render |
   | `BACKEND_URL` | alamat backend di Render, sama dengan yang di Pages |
   | `CLOUDFLARE_API_TOKEN` | token dari langkah 4 |
   | `CLOUDFLARE_ACCOUNT_ID` | Account ID dari langkah 4 |

## 6. Deploy pertama

1. Di repo GitHub: tab **Actions** > **Deploy** (di daftar kiri) > **Run workflow**, pilih branch `main`, lalu **Run workflow**.
2. Tunggu sekitar 10 menit. Urutannya: build frontend, migration database, deploy backend, tunggu backend baru, deploy frontend, lalu cek lewat `viastra.pages.dev`.
3. Semua langkah harus hijau.

Kalau workflow hijau tapi isinya "Deploy skipped", buka pesannya. Biasanya ada nama rahasia yang salah ketik.

Kalau ada yang merah:

| Langkah yang gagal | Yang diperiksa |
| --- | --- |
| Migrate the database | `NEON_DIRECT_URL` |
| Start the deploy on Render | `RENDER_DEPLOY_HOOK_URL` |
| Wait for the new backend | log di Render, dan `BACKEND_URL` di GitHub |
| Deploy the frontend | token dan Account ID Cloudflare |
| Check the way through Pages | `BACKEND_URL` di Pages. Perbaiki, lalu jalankan workflow lagi |

## 7. Google (alamat login)

1. Buka <https://console.cloud.google.com/auth/clients> dan klik OAuth client Viastra.
2. Di **Authorized redirect URIs**, klik **Add URI** dan isi:

   ```text
   https://viastra.pages.dev/api/auth/google/callback
   ```

3. **Jangan hapus** yang lokal (`http://localhost:5173/api/auth/google/callback`), supaya di laptop tetap bisa login.
4. **Save**. Perubahannya kadang baru berlaku beberapa menit kemudian.

Sekarang buka `https://viastra.pages.dev` dan coba masuk. **Jangan membuat data apa pun dulu** kalau kamu mau memindahkan data dari laptop (langkah 9).

## 8. cron-job.org (pengingat dan pembangun server)

Server gratis Render tidur setelah 15 menit tidak ada kunjungan, dan butuh sekitar 1 menit untuk bangun. Dua cronjob ini mengurusnya. Keduanya memanggil **alamat Render langsung**, bukan `viastra.pages.dev`, supaya pengingat tetap jalan walaupun frontend sedang bermasalah.

Atur zona waktu akun (atau tiap cronjob) ke **Asia/Jakarta**.

### Cronjob 1: jalankan job

| Isian | Nilai |
| --- | --- |
| Judul | `Viastra jobs` |
| URL | `https://viastra-api.onrender.com/api/internal/jobs/run` |
| Jadwal | custom, isi crontab `0,30 5-23 * * *` (tiap 30 menit, pukul 05.00 sampai 23.30) |
| Request method (tab Advanced) | **POST** |
| Header (tab Advanced) | nama `Authorization`, isi `Bearer ` diikuti `JOBS_TOKEN` |

Perhatikan: ada **satu spasi** setelah `Bearer`. Ketik `Bearer ` dulu, lalu tempel tokennya dari password manager.

### Cronjob 2: jaga server tetap bangun

| Isian | Nilai |
| --- | --- |
| Judul | `Viastra bangun` |
| URL | `https://viastra-api.onrender.com/api/live` |
| Jadwal | custom, isi crontab `*/10 5-23 * * *` (tiap 10 menit, pukul 05.00 sampai 24.00) |

### Yang wajar terjadi

Antara tengah malam dan pukul 05.00 server boleh tidur, jadi pengingat dan sinkronisasi juga berhenti di jam itu. cron-job.org hanya menunggu 30 detik, jadi panggilan pertama pukul 05.00 **bisa tercatat gagal** (timeout) saat server baru bangun. Panggilan berikutnya normal lagi.

Karena itu, **jangan** nyalakan email untuk setiap kegagalan. Nyalakan email kalau **cronjob dinonaktifkan**. cron-job.org mematikan cronjob yang gagal lebih dari 25 kali berturut-turut.

Coba cronjob 1 dengan tombol **Test run** saat server bangun. Jawabannya harus **200**. Kalau **404**, `JOBS_TOKEN` di Render kosong. Kalau **401**, token di header tidak sama. Kalau **500**, ada job yang gagal: lihat log di Render.

## 9. Memindahkan data dari laptop

Lakukan ini **segera setelah login pertama**, sebelum membuat apa pun. Pemulihan hanya bisa di akun kosong. Area bawaan yang belum diubah boleh ada. Kalau kamu memang mulai dari nol, lewati langkah ini.

1. Di laptop, jalankan Viastra lokal seperti biasa.
2. **Pengaturan** > **Data** > **Unduh semua data**. Kamu dapat file ZIP.
3. Buka `https://viastra.pages.dev`, masuk, lalu **Pengaturan** > **Data** > **Pulihkan data**.
4. Pilih ZIP-nya, klik **Periksa file**, baca hasilnya, lalu **Konfirmasi pemulihan**.
5. Sambungkan lagi GitHub, WakaTime, dan Obsidian, buat lagi token AI kalau dipakai, dan nyalakan lagi notifikasi. Itu semua sengaja tidak ikut di ZIP.

ZIP itu berisi data pribadi. Setelah selesai, simpan di tempat aman atau hapus.

Setelah ini, pakai yang online. Data yang ditambahkan di laptop tidak ikut pindah.

## 10. Cek setelah deploy

Di laptop:

```powershell
Invoke-RestMethod https://viastra.pages.dev/api/live
```

Jawabannya berisi `version` (nomor commit). Database-nya terbukti jalan kalau kamu bisa masuk. `/api/health` sengaja tidak ada di sini, karena memanggilnya membangunkan Neon.

Di browser laptop:

- Masuk dengan Google, lalu keluar, lalu masuk lagi.
- Buat satu tugas, muat ulang halaman, tugasnya masih ada.
- Buka halaman lain (misalnya Goal), lalu muat ulang di situ. Halamannya harus tampil, bukan 404.

Di HP Android:

1. Buka `https://viastra.pages.dev` di **Chrome**, lalu masuk.
2. Menu titik tiga > **Instal aplikasi** (atau **Tambahkan ke layar utama**).
3. Buka dari ikon di layar utama. Tampilannya tanpa address bar.
4. Ubah sesuatu di laptop. Di HP, halamannya ikut berubah sendiri dalam beberapa detik.
5. Di **Pengaturan** > **Notifikasi perangkat**, daftarkan HP ini, lalu **Kirim tes ke semua perangkat**.

Kalau dibuka saat server tidur, muncul pesan bahwa server sedang bangun. Tunggu sekitar 1 menit, aplikasinya mencoba lagi sendiri.

## Deploy berikutnya

Tidak perlu apa-apa. Setiap kali perubahan digabung ke `main` dan **CI** lulus, workflow **Deploy** jalan sendiri. Kalau mau mengulang deploy, pakai **Run workflow** seperti di langkah 6. Commit yang CI-nya belum lulus ditolak.

Kalau yang diubah hanya nilai di Render (menu **Environment**), pilih tombol simpan yang sekaligus men-deploy. Kalau yang diubah `BACKEND_URL` di Pages, jalankan workflow Deploy lagi.

## Kembali ke versi sebelumnya

**Cara yang paling aman:** batalkan perubahannya di GitHub (tombol **Revert** di pull request), lalu gabungkan. Deploy jalan seperti biasa.

**Cara cepat, kalau aplikasinya rusak sekarang:**

1. Render > `viastra-api` > **Deploys** (atau **Events**) > pilih deploy yang masih baik > **Rollback**. Di paket gratis, hasil build lama hanya disimpan 7 hari. Kalau tombolnya tidak ada, pakai **Manual Deploy** > **Deploy a specific commit**.
2. Cloudflare > **Workers & Pages** > `viastra` > **Deployments** > titik tiga di versi yang sama > **Rollback to this deployment**.

Kembalikan **keduanya** ke versi yang sama. Penggabungan berikutnya ke `main` akan men-deploy versi terbaru lagi.

Database **tidak** ikut mundur. Perubahan struktur database tetap ada. Jangan menjalankan `goose down` di Neon tanpa dibahas dulu, karena data bisa hilang.

## Kalau kuota habis

| Layanan | Jatah gratis | Kalau habis |
| --- | --- | --- |
| Render | 750 jam menyala per bulan untuk seluruh akun | Backend dimatikan sampai bulan depan |
| Render | bandwidth dan menit build bulanan (lihat halaman **Billing**) | Tanpa kartu: layanan dimatikan, atau build baru ditolak dan versi lama tetap jalan |
| Neon | 100 CU-jam komputasi per bulan | Database berhenti sampai bulan depan. Data tidak hilang |
| Neon | 5 GB transfer keluar per bulan | Database berhenti sampai bulan depan |
| Cloudflare | 100.000 panggilan `/api` per hari | `/api` tidak bisa dipakai sampai pukul 07.00 WIB. Lihat **Settings** > **Runtime** > **Fail open / closed** di project Pages |

Dengan jadwal cron di atas, Render menyala sekitar 670 jam dalam bulan 31 hari. Sisanya tidak banyak, jadi **jangan menambah layanan gratis lain di akun Render yang sama**, dan jangan memperpanjang jam cronjob 2 tanpa menghitung ulang. Angka bisa berubah, jadi sesekali lihat halaman pemakaian di Render dan Neon, terutama di bulan pertama.

Kuota habis tidak pernah boleh diatasi dengan menambahkan kartu.

## Backup

Setelah pindah ke Neon, datamu tidak lagi ada di laptop, jadi sumber backupnya juga harus diganti.

1. Isi `BACKUP_NEON_URL` di `.env` laptop dengan alamat **langsung** dari Neon (Connection pooling dimatikan, jadi tidak ada `-pooler`). Biarkan `sslmode=require` tetap ada.
2. Pastikan `BACKUP_PASSPHRASE` terisi dan salinannya ada di password manager.
3. Nyalakan Docker dan container postgres di laptop, lalu jalankan:

   ```powershell
   .\backup.ps1 -Source neon
   ```

Container di laptop dibutuhkan karena setiap backup langsung dicoba dipulihkan di situ. File yang gagal dipulihkan tidak disimpan.

Kalau sudah punya jadwal di Task Scheduler, ganti argumen `create` menjadi `-Source neon`. Kalau tidak, yang ter-backup masih database lama di laptop.

Untuk memulihkan, pakai `.\backup.ps1 restore backups\viastra-neon-<...>.dump.age viastra_pulih`. Perintah ini hanya menulis ke laptop, tidak pernah ke Neon.

Kalau isi Neon hilang dan harus dikembalikan:

1. Pulihkan backup ke laptop dengan perintah di atas, lalu ikuti "Memulihkan lalu pindah ke hasilnya" di README sampai Viastra lokal menampilkan datanya.
2. Siapkan database Neon yang kosong dan jalankan workflow **Deploy**, supaya tabelnya dibuat.
3. Pindahkan datanya seperti langkah 9: **Unduh semua data** di laptop, lalu **Pulihkan data** di yang online.

File backup ada di laptop yang sama. Salin sesekali ke tempat lain, misalnya flashdisk. Isinya sudah terenkripsi.

Penjelasan lengkapnya ada di README, bagian "Backup dan pemulihan".
