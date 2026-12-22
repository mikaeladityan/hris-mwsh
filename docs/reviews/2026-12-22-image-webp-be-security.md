# Security review: image-webp be track (T7, T8), self-review T10

Branch: `feature/image-webp`. Reviewed diff: `e3ad584..cb4fec0` under `apps/api` (T7 `9982ca9`, CI fix `6664ec3`, T8 `139aca3`).
Reviewer: claude:sonnet (the be worker that built the track; self-review, flow §7).

Scope: apps/api (`internal/modules/me` (`webp.go`, `reencode.go`, `profile.go`, `signature.go` and their tests), `go.mod`, `go.sum`)

Skill: backend-security-review

Verification note: the user decision of 2026-12-23 (CI only, temporary) forbids local gates in this sprint. `go test`, `vulncheck`, `check:security`, and `check:audit` ran in CI only. This file reports what CI showed on `6664ec3` and what the code review by hand found. A scan result on the final head is not in this file yet.

Section result: no must-fix finding. One dependency note (D1) and one environment note (E1) are accepted. Nothing is open.

## Routes reviewed: 5

The change adds no route, no permission key, no migration, and no contract change. It changes the output of two self-service routes in `apps/api/internal/modules/me/routes.go`:

1. `POST /api/app/me/photo` (`forbid`, `photoBody`)
2. `DELETE /api/app/me/photo` (unchanged)
3. `GET /api/app/me/signature` (unchanged)
4. `POST /api/app/me/signature` (`forbid`, `signatureBody`)
5. `DELETE /api/app/me/signature` (unchanged)

Every chain keeps Authenticate, RequireActive, and Validate. These routes are the S01 exception (self-service, own account rows, no `RequirePerm`). The identity comes from the token only (S10).

## Findings

| # | Severity | Disposition | What |
|---|---|---|---|
| D1 | note | accepted | `github.com/kolesa-team/go-webp/v2` v2.1.0 is a new dependency with cgo-free native code, but it uses `unsafe` and assembly (`internal/resample` for amd64 and arm64, `internal/vp8enc/trellis_avx2_amd64.go`). It requires `golang.org/x/sys v0.50.0`; the repo has v0.51.0, so Go keeps v0.51.0 (minimum version selection). Risk: a memory bug in the encoder. The encoder gets only an image that the pipeline already decoded and fitted to 800 pixels or less per side (AB5), so an attacker controls pixel values, not sizes. No external input is parsed by this package. |
| E1 | note | accepted | In the local browser check, the `/me` page did not show the stored images. The CSP `img-src 'self' data: blob: https:` (`apps/web/src/lib/csp.ts:32`) blocks the `http://` local MinIO URL. This is the local environment. It is not a WebP defect and not a CSP change request. |

No finding changes code. Remediation: none needed.

## Checklist coverage

### 0. Business rules
BR4 (no metadata), BR5, BR6 to BR11 each have a test in `webp_test.go`, `reencode_test.go`, `photo_test.go`, or `signature_test.go`. No gap.

### 1. Authorization (S01, S05)
- The five routes keep their chains. The 401 tests and the own-row scope tests of `photo_test.go` and `signature_test.go` stay.
- The actor comes from `auth.UserFrom(ctx)` only (AB6, S10).

### 3. Input (H02, H03, S06, S19)
- `middleware.BodyLimit` stays on both uploads (`maxPhotoBody`, `maxSignatureBody`).
- The decoder is unchanged: JPEG, PNG, and WebP input through `golang.org/x/image v0.49.0` (pure Go). The size and magic-byte checks run before the pixel decode (AB1, AB2).
- Storage keys stay random (`<uuid>.webp`). The content type is fixed by the server (`image/webp`), not by the client.

### 4. Data exposure (S19)
- The encoder writes the pixels only. The RIFF chunk list of the output has only `VP8`, `VP8L`, `VP8X`, and `ALPH` chunks. No `EXIF`, `XMP `, or `ICCP` chunk (AB3, BR4). Test: `webp_test.go`, `reencode_test.go` (EXIF photo through `requireOnlyImageChunks`).
- Errors from the encoder map to 500 `IMAGE_PROCESS_ERROR`. No library text reaches the response.

### 5. Configuration (S04, S07, S08)
- No new variable, no secret. A new dependency is in `go.mod` and `go.sum` from `go get` and `go mod tidy`.
- `govulncheck` and `bun audit`: run in CI only (user decision). The CI result on the final head is a gate for the merge, not recorded here.

