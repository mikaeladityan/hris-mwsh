# Notification (bell)

Status: implemented
Owner modules: backend `apps/api/internal/modules/me/` (read and mark read) and `apps/api/internal/platform/notify/` (write helper); contract `packages/contract/openapi/paths/me.yaml`; frontend `apps/web/src/features/me/notification/`
Base path: `/api/app/me/notifications`

Design: [UI](ui.md), [API](api.md), [data](data.md), [flow](flow.md).

## Purpose

A module tells an account about an event that needs its attention. The account sees an unread count in a
topbar bell and opens the related page from the notification. The first writer is the Settings change
workflow (ADR 0036 §5).

## Problem and impact

- Problem: a toast lasts 4 seconds (`apps/web/src/components/providers/notification.tsx`). An event for an
  account that is not on the page is lost.
- Outcome: every signed-in account has a list of its own notifications and an unread count.
- Non-goals: email or push, delete, "mark all read", settings per account.
- Affected data: the `notifications` table.

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| A module (writer) | Write one notification for each recipient account | none: the module decides the recipients | the transaction of the module change | implemented |
| Any signed-in account | Read and mark read its own notifications | none (self-service, S01 exception) | own rows | implemented |

## Scope

In scope: the notification store, the write helper, the bell with an unread count, mark read on click.

Out of scope: mark all read, delete, settings per account, email or push, real-time push (polling only).

## Business rules

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR31 | A writer gives one unread notification to each distinct recipient account. It writes in the transaction of the caller, so a rollback removes the notification. | ADR 0036 §5 | `platform/notify` | implemented |
| BR32 | Every read and the mark read use only the rows of the token account. | S05, S09 | `me` service | implemented |

## Acceptance criteria

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC37 | BR31 | Given a writer passes two equal account ids, when it commits, then that account has one new unread notification. | - | `platform/notify` test |
| AC38 | BR32 | Given an unread notification with an in-app link, when the account clicks it, then it is marked read and the app opens the link. | Bell popover | UI test |
| AC39 | BR32 | Given notifications of two accounts, when one account lists them, then it sees only its own rows, newest first. | Bell popover | route test |
| AC45 | BR32 | Given an act-as session, when it clicks a notification, then the app sends no mark read and the target's unread count does not change. | Bell popover | route test, UI test |

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB4 | Unknown slug | An account marks read a slug that does not exist | 404 | S09, BR32 | route test | implemented |
| AB6 | Notification of another account | P2 marks P3's notification read by its slug | 404; P3's `read_at` stays null | S09, BR32 | route test | implemented |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| S01 | Self-service routes under `me/` without `RequirePerm` | Each account reads only its own rows; no key gates an inbox |
| S05, S09 | Every read and the mark read filter by `account_id` = token account | BR32 |
| S11 | No idempotency key on mark read | Mark read is idempotent: a repeat keeps the first `read_at` |
| D11 | Never deleted; an account delete cascades | An inbox has no meaning without its account |
| A08 | The write helper lives in `platform/notify` and takes the recipient ids from the caller | `platform/` never imports `modules/` |

## Open questions

- None open.
