---
name: file-upload
description: 'File and document upload across backend and frontend — multipart parsing with bodyLimit, size and MIME checks, magic-byte detection (src/lib/document-file.ts: assertDocumentFile, detectDocumentFile), S3 storage through src/lib/s3.ts (putObject, deleteObject, presignUrl, random keys), the S3-first-then-metadata order with cleanup, owner permission and scope checks, presigned download URLs, soft delete with reason, image conversion with sharp (src/lib/image.ts), the multipart CSV/JSON helpers in src/lib/get.file.ts, and the frontend dropzone, upload dialog, FormData service, idempotency key, 413 handling, and safe download popup. Use when you add an attachment, document, photo, or signature upload, a download link, or a delete of an uploaded file, or when the user says "upload dokumen", "lampiran", "unggah file", "bukti bayar", "attachment", "foto profil", "download dokumen", "file terlalu besar".'
---

# File and Document Upload

ERP stores uploaded documents in S3-compatible storage. The database holds only metadata and the
storage key. The browser downloads through a short-lived presigned URL.

This skill exists because the same pattern runs in three features: QC attachments, PO payment-term
documents, and FG reject attachments. Profile photo and signature use the same storage with an
image conversion step.

| Reference | Read when |
|---|---|
| `references/backend.md` | You add or change an upload, download, or delete endpoint |
| `references/frontend.md` | You add or change a dropzone, an upload dialog, a list, or a download button |
| `references/implementations.md` | You need the canonical files, the drift list, and the test files |

## 1. When to use

Use this skill for:
- a new document or attachment on a business record (PDF, JPEG, PNG, WebP);
- a new image upload (photo, signature);
- a change to size limits, allowed types, the active-file limit, or download rules.

Do not use it for:
- a CSV, XLSX, or JSON data import (preview → execute) → `import-pipeline`. That skill owns the
  rows. This skill still owns the multipart boundary (`src/lib/get.file.ts`) it uses;
- a generated file download (CSV, print) → `export-csv`, `print-report`.

**Tier:** `../import-pipeline/references/cross-track-common.md` → Tier. An upload adds an S19 security
surface. A change that touches a posted document with history is **Full** (S13, S17).

## 2. Shared contract

The `contract` task commits these before the `fe` task starts (flow §6.2, H07).

| Item | Source | Notes |
|---|---|---|
| Limits and types | `packages/shared/src/inventory/document-attachment/document-attachment.schema.ts` (`DOCUMENT_ATTACHMENT_MAX_BYTES` 50 MiB, `DOCUMENT_ATTACHMENT_MAX_ACTIVE` 30, `DOCUMENT_ATTACHMENT_MIME_TYPES`) | One source today: these alias the PO term-document constants. A new feature aliases them, it does not copy numbers |
| Request base | `Request<X>AttachmentSchema` (strict): `title`, `expected_version` (`zQueryNumber.pipe(...)` for multipart strings), `idempotency_key` (`z.uuid`), `reason` | Routes `.pick()` / `.required()` the fields per action |
| Response | `Response<X>AttachmentSchema`: `slug`, `title`, `original_name`, `mime_type` (`z.enum`), `size_bytes`, `uploaded_by`, `created_at`, `deleted_at` | Never the storage key (H04) |
| Download | `Response<X>AttachmentDownloadSchema`: `{ url, expires_at }` | URL is presigned, TTL `S3_PRESIGNED_TTL_SEC` |
| Prisma model | Row with `slug`, owner FK, `title`, `file_key`, `original_name`, `mime_type`, `size_bytes`, `uploaded_by`, `deleted_at`, `deleted_by`, `delete_reason`, `idempotency_key`, `request_hash` | Unique on scope + `idempotency_key` (S11) |
| Permission keys | Owner keys (read, write) or a dedicated `*:document` key | The attachment inherits the owner permission |
| Error codes | `DOCUMENT_FILE_TOO_LARGE` (413), `DOCUMENT_FILE_INVALID` (400), `DOCUMENT_LIMIT_REACHED` (400), `STALE_VERSION` (409), `IDEMPOTENCY_CONFLICT` (409) | From `assertDocumentFile` and the feature service |

Contract-lock order: migration → shared schema + test (limits, MIME enum, strict fields) →
permission keys when new → contract gates (flow §6.2 step 4) → commit, record the SHA.

