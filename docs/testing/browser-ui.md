# Browser and UI Verification

Use this recipe for a change to a route, component, form, table, dialog, permission visibility,
or responsive behavior. The visual rules come from `apps/web/src/styles.css`, `docs/DESIGN.md`,
and the `frontend-ui` skill.

The run procedure and the ask-first question are in `frontend-testing` → Browser and E2E gate
(FQ06). This file owns the matrix and the evidence format.

## Setup

1. Get the user's yes first (`frontend-testing` → Browser and E2E gate).
2. Follow steps 1–5 under "After a yes" in that gate.
3. Open the affected route with an authenticated account that has the right permissions. Record
   the role or permissions, the seed or fixture, and the URL.
4. If no browser is available, run `bun run check`. Then report the browser verification as
   `unavailable`, not as a pass.

## Verification matrix

| Area | Check |
|---|---|
| Viewport | Narrow mobile, tablet (`md`), desktop (`lg`), and `xl` when the layout changes |
| Navigation | Route entry, active sidebar item, back and refresh, direct URL |
| State | Loading, success, empty, validation error, API error, disabled or pending |
| Permission | An action without permission is hidden or disabled, and the backend still refuses the route |
| Form | Linked labels, keyboard order, visible focus, invalid message, submit and retry |
| Table | Readable header and cells, horizontal overflow, sort, filter, pagination, sticky behavior |
| Responsive | No clipped action, no dialog outside the viewport, large enough touch targets |
| Accessibility | Semantic role and name, dialog focus trap, Escape, contrast, screen-reader text |
| Print | Only when the scope prints: A4 preview, repeated header, readable in grayscale |

Check the states that the change touches. For a data-fetching UI, also check the error, loading,
and empty states.

## Evidence format

```text
Route: /purchase/po/local
Account: staff fixture; purchase:local:read
Viewports: 390x844, 1024x768, 1440x900
States: loading, empty, populated, 403 action hidden
Evidence: screenshot <path> / browser unavailable (reason)
Result: pass | fail | blocked
```

A presentation-only change does not need a component test by default. A concrete behavior risk
needs an RTL test at the right layer. Examples: submit, permission gate, keyboard, conditional rendering. Do not add a snapshot only to raise coverage.
