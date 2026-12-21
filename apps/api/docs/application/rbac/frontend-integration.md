# RBAC — Frontend Integration (Module Level)

**TIPIS by design** — dokumen ini hanya berisi (a) konvensi global yang berlaku se-modul, (b) navigasi ke per-scope FE doc. Untuk implementasi end-to-end satu scope, **baca per-scope file** `<scope>/frontend-integration.md`.

Mengikuti SOP canonical [frontend-dev-flow](../../../../../.claude/skills/frontend-dev-flow/SKILL.md) (stack: TanStack Start + TanStack Router/Query).

**Backend base path**: `/api/app/rbac`
**Frontend feature logic**: `apps/web/src/features/rbac/`
**Shared contract**: `@hris/shared/rbac/<scope>/<scope>.schema` (BE dan FE import schema yang sama, tanpa mirror)

---

## 1. Path Mirror (Backend ↔ Frontend)

| Layer        | Backend                                                 | Frontend                                                    | Shared contract                                       |
| :----------- | :------------------------------------------------------ | :---------------------------------------------------------- | :---------------------------------------------------- |
| Module       | `apps/api/src/modules/application/rbac/`                | `apps/web/src/features/rbac/`                               | `packages/shared/src/rbac/`                           |
| `division`   | `apps/api/src/modules/application/rbac/division/`       | `apps/web/src/features/rbac/division/`                      | `@hris/shared/rbac/division/division.schema`           |
| `position`   | `apps/api/src/modules/application/rbac/position/`       | `apps/web/src/features/rbac/position/`                      | `@hris/shared/rbac/position/position.schema`           |
| `role`       | `apps/api/src/modules/application/rbac/role/`           | `apps/web/src/features/rbac/role/`                          | `@hris/shared/rbac/role/role.schema`                   |
| `account`    | `apps/api/src/modules/application/rbac/account/`        | `apps/web/src/features/rbac/account/`                       | `@hris/shared/rbac/account/account.schema`             |
| `permission` | `apps/api/src/modules/application/rbac/permission/`     | `apps/web/src/features/rbac/permission/`                    | `@hris/shared/rbac/permission/permission.schema`       |
| Route agg    | `rbac.route.ts` (semua sub-route di bawah `authenticate`) | route file `index.tsx` (`createFileRoute` + loader prefetch) | —                                                   |

**Naming sub-module (leaf-prefix)**:

- Service: `<scope>.service.ts` — **fungsi terekspor** (bukan class).
- Queries: `<scope>.queries.ts` — queryOptions factory (single source queryKey+queryFn).
- Hook: `use.<scope>.ts`.
- Schema: import langsung dari `@hris/shared/rbac/<scope>/<scope>.schema`. Jangan buat mirror lokal.

---

## 2. Konvensi Global Modul `RBAC`

Detail lengkap di [frontend-service](../../../../../.claude/skills/frontend-service/SKILL.md) & [frontend-query-hooks](../../../../../.claude/skills/frontend-query-hooks/SKILL.md):

- **API client**: `apiFetch` dari `@/lib/api`. `apiFetch` mengirim `Authorization: Bearer <accessToken>` dan membuka envelope `{ status, data }`.
- **Auth**: PASETO Bearer + refresh rotation, tanpa CSRF. Detail: [`AUTH.md`](../../AUTH.md).
- **Parse respons**: service memanggil `parseRbacResponse(schema, body)` (`apps/web/src/features/rbac/rbac-response.ts`) dengan schema shared.
- **queryKey root**: `RBAC_KEYS` (`apps/web/src/features/rbac/rbac-keys.ts`) — `["rbac.division"]`, `["rbac.position"]`, `["rbac.role"]`, `["rbac.account"]`. Invalidation memakai `type: "all"`.
- **Error code**: baca field `code` dengan `apiErrorCode(error)` (`apps/web/src/features/rbac/rbac-error.ts`). Kode khusus modul: `DIVISION_CYCLE`, `POSITION_ORDER_STALE`, `ROLE_DIVISION_HIDDEN`.
- **Status code**: 201 create, 200 read/update/delete. Validasi gagal = 422.
- **Gate UI**: tampilkan aksi baca jika user memegang salah satu key `READ_ANY`. Tampilkan aksi tulis sesuai key per endpoint (lihat [README.md](./README.md#gates)).
- **Data Account**: hanya `GET /rbac/accounts` (gate `system:account:assign`) mengembalikan email dan nama Account. Respons Division, Position dan Role hanya memuat `account_count`.
- **Thin client**: semua aturan domain (siklus pohon, rank, delegasi) ada di backend. FE menampilkan error dari API.

---

## 3. Reusable Mermaid — Create flow (template lintas scope)

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant H as Hook (useMutation)
    participant S as <scope>.service
    participant A as apiFetch (@/lib/api)
    participant BE as Backend
    participant Q as QueryClient

    U->>H: Submit
    H->>S: create(body)
    S->>A: apiFetch POST endpoint
    A->>BE: Request + Authorization: Bearer
    BE-->>A: 201 Created {status,data}
    A-->>S: data (unwrapped)
    S->>S: parseRbacResponse(Response<Scope>Schema, data)
    S-->>H: DTO
    H->>Q: invalidateQueries({ queryKey: RBAC_KEYS.<scope>, type: "all" })
    H-->>U: notif sukses
```

---

## 4. Per-scope FE Docs Index

| Scope        | BE README                                        | FE Integration                                                               |
| :----------- | :----------------------------------------------- | :--------------------------------------------------------------------------- |
| `division`   | [./division/README.md](./division/README.md)     | [./division/frontend-integration.md](./division/frontend-integration.md)     |
| `position`   | [./position/README.md](./position/README.md)     | [./position/frontend-integration.md](./position/frontend-integration.md)     |
| `role`       | [./role/README.md](./role/README.md)             | [./role/frontend-integration.md](./role/frontend-integration.md)             |
| `account`    | [./account/README.md](./account/README.md)       | [./account/frontend-integration.md](./account/frontend-integration.md)       |
| `permission` | [./permission/README.md](./permission/README.md) | [./permission/frontend-integration.md](./permission/frontend-integration.md) |

---

## 5. Checklist saat menambah scope baru ke modul `RBAC`

1. Tulis BE scope README dengan skill `module-documentation` (`apps/api/docs/application/rbac/<new_scope>/README.md`).
2. Tulis per-scope `frontend-integration.md` dengan skill yang sama.
3. Tambah baris di tabel §1 (path mirror) dan §4 (index) dokumen ini.
4. Tambah baris di tabel sub-modul `./README.md`.
Postman collection: belum ada untuk HRIS. Buat saat dibutuhkan.

---

## 6. Cross-link

- SOP FE canonical: [frontend-dev-flow](../../../../../.claude/skills/frontend-dev-flow/SKILL.md)
- SOP FE testing: [frontend-testing](../../../../../.claude/skills/frontend-testing/SKILL.md)
- SOP BE canonical: [backend-dev-flow](../../../../../.claude/skills/backend-dev-flow/SKILL.md)
- Auth (Bearer + refresh): [`AUTH.md`](../../AUTH.md)
- Module index: [./README.md](./README.md)
- Postman collection: belum ada untuk HRIS. Buat saat dibutuhkan.
