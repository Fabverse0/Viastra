# ADR 0003: Login Google dengan Sesi di Database

- **Status**: Diterima
- **Tanggal**: 2026-12-19

## Konteks

Viastra butuh login. Frontend adalah SPA, sedangkan API ditulis dengan Go dan nantinya dihosting terpisah. Data di dalamnya pribadi, dan saat ini penggunanya hanya satu.

## Keputusan

1. **Satu alamat.** Browser mengakses frontend dan API dari alamat yang sama. Semua endpoint API ada di bawah `/api`. Di lokal, Vite meneruskannya ke backend. Di production, Cloudflare Pages Functions yang akan meneruskannya.
2. **Login lewat Google (OpenID Connect).** Backend menjalankan authorization code flow dengan PKCE, `state`, dan `nonce`. Pengguna dikenali dari `sub`, bukan email, karena email bisa berubah.
3. **Sesi disimpan di database.** Browser menyimpan token acak di cookie `HttpOnly`, `SameSite=Lax`. Database hanya menyimpan hash SHA-256 dari token itu.
4. **Sesi berlaku 30 hari** dan diperpanjang saat dipakai, paling sering sekali sehari.
5. **Hanya email di `ALLOWED_EMAILS` yang bisa masuk.** Daftar ini diperiksa saat login dan di setiap request.
6. **Token akses Google tidak disimpan**, karena login hanya membutuhkan identitas.

## Alternatif yang tidak dipilih

- **JWT di browser**: tidak bisa langsung dicabut, dan token di `localStorage` bisa dibaca script jahat.
- **Frontend dan API di alamat berbeda**: cookie-nya menjadi cookie pihak ketiga, yang diblokir sebagian browser.
- **Mengandalkan status "Testing" di Google**: pembatasan penguji tidak berlaku untuk aplikasi yang hanya meminta `openid`, `email`, dan `profile`.

## Konsekuensi

- Sesi bisa dicabut kapan saja, termasuk dari semua perangkat.
- Setiap request yang butuh login membaca database sekali.
- CORS tidak diperlukan. Request yang mengubah data dari situs lain ditolak oleh `http.CrossOriginProtection`.
- Izin Google Calendar dan Drive diminta terpisah di fase berikutnya, dan token-nya wajib dienkripsi.
- OAuth client yang tidak dipakai selama 6 bulan bisa dihapus Google.

## Diputuskan saat deploy

- Penerusan `/api` di Cloudflare Pages Functions.
