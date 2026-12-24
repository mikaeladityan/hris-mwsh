# Account activation, fe track: frontend security review

Skill: frontend-security-review. Plan: `docs/plans/2026-12-24-account-activation.md` task T28. Branch: `feature/account-activation-fe`. Reviewer: the building session (Claude Sonnet 5.5); the track CODE review by another model family follows.

Scope: apps/web/src/features/auth, apps/web/src/features/employee, apps/web/src/features/user, apps/web/src/components/account-link, apps/web/src/lib/account-link.ts, apps/web/src/lib/csv-file.ts, apps/web/src/app/(auth)/aktivasi.tsx, apps/web/src/app/(application)/employee/account-links/result.tsx, apps/web/src/app/(application)/employee/$id/index.tsx

Findings: 1 finding, rule FS02 and AA-BR9 (should fix, fixed). No high or medium finding.
1. apps/web/src/app/(auth)/aktivasi.tsx:8 (at the first review), rule FS07 and AA-BR9. The route set `Referrer-Policy: no-referrer`. The request middleware `securityHeaders` in `apps/web/src/start.ts` calls `stampSecurityHeaders` on the finished answer. It uses `response.headers.set`, so it replaced the route value with `strict-origin-when-cross-origin`. The token is in the URL fragment, and a browser never sends a fragment in `Referer`, so no token leaks. The origin and path of the page could still go to a cross-origin request. Confidence: likely; no browser run checked the final header.

Items checked with no finding:
- Fragment token (FS02, AA-BR9): `activation-page.tsx:60-61` copies the fragment to memory and removes it with `history.replaceState` before any request. The route has no loader and no `beforeLoad`, so the server render holds no token. The token goes in the POST body of `linkRedeemFn`, not in a URL. A test checks the route options.
- Public server function (FS07): `linkRedeemFn` is the only new function without `requireSessionMiddleware`. It is public by design (AA-BR8) and uses the `noStore` middleware and `POST`. CSRF runs in `start.ts` for every request.
- Session middleware (FS07): every other link function in `employee.functions.ts` and `user.functions.ts` (issue, void, bulk, preview, selection) lists `requireSessionMiddleware` and uses `POST` for writes. `guardSession` sets `Cache-Control: private, no-store` on each answer, so the issue and bulk answers that carry a link are not cached.
- Token never in the browser cache (AA-BR13): the BFF swaps the raw token for the link text with `toIssuedLink` and `toBulkLinks`, using `APP_ORIGIN` from `serverEnv()`. Every link mutation has `gcTime: 0` and `retry: false` (6 in `use.employee.ts`, 3 in `use.user.ts`). The link lives in the state of the open dialog. No atom, query, storage, or URL holds it. The bulk result lives in `accountLinkRunAtom`, which holds the account id, is cleared when the result route unmounts, and is never persisted.
- Web Storage and sinks (FS03): a grep of the track files finds no `localStorage`, `sessionStorage`, `dangerouslySetInnerHTML`, `eval`, `new Function`, `import.meta.env`, `process.env`, or `console.*`. The only `window.location` read is the fragment read above.
- WhatsApp link (FS03): the anchor has `target="_blank"` and `rel="noopener noreferrer"`. The `href` is `https://wa.me/<digits>?text=<encoded message>`; the host is fixed, so the value cannot choose a scheme. The message holds the link, which the user already holds.
- CSV (FS09, S18): `csv-file.ts` writes the BOM, CRLF, RFC 4180 quoting, and a leading `'` for `=`, `+`, `-`, `@`, tab, and CR. It does not use `exportToCSV`. The file is built in the browser from the in-memory result, saved through a `Blob`, and the object URL is revoked.
- Authorization (FS01): the employee detail buttons sit in `<Can perm={PERMISSIONS.employee.manage}>`, and the result route has `requirePermission(employee.manage)`. The `/user` row actions need `can("user:update")`, hide for the own account, an employee account, a protected target, and an act-as session. All keys come from `PERMISSIONS`. No new key. The API `RequirePerm` is the authority; the route side is "verify after merge" because the `be` track merges separately.
- Client trust (FF05, FS10): the browser sends `replace_link_id` and `link_id` only from a state that it read and showed in a confirm. The API still checks them (409 `LINK_CHANGED`). The issue routes carry no `idempotency_key` by design: a replay cannot return the same secret, and a lost answer goes to the confirm flow (AA-AC36).
- URLs (FS11): the new URL values are `account_state` (an enum), ids, and router history state `{ accountCreated: true }`. No name, email, phone, or token is in a URL.
- Redirects (FS04): `/aktivasi` redirects only to fixed `/login?notice=link_done` values. No user value reaches `navigate`.
- Errors (FS06): messages come from fixed Indonesian texts (`account-link.messages.ts`). No server text or stack shows.
- Removed surface: the typed-password reset dialog, hook, service function, and server function are gone. The `reset-password` path entry stays in `api-paths.ts` until T30.
- Dependencies: no package added.

Coverage (owasp.md): A01 access control: UI layers present, API authority, verify after merge. A02/A04 token handling: no token in cache or storage. A03 injection: no raw HTML, CSV formula escape. A05 headers: finding 1. A07 session: no change to cookie or session code. A08 integrity: ids from confirmed state only. Double submit: the link flow sends one call per confirm; a lost answer shows the uncertain state and never resends silently (AA-AC32, AA-AC36). HTTP N+1: no API call per row; the bulk run is one call.

Remediation: finding 1 first got a meta tag in `aktivasi.tsx`. The CODE review r1 (aafe-r1-r1-s0-F2, s10-F1) asked for the HTTP header on the final answer, and the orchestrator added `csp.ts` and `start.ts` to the fe track for this fix. `withSecurityHeaders` in `apps/web/src/lib/csp.ts` is now the body of the request middleware. It stamps `Referrer-Policy: no-referrer` and `Cache-Control: no-store` on the finished answer for the path `/aktivasi`, and keeps the global policy for every other path. The route sets no header of its own. The meta tag stays as a second layer. Tests in `apps/web/src/test/lib/csp.test.ts` read the headers of the final answer and fail without the stamp.

CODE review r1 changes with a security effect:
- The issue hooks of `employee` and `user` return the link to the caller by a `keep` callback and cache only the answer without it (AA-BR13, aafe-r1-r1-s6-F1). Tests read the mutation cache while the dialog is open.
- The dialog sends no issue after an unmount during the state read (AA-AC36, s0-F1).
- The result holder of a bulk run has the session identity as its `key`. A change of account unmounts it and clears the links (AA-AC22, s4-F1).
- A third-party origin check covers the page, the root route, the app stylesheet, and the CSP. A browser request recording needs a user yes and is not done (s10-F2, partial).

Re-review: CODE review r2 changed `issueOnce` (one-shot hand-off of the link, AA-BR13), the `resultWaiting` duty of the selection bar, the aria merge of the form input, and the static third-party check of the activation page test. Cheap checks run after the fixes in this session: `test:ui` for `src/test/account-link`, `auth`, `employee`, `user`; `test:logic` for the same folders and `src/test/lib`; `typecheck:heap`; `check:conventions`; `check:arch`; `check:parity` without `--strict`. All passed. `bun run check:security` was not run. Verification is CI only (user decision 2026-12-23, temporary deviation); CI runs the scan on the committed refs.

Status: PASS
