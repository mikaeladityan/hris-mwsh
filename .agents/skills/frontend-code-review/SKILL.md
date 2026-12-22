---
name: frontend-code-review
description: 'Review apps/web code against the frontend rule catalog (F rule IDs, machine IDs, DS rules). Report findings by severity with file:line and a fix. Use to review a diff, branch, or snippet, and as the frontend code review gate; "review kode frontend". Not for backend.'
---

# Frontend Code Review (Gate)

Gate position, reviewer, modes, severity, and report rules:
`../backend-code-review/references/gate-protocol.md`. Use this skill for frontend (`apps/web`) code only.

## Procedure

1. Read `../frontend-dev-flow/references/rules.md`. For UI changes, read `docs/DESIGN.md`
   and cite `DS-xxx` IDs next to FU IDs. Open `architecture.md`, `react.md`, or
   `anti-patterns.md` only to confirm a finding.
2. Confirm the earlier gates ran. Flag 🔴 if visibly skipped:
   - `frontend-security-review` with its evidence file for a change to production source under
     `apps/web/src/`: `docs/reviews/YYYY-MM-DD-<topic>-fe-security.md` (one record per gate,
     flow §7). The format and the labels the scan needs are in `feature-execute` §4 step 1;
   - `frontend-auth` Checklist B for each new or changed gated screen: route guard, `<Can>` on
     write controls, sidebar `perm:`. A missing layer is 🔴: the feature works only for
     super-admins;
   - tests for each changed service, query factory, hook, schema, and converter (FQ01), the
     permission tests (FQ04), and exact call assertions (FQ07).
3. For each new or changed list screen, open `docs/modules/<module>/ui.md`. Find the recorded
   list loading mode (`paged`, `infinite`, or `infinite-virtual`). Check the code against it.
4. Check the diff against the high-miss table, then the rest of the catalog.
5. Run the cheap, decisive checks from the repo root. A read-only reviewer reads the author's
   output instead (`../backend-code-review/references/gate-protocol.md`).
   ```bash
   bun run --cwd apps/web check   # conventions F001-F008/FA01/FA02/FA05/FA06/FD04/FS1, arch FL/FN/FA01b/F005/palette, tsc
   bun .agents/skills/frontend-verify/scripts/verify-greps.ts   # 6a-6i on added lines
   ```
   That set is canonical. Do not invent new greps and do not keep a second copy here. A
   convention, arch, or grep hit is a finding; cite the rule ID it names. A `warn` line
   (F003, F006, and a local schema mirror of F005) in a changed file is 🟡 at least.
6. Write the report below. Cite the rule ID in every finding.

## High-miss checks

