# ADR 0004: Progres Goal Dihitung Saat Dibaca

- **Status**: Diterima
- **Tanggal**: 2026-12-20

## Konteks

Fase 1 mendukung goal dengan progres otomatis dan manual. Progres otomatis perlu mengikuti perubahan milestone, termasuk saat milestone diarsipkan atau dipulihkan.

## Keputusan

1. **Progres otomatis memakai bobot milestone yang sama.** Milestone yang selesai menyumbang 100. Untuk milestone lain, bagi jumlah tugas satu kali yang selesai dengan jumlah tugas satu kali yang tidak diarsipkan, lalu kalikan 100 dan bulatkan ke bawah. Jika tidak ada tugas yang dihitung, kontribusinya 0. Rata-rata kontribusi milestone yang tidak diarsipkan juga dibulatkan ke bawah. Goal tanpa milestone tersebut mengembalikan `null`.
2. **Progres manual memakai nilai yang diisi pengguna.** Nilai ini disimpan di `manual_progress`. Saat membaca daftar goal, kontribusi milestone dibaca sekaligus untuk goal otomatis yang masuk filter.
3. **Status selesai ditetapkan pengguna.** `completed_at` diisi saat status menjadi `completed` dan dikosongkan saat status berubah dari `completed`. Progres 100 tidak mengubah status.
4. **Goal terbuka memerlukan area aktif.** Pengarsipan area dan perubahan goal yang memerlukan area aktif memakai kunci transaksi per pengguna yang sama. Modul pemilik tabel menjalankan pemeriksaan masing-masing di transaksi tersebut.

## Alternatif yang tidak dipilih

- **Menyimpan persentase otomatis** menambah state yang harus disinkronkan dengan perubahan milestone dan tugas.
- **Menandai goal selesai pada progres 100** menghilangkan keputusan pengguna saat menutup goal.

## Konsekuensi

- Mengarsipkan atau memulihkan milestone langsung memengaruhi progres otomatis.
- Modul tugas menghitung kontribusi tugas untuk semua milestone yang diperlukan dalam satu query. Modul goal memakai hasil itu dalam transaksi yang sama dengan pembacaan milestone.
- Setelah area diarsipkan, goal lama tetap dapat dibaca. Membuka kembali atau memulihkan goal memerlukan area aktif.
