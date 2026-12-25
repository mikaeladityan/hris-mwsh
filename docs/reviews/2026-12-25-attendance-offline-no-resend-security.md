# Security review: an offline command send never resumes by itself (fe)

Branch: `bugfix/attendance-offline-no-resend`. Plan: `docs/plans/2026-12-25-attendance-offline-no-resend.md` (T1, T2). Issue #132. Reviewed range: `origin/staging..HEAD` for `apps/web/src` (commits `60ecb77a` fix, `d43cad22` tests).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the track; self-review). The CODE gate is a separate review by another model family.

Scope: apps/web/src/hooks/use-command-outcome.ts (tests only elsewhere: apps/web/src/test/hooks, apps/web/src/test/rbac/use.account-companies.test.tsx, apps/web/src/test/settings/settings-write-outcome.test.tsx)
Skill: frontend-security-review
Findings: none; no must-fix and no should-fix finding
Remediation: none needed
Re-review: first review of the track. Scan `bun run check:security -- --base 6c0943cbd631ff85fce05c37192f64bc7eddf3bc --head HEAD` printed: security-quality: PASS (7 changed files, 1 security scope(s)). The later commit changes one test name and one plan line only.
Status: PASS

Entry points reviewed: 1 shared hook, no route and no server function.

- `useCommandOutcome` (used through `useSessionCommand` and `useSubmitFlow` by about 25 forms, and by the attendance punch flow) → the `mutationFn` of one `useMutation`.

## What changed

- `networkMode` is `'always'` instead of `'online'`. The mutation never pauses, so it never resumes by itself on the `online` event (BR31).
- `assertOnline()` runs after `onSend()` and before `options.execute`, on the first send and on the resend. When `onlineManager` is offline it throws `ApiOutcomeUnknownError('network')`. The attempt ends uncertain and keeps its key and payload; only Kirim Ulang sends it again.
- No new server function, route, permission key, dependency, request field, or `VITE_*` value. The change only stops a send; it adds no send path.

## Checklist result

### 1. Authorization (FS01)
No screen, route guard, `<Can>`, sidebar entry, or permission key changed. The API `RequirePerm` stays the authority. No super-admin logic.
Section result: PASS, no finding.

### 2. Session, cookie, and tokens (FS02, FA07)
No token, cookie, session ID, or storage code is touched. The identity is still read at each send, and a resend still checks it (`readIdentityRef.current()` against the attempt identity), so a resend cannot go out as another account. No module-level state is added (`assertOnline` reads the `onlineManager` singleton and holds no request or user data).
Section result: PASS, no finding.

### 3. BFF boundary and request middleware (FS07, FS08, FD03)
No server function, `bffCall`, CSRF, or CSP file changed. The guard sends nothing; it cannot add a request to the BFF.
Section result: PASS, no finding.

### 4. Env and bundle (FS05)
No `import.meta.env`, `process.env`, or `*.server.ts` import in the changed source.
Section result: PASS, no finding.

### 5. Rendering untrusted content (FS03)
No rendering change. The new error carries a fixed English message that no component shows.
Section result: PASS, no finding.

### 6. Redirects (FS04)
No redirect or `navigate` call.
Section result: PASS, no finding.

### 7. Errors (FS06)
The thrown error holds no stack, token, or body. No `console.*` call is added.
Section result: PASS, no finding.

### 8. Client trust and integrity (FF05, FS09 to FS12)
- Idempotency and lost answer (FS10, FS12): the key and payload of an attempt stay in the slot while the outcome is uncertain. An offline attempt ends uncertain with its key; Kirim Ulang reuses that key and payload. A new key is never computed for a command that may have committed. The change closes a gap in BR31: an offline attempt no longer leaves by itself later with the time of the return.
- Race: the pause is gone, so no send waits in memory across an identity change. The tests cover offline submit, offline resend, and an identity A, B, A round trip; none sends under a key the slot does not hold.
- No authority field is added to a request.
Section result: PASS, no finding.

### 9. Uploads and downloads
No change.
Section result: PASS, no finding.

### 10. Dependencies
No package added or changed. `bun run check:audit` is not required.
Section result: PASS, no finding.

## Coverage (owasp.md)
- Idempotency: not found: checked that an offline attempt keeps its key and a resend reuses it (tests "only Kirim Ulang sends the attempt again, with the same key").
- Race conditions: not found: checked a send that waited across an identity change (the pause no longer exists) and a second hook on the same slot (blocked while the attempt is uncertain).
- N+1: n/a: no call per row or in a loop.
- A01 Access control / API1 / API5 / API7: n/a: no access rule changed.
- A02 Misconfiguration / API8: not found: no env or header change.
- A03 Supply chain: n/a: no dependency change.
- A04 Cryptography: n/a: no crypto in the changed files.
- A05 Injection: n/a: no input reaches a query, HTML, or command.
- A06 Insecure design / API6: not found: the change enforces BR31 (no queue, no late send).
- A07 Authentication / API2: not found: checked that the identity check at each send is unchanged.
- A08 Data integrity: not found: checked that no stored time can come from a late send of an offline tap.
- A09 Logging and alerting: n/a: no log call added.
- A10 Exceptional conditions: not found: checked the offline path ends in the uncertain state, not in a stuck "saving" state.
- API3 Object properties, API4 Resource consumption, API9 Inventory, API10 Third-party APIs: n/a: no request shape or route change.

## Checked, no issue
- Authorization: no screen or key changed.
- Session: no token in the browser; no cookie change; identity read at each send.
- Integrity: no authority field in a request; key and payload kept while uncertain.
- Rendering: no `dangerouslySetInnerHTML`; no new text shown.

## Verification run in this launch
- `bun run --cwd apps/web test:logic`: exit 0 (273 files, 2828 tests).
- `bun run --cwd apps/web test:ui`: exit 0 (191 files, 2251 tests).
- `bun run --cwd apps/web typecheck:heap`: exit 0.
- `bun run --cwd apps/web check:conventions`: exit 0 (0 error, 0 warn).
