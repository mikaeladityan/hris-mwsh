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
| Entry | One outline button "Impor CSV" with a menu in the toolbar of the org chart (`/settings`), left of "Divisi puncak": "Impor Divisi" (`system:division:manage`) and "Impor Posisi" (`system:position:manage`). Every item also needs `company:access:all` (DS-O03: hide a control the user can never use). The button shows when the actor holds `company:access:all` and at least one of the keys; each menu item needs its own key | The data lives here (BR39 keeps them out of Data Master). One primary action stays: the toolbar has no primary action today besides "Divisi puncak" (DS-F02) |
| Routes | `/settings/import/$target` with `$target` = `divisions` or `positions`; any other value answers not found | Parallel to `/master-data/import/$list` |
| Guard | `system:division:manage` and `company:access:all` for `divisions`; `system:position:manage` and `company:access:all` for `positions` | `README.md` BR12 |
| Title and back link | "Impor Divisi" / "Impor Posisi"; the back button "Kembali" (platform text) goes to Struktur Organisasi | – |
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
| Menu "Impor CSV" | – | opens "Impor Divisi" or "Impor Posisi" | `system:division:manage` or `system:position:manage`, and `company:access:all` | AC17 |
| Template, upload, review, confirm, loader, result | as `settings/ui.md` with the columns above | the routes of `api.md` → Import of divisions and positions | the key of the list | AC12, AC13, AC14, AC15, AC16 |

Permission matrix rows: "Import divisions (`system:division:manage` and `company:access:all`)": group administrator with the key `allow`; "Import positions (`system:position:manage` and `company:access:all`)": group administrator with the key `allow`; a holder of a manage key without `company:access:all` (company administrator) `deny` (hidden, and 403 at the API); an account with only the other key, `deny` for that list; settings maker and other accounts `deny`.

## Delta: company access scope (implemented, 2026-12-22)

Screen: `/settings` (Struktur Organisasi). No new screen and no new element type. Feature code:
`apps/web/src/features/rbac/` (`rbac-access.ts` and the components that read it). The wording below is final UI text.

| Screen | Route | Change | Status |
|---|---|---|---|
| Chart, Jabatan, Posisi & Rank, permission editor | `/settings` | Every write control of a division, position, or Jabatan, and "Atur Izin", needs `company:access:all` on top of its `system:*:manage` key. Without it the control is hidden, and the chart is read-only (`chartReadOnly`). The reason: a Jabatan is global and a change affects every company (BR-R4, DS-O03: hide a control the user can never use) | implemented |
| Jabatan side panel, Akun section | `/settings` → Jabatan | The account list follows user BR1; the account count of the Jabatan counts accounts inside the scope. "Akses Perusahaan" and the company options stay inside the scope (exists) | implemented |
| Read-only note | `/settings` | A holder of a manage key without the all-key sees one line at the top of the chart: "Perubahan struktur dan hak akses berlaku untuk semua perusahaan. Hubungi administrator grup." (DS-M: a notice, not a toast) | implemented |

Elements changed (all on `/settings`):

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Tambah, Ubah, Sembunyikan, Hapus Divisi | – | `POST/PATCH/DELETE /api/app/rbac/divisions…` | `system:division:manage` and `company:access:all` | AC-R6 |
| Tambah, Ubah, Urutkan, Hapus Posisi | – | `POST/PUT/PATCH/DELETE /api/app/rbac/positions…` | `system:position:manage` (create also `system:role:manage`) and `company:access:all` | AC-R6 |
| Tambah Jabatan, Hapus Jabatan, Atur Izin | – | `POST/DELETE /api/app/rbac/roles…`, `PUT /api/app/rbac/roles/{id}/permissions` | `system:role:manage` and `company:access:all` | AC-R5 |
| Akun section rows | `email`, `company_all`, `company_count` | `GET /api/app/rbac/accounts` | `system:account:assign` | AC-R2 |
| Account count in a Jabatan row | `account_count` | `GET /api/app/rbac/roles` | any RBAC read key | AC-R4 |
| Assign Jabatan to an account (exists) | `role_id` | `PATCH /api/app/rbac/accounts/{id}/role` | `system:account:assign` | AC-R7 |

### Permission matrix (company access scope)

| Action (permission) | Company administrator with the manage keys | Group administrator |
|---|---|---|
| read chart, Jabatan, positions (any RBAC read key) | allow | allow |
| write division, position, Jabatan, permissions (`system:*:manage` and `company:access:all`) | deny (hidden) | allow |
| assign a Jabatan to an account in scope (`system:account:assign`) | allow | allow |
| set the company list of an account in scope (`system:account:assign`) | allow | allow |

States: an account list with no visible account shows "Belum ada akun pada perusahaan Anda." (DS-G06). Other states unchanged.
`<Can>` and the route guards are UX only. The API chain is the authority (FA, S01).
