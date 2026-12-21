# RBAC — UI changes

| Screen | Route | Change | Status |
|---|---|---|---|
| Org chart, "Divisi tersembunyi" | `/settings` | List of hidden Divisions with "Tampilkan" (#114) | implemented |
| Permission editor dialog | `/settings` → Jabatan → "Atur Izin" | Per scope: a level control ("Tidak ada", "Lihat", "Kelola", "Penuh", "Kustom") above the key list; a notice "Ditambahkan otomatis: …" after an auto-add; a confirm listing dependents before a clear (#111) | implemented |

```wireframe
[Purchase Order — Local]            ( Tidak ada | Lihat | Kelola | [Penuh] )  Kustom
  [x] Lihat PO lokal
  [x] Buat / edit draft PO lokal
  [x] Setujui PO lokal
  ...
  ! Ditambahkan otomatis: Lihat Supplier, Lihat Warehouse, Lihat RM, Lihat Jenis Biaya PO
```

Implemented (revision 2026-11-21): the editor has the panel "Gudang" with a Cakupan and a cumulative Level;
it replaces the panels "Warehouse" and "Warehouse — Akses per Gudang". Its elements are in [`warehouse/access-scope/ui.md`](../warehouse/access-scope/ui.md) → Role permission editor.
