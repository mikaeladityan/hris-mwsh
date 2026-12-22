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

## Import (Divisi, Posisi) — planned

Status: `planned` ([plan](../../plans/2026-12-23-master-data-import.md)). The place of the entry is Struktur Organisasi, not Data Master (MQ3 answered by the user, 2026-12-23). The page, the steps, the loader, the template button, and the result follow [`settings/ui.md`](../settings/ui.md) → Import (Data Master). Only the differences are here.

| Decision | Choice | Reason |
|---|---|---|
| Entry | One outline button "Impor CSV" with a menu in the toolbar of the org chart (`/settings`), left of "Divisi puncak": "Impor Divisi" (`system:division:manage`) and "Impor Posisi" (`system:position:manage`). The button shows when the actor holds at least one of the keys; each menu item needs its own key | The data lives here (BR39 keeps them out of Data Master). One primary action stays: the toolbar has no primary action today besides "Divisi puncak" (DS-F02) |
| Routes | `/settings/import/$target` with `$target` = `divisions` or `positions`; any other value answers not found | Parallel to `/master-data/import/$list` |
| Guard | `system:division:manage` for `divisions`, `system:position:manage` for `positions` | `README.md` BR12 |
| Title and back link | "Impor Divisi" / "Impor Posisi"; "Kembali ke Struktur Organisasi" | – |
| Hint (divisions) | "Induk ditulis dengan jalur nama, misalnya Operasi > Gudang. Induk boleh dibuat di file yang sama." | BR9 |
| Hint (positions) | "Urutan baris menjadi urutan peringkat setelah posisi yang ada." | BR11 |
| Mode radio | none: a line says "Data yang sudah ada dilewati." | BR10 |
| Review (Pratinjau) | The shared review of `settings/ui.md`: counts, sample rows (divisions: `Nama`, `Induk`; positions: `Nama`, `Lintas Divisi`), and the issue table `Baris`, `Kolom`, `Pesan`, `Tingkat` (20 per page). A division that exists is a warning `KEY_EXISTS` (skipped). Execute needs the confirm with the valid and invalid counts (BR59) | BR9, BR11 |
| After `completed` | invalidate the division tree and the position list once per `import_id` | FD05 |

```wireframe
Struktur Organisasi
Cari divisi atau jabatan | Buka semua | Impor CSV v | Divisi puncak @primary
Impor Divisi
Impor Posisi
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Menu "Impor CSV" | – | opens "Impor Divisi" or "Impor Posisi" | `system:division:manage` or `system:position:manage` | AC17 |
| Template, upload, review, confirm, loader, result | as `settings/ui.md` with the columns above | the routes of `api.md` → Import of divisions and positions | the key of the list | AC12, AC13, AC14, AC15, AC16 |

Permission matrix rows: "Import divisions (`system:division:manage`)": RBAC admin `allow`; "Import positions (`system:position:manage`)": position admin `allow`; an account with only the other key, `deny` for that list; settings maker and other accounts `deny`.
