# Me

Status: implemented (own profile, photo, signature, lossy WebP photo, lossless WebP signature; `docs/plans/2026-12-22-image-webp.md`)
Owner modules: backend `apps/api/internal/modules/me/`, contract `packages/contract/openapi/paths/me.yaml`, frontend `apps/web/src/features/me/`
Base path: `/api/app/me`
Plans: [2026-12-22-image-webp](../../plans/2026-12-22-image-webp.md) (approved 2026-12-23, mode 1)
Design: [`flow.md`](flow.md) (image upload pipeline)

Legacy doc: `apps/api/docs/application/me/README.md`. This folder holds only the image upload
change. The rest of the module is still described in the legacy doc.

## Purpose

An account holder manages their own data. Two uploads are images: the profile photo and the
signature. The API stores each image in S3-compatible storage and the database holds the key.
This change stores both images as WebP.

## Problem and impact

- **Problem:** the API stores the photo as JPEG and the signature as PNG. Both files are larger than
  the same image as WebP. The signature PNG is the larger loss.
- **Who has it:** every account holder who sees the photo or the signature, and the storage bill.
- **Outcome:** a new photo is lossy WebP. A new signature is lossless WebP with its transparency.
- **Success signal:** a new object has content type `image/webp` and key extension `webp`. It has no
  source metadata. The size is not larger than the JPEG or PNG output of the same input at the same
  fit. The plan measures this on sample files.
- **Non-goals:**
  - No move of `reencode` to `platform/`. It stays in `me`.
  - No change of the accepted input types (JPEG, PNG, WebP), the file limits, or the fit sizes.
  - No backfill of existing objects.
  - No fallback for a browser without WebP.
  - No change of the OpenAPI contract and no database migration.
- **Affected:** `me` (photo and signature upload), the web display of the photo and the signature
  (`<img>` with a presigned URL), modules that presign the photo (`auth`, `user`; they read only the key).

## Codebase findings

Existed before the change (discovery findings of 2026-12-22; the names `formatJPEG` and `formatPNG` are now `formatWebPLossy` and `formatWebPLossless`):
- `apps/api/internal/modules/me/reencode.go`: decodes JPEG, PNG, and WebP; rotates by the EXIF
  orientation; fits inside a square; drops all metadata; checks `maxPixels` (40 million) and
  `maxDecodedBytes` (160 MiB); allows 2 decodes at once. The output is JPEG quality 80 (`formatJPEG`)
  or PNG best compression (`formatPNG`).
- `apps/api/internal/modules/me/profile.go:38` uses `formatJPEG` (fit 512). `signature.go:38` uses
  `formatPNG` (fit 800).
- `apps/api/internal/modules/me/upload.go:75,87` calls `reencode` and returns the content type and
  the extension of `rules.output`. `profile.go:104` and `signature.go:69` build the key with that
  extension. `service.go:145` stores the object with that content type.
- `checkImage` (`image.go`) accepts the declared type only when the magic bytes agree.
- `golang.org/x/image v0.49.0` (`apps/api/go.mod:30`) decodes WebP and does not encode it.
- `photo_test.go:36` asserts the `.jpg` key suffix. `reencode_test.go` asserts JPEG or PNG output
  in `TestUploadPhotoStoresAJPEGForEverySourceFormat` (line 191),
  `TestUploadPhotoPutsATransparentPNGOnAWhiteBackground` (215),
  `TestUploadSignatureStoresAPNGForEverySourceFormat` (229), and the signature alpha test (252).
  The plan changes these tests to expect WebP. The photo flattens alpha onto white today
  (`flatten`, JPEG has no alpha); the WebP photo keeps this behavior (see SOP decisions).
- The web app shows the images with `<img>` and a presigned URL. The file route accepts JPEG, PNG,
  and WebP (`apps/web/src/features/me/file-route.server.ts:21`). The photo input uses `accept="image/*"`.
- `uploadPhoto` stores the new object, writes the row, then deletes the old object
  (`profile.go` `uploadPhoto`). A new upload therefore replaces an old JPEG or PNG object.
- `apps/api/.golangci.yml` has no depguard rule against an image encoder.
- No other module reads a signature. `auth` and `user` presign only the photo key.
- Lessons: none match upload or image encoding. L402 and L569 apply to the plan tests (probe the
  multipart part type and the library input limits before they become rules).

Not found: a WebP encoder in the repo; a module doc for `me` (this file is the first).

