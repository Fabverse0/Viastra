---
format: viastra-goals/v1
period: 2027
---

# Goal 2027

File ini hanya template, karena repo ini publik. Salin ke `docs/goals-2027.local.md`, lalu isi salinannya. File salinan itu diabaikan Git dan akan diimpor ke Viastra di Fase 1.

## Cara mengisi

Strukturnya **Area → Goal → Milestone**, memakai tingkat heading:

- `## Area: <nama>`
- `### Goal: <judul>`
- `#### Milestone: <judul>`

Atribut ditulis tepat di bawah heading dalam bentuk `- nama: nilai`. Teks setelah atribut menjadi deskripsi.

| Atribut | Dipakai di | Isi |
| --- | --- | --- |
| `progress` | Goal | `auto`, `target`, atau `manual` |
| `target` | Wajib untuk goal bertipe `target` | Angka positif dengan maksimal dua angka desimal |
| `unit` | Opsional untuk goal bertipe `target` | Satuan satu baris, maksimal 50 karakter, misalnya `km` |
| `due` | Milestone | Tanggal `YYYY-MM-DD` |
| `celebrate` | Milestone | `true` kalau layak dirayakan |

Goal bertipe `target` diimpor dengan nilai target dan satuannya. Progres awalnya 0 dan bertambah saat kamu mencatat entri progres. Tulis angka seperti `500`, `12.5`, atau `12,5`, dengan batas `999999999999.99`. Tulis `1000` untuk seribu. Format ambigu seperti `1.000` dan `1,000` menghasilkan kesalahan impor. Jika `progress` tidak diisi, tipenya `auto`.

Aturan penulisan:

- Atribut menempel tepat di bawah heading, tanpa baris kosong. Daftar setelah baris kosong atau setelah teks masuk ke deskripsi.
- Semua goal berlaku dari 1 Januari sampai 31 Desember tahun `period`.
- Teks di bawah area dan milestone tidak disimpan, hanya deskripsi goal.
- Komentar Markdown (`<!-- ... -->`) yang dimulai di awal baris dilewati.
- Satu file memuat paling banyak 500 goal dan milestone.
- Kalau ada kesalahan, tidak ada satu pun yang diimpor.
- Mengimpor ulang tidak menggandakan apa pun. Goal yang judulnya sudah ada di area dan tahun yang sama dilewati beserta milestone-nya, walaupun sudah diarsipkan. Perubahan pada goal itu tidak diterapkan.

Importer melewati bagian "Cara mengisi", blok kode, dan area yang masih kosong.

### Contoh

```markdown
## Area: Karier

### Goal: Punya portofolio backend yang siap dipakai melamar
- progress: auto

Portofolio berisi project yang benar-benar dipakai dan bisa dijelaskan saat wawancara.

#### Milestone: Viastra Fase 1 dipakai setiap hari
- due: 2027-01-31
- celebrate: true

#### Milestone: Dua project punya README lengkap
- due: 2027-03-31
```

## Area: Kuliah

## Area: Karier

## Area: Kesehatan

## Area: Keuangan

## Area: Organisasi (KSM Veterantech)

## Area: Hobi

## Area: Relasi
