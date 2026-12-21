# Notification (bell)

Status: implemented ([plan](../../plans/2026-12-11-termin-tracking-s4.md), slice S4 of [termin-tracking](../purchase/termin-tracking/README.md))
Owner modules: backend `apps/api/src/modules/application/me/notification/` (read) and `apps/api/src/lib/notification.ts` (fan-out helper); contract `packages/shared/src/me/notification/`; frontend `apps/web/src/features/me/notification/`
Base path: `/api/app/me/notifications`
Plans: [2026-12-11-termin-tracking-s4](../../plans/2026-12-11-termin-tracking-s4.md)

Design: [UI](ui.md), [API](api.md), [data](data.md), [flow](flow.md).

## Purpose

After a supplier payment, nobody is told to start or check the production tracking of the PO.
This module stores one unread notification per eligible account and shows it in a topbar bell.
It serves one event only: a payment recorded on a PO (user 2026-12-11: "Bell minimal").

## Problem and impact

- Problem: termin-tracking problem 5 ([README](../purchase/termin-tracking/README.md#problem-and-impact)).
  The only general message today is a 4-second toast (`apps/web/src/components/providers/notification.tsx:6-17`).
- Outcome: Purchasing sees an unread count in the bell. A click opens the PO Tracking detail of the PO.
- Success signal: each payment save gives one notification per eligible account (AC37).
- Non-goals: a general notification module for other events; email or push; delete; "mark all read".
- Affected data: a new `notifications` table. The payment record transaction writes it.

## Codebase findings

- Not found: a notification table, bell, inbox, or unread count in api, shared, or web.
- Reuse: the reverse lookup "accounts that hold key X" of `pjEligibleWhere`
  (`apps/api/src/modules/application/warehouse/stock-opname/stock-opname.shared.ts:76-89`). The bell
  copies its shape without the `is_system` branch.
- Reuse: a `src/lib` helper that takes the caller's `tx` (`apps/api/src/lib/stock-ledger.ts:5-6`). The
  caller owns the transaction. `src/lib` never imports `src/modules` (B1, `apps/api/src/test/arch/dependencies.arch.test.ts:6`).
- Hook point: `recordPurchaseOrderPayment` (`apps/api/src/modules/application/purchase/po/payment-term/payment-term.service.ts:94`)
  runs one transaction under the PO row lock (`:102-103`). A replay returns early at `:114-120` and writes nothing.
- Permissions live in the token (`apps/api/src/middleware/auth.ts:155-161`). `Role.permissions` is a
  `String[]` (`apps/api/prisma/schema.prisma:231`). `Account.status` is `PENDING | ACTIVE | SUSPENDED`;
  `User.deleted_at` marks a removed profile (`schema.prisma:250`, `:290`).
- Act-as: `RequestUser.act` names the real actor; the other fields name the target (`apps/api/src/types/index.ts:12`).
  The payment route does not forbid act-as (`payment-term.route.ts:14`).
- Self-service routes: `me/address` has no `requirePerm` and uses `forbidActAs` on writes
  (`apps/api/src/modules/application/me/address/address.route.ts:19-26`). Its writes call `logActivity`
  (`address.controller.ts:24`, `:33`).
- Topbar: the right side holds only the avatar menu (`apps/web/src/components/layout/topbar.tsx:68-69`).
- Polling: `refetchInterval` exists (`apps/web/src/features/master/exchange-rate/exchange-rate.queries.ts:29`).
  The query client turns `refetchOnWindowFocus` off by default (`apps/web/src/lib/query.ts:7`).
- Recommendation: insert the rows in the payment transaction through one lib helper. Read them through a
  self-service route that filters by the PO categories the token can read.

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| Purchasing (recipient) | Receive a notification for a payment on a PO | role holds `purchase:tracking:write`, `purchase:tracking:read` (A15), and `purchase:po:<category>:read` | PO category of the payment | implemented |
| Any signed-in account | Read and mark read its own notifications | none (self-service, S01 exception) | own rows, PO categories the token reads now | implemented |

No new permission key. A system position is not a recipient for being a system position (Clarifications).

## Scope

In scope: the notification store, the fan-out at payment save, the bell with an unread count, mark read on click.

Out of scope: other events, mark all read, delete, settings per account, email or push, real-time push (polling only).

## Business rules

The rules live in the termin-tracking README. This module implements them.

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR31 | [termin-tracking BR31](../purchase/termin-tracking/README.md#business-rules) | User "Bell minimal"; A5 | lib helper (fan-out), UI | implemented |
| BR32 | [termin-tracking BR32](../purchase/termin-tracking/README.md#business-rules) | S05, S09 | service (read, count, mark read) | implemented |

## Acceptance criteria

AC37–AC41 and AC45 of the [termin-tracking README](../purchase/termin-tracking/README.md#acceptance-criteria). AC40 and AC41 are copied here for reading.

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC40 | BR31 | Given a payment request replayed with the same key, when it returns 201, then no new notification exists | - | service test |
| AC41 | BR31 | Given P1 acts as P2 and records a payment, when the save commits, then neither P1 nor P2 gets a notification | - | service test |

QA scope: part of the termin-tracking S4 report (black box AC37–AC41, AC45, white box BR31–BR32, AB4 notification part, AB6).

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB4 | Cross-scope read | An account without the import read lists, counts, or marks read a notification of an import PO | Not in the list or the count; mark read 404 | S05, BR32 | route test | implemented |
| AB6 | Notification of another account | P2 marks P3's notification read by its slug | 404; P3's `read_at` stays null | S09, BR32 | route test | implemented |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| S01 | Self-service route under `me/` without `requirePerm` | Each account reads only its own rows; no key gates an inbox |
| S05, S09 | Every read and the mark read filter by `account_id` = token account and by the PO categories the token reads now | BR32; a lost category read hides old rows |
| S11 | No idempotency key on mark read | Mark read is idempotent: a repeat keeps the first `read_at` |
| D11 | Never deleted; account delete cascades | A6 keeps notifications; an inbox has no meaning without its account |
| D12 | Fan-out runs in the payment transaction under the PO row lock | A payment and its notifications commit or roll back together |
| J01 | No BullMQ job | The recipient count is bounded by the accounts with tracking write (tens of rows); one `createMany` in the transaction |
| H06 | New endpoints only; no existing response changes | Additive |
| A08 | The helper lives in `src/lib/notification.ts` and takes keys and ids from the caller | `src/lib` never imports `src/modules` |

## Clarifications

### Session 2026-12-11 (design S4)

- Q: Do system-position accounts receive notifications → A: no, only roles that hold both keys ("Hanya kunci eksplisit").
- Decided by design: under act-as, the list and the count stay readable (the target's rows), the mark read is refused like the
  other `me` writes (`forbidActAs`), and a row click opens the PO Tracking detail without a mark read request; the unread
  count does not change (AC45).

## Assumptions

ASSUMPTION A14 (a cancel keeps its notifications), A15 (a recipient role also holds `purchase:tracking:read`), and A16
(the actor exclusion covers the token account and the act-as real actor) live in the termin-tracking README →
Clarifications. Accepted by ARC on 2026-12-11; the start bundle shows them to the user.

## Open questions

- None open.
