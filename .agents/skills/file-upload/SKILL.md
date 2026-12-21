---
name: file-upload
description: 'File upload in the Go API and the web BFF: multipart limits, MIME and magic-byte checks, S3 storage, presigned downloads, owner scope, and the upload server route. Use for an attachment, photo, or signature upload or download; "upload dokumen", "lampiran", "foto profil".'
---

# File and Document Upload

HRIS stores uploaded files in S3-compatible storage. The database holds only the storage key.
The browser downloads through a short-lived presigned URL.

The browser never calls the Go API (ADR 0033). A file goes to one BFF server route. That route
checks the session, the CSRF rule, and the limits, then forwards only the file to the Go API.

Implemented today: the profile photo and the signature (`apps/api/internal/modules/me/`).
They add an image re-encode step. A document upload (employee document, contract file, leave
evidence) is a `Pattern (no HRIS implementation yet)`. It uses the document pattern of this skill.

| Reference | Read when |
|---|---|
| `references/backend.md` | You add or change an upload, download, or delete endpoint in Go |
| `references/frontend.md` | You add or change a BFF file route, a dropzone, an upload dialog, or a download button |
| `references/implementations.md` | You need the canonical files, the drift list, and the test files |

## 1. When to use

Use this skill for:
- a new document or attachment on a business record (PDF, JPEG, PNG, WebP);
- a new image upload (photo, signature);
- a change to size limits, allowed types, or download rules.

Do not use it for:
- a CSV data import (preview, execute) → `import-pipeline`;
- a generated file download (CSV, print) → `export-csv`, `print-report`.

**Tier:** `../import-pipeline/references/cross-track-common.md` → Tier. An upload adds an S19 security
surface. A change that touches a posted document with history is **Full** (S13, S17).

## 2. Shared contract

The `contract` task commits these before the `fe` task starts (flow §6.2, H07).

| Item | Source | Notes |
|---|---|---|
| Operation | `packages/contract/openapi/` path with a `multipart/form-data` request body (example: `meUploadPhoto`, `meUploadSignature`) | One `file` field. Add text fields only when the feature needs them |
| Limits and types | Go constants in the module (`apps/api/internal/modules/me/profile.go`, `signature.go`, `image.go`) and the same numbers in the BFF `FILE_RULES` (`apps/web/src/features/me/file-route.server.ts`) | Both sides must match. Write the numbers in the module `api.md` |
| Response | A schema in the spec. Example: `ResponsePhoto`, `ResponseSignature` | Never the storage key (H04). The response holds a presigned URL |
| Download | `{ url, expires_at }` for a document | URL is presigned, TTL `S3_PRESIGNED_TTL_SEC` (`apps/api/internal/platform/config/config.go`) |
| Table | A goose migration in `apps/api/migrations/` | Columns: owner FK, `file_key`, `original_name`, `mime_type`, `size_bytes`, `uploaded_by`, `deleted_at`. A document table adds `idempotency_key` with a unique index (S11) |
| Permission keys | `packages/contract/permissions.yaml` | The attachment inherits the owner permission. A `me/` route has no key (S01 exception) |
| Error codes | Go: `IMAGE_TOO_LARGE` (413), `IMAGE_PROCESS_ERROR` (500), `S3_UPLOAD_ERROR`, `S3_PRESIGN_ERROR`; a bad type is a 422 validation error. BFF: `PAYLOAD_TOO_LARGE` (413), `UNSUPPORTED_IMAGE_TYPE` (422) | A document feature adds `DOCUMENT_FILE_TOO_LARGE` (413) and `DOCUMENT_FILE_INVALID` (400) |

Probe a library input limit with every character class before you write the limit as a rule (L569).

Contract-lock order: goose migration → OpenAPI path and schemas → permission keys when new →
`bun run --cwd packages/contract gate` → commit, record the SHA.

## 3. Backend

Details: `references/backend.md`.

| Layer | What | Skill | Rules |
|---|---|---|---|
| Route | `Authenticate` → `RequireActive` → guards (`ForbidActAs`, `BodyLimit`) → `Validate` → handler. A document route adds `RequirePerm` after `RequireActive` | `backend-endpoint`, `backend-auth` | S01, S06 |
| App chain | A route above the 1 MiB default body limit is named in `uploadPaths` in `apps/api/internal/app/app.go` | `backend-endpoint` | S06 |
| Handler | `readImage` reads one `file` field, checks the declared type, the size, and the content | `backend-endpoint` | E01 |
| Service | Owner check → put the object → write the row → on error delete the object | `backend-endpoint`, `backend-database` | S05, S19, D03 |
| Download | Owner check before the lookup; `PresignGet(key, ttl)` | `backend-endpoint` | S05, S19 |
| Images | `reencode` decodes and encodes again: no source metadata reaches storage | `backend-endpoint` | S19, C01 |
| Tests | Real Postgres through `dbtest`; a fake `deps.Storage` | `backend-testing` | T01, T02, T04 |

## 4. Frontend

Details: `references/frontend.md`.

| Layer | What | Skill | Rules |
|---|---|---|---|
| File route | `apps/web/src/app/api/files/<kind>.ts` calls `handleFileUpload`: CSRF, session, length, one file, size, type | `frontend-api-client`, `frontend-auth` | FS01 |
| Browser helper | `postFile(path, file)` in `apps/web/src/features/me/file-upload.ts` posts `FormData` to the route | `frontend-api-client` | FA02, FD02 |
| Service | `<feature>.service.ts` calls `postFile`; a delete goes through a server function | `frontend-api-client` | FA02 |
| Hooks | `useForm<X>` with `useMutation<ResponseDTO, ApiClientError, File>`; invalidate the owner keys | `frontend-api-client` | FD05, FD10 |
| Dropzone, dialog | shadcn `Button` + hidden file input; local error under it | `frontend-ui`, `frontend-forms` | FU05, FU08, FF06 |
| Download | Open the tab in the click, `opener = null`, then set the presigned URL after the protocol check | `frontend-ui` | FS03 |
| Gating | `<Can perm={write key}>` around upload and delete | `frontend-auth` | FS01 |