## 3. Backend

Details: `references/backend.md`.

| Layer | What | Skill | Rules |
|---|---|---|---|
| Route | `requirePerm` → `validate("param")` → `bodyLimit(MAX + 1 MiB)` → handler. Download: read key. Delete: write key + `validate("json")` | `backend-endpoint`, `backend-auth` | S01, S06, H03 |
| Controller | `c.req.parseBody({ all: true })`; one `File` only; parse the text fields with the shared schema; `ValidationError` with field paths | `backend-endpoint` | H02 (review only for multipart), E01 |
| Service | Owner + scope check → size and magic bytes (`assertDocumentFile`) → active limit → `putObject` → transaction (lock owner, recheck, insert, history) → on error `deleteObject` | `backend-endpoint`, `backend-database` | S05, S11, S19, D03, D14 |
| Download | Owner check before the lookup; `presignUrl(key, ttl, { contentDisposition })` with RFC 5987 file name | `backend-endpoint` | S05, S19 |
| Delete | Soft delete with reason and actor in one guarded `updateMany`; history row in the same transaction | `backend-database` | D11, D12, S02 |
| Images | `toWebp` (sharp) bounds the size; heavy work belongs in a worker (C01) | `backend-jobs` | C01 |
| Tests | `spyOn(s3Lib, "putObject" | "deleteObject" | "presignUrl")`; real DB | `backend-testing` | T01, T02, T04, T08 |

## 4. Frontend

Details: `references/frontend.md`.

| Layer | What | Skill | Rules |
|---|---|---|---|
| Service | `FormData` with `file` + text fields → `apiFetch(path, { method: "POST", formData })`; parse the response; map an HTML 413 to a clear message | `frontend-api-client` | FA02, FD02, FT09 |
| Hooks | `useAction<X>Attachment` (upload, remove, download); invalidate the owner detail and list keys | `frontend-api-client` | FD05, FD10, FS10 |
| File helper | `<x>-files.ts`: accept string from the shared MIME list, `validate<X>File`, default title | `frontend-forms` | FF05, FQ01 |
| Dropzone | Drag-and-drop `Card` + hidden file input + "Pilih file"; local error under it | `frontend-ui` | FU05, FU08 |
| Upload dialog | react-hook-form for title (and type); `handleApiFormError` for field errors | `frontend-forms` | FF01, FF06, FF07 |
| Delete dialog | `ConfirmDialog` with a required reason | `frontend-forms` | FF08 |
| Download | Open the tab in the click, `opener = null`, then set the presigned URL after the protocol check (`https:`; `http:` only when the page is `http:`, local dev) | `frontend-ui` | FS03 |
| Gating | `<Can perm={write key}>` around upload and delete; list under the read key | `frontend-auth` | FS01 |

**States.** `idle` → `selected` (local check passed) or `invalid` (local message) → `uploading`
(`isPending`, submit disabled, text "Mengunggah...") → `done` (dialog closes, owner queries
refresh) or `error` (field errors on the form; other errors as a form message or toast). A retry
after an error reuses the idempotency key; a new file or title gets a new key (FS10).

## 5. Tests

Common rules: `../import-pipeline/references/cross-track-common.md` → Tests and QA.
- **Shared:** limits, MIME enum, strict fields, `expected_version` from a multipart string.
- **Backend service:** happy path stores metadata and calls `putObject` once; bad magic bytes
  → 400 before S3; size above the limit → 413; active limit; stale version → 409; replay with the
  same key → same row and no second object; DB failure → `deleteObject` called; download for a
  foreign owner → 404.
- **Backend route:** 201, 401, 403, 413 from `bodyLimit`, 400 for two files or no file.
- **Frontend logic:** the file helper (empty, too large, wrong type), the service (`FormData`
  fields, 413 message), hooks (invalidated keys, idempotency key reuse and reset, unsafe URL
  rejected).
- **Component** (FQ02): the dropzone rejects a bad file; the dialog keeps the submit disabled
  while uploading.

