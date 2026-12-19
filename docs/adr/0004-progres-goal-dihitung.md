# ADR 0004: Progres Goal Dihitung Saat Dibaca

- **Status**: Diterima
- **Tanggal**: 2026-12-20

## Konteks

Fase 1 mendukung goal dengan progres otomatis dan manual. Progres otomatis perlu mengikuti perubahan milestone, termasuk saat milestone diarsipkan atau dipulihkan.

## Keputusan

1. **Progres otomatis memakai bobot milestone yang sama.** Milestone aktif yang selesai menyumbang 100 dan sisanya menyumbang 0. Rata-rata dibulatkan ke bawah. Goal tanpa milestone aktif mengembalikan `null`.
2. **Progres manual memakai nilai yang diisi pengguna.** Nilai ini disimpan di `manual_progress`. Saat membaca daftar goal, kontribusi milestone dibaca sekaligus untuk goal otomatis yang masuk filter.
3. **Status selesai ditetapkan pengguna.** `completed_at` diisi saat status menjadi `completed` dan dikosongkan saat status berubah dari `completed`. Progres 100 tidak mengubah status.
4. **Goal terbuka memerlukan area aktif.** Pengarsipan area dan perubahan goal yang memerlukan area aktif memakai kunci transaksi per pengguna yang sama. Modul pemilik tabel menjalankan pemeriksaan masing-masing di transaksi tersebut.

## Alternatif yang tidak dipilih

- **Menyimpan persentase otomatis** menambah state yang harus disinkronkan dengan perubahan milestone dan tugas.
- **Menandai goal selesai pada progres 100** menghilangkan keputusan pengguna saat menutup goal.

## Konsekuensi

- Mengarsipkan atau memulihkan milestone langsung memengaruhi progres otomatis.
- Kontribusi sebagian dari tugas dapat ditambahkan saat modul tugas tersedia. Rumus rata-rata tetap menerima persentase per milestone.
- Setelah area diarsipkan, goal lama tetap dapat dibaca. Membuka kembali atau memulihkan goal memerlukan area aktif.