Practice (encoder research, 2026-12-22):
- Practice: `golang.org/x/image/webp` is decode only; an encoder proposal is open at
  <https://golang.org/issue/45121> (status not confirmed).
- Practice: `github.com/kolesa-team/go-webp/v2` v2.1.0 (2026-12-04) is pure Go with no cgo and no
  libwebp. It encodes lossy VP8 (`Quality` 0–100), lossless VP8L (level 0–9), and alpha. License MIT
  (parts adapted from libwebp under BSD-3-Clause). It requires Go 1.27. Its only non-stdlib
  dependency is `golang.org/x/sys` (already an indirect requirement, `go.mod:327`). It has assembly
  on amd64 and arm64 and a `-tags purego` build. GitHub lists no security advisory and no security
  policy. Source: <https://github.com/kolesa-team/go-webp>,
  <https://pkg.go.dev/github.com/kolesa-team/go-webp/v2>. v2 is new (v2.0.0 on 2026-11-22).
- Practice: `mayahiro/go-webp` v0.4.0 is pure Go with lossy, lossless, and alpha, but has 1 star and
  an 0.x API. Source: <https://github.com/mayahiro/go-webp>.
- Practice: `HugoSmits86/nativewebp` encodes lossless only. Source: <https://github.com/HugoSmits86/nativewebp>.
- Practice: `gen2brain/webp` was archived on 2026-11-26. Source: <https://github.com/gen2brain/webp>.
- Practice: libwebp bindings with cgo (for example `chai2010/webp`) carry the CVE-2023-4863 history
  (heap overflow in the lossless decode path, fixed in libwebp 1.3.2) and add cgo to the CI and deploy
  build. Source: <https://security.snyk.io/vuln/SNYK-GOLANG-GITHUBCOMCHAI2010WEBP-5922121>.
- Practice: browser support of WebP is 97.3 percent global (Chrome 32, Edge 18, Firefox 65, Safari 16
  full; Safari 14–15.6 partial). Source: <https://caniuse.com/webp>.

Recommendation: use `kolesa-team/go-webp/v2` for the encoder, keep `x/image/webp` for the decoder.
Reason: pure Go (no cgo risk on CI and deploy), lossy and lossless with alpha, MIT, and the Go 1.27
floor equals this repo's toolchain (`go 1.27.5`). The encoder runs on an image that `fit` already
reduced to 800 pixels or less per side, so its memory use is small and bounded.

Unverified (labeled `[Guessing]`, each becomes a plan task):
- `govulncheck` result for the new module.
- That the encoder writes no EXIF, XMP, or ICC chunk. The documented options name no metadata field.
  A test must scan the output bytes for those chunks (`EXIF`, `XMP `, `ICCP`).
- That lossless output keeps the exact color under transparent pixels only with the `Exact` option.
  The default is smaller and the difference is invisible. The plan tests alpha round trip.

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| Any active account | Upload, replace, and remove their own photo and signature | none (S01 exception for `me/`) | the token account only | implemented |

## Scope

In scope:
- The stored format of the profile photo (lossy WebP) and the signature (lossless WebP).
- The content type and the key extension of new objects.
- The security evidence for the new encoder dependency.

Out of scope: see Non-goals.

## Business rules

Rows BR1–BR5 describe behavior that exists and stays. Rows BR6–BR11 are the WebP change.

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | An upload accepts JPEG, PNG, and WebP. The declared type must equal the type of the first bytes | `image.go` `checkImage` | handler | implemented |
| BR2 | The photo file is at most 5 MiB (body 6 MiB). The signature file is at most 2 MiB (body 3 MiB) | `profile.go`, `signature.go` | route `BodyLimit`, handler | implemented |
| BR3 | The decode refuses an image over 40 million pixels or over 160 MiB decoded, and allows 2 decodes at once | `reencode.go` | handler | implemented |
| BR4 | The stored image holds no source metadata (EXIF, XMP, ICC, GPS). The EXIF orientation of a JPEG is applied before the encode | `reencode.go` | handler | implemented |
| BR5 | The stored image fits inside 512 pixels (photo) or 800 pixels (signature) and is never enlarged | `profile.go`, `signature.go` | handler | implemented |
| BR6 | A new photo is stored as lossy WebP with quality 80 | user Q2, 2026-12-22 | handler | implemented |
| BR7 | A new signature is stored as lossless WebP and keeps its transparency | user request, 2026-12-22 | handler | implemented |
| BR8 | A new object has content type `image/webp` and key extension `webp` | user request | handler, service | implemented |
| BR9 | An object stored before this change stays JPEG or PNG, keeps working, and is not rewritten. The next upload replaces it | user Q4, 2026-12-22 | service | implemented |
| BR10 | The WebP encoder is pure Go (no cgo), has a clean `govulncheck`, and has a recorded security review before the merge | user Q1, 2026-12-22 | CI, `docs/reviews/` | implemented |
| BR11 | The system gives no fallback for a browser without WebP | user Q3, 2026-12-22 | none (accepted) | implemented |