## 6. Plan task rows

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | contract | ARC | migration, shared contract | `apps/api/prisma/migrations/<ts>_<name>/migration.sql` (when a migration is needed), `apps/api/prisma/schema.prisma` (`<X>Attachment`; only when it changes), `packages/shared/src/<module>/<scope>/attachment.schema.ts`, `.schema.test.ts`, `packages/shared/src/rbac/permissions.ts` (only for a new key) | `file-upload`, `backend-database`, `backend-module`, `backend-auth` | D01, D02, D11, D13, H01, H04, S01 | One contract-lock commit (L111). For the migration, follow `import-pipeline/references/cross-track-common.md` → Contract lock. From `packages/shared`: `bun test src/<module>` (fails first). From the repo root: `bun run --cwd packages/shared gate`; `bun run check:parity`; `bunx turbo run typecheck --filter=@hris/api --filter=@hris/web` (flow §6.2 step 4, L247) | – |
| T2 | be | BE | endpoint | `<module>/<scope>/attachment.{route,controller,service}.ts`, `apps/api/src/test/<module>/<scope>/attachment.*.test.ts` | `file-upload`, `backend-endpoint`, `backend-testing` | S05, S06, S11, S19, D03, D14, T08 | `bun run --cwd apps/api test src/test/<module>/<scope>/` (fails first) | T1 |
| T3 | fe | FE | api-client | `features/<module>/<scope>/{attachment.service,use.attachment,<x>-files}.ts`, `apps/web/src/test/<module>/<scope>/` | `file-upload`, `frontend-api-client`, `frontend-testing` | FA02, FD05, FS10, FQ07 | `bun run --cwd apps/web test:logic src/test/<module>` (fails first) | T1 |
| T4 | fe | FE | form | `features/<module>/<scope>/components/attachment-{dropzone,upload-dialog,delete-dialog,list}.tsx` | `file-upload`, `frontend-forms`, `frontend-ui`, `frontend-auth` | FF01, FF06, FF08, FS01, FS03 | `visual: upload idle/invalid/uploading/error` | T3 |
| T5 | docs | ARC | docs | `docs/modules/<module>/{api,data,ui}.md`, Postman | `module-documentation` | – | links resolve; `bun run --cwd apps/api postman:validate` | T2, T4 |
| T6 | qa | QA | qa | `docs/qa/<YYYY-MM-DD>-<topic>.md` → Black box, White box | `frontend-testing`, `backend-testing`, `backend-security-review`, `frontend-security-review` | – | Per `docs/qa/README.md`: BB cases: upload idle, invalid type, too large, error, delete, no permission; WB row per BR; every row PASS | T5 |

Self-review, hand-off, and `qa` rows: `../import-pipeline/references/cross-track-common.md` → Plan rows.

## 7. Checklist

- [ ] `bodyLimit` on the upload route before the handler parses the body (S06).
- [ ] For a multi-file endpoint, write the file count, per-file limit, total limit, and `bodyLimit` in `api.md` (S06, S22, L225).
- [ ] The service checks size and magic bytes with `assertDocumentFile` before S3 (S19).
- [ ] The storage key is random (`randomUUID` or `generateKey`); never the original file name (S19).
- [ ] Order: checks → `putObject` → transaction → on any error `deleteObject` (no metadata without an object).
- [ ] Owner permission and scope are checked in the service, also for download (S05).
- [ ] The response never holds `file_key`; download returns a presigned URL (H04, S19).
- [ ] `Content-Disposition` uses `filename*=UTF-8''${encodeURIComponent(name)}`.
- [ ] Delete is soft, with actor and reason, in one transaction with the history row (D11, S02).
- [ ] Upload replays with the same `idempotency_key` return the first row (S11, T08).
- [ ] The frontend checks the file for UX only; the server is the authority (FF05).
- [ ] The download tab opens in the click; the URL passes the protocol check: `https:`, or `http:` only when the page is `http:` (FS03).

## 8. Anti-patterns

| Do not | Do instead |
|---|---|
| Trust `file.type` or the extension | Magic bytes must match the declared MIME (`detectDocumentFile`) |
| Store the file name as the key | Random key under `<prefix>/<owner id>/` |
| Write the DB row first, then upload | Upload first; delete the object if the transaction fails |
| Return a public or permanent URL | Presigned GET with the configured TTL |
| Proxy the file bytes through the API on download | Return `{ url, expires_at }` |
| Copy limits into the frontend | Import them from `@hris/shared` |
| Resize large images in the request for a new feature | Bound the input size; move heavy work to a worker (C01) |
| Hard-delete the object on remove | Soft delete the row; keep the object for history |