**States.** `idle` → `selected` (local check passed) or `invalid` (local message) → `uploading`
(`isPending`, submit disabled, text "Mengunggah...") → `done` (queries refresh) or `error`
(message from the BFF failure).

## 5. Tests

Common rules: `../import-pipeline/references/cross-track-common.md` → Tests and QA.
- **Go service and handler:** happy path stores the object once; bad magic bytes → 422 before storage; size above the limit → 413; storage failure keeps the old row; DB failure deletes the new object; delete touches only the token account.
- **Go route:** 401 without a token; 413 over the body limit before parsing; no file → 422.
- **BFF file route** (`apps/web/src/test/me/file-route.server.test.ts`): CSRF refusal, no session, no length (411), over the limit (413), two files (400), wrong type (422), only `file` forwarded.
- **BFF browser helper** (`apps/web/src/test/me/file-upload.test.ts`): `FormData` field, no manual `Content-Type`, 413 message, failure mapping.
- **Component** (FQ02): the dropzone rejects a bad file; the submit stays disabled while uploading.

## 6. Plan task rows

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | contract | ARC | migration, contract | `apps/api/migrations/<ts>_<name>.sql` (when a table is needed), `packages/contract/openapi/` (path and schemas), `packages/contract/permissions.yaml` (only for a new key) | `file-upload`, `backend-database`, `backend-module`, `backend-auth` | D01, D02, D11, H01, H04, S01 | One contract-lock commit (L111). `bun run --cwd packages/contract gate`; `bun run --cwd apps/api migrate` | – |
| T2 | be | BE | endpoint | `apps/api/internal/modules/<module>/` (`routes.go`, `handler*.go`, `service*.go`, `queries.sql`, `*_test.go`); `uploadPaths` in `apps/api/internal/app/app.go` | `file-upload`, `backend-endpoint`, `backend-testing` | S05, S06, S11, S19, D03, T08 | `bun run --cwd apps/api test` (fails first); `bun run --cwd apps/api gate` | T1 |
| T3 | fe | FE | BFF route, api-client | `apps/web/src/app/api/files/<kind>.ts`, `apps/web/src/features/<module>/file-route.server.ts`, `<feature>.service.ts`, `use.<feature>.ts`, `apps/web/src/test/<module>/` | `file-upload`, `frontend-api-client`, `frontend-testing` | FA02, FD05, FS10, FQ07 | `bun run --cwd apps/web test:logic src/test/<module>` (fails first) | T1 |
| T4 | fe | FE | form | `apps/web/src/features/<module>/components/` (dropzone, dialogs, list) | `file-upload`, `frontend-forms`, `frontend-ui`, `frontend-auth` | FF01, FF06, FF08, FS01, FS03 | `visual: upload idle/invalid/uploading/error` | T3 |
| T5 | docs | ARC | docs | `docs/modules/<module>/{api,data,ui}.md` | `module-documentation` | – | links resolve | T2, T4 |
| T6 | qa | QA | qa | `docs/qa/<YYYY-MM-DD>-<topic>.md` → Black box, White box | `frontend-testing`, `backend-testing`, `backend-security-review`, `frontend-security-review` | – | Per `docs/qa/README.md`: BB cases: upload idle, invalid type, too large, error, delete, no permission; WB row per BR; every row PASS | T5 |

Self-review, hand-off, and `qa` rows: `../import-pipeline/references/cross-track-common.md` → Plan rows.

## 7. Checklist

- [ ] `BodyLimit` is on the upload route, and the path is in `uploadPaths` of `apps/api/internal/app/app.go` (S06).
- [ ] The BFF route refuses a request with no `Content-Length` and a length over its body limit before it reads the body.
- [ ] For a multi-file endpoint, write the file count, per-file limit, total limit, and `BodyLimit` in `api.md` (S06, S22, L225).
- [ ] The Go handler checks the declared type, the size, and the magic bytes before storage (S19).
- [ ] The storage key is random (`storage.GenerateKey`); never the original file name (S19).
- [ ] Order: checks → put the object → write the row → on error delete the object. No row without an object.
- [ ] Owner permission and scope are checked in the service, also for download (S05).
- [ ] The response never holds the storage key; download returns a presigned URL (H04, S19).
- [ ] Delete removes the row and deletes the object after the row write. A document with history is soft deleted (D11).
- [ ] Each POST, PUT, PATCH, and DELETE handler writes the activity log (S02).
- [ ] The browser checks the file for UX only; the server is the authority (FF05).
- [ ] The download tab opens in the click; the URL passes the protocol check (FS03).

## 8. Anti-patterns

| Do not | Do instead |
|---|---|
| Call the Go API from the browser | POST to the BFF file route; the route forwards the file |
| Forward every browser form field to the API | Forward only the fields the contract names (`file`) |
| Trust the declared `Content-Type` or the extension | Compare it with `http.DetectContentType` on the bytes |
| Store the file name as the key | Random key under `<module>/<entity id>/` |
| Write the DB row first, then upload | Put the object first; delete it if the row write fails |
| Return a public or permanent URL | `PresignGet` with the configured TTL |
| Proxy file bytes through the API on download | Return `{ url, expires_at }` |
| Keep a full-size decode in memory | Check the header size first; cap the pixels and the parallel decodes |
| Hard-delete the object of a document with history | Soft delete the row; keep the object |