| Rule | Check | 🔴 when |
|---|---|---|
| FS01 | Each gated screen: route `beforeLoad` `requirePermission(context.store, PERMISSIONS...)`, `<Can perm>` on create, edit, delete, and bulk controls, sidebar `perm:`; the Go route has `RequirePerm` with the same key (before the `be` merge: the key in the contract, `api.md`, or the plan; verify the route after the merge) | Any of the three UI layers missing; a raw string key; the UI layer treated as the only check |
| FA02 | API calls only through a server function (`<feature>.functions.ts`: `requireSessionMiddleware` + `bffCall`) that only `<feature>.service.ts` calls | `fetch`, a `*Fn` call, or axios in a component, hook, route, or loader; a server function without `requireSessionMiddleware` |
| FS07 / FS08 | A state-changing server function uses `POST`; `start.ts` keeps the CSRF and CSP middleware; no generic proxy; no API response header forwarded; `apps/web/src/lib/api-paths.ts` has the path | `method: "GET"` for a write; a server function that takes a path from input; a new cookie; `'unsafe-inline'` in a production `script-src` |
| FA03 / FA04 | Layer direction schema → service → queries → hooks → components → routes; no cross-feature `.service.ts` import | A lower layer imports an upper one; `import ... from "@/features/<other>/<other>.service"` |
| FT02 / FD01 | DTOs from `@/lib/contract-types` (generated contract types); enums from `@hris/shared/enums`; FE schema file holds only `.extend()` form fields | Local `z.object` or interface for a wire shape; a field list in `contract-types.ts`; a `Response…` or `Param…` import from `@hris/shared`; re-export file; named derivative DTO export; index-signature API type |
| FT01 / FT03 | No `any`, `as any`, `Record<string, any>`, `Function`; `unknown` narrowed | Any of them outside `components/ui/form/*` and test mocks; `JSON.parse(...) as X` |
| FT09 / FD02 | Explicit service return types; `useMutation<ResponseDTO, ApiClientError, RequestDTO>` | Inferred return type or mutation generics |
| FD10 | Hook split `use<X>` / `useForm<X>` / `useAction<X>` / `use<X>TableState` / `use<X>Query`; combined list + detail hook gated with `skipToken` | Mutation in a `use<X>` hook; `enabled: !!id` on a combined hook that exposes `refetch()` (stray 404s) |
| FA06 / FD05 | `queryKey` + `queryFn` only in the query factory; root key constant; `invalidateQueries({ queryKey: [KEY], type: "all" })` after every mutation (sign-in and logout remove `AUTH_ME_KEY` instead, FD05); new loader lines use `queryClient.query({ ...opts, staleTime: "static" })`; a list that follows the URL search starts with `startQuery` / `startInfiniteQuery` and is never awaited | Inline keys in a hook or loader; a mutation without invalidation, except that case; a new `ensureQueryData` / `fetchQuery` / `prefetchQuery`; a list loader that awaits or returns its list query |
| FD06 / FQ07 | One API call per list or detail; independent calls run in `Promise.all` in a loader. The service test asserts the exact server function calls | An API call in a loop or per row (HTTP N+1); sequential awaits that do not depend on each other; a call-count assertion missing for a changed service |
| FD04 | List state in the URL: shared query schema in `validateSearch` through `parseListSearch`, `loaderDeps`, TableState hook; filter and sort reset `page: 1`; debounced search; mode matches `ui.md` | Filters in `useState`; `URLSearchParams` by hand; page not reset; list screen without a recorded mode |
| FD03 / FF06 | Errors surface as `ApiClientError`; forms call `handleApiFormError(error, form.setError)`; other actions set `errorAtom` | try/catch in a service; a swallowed error; server field errors shown only as a toast |
| FF01 / FF04 | react-hook-form + `zodResolver` + `<Form methods={form}>` + `*Form` wrappers; no `z.coerce` | Raw `<form>`; `useState` per field; another form library; `z.coerce.*` |
| FF02 / FF03 | Form schema `.extend()`s the form-only schema of `@hris/shared`; the converter is typed `(values) => RequestXDTO` and `satisfies` the contract request; field names equal contract field names | Form schema written from scratch; untyped converter; renamed fields |
| FF08 | Destructive actions through `ConfirmDialog` + an action hook | `window.confirm`; a delete on a plain `onClick` |
| FT04 / FT05 | Hooks at the top level in the same order; no `useEffect` to derive state or fetch (accepted effects in `react.md`) | A hook after an early `return` or in a condition; `useEffect(() => setX(...), [y])`; fetch in an effect |
| FT08 | List items keyed by the data id; `DataTable` `getRowId` | `key={index}` on data rows |
| FA07 | No server-side writes of user data into module state; the store of a request is per request | A module-level variable that holds a user or session data; a route with user data and no `private, no-store` |
| FU01 / FU02 | shadcn primitives from `@/components/ui`; `DataTable` for tables; semantic tokens only (DS-N01–N05, DS-C01–C07) | A native control, raw `<button>` / `<table>`, `title=` tooltip, palette class, hex or `rgb()`, `bg-white` (verify-greps 6a–6c, 6g) |
| FU04 | Loading (`TableSkeleton` / `Skeleton`), empty, and error states; submit disabled while pending | A data view without one of these states |
| FU05 | Labels, accessible names, dialog titles (DS-A02–A05) | An input without a label; an icon button without `aria-label`; a click handler on a `div` |
| FU06 | Sort, filter, and paging through the API | `.sort()` / `.filter()` on page data |
| FU07 | Enum labels in `<feature>.labels.ts` typed with the shared enum type | Inline label switch; a `Record<string, string>` map |
| FU09 | `meta.label` on every column with a renderer `header`; the text equals the first line of the visible header, dynamic parts included; `<group> · <leaf>` when a leaf text repeats | A label copied from a tooltip `title`; a label without the dynamic part; a helper-call, spread, or empty string header without a label (F008); a label built from a nullable field |
| FU10 | Screen patterns of `docs/DESIGN.md` → Screen Patterns on new and touched screens (DS-F, DS-G, DS-O, DS-B, DS-M, DS-W; `frontend-design`) | Two primary actions on one page; a long form with line items in a dialog; a success dialog that shows no one-time value; a warning in a toast; "Apakah Anda yakin" or `Ya` / `Tidak` buttons; a generic "Tidak ada data"; a disabled row checkbox |
| FS02 / FS04 / FS05 | No token in the browser (storage, atom, server function result); cookie only through `SESSION_COOKIE_OPTIONS`; `next` checked; no secret `VITE_*`; server env only in `.server.ts` | Any of them (also `check:security` FSEC001–FSEC004) |
| FS10 | `idempotency_key` lifecycle where the contract request has the field: one key per dialog open, a new key when the payload changes, a reset after success (S11); the key and payload stay while an outcome is uncertain (FS12) | No key; a key per click, per render, or per `mutate` call; no reset after success; a disabled button used as the only double-submit guard |
| FS12 | An S11 write: the hook uses `@/hooks/use-command-outcome`; uncertain state with read-only fields and "Kirim Ulang"; identity read inside `mutationFn`; per-command list of post-replay codes; refresh after `mutateAsync`, outside `onSuccess`; pending attempt owned by the component that stays mounted | A lost answer shown as a failure; an editable form or a renewed key while uncertain; a refresh returned or awaited in `onSuccess`; a resend rejection that unlocks the form without a listed post-replay code; a generic `VALIDATION_ERROR` in that list; an identity check only at click time |
| FQ08 | Each write hook on the outcome layer has the FQ08 tests (rejection, lost answer then resend, rejected resend, identity change, refresh failure) and the UI hand-off test | A missing path; a network failure faked as `ApiClientError(0, ...)` |
| FQ01 / FQ07 | Logic tests exist; service tests assert the exact server function calls | Missing; `toHaveBeenCalled()` without arguments |

