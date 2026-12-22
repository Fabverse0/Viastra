# ADR 0008: Validasi Zona Waktu

- **Status**: Diterima
- **Tanggal**: 2026-12-22

## Konteks

`time.LoadLocation` di Go membaca file zona dari sistem operasi lebih dulu. Hasilnya ikut bergantung pada filesystem: di filesystem yang tidak membedakan huruf besar dan kecil, `asia/jakarta` diterima, dan di Linux `Asia//Jakarta` juga diterima. Nama yang tersimpan lalu bisa gagal dimuat saat server pindah.

## Keputusan

`PATCH /api/me` menerima zona waktu hanya kalau memenuhi ketiganya:

1. Namanya sama persis dengan salah satu baris `pg_timezone_names` di PostgreSQL. Perbandingan di SQL selalu membedakan huruf.
2. `time.LoadLocation` bisa memuatnya, karena batas hari dihitung di Go.
3. Bukan nama yang bergantung pada pemasangan server (`localtime`, `posixrules`, dan awalan `posix/` atau `right/`), dan bukan `Factory`, penanda "zona belum diatur" yang ditolak `Intl` di browser.

Binary server sudah menyertakan `time/tzdata`, jadi zona yang tersimpan tetap bisa dimuat di container tanpa zoneinfo.

## Konsekuensi

- Daftar zona yang diterima mengikuti versi tzdata di database dan di Go. Zona yang baru ditambahkan IANA diterima setelah keduanya mengenalnya.
- Tidak ada daftar nama zona yang harus dirawat di repo.
- Membaca `pg_timezone_names` cukup lambat karena PostgreSQL membaca file zona. Ini diterima karena pengaturan ini jarang diubah.