### 8. Fraud and integrity (S19)
- Uploads: size, magic bytes, random key, private storage, presigned download. Unchanged.
- The transaction rule holds: a failed write removes only the new object (`TestTransactionFailureRollsBackAndRemovesOnlyTheNewObject`). The SQLSTATE 22001 line in the CI log comes from this intended test.
- Old objects (`.jpg`, `.png`) stay readable: the key comes from the row, not from the extension (AC13, T8 test).

### Coverage (owasp.md)
- Idempotency: n/a. The two routes replace an own-account file. They post no balance, money, or document.
- Race conditions: not found. Checked: the service keeps the account lock and the single transaction of the row write; the change touches only the encode step before it.
- N+1: n/a. No new query.
- A01 Access control / API1 / API5 / API7: not found. Checked: the S01 exception chains and the own-row scope tests.
- A02 Misconfiguration / API8: not found. Checked: no new variable, route, header, or CSP change (E1 is a local setup note).
- A03 Supply chain: found, D1. Checked: the module path, the pinned version v2.1.0, the `x/sys` floor, `go.sum` lines. The user chose this encoder (Q1 round 1, 2026-12-22). Other encoders were rejected in discovery (archived, one star, lossless only, or cgo with the CVE-2023-4863 history).
- A04 Cryptography: n/a. No hash or key change.
- A05 Injection: n/a. No SQL, shell, or template change.
- A06 Insecure design / API6: not found. Checked: AB1 to AB6 each have a test (list below).
- A07 Authentication / API2: n/a. No auth change.
- A08 Data integrity: not found. Checked: the encode happens before the storage write; an encode error stores nothing and keeps the old row.
- A09 Logging and alerting: not found. Checked: no new log call. No user value in a log.
- A10 Exceptional conditions: not found. Checked: a malformed lossless WebP input returns a decoder error and 500 `IMAGE_PROCESS_ERROR`, and the process stays up (AB4 test).
- API3 Object properties: n/a. The response types are unchanged.
- API4 Resource consumption: not found. Checked: the encoder input is at most 800 x 800 (AB5 test with a 24 MP image that fits to 512 x 341 and 800 x 533). The 60 s request timeout stays. No new cap needed.
- API9 Inventory: n/a. No route added.
- API10 Third-party APIs: n/a. The encoder is a library, not a remote call.

### Abuse-case walk (AB1 to AB6)

| Case | Result | Test |
|---|---|---|
| AB1 wrong content (HTML with an image type) | 422, nothing stored. ok (S19) | existing `image_test.go` |
| AB2 decompression bomb (huge header) | 422 `dimensions`, no pixel decode. ok (C01) | existing `reencode_test.go` |
| AB3 metadata leak (GPS EXIF, XMP, ICC) | chunk list has only image chunks. ok (S19) | `webp_test.go` (AC4 at the encoder), `reencode_test.go` (AC4 by route) |
| AB4 crafted WebP (truncated lossless) | decoder error, 500 `IMAGE_PROCESS_ERROR`, process stays up. ok (C01) | `reencode_test.go` |
| AB5 encoder memory (40 MP class upload) | encoder sees the fitted image only. ok (C01) | `reencode_test.go` (24 MP gray PNG) |
| AB6 other account | not possible, identity from the token. ok (S05) | existing `photo_test.go`, `signature_test.go` |

Abuse-case rows 1, 2, 5, 6 of the generic walk (tamper, repeat, amount, posted record) are n/a: the routes take a file, no price, quantity, or status.

## Evidence from the browser check (T9)

- Photo (JPEG 800 x 600, 26,296 B) became `accounts/.../*.webp`, 3.4 KiB, `image/webp`, chunk `VP8 `.
- Signature (PNG 600 x 200 with alpha, 4,200 B) became `signatures/.../*.webp`, 1.3 KiB, `image/webp`, chunk `VP8L`.
- The browser decodes both files (512 x 384 and 600 x 200).
- Limits: see E1 and the T9 ledger row (AC13 in the browser was not run; the T8 Go test covers it).

## CI evidence (final head is not yet scanned)

- PR #85 head `6664ec3`: sop-gate, backend-integration, backend-migration green. The CI log is the only run of `go test -race` for this track.
- Lint QF1002 and the unused helper `near` were fixed in `6664ec3`.
- The SECURITY QUALITY job failed before this file existed. It reads this file.

Findings: D1 (new encoder dependency with `unsafe` and assembly, accepted, A03) and E1 (local CSP and `http` storage, accepted). No must-fix and no should-fix finding.

Remediation: none needed.

Re-review: not run locally (CI only, user decision 2026-12-23). The scan `bun run check:security` runs in CI after the push of this file. If CI prints a finding or a different result, fix the cause, commit, and push again.

Status: PASS