An encode failure keeps the existing result: 500 `IMAGE_PROCESS_ERROR`, no object stored, the old row
and object unchanged (`upload.go` `readImage`, `profile.go` `uploadPhoto`).

## Acceptance criteria

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR6, BR8 | Given an active account, when it uploads a JPEG photo, then the response holds a presigned URL, the stored key matches `accounts/<id>/<random>.webp`, and the content type is `image/webp` | `/me` profile | Go handler test |
| AC2 | BR6 | Given a photo of 2000 x 1000 pixels, when it is uploaded, then the stored image is 512 x 256 and decodes as WebP | `/me` profile | Go test |
| AC3 | BR7, BR8 | Given a PNG signature with a transparent background, when it is uploaded, then the stored key ends in `.webp`, the content type is `image/webp`, and the stored image has the same pixels, including alpha, as the fitted source | `/me` signature | Go test |
| AC4 | BR4 | Given a JPEG of 200 x 100 pixels with GPS EXIF, an XMP block, an ICC profile, and orientation 6, when it is uploaded as a photo, then the stored bytes decode as WebP, the stored image is 100 x 200 pixels (the pixels move as orientation 6 says), and the RIFF chunk list of the output holds only `VP8`, `VP8L`, `VP8X`, and `ALPH` chunks: no `EXIF`, `XMP `, or `ICCP` chunk | `/me` profile | Go test on the RIFF chunk list and the decoded image |
| AC5 | BR9 | Given an account whose photo key ends in `.jpg`, when it reads its profile, then the presigned URL is returned and the object is not changed | `/me` profile | Go test |
| AC6 | BR9 | Given an account whose photo key ends in `.jpg`, when it uploads a new photo, then the new key ends in `.webp` and the old object is deleted | `/me` profile | Go test |
| AC7 | BR1 | Given HTML bytes declared as `image/png`, when they are uploaded, then the answer is 422 and nothing is stored | `/me` profile | existing test |
| AC8 | BR3 | Given a PNG header of 10000 x 10000 pixels, when it is uploaded, then the answer is 422 `dimensions` and no pixel is decoded | `/me` profile | existing test |
| AC9 | BR1, BR6 | Given a WebP photo, when it is uploaded, then it is decoded, fitted, and stored as lossy WebP quality 80 | `/me` profile | Go test |
| AC10 | BR2 | Given a photo of 5 MiB plus 1 byte, when it is uploaded, then the answer is 413 `IMAGE_TOO_LARGE` | `/me` profile | existing test |
| AC11 | BR10 | Given the final commit, when `bun run --cwd apps/api vulncheck` runs, then it reports no vulnerability, and the security evidence file names the new encoder | `-` | CI, QA white box |
| AC12 | BR8, BR11 | Given a browser that supports WebP, when the page shows the new photo or signature stored as WebP, then the image renders | `/me` | visual evidence (T9: the stored files decode in the browser; the local `/me` page did not show them because the CSP blocks the `http` MinIO URL) |
| AC13 | BR9 | Given an account whose photo object is JPEG and whose active signature object is PNG, and a second account whose photo and signature are new WebP objects, when each account opens its pages, then all four images render and the two old objects are not changed | `/me` | Go test (the `.jpg` photo and the `.png` signature presign, nothing is put or deleted). The browser check of old objects was not run (T9) |

