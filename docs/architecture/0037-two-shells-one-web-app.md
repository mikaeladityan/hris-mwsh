# 0037 One web app with two shells

Status: Accepted (2026-12-22, user; proposed 2026-12-22, branch `feature/hr-core`). It extends ADR 0033; it changes no rule of ADR 0033.

## Context

HRIS will have two kinds of screens. Back office staff (HR, administrators, managers) work on a
desktop with a sidebar. Employees use their own phone for self-service work such as attendance, leave,
and payslips. The user wants the employee screens to feel like an installed phone app (a PWA with a
bottom navigation). Today `apps/web` is one TanStack Start BFF with one session and one shell, the route
group `(application)` (ADR 0033; `AGENTS.md` → Project). The module docs of `hr-core` (`employee`,
`organization`) contain back office screens only. SSO and an integration API are out of scope
(`docs/product-context.md` → Target domains).

## Decision

1. **One web app, one BFF, one session.** `apps/web` stays one deployment with one cookie
   `__Host-hris_session`, one Redis session, one CSRF middleware, and one CSP (ADR 0033). No second app is created.
2. **Two shells as two route groups.** The existing group `(application)` is the **backoffice shell**:
   desktop first, sidebar. A second group, the **employee shell**, is added later: mobile first, bottom
   navigation, installable as a PWA. A shell is a layout and a set of routes. It is not a security boundary.
3. **The server decides the shell, by a rule that stays open.** The direction is that the server sends an
   account to a shell after login, and that an account with access to both can switch. The rule itself is
   not decided here: the permission keys that select a shell, and the outcome for an account with neither
   or both shell permissions, stay open until the employee shell design names them. That design writes the
   rule as a BR and an AC. The API `RequirePerm` stays the only authority (FS01). A hidden shell route is UX only.
4. **When the employee shell is built.** With the first module that needs employee screens (attendance), not in the
   job `hr-core`. This ADR fixes only the direction. It adds no route, no manifest, and no service worker now.
5. **Shared code.** The two shells share `apps/web/src/features/<module>/`, `src/lib/`, and `src/components/ui/`. A
   feature keeps one `service`, `queries`, and `hooks` layer; a shell owns only its layout, navigation, and thin
   route files (FA01).

## Considered

| Option | Result | Reason |
|---|---|---|
| Two separate apps (backoffice and employee) | Rejected | Login, session, CSRF, CSP, and Web Push would exist twice. A shared login across two origins needs SSO, which is out of scope |
| One app, one shell, responsive pages | Rejected | The backoffice layout (sidebar, wide tables) and an installed phone app (bottom navigation, offline cache) differ in structure, not only in width |
| One app, two shells (this ADR) | Chosen | One login and one session; the two navigation models stay separate |

## Consequences

- The PWA scope, manifest, and service worker are designed with the employee shell. They must not cache
  `__Host-hris_session` responses or API data of another account (a later design records this).
- Web Push (PRD row `notification`) needs one registration, not two.
- The permission catalog gains the permissions that select a shell when the employee shell is designed. This job adds none.
- The shell choice after login is a new rule of the auth flow. It needs its own BR and AC in the module that builds the second shell.
- All screens of `hr-core` use the backoffice shell.

## Revisit when

- Offline attendance (PRD row, issue #54) needs a service worker that conflicts with the backoffice shell.
- The company wants the backoffice reachable only from a separate network, so the two shells need two origins.
