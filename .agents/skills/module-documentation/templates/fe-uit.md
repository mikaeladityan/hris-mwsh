# <Scope> FE UIT

Status: not run | <n> Pass, <n> Fail, <n> Not run on <date>.
FE source of the controls in this document: branch `<branch>`, commit `<sha>`.
If a control or a message changes after that commit, mark the case
`TBD <!-- verify after FE implementation -->` and check it again.

## Scope and environment

- FE routes: `<route>`, `<route>/$slug`.
- FE: Vite dev server on port 3001 (`bun run dev` in `apps/web`). API: the configured origin.
- Database: a disposable test database with its own test slot. Never use the development or
  production database for write cases.
- Storage, queue, or sheet targets the cases need: <target, or "none">.
- API contract: [api.md](../modules/<module>/api.md).

## Actors and permissions

Use non-system accounts for every case. A system position passes every permission check, so
it cannot prove a 403, a hidden control, or a maker-checker rule. Give the keys through the
role of each account; do not hard-code a division or position name.

| Actor | Permission keys | Use |
| --- | --- | --- |
| A1 <role> | `<module>:<feature>:read`, ... | <cases> |
| A2 read-only | `<module>:<feature>:read` | hidden actions, 403 |

## Fixtures

| ID | Data | How to create |
| --- | --- | --- |
| F1 | <record in state X> | <seed, API call, or UI steps> |

## Case matrix

| ID | Actor | Steps | Expected result | Result |
| --- | --- | --- | --- | --- |
| U-01 | A1 | Open the list | Table shows F1; loading and empty states correct | Not run |
| U-02 | A2 | Open the detail | Action buttons hidden; direct API call returns 403 | Not run |
| U-03 | A1 | Submit the form with an invalid field | Field error from the 422 response | Not run |

## Network proof

The request method, path, status code, and the request payload for each mutating case.

## Viewports

Desktop 1440 px and mobile 390 px for each screen. No horizontal page scroll.

## Cleanup

Remove or reset the fixtures after the run.

## Sign-off

| Date | Tester | Commit | Result |
| --- | --- | --- | --- |
