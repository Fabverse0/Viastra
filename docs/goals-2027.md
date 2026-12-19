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
| `target` | Goal bertipe `target` | Angka, misalnya `500` |
| `unit` | Goal bertipe `target` | Satuan, misalnya `km` |
| `due` | Milestone | Tanggal `YYYY-MM-DD` |
| `celebrate` | Milestone | `true` kalau layak dirayakan |

Tipe `target` baru didukung di Fase 2, tapi sudah boleh ditulis dari sekarang.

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
