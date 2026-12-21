# <Module name> — UI

Design rules: `docs/DESIGN.md`. Feature code: `apps/web/src/features/<module>/`. Routes:
`apps/web/src/app/(application)/<module>/`. QA report (black box per AC): `docs/qa/<YYYY-MM-DD>-<topic>.md`.

This file is written first on a change with screens (`feature-design` step 3). `api.md` lists
the endpoints that the `Elements` tables name; `data.md` holds the fields they show. The
floorplan of each screen comes from `frontend-design`.

## Screen flow

Places and connection lines (`feature-design` step 3). One node per screen or dialog, one edge
per action that moves the user. Mark the entry point per role. Keep it under 12 nodes; split
a bigger flow by role.

```mermaid
flowchart LR
  list["/<module>/<feature> list"] -->|"+ Tambah"| create{{"Create dialog"}}
  create -->|"Simpan"| list
  list -->|"row"| detail["/<module>/<feature>/$slug"]
  detail -->|"Approve"| confirm{{"Approve dialog"}}
  confirm -->|"Konfirmasi"| detail
```

## Screens

| Route | Purpose | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/<module>/<feature>` (`app/(application)/<module>/<feature>/index.tsx`) | List | `<module>:<feature>:read` | archive (`<module>:<feature>:delete`) | planned |
| `/<module>/<feature>/$slug` | Detail | `<module>:<feature>:read` | approve (`<module>:<feature>:approve`) | planned |

## Elements

One section per screen or dialog: the floorplan (`frontend-design`), one wireframe (layout and
labels only, `design-board/references/wireframe.md`), and one `Elements` table. Write the data
names and the action names; the OpenAPI path file and the route file are the source after the contract
lock. The endpoint column is a method and a path, not a DTO. A read may be one endpoint per
screen; a write stays on the resource that owns the invariant (D12–D14, S10).

### List `/<module>/<feature>`

Floorplan: list report.

```wireframe
Sidebar @sidebar | <Module name> @primary
Search | Status | + Tambah @primary
Table @table
< 1 2 3 > @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table row | `code`, `name`, `status`, `created_at` | open → `/<module>/<feature>/$slug` | `<module>:<feature>:read` | AC1 |
| Search, Status | – | filter → `GET /api/app/<base-path>?search&status` | `<module>:<feature>:read` | AC2 |
| + Tambah | – | → Create dialog | `<module>:<feature>:create` | – |
| Arsipkan (row menu) | – | `DELETE /api/app/<base-path>/:slug` | `<module>:<feature>:delete` | AC4 |

## Permission matrix

Role × action. Every cell is `allow` or `deny`; an empty cell is a defect. Roles come from
`README.md` → Actors and permissions. A system position passes every check; do not list it.

| Action (permission) | <Role A> | <Role B> |
|---|---|---|
| read list and detail (`<module>:<feature>:read`) | allow | allow |
| create (`<module>:<feature>:create`) | allow | deny |
| archive (`<module>:<feature>:delete`) | allow | deny |

## List loading mode (user decision, FD04)

Ask the user for every list screen: "Mode daftar untuk <screen>? 1 = paginasi (default),
2 = infinite scroll, 3 = infinite scroll + virtualisasi". Never pick silently.

| Screen | Mode | Page size | `maxPages` (modes 2, 3) | `staleTime` | Decided |
|---|---|---|---|---|---|
| list | paged | 20 | – | 30 s | <date, by user> |

## List state in the URL (FD04)

| URL param | Control | Default |
|---|---|---|
| `search` | search input | empty |
| `status` | select | all |

## Forms

| Form | Fields (from the form schema in `packages/shared/src/<module>/`) | Server errors mapped | Status |
|---|---|---|---|
| create | names only, for example `employee_id`, `days` | 409 → field, 422 → fields | planned |

## States

Loading, empty, error, and no-permission states for each screen. Note any state that differs
from the standard in `docs/DESIGN.md`.