QA report: deferred by the user (2026-12-23). The plan has no QA task.

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Wrong content | HTML bytes with an image content type | 422, nothing stored | S19 | existing `image_test.go` | implemented |
| AB2 | Decompression bomb | A small file whose header claims a huge image | 422 `dimensions`, no pixel decode | C01, S19 | existing `reencode_test.go` | implemented |
| AB3 | Metadata leak | A photo with GPS in EXIF, or an XMP block | The RIFF chunk list of the stored WebP holds only `VP8`, `VP8L`, `VP8X`, and `ALPH` chunks | S19 | Go test on the RIFF chunk list | implemented |
| AB4 | Crafted WebP input | A malformed lossless WebP (the CVE-2023-4863 class) | The pure Go decoder returns an error; the answer is 500 `IMAGE_PROCESS_ERROR`; the process stays up | S19, C01 | Go test with a truncated WebP | implemented |
| AB5 | Encoder memory | A 40-million-pixel upload | The encoder sees only the fitted image (800 pixels or less per side) | C01 | Go test of the encoder input size | implemented |
| AB6 | Other account | Upload or delete for another account | Not possible: the identity comes from the token only | S05 | existing tests | implemented |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| S19 | The decode path, the type checks, and the limits do not change. The encoder is the only new code path | Smallest change to the upload security surface |
| C01 | The encode runs on the fitted image, not on the source | Bounds the encoder memory |
| G15 | The encoder joins `apps/api/go.mod` only. `vulncheck` runs after the change (S08) | `backend-dev-flow/references/dependencies.md` |
| BR5 | The photo keeps the white background (`flatten`) before the lossy encode, so the output has no alpha chunk and looks as before | Same look as the JPEG photo; no new alpha path in the lossy encoder |
| S11 | No change: an upload is a replace of one row with a random key | The key is random per upload |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | user request 2026-12-22 |
| C2 | Actors, permissions, scope | Clear | `me/` S01 exception; token account only |
| C3 | Scope and non-goals | Clear | user request, Q3, Q4 |
| C4 | Rules and examples | Clear | BR1–BR11, AC1–AC13 |
| C5 | Data, lifecycle, delete strategy | Clear | the key column keeps its value; old objects stay; no migration (`profile.go` `uploadPhoto`) |
| C6 | States and transitions | N/A | no status; an upload replaces the active image |
| C7 | UX flow and list mode | N/A | no screen change; the screens use `<img>` with a presigned URL |
| C8 | Edge, failure, abuse | Clear | AB1–AB6; encode failure keeps the old row |
| C9 | Integrations and background work | Clear | S3 `Put` with `image/webp`; no job |
| C10 | Non-functional, privacy, compliance | Clear | BR4 (UU 27/2022 personal data: no GPS in storage), BR10 |
| C11 | Impact on modules and contract | Clear | no OpenAPI change (`paths/me.yaml:87` names only the input types, which stay); `auth` and `user` read only the key |
| C12 | Terminology | Clear | terms exist in `docs/product-context.md` (foto, tanda tangan) |
| C13 | Completion signal | Clear | AC1–AC13 |

## Clarifications

### Session 2026-12-22

- Q1 Encoder → 1: `github.com/kolesa-team/go-webp/v2`. `govulncheck` and the metadata test become plan tasks (user).
- Q2 Photo quality → 1: lossy WebP quality 80 (user).
- Q3 Browsers without WebP → 1: accept, no fallback (user).
- Q4 Existing objects → 1: keep, no backfill (user).
- ASSUMPTION: the lossless signature uses the library default level and no `Exact` option → the plan measures the size and the alpha round trip, and the user can change the level.
- ASSUMPTION: the size of the new output must not exceed the old JPEG or PNG output for the sample files → the plan records the measured sizes; a larger result is reported, not hidden.

## Ready

Ready: 2026-12-22, user — the Definition of Ready holds (`feature-discovery` step 7).

SA hand-off (solo mode, no screens): the design delta is [`flow.md`](flow.md). Self-review of the
README and `flow.md` (feature-design step 6, parts A and B) passed on 2026-12-22.
For `ARC`: no contract lock (no OpenAPI, permission, or migration change). The work items are in
the plan, not in this file.

## Delta: name tidy-up (implemented, job `name-tidy-up`, rules in [`employee`](../employee/README.md) → Name tidy-up delta)

| Item | Change |
|---|---|
| Profile update (`PATCH /api/app/me`) | The service tidies `first_name` and `last_name`, each by itself, before the store (BR70, BR74, BR76). A field that the request does not send is not read. The reply holds the stored values. A single name stays one word |
| Failure | With no valid rules value the update answers 500 and stores nothing (BR79) |
| Constructor | `me` already holds `hrsettings.NewPolicy(reader)` (`me/service.go:74`); it adds the call `NameTidyRules` before its transaction (D2) |
| Reading the rules | `me` calls `NameTidyRules` only when the request sends `first_name` or `last_name` (BR75) |
| Tests | AC159 and AC177 of the employee README |

## Open questions

- None.
