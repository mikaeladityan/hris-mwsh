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
