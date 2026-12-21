# Notification (bell) — API

After the contract lock, the source of truth is `@hris/shared` (`packages/shared/src/me/notification/`, next to
`packages/shared/src/me/address/`) and `apps/api/src/modules/application/me/notification/notification.route.ts`,
mounted in `me.route.ts` like `/addresses` (`apps/api/src/modules/application/me/me.route.ts:49-52`). Base path
`/api/app/me/notifications`. Error envelope: `apps/api/docs/ERROR_HANDLING.md`.

| Method | Path | Purpose (consumer) | Permission | Success | Errors | Status |
|---|---|---|---|---|---|---|
| GET | `/` | Own notifications, newest first, page and take (popover list) | none: self-service (S01); own rows and readable categories (BR32) | 200 | 401; 400 or 422 query (`withListWindow`, `zListTake`) | implemented |
| GET | `/unread-count` | Own unread count (bell badge) | same | 200 | 401 | implemented |
| POST | `/:slug/read` | Mark one notification read (row click) | same; `forbidActAs` | 200, the notification | 401; 403 `ACT_AS_BLOCKED`; 404 unknown slug, another account's row, or a category the token cannot read (AB4, AB6) | implemented |

The account is the token account (`getAccountId`, `apps/api/src/modules/application/me/me.controller.ts:9-10`). In
act-as the two GET routes stay allowed and return the target account's rows, as the other `me` reads do; only the POST
route is refused (`forbidActAs`, 403 `ACT_AS_BLOCKED`), so an act-as session never changes the target's read state
(AC45). No route takes an account id.

## Scope filter (BR32)

Every query has `account_id = <token account>` and `category IN <readable categories>`. Readable categories are the
PO categories whose read key the token holds (`purchase:po:fragrance:read`, `purchase:po:import:read`,
`purchase:po:local:read`, from `PERMISSIONS` in `packages/shared/src/rbac/permissions.ts`). A system position reads
every category, as `purchaseOrderCategoriesForAction` does (`purchase/internal/purchase-order.shared.ts:147-152`). With
no readable category, the list is empty and the count is 0 (no 403: the bell is self-service).

The `me` service maps keys to categories from `@hris/shared` only. It does not import `purchase/internal`.

## List query

| Param | Values | Default |
|---|---|---|
| `page` | ≥ 1, inside `MAX_LIST_WINDOW` (`packages/shared/src/lib/boundary.ts:90`) | 1 |
| `take` | `zListTake`, 1–500 (ADR 0026) | 50 (the bell asks 50) |

Order: `created_at` DESC, then `id` DESC (stable paging).

## Response

| Field | Source |
|---|---|
| `slug`, `type`, `created_at`, `read_at` | `notifications` columns |
| `message` | fixed text per `type`: `PO_PAYMENT_RECORDED` → "Pembayaran tercatat, cek PO Tracking produksi" (from `@hris/shared`, not stored) |
| `po.slug`, `po.po_number` | `purchase_orders` through `po_id` |
| `payment.amount`, `payment.currency` | `purchase_order_payments.amount` through `payment_id`; `purchase_orders.currency` |

The list response uses the standard paged shape: `items`, `total`, `page`, `take`. The count response is `{ unread_count }`.
Mark read answers the row with `read_at` set. A repeat answers the same row with its first `read_at` (idempotent, no key).

## Write path

No endpoint creates a notification. The payment record service writes them (`flow.md#fan-out`).

## Activity log

Mark read is a self-service write. The `me` writes log activity (`address.controller.ts:24`, `:33`), and every POST
handler logs (AGENTS.md → Backend rules). The handler calls `logActivity(c, "UPDATE", "Notifikasi dibaca")` only when
the row changed from unread to read; a repeat logs nothing.

## Contract changes

| Date | Change | Breaking (H06) | Plan |
|---|---|---|---|
| 2026-12-11 | New query, param, and response schemas under `packages/shared/src/me/notification/`; enum `NotificationType` in `packages/shared/src/enums.ts` | no (new endpoints) | termin-tracking S4 plan |

## Postman

Folder `Me / Notifications` in `apps/api/docs/postman/erp-flamboyan.postman_collection.json`: list, unread count, mark read.
