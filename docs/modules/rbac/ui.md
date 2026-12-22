# RBAC — UI changes

| Screen | Route | Change | Status |
|---|---|---|---|
| Org chart, "Divisi tersembunyi" | `/settings` | List of hidden Divisions with "Tampilkan" (#114) | implemented |
| Permission editor dialog | `/settings` → Jabatan → "Atur Izin" | Per scope: a level control ("Tidak ada", "Lihat", "Kelola", "Penuh", "Kustom") above the key list; a notice "Ditambahkan otomatis: …" after an auto-add; a confirm listing dependents before a clear (#111) | implemented |
| Jabatan side panel, Akun section | `/settings` → Jabatan | Each account row shows its company access ("Semua perusahaan", "<n> perusahaan", "Belum ada perusahaan") and a row menu "Akses Perusahaan" that opens the company access dialog (ADR 0035; [`settings/ui.md`](../settings/ui.md) → Company access dialog) | implemented (`docs/plans/2026-12-22-settings.md`) |

```wireframe
[Pengguna]                          ( Tidak ada | Lihat | Kelola | [Penuh] )  Kustom
  [x] Lihat pengguna
  [x] Tambah pengguna
  [x] Ubah pengguna
  ...
  ! Ditambahkan otomatis: Lihat pengguna
```
