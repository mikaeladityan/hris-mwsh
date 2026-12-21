# Master Module

Modul untuk manajemen master data. Menyediakan daftar referensi ringan (thin selectors) untuk diakses via form secara luas, serta data eksternal terjadwal (seperti kurs mata uang).

**Base path**: `/api/app/master`
**Source**: `src/modules/application/master/`
**Routes aggregator**: `master.route.ts`

---

## Sub-modul

| Sub | Mount path | Source | Status | Dok |
| :-- | :--------- | :----- | :----- | :-- |
| Exchange Rate | `/api/app/master/exchange-rates` | `src/modules/application/master/exchange-rate` | ✅ Done | [exchange-rate/README.md](./exchange-rate/README.md) |
| User | `/api/app/master/users` | `src/modules/application/master/user` | 🚧 Contract (docs only) | [user/README.md](./user/README.md) |
| RM Category | `/api/app/master/rm-category` | `src/modules/application/master/rm-category` | ✅ Done | [rm-category/README.md](./rm-category/README.md) |
| FG Category | `/api/app/master/fg-category` | `src/modules/application/master/fg-category` | ✅ Done | [fg-category/README.md](./fg-category/README.md) |
| Unit | `/api/app/master/unit` | `src/modules/application/master/unit` | ✅ Done | [unit/README.md](./unit/README.md) |
| Size | `/api/app/master/size` | `src/modules/application/master/size` | ✅ Done | [size/README.md](./size/README.md) |
| Charge Category (Jenis Biaya PO) | `/api/app/master/charge-category` | `src/modules/application/master/charge-category` | ✅ Done | [charge-category/README.md](./charge-category/README.md) |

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
