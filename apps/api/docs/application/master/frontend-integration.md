# Master — Frontend Integration (Module Level)

**TIPIS by design** — dokumen ini hanya berisi (a) konvensi global yang berlaku se-modul, (b) navigasi ke per-scope FE doc. Untuk implementasi end-to-end satu scope, **baca per-scope file** `<scope>/frontend-integration.md`.

**Backend base path**: `/api/app/master`
**Frontend feature logic**: `app/src/features/master/`
**Frontend route entry**: `app/src/app/(application)/master/`

> **Status FE**: 🚧 Contract (docs only).

---

## 1. Path Mirror (Backend ↔ Frontend)

Frontend module path **WAJIB** cermin backend. Diff struktur = sinkronisasi rusak.

| Layer       | Backend                                                  | Frontend                                                              |
| :---------- | :------------------------------------------------------- | :------------------------------------------------------------------- |
| Module      | `api/src/modules/application/master/`                | logic: `app/src/features/master/` · route: `app/src/app/(application)/master/` |
| Scope `<a>` | `api/src/modules/application/master/<a>/`            | files `app/src/features/master/master.<a>.*` · route `app/src/app/(application)/master/<a>/` |
| Route agg   | `master.route.ts`                                    | route file `index.tsx`                                               |

---

## 2. Konvensi Global Modul `Master`

Berlaku untuk **SEMUA** scope di bawah `master`.

- **API client**: `apiFetch` dari `@/lib/api`. `Authorization: Bearer <accessToken>` di-inject otomatis (tanpa CSRF).
- **queryOptions factory**: queryKey dan queryFn HANYA di `<scope>.queries.ts`.
- **queryKey naming**: `["master.<scope>", params]` untuk data list/selector.
- **Hook split**: WAJIB patuh pada aturan 5-split rule. Untuk selector read-only, cukup gunakan READ dan TableState (WRITE/ACTION = N/A).
- **Design tokens**: Sesuai dengan design system global (Gold/Zinc, `rounded-xl`, uppercase label font).
- **Thin client**: FE murni UI, tidak ada business logic di FE.

---

## 3. Per-scope FE Docs Index

Setiap scope punya `<scope>/frontend-integration.md` sendiri.

| Scope | BE README | FE Integration | Status FE | Consumer |
| :---- | :-------- | :------------- | :-------- | :------- |
| `user` | [./user/README.md](./user/README.md) | [./user/frontend-integration.md](./user/frontend-integration.md) | 🚧 TBD | — |

---

## 4. Cross-link

- SOP FE canonical: [frontend-dev-flow](../../../../.claude/skills/frontend-dev-flow/SKILL.md)
- Konvensi global: [CONVENTIONS.md](../../CONVENTIONS.md)
- Auth (Bearer): [`AUTH.md`](../../../AUTH.md)