## Also check

- DRY (`AGENTS.md` → Coding guidelines, "Reuse before you write"): a pattern used twice becomes
  a shared component, hook, or helper (`frontend-ui`). Search `@/lib/utils`, `@/shared/hooks`,
  `@/hooks`, and `@/components/ui/*` with CodeGraph or Grep before you accept a new helper. Only
  business-agnostic code moves there; feature code stays in `src/features/<module>/`, and the
  shared folders never import `@/features/*` (`docs/conventions/discovery.md` §4). New code that
  rebuilds an existing shared export is a finding.
- Names (`AGENTS.md` → Coding guidelines, "Readable code"): use the domain terms of
  `docs/product-context.md` and the Go module name; one responsibility per file.
- Comments explain why, not what. No `TODO`/`FIXME`, no commented-out code.
- No dead code: unused imports, props, exports, hooks, atoms, or Tailwind classes.
- Component size (FA08): 400 lines or less, one responsibility per file (list orchestrator,
  form body, dialog shell, columns). More than three `useState` or two `useEffect` calls in one
  component → consider a custom hook.
- Props (FT06): a named `Props` type or interface, no `React.FC`, callbacks named `onX`.
- `className` order: the component's own classes first, the incoming `className` last, through
  `cn()`, so callers can override.
- Hydration safety (FD08): no `new Date()`, `Date.now()`, or `Math.random()` in render;
  formatters from `@/lib/utils`; `useId()` for label ids.
- Component isolation: a reusable component gets its data through props or a provider that
  always exists where it renders. It does not read a feature hook or atom that some callers
  lack.
- Memoization: `useMemo` / `useCallback` for a measured cost or a stable reference (a
  `DataTable` `columns` array, a complex object prop to a memoized child).
- Framework habits: no `next/*` imports, no `"use client"`, no `process.env.NEXT_PUBLIC_*`.
- Search input: a URL-backed input uses `useDebouncedUrlInput` (`@/shared/hooks`), not
  `useState(search.x)` + `useDebounce` + an effect (stale text after back navigation).
- Combined list + detail hook: `refetch` calls only the active query, never
  `Promise.all([list.refetch(), detail.refetch()])` (a `skipToken` refetch sets `isError`).

## Report format

```markdown
# Frontend Code Review — <scope> (<mode>, self-review: yes/no)

## 🔴 Critical (must fix)
### 1. <short title> (<rule ID>)
`apps/web/src/features/master/unit/components/index.tsx:42`
Problem: <what is wrong and the concrete consequence>.
Fix:
```tsx
<corrected code>
```

## 🟡 Should fix
### 1. ...

## 🟢 Nits
### 1. ...

## ✅ Good
- <specific things done well, max 3>

Gates: security review <ran + evidence / not applicable / MISSING>, tests <present / MISSING>,
list mode in ui.md <recorded / not applicable / MISSING>, check <clean / N errors, M warn>,
design greps <clean / N matches>.
```

Follow the report rules of `../backend-code-review/references/gate-protocol.md`.
