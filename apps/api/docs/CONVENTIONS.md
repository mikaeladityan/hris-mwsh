# API Conventions — HRIS

Dokumen ini adalah sumber kebenaran tunggal untuk konvensi boundary BE↔FE. Setiap scope doc me-link ke sini — tidak menduplikasi isi.

---

## Response Shape

Semua endpoint sukses menggunakan `sendSuccess` dari `src/lib/api.response.ts`:

```ts
{ status: "success", data: T }
```

Semua endpoint error menggunakan `AppError` dari `src/lib/errors.ts`:

```json
{ "status": "error", "message": "...", "code": "ERROR_CODE" }
```

Status code sukses: `200` (read/update/delete), `201` (create), `202` (enqueue BullMQ).

---

## Casing

| Layer | Casing |
|---|---|
| Prisma / Postgres | `snake_case` |
| Response API (JSON) | `snake_case` — sesuai Zod DTO, **tidak di-convert ke camelCase** |
| FE — shared Zod contract | `snake_case` — import langsung dari `@hris/shared`, tidak membuat mirror atau auto-transform |

> FE yang menggunakan TanStack Query menerima `snake_case` langsung dari API. Tidak ada transform layer.

---

## Pagination

| Param | Type | Default | Max |
|---|---|---|---|
| `page` | `number` | `1` | — |
| `take` | `number` | `20` | `100` |

Response pagination:

```json
{
  "status": "success",
  "data": {
    "items": [...],
    "total": 42,
    "page": 1,
    "take": 20
  }
}
```

---

## Filter & Sort

| Param | Type | Keterangan |
|---|---|---|
| `search` | `string` | Full-text / ILIKE search (kolom per-modul) |
| `sortBy` | `z.enum([...])` | Di-whitelist per-scope schema |
| `sortOrder` | `"asc" \| "desc"` | Default `"asc"` |

Kolom yang boleh di-sort di-whitelist via `z.enum` di schema — tidak menerima kolom arbitrary.

---

## Tanggal & Waktu

- Server simpan dan kembalikan **UTC ISO 8601** (contoh: `"2026-06-17T07:00:00.000Z"`).
- FE dan shared schema gunakan `zDate` dari `@hris/shared/lib/boundary` saat parse
  response tanggal. `z.coerce.*` dilarang di production TS/TSX; helper boundary
  ini menerima ISO string tervalidasi atau `Date` native dan menghasilkan `Date`.
- Tampilkan ke user dalam **WIB (UTC+7)** — transformasi di UI layer.

---

## `null` vs Field Absent vs Empty String

| Value | Makna |
|---|---|
| `null` | Kosong eksplisit (field ada tapi tidak berisi nilai) |
| Field absent (PATCH) | Tidak diubah — Prisma `update` hanya field yang hadir |
| `""` empty string | **Tidak digunakan** — gunakan `null` untuk kosong |

---

## Upload File & Storage

File tidak dikirim sebagai base64. Dua flow yang didukung:

| Flow | Kapan | Detail |
|---|---|---|
| **Backend-proxy** | Upload image (perlu sharp compress) | FE kirim multipart ke BE → BE compress + `putObject` → kembalikan presigned GET URL |
| **Presigned PUT** | Upload file mentah (PDF, XLSX) | BE generate `presignPutUrl` → FE PUT langsung ke S3 → FE notify BE → BE simpan key |

DB selalu menyimpan **key** (contoh: `accounts/abc/uuid.webp`), bukan URL. URL di-generate fresh via `presignUrl(key)` tiap response — presigned URL expire setelah `S3_PRESIGNED_TTL_SEC` (default 3600s).

Lihat [`docs/lib/storage/README.md`](lib/storage/README.md) untuk API contract lengkap.

---

## Auth

Lihat [`docs/auth/README.md`](auth/README.md) untuk detail PASETO flow.

Ringkasan:
- Access token: `Authorization: Bearer <token>` (15 menit)
- Refresh token: httpOnly cookie `REFRESH-TOKEN` (30 hari), rotation aktif
- 401 → FE refresh sekali → retry; refresh gagal → redirect login
- Tidak ada CSRF middleware — defense via `SameSite=Strict` + Origin allowlist

---

## Referensi

- [`docs/ERROR_HANDLING.md`](ERROR_HANDLING.md) — error shape & catalog
- [`docs/auth/README.md`](auth/README.md) — auth & PASETO flow detail
- [`docs/lib/storage/README.md`](lib/storage/README.md) — storage lib API

## Verification Gates

Backend semantic and structural rules run from `apps/api`:

```bash
bun run check:conventions
bun run check:arch
bun run gate
```

`check:conventions` enforces R001–R011; `check:arch` enforces the structural
rules. `gate` runs both checks plus TypeScript. The repository-wide gate is
`bunx turbo run gate`, which also runs the frontend and shared-package gates.
