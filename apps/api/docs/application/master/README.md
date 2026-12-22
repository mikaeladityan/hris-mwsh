# Master Module

Modul untuk manajemen master data. Menyediakan daftar referensi ringan (thin selectors) untuk diakses via form secara luas, serta data eksternal terjadwal (seperti kurs mata uang).

**Base path**: `/api/app/master`
**Source**: `src/modules/application/master/`
**Routes aggregator**: `master.route.ts`

---

## Sub-modul

| Sub | Mount path | Source | Status | Dok |
| :-- | :--------- | :----- | :----- | :-- |
| User | `/api/app/master/users` | `src/modules/application/master/user` | 🚧 Contract (docs only) | [user/README.md](./user/README.md) |

---

## Konvensi modul master

- **Layer SOP**: schema (Zod) → service (Prisma) → controller (Hono Context) → routes (Hono).
- **Thin selectors**: Endpoint didesain sebagai list ringan (read-only) untuk kebutuhan form dropdown, bukan list admin yang berat.
- **Akses**: Diamankan oleh permission-gated access.
- **Soft-delete**: Query selector menyertakan filter `deleted_at IS NULL` dan mem-filter entity yang aktif.

---

## Cross-link

- Frontend integration: [./frontend-integration.md](./frontend-integration.md)
- Konvensi: [CONVENTIONS.md](../../CONVENTIONS.md)
- Postman collection: folder `Master`
