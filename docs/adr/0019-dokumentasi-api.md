# ADR 0019: Dokumentasi API

- **Status**: Diterima
- **Tanggal**: 2026-12-23

## Konteks

API-nya sudah punya puluhan operasi, dan satu-satunya penjelasannya adalah kode Go dan klien TypeScript. Pemilik project, perekrut, dan agent lain butuh satu tempat untuk melihat isi permintaan, jawaban, dan kode error. Dokumentasi yang ditulis terpisah biasanya pelan-pelan tidak cocok lagi dengan kodenya, dan tidak ada yang menyadarinya.

## Keputusan

1. **Satu file OpenAPI 3.1 yang ditulis tangan**, `docs/api/openapi.yaml`, dalam bahasa Inggris. Aturan yang berlaku di banyak endpoint (batas hari, bentuk error, arsip, halaman) dijelaskan sekali di awal file.
2. **Test menjaga file dan server tetap sama.** Ketiganya ada di `backend/cmd/api`:
   - `TestDocsListEveryRoute` membandingkan daftar route di router dengan daftar operasi di file, dua arah. Test ini tidak butuh database.
   - `TestDocsFileIsValid` memeriksa file terhadap aturan OpenAPI, termasuk contoh-contohnya.
   - `TestDocsMatchTheServer` mengirim permintaan sungguhan ke router dengan database test, lalu mencocokkan permintaan dan jawabannya dengan file.
3. **Objek di file tertutup.** Field yang tidak tercatat membuat test gagal, jadi field baru di struct Go tidak bisa lewat diam-diam. Skema yang dipakai lewat `allOf` memakai `unevaluatedProperties: false`, karena `additionalProperties: false` tidak melihat ke dalam `allOf`.
4. **Kode error ditulis sebagai enum per operasi dan status.** Kode yang tidak tercatat membuat test gagal.
5. **Isi file juga harus pernah terlihat.** Test mencatat setiap status, kode error, parameter query, dan field, termasuk saat nilainya `null` atau tidak dikirim. Yang tertulis di file tetapi tidak pernah muncul membuat test gagal, jadi baris yang sudah usang ikut ketahuan. Pengecualiannya ada di `docsNotCovered` beserta alasannya. Header jawaban juga diperiksa: yang tidak tercatat di operasinya dan bukan header umum (`docsHeaders`) membuat test gagal.
6. **Validatornya `kin-openapi`, hanya untuk test.** Lisensinya MIT, mendukung OpenAPI 3.1, dan menambah 5 modul di `go.mod` (termasuk dirinya). Pilihan lain, `libopenapi` dengan `libopenapi-validator`, membawa sekitar dua kali lebih banyak. Kode server tidak mengimpornya, jadi ia tidak ikut ke binary.
7. **`run()` di `main.go` dipecah** menjadi `newRouter` dan `serve`, supaya test memakai router yang sama persis dengan server. Test mengisi semua field `config.Config`, karena ada route yang baru muncul setelah pengaturannya diisi. Field baru yang masih kosong membuat test gagal.

## Menambah endpoint

1. Daftarkan route-nya seperti biasa. `go test ./cmd/api -run TestDocsListEveryRoute` gagal dan menyebut route yang belum tercatat.
2. Tulis operasinya di `docs/api/openapi.yaml` di bawah `paths`. Contoh terdekat biasanya endpoint lain di modul yang sama. Pakai ulang `components`, dan tutup setiap objek baru. Operasi yang mengubah data pengguna juga merujuk parameter `ClientId` (ADR 0018); test menyebutnya kalau lupa.
3. Kirim permintaannya di `openapi_contract_test.go`: `p.ok` untuk yang berhasil dan `p.refused` untuk setiap kode error. Error umum (belum login, situs lain, query atau JSON rusak, ID yang bukan ID, database mati) sudah dikirim otomatis ke semua operasi.
4. Jalankan `go test ./cmd/api -run TestDocs` dengan `TEST_DATABASE_URL`. Pesannya menyebut apa yang belum cocok.

## Alternatif yang tidak dipilih

- **Membuat file dari komentar di kode** (misalnya swaggo) memindahkan dokumentasi ke komentar, yang sama mudahnya usang karena tidak ada yang memeriksanya terhadap jawaban server.
- **Framework yang menghasilkan spesifikasi dari tipe Go** (misalnya Huma) mengharuskan semua handler ditulis ulang, dan kode error per operasi tetap harus ditulis tangan.
- **Membuat handler dari spesifikasi** (misalnya oapi-codegen) juga menulis ulang semua handler yang sudah ada.
- **Penganalisis kode untuk mencari kode error** rumit dan mudah salah. Permintaan sungguhan memberi jawaban yang sama dengan lebih sederhana.
- **Halaman dokumentasi di server** menambah endpoint yang harus dijaga, padahal pembacanya sudah punya akses ke repo.

## Konsekuensi

- Mengubah API berarti mengubah tiga tempat: kode, file, dan test kontrak. CI gagal kalau salah satunya tertinggal.
- Login Google yang berhasil tidak bisa diuji tanpa Google. Yang diuji hanya awal login dan kegagalannya.
- **Yang tidak tertangkap test**, jadi harus dibaca manusia saat review:
  - kode error, field opsional, atau nilai enum baru yang tidak pernah muncul di test;
  - field permintaan dan parameter query baru yang tidak tercatat;
  - nilai bawaan dan batas `limit`, batas ukuran isi permintaan, dan batas panjang teks;
  - route yang justru hilang saat sebuah pengaturan diisi, atau yang hanya ada di `APP_ENV=production`;
  - penjelasan dalam kalimat. Review pertama menemukan empat kalimat yang salah, padahal semua test lulus.
- Test kontraknya mengirim sekitar seribu permintaan ke database. Lamanya sekitar 6 detik di laptop yang tidak sibuk, dan bisa berkali lipat saat database test dipakai bersama.
