# File and Document Upload — Implementations and Drift

Checked against the code on 2026-12-21.

## Why this skill exists

Every upload uses `src/lib/document-file.ts` or `src/lib/image.ts`, and `src/lib/s3.ts`, in the
same order: checks → S3 → transaction → cleanup → presigned download. Target domains (employee
documents, contract files, leave evidence) will add document uploads.

| Feature | Backend | Frontend | Key prefix |
|---|---|---|---|
| Profile photo, signature (images) | `me/me.service.ts`, `me/signature/` | `features/me/` | `accounts/<account id>/` (`generateKey`) |

A JSON or CSV data import (preview → execute) belongs to `import-pipeline`. It shares only the
multipart boundary helpers of `src/lib/get.file.ts` and `bodyLimit` with this skill.

## Canonical

| Side | Path | Why |
|---|---|---|
| Backend, image | `apps/api/src/modules/application/me/signature/` | Magic-byte check before decode (`hasAllowedImageSignature`), S3 first, DB second |
| Backend, document | none yet; follow `backend.md` | The first document feature becomes the example: per-owner permission, `assertDocumentFile`, idempotency with content hash, version check, S3 cleanup, tombstone delete, audit |
| Frontend | `apps/web/src/features/me/signature/` | Upload through `apiFetch` with `formData`; tests in `apps/web/src/test/me/signature/` |

## Drift that affects new work

| Where | Drift | Standard |
|---|---|---|
| `me/me.service.ts` `uploadPhoto` | DB row first, then `putObject` | S3 first, DB second, delete the object on failure (as `signature.service.ts`) |
| `me` photo and signature | sharp conversion runs in the API request | C01: heavy image work belongs in a worker. Accepted today with a small `bodyLimit` (6 MiB photo, 3 MiB signature) and `maxSize` |
| `me` photo | MIME allowlist only; no magic-byte check | Review only: sharp decode rejects non-images. A new upload checks magic bytes before decode (`hasAllowedImageSignature` in `signature.service.ts`) |
| `me` photo and signature | `deleteObject(oldKey).catch(() => {})` drops the error | Log the orphan key with `logger.warn` |
| Document limits | `DOCUMENT_FILE_MAX_BYTES` and the MIME list live only in `src/lib/document-file.ts` | The first document feature moves them to `@hris/shared` (`SKILL.md` → Shared contract) |
| New document feature | No idempotency key, or own size and magic-byte checks | Idempotency key with a request hash (S11, T08); `assertDocumentFile`: `DOCUMENT_FILE_TOO_LARGE` 413, `DOCUMENT_FILE_INVALID` 400 |
| FE download link | Presigned URL used with no protocol check | Check `https:` before you open it (FS03) |
| FE file helpers | Same size, validate, and default-title code in two features | The second feature extracts a shared helper in `src/lib/utils/` with tests |
| FE dropzones | Hidden native `<input type="file">` | No shadcn file input exists; keep it hidden behind a `Button` (DS-N03) |

`presignPutUrl` (direct browser upload) exists in `src/lib/s3.ts`, but no feature uses it. Ask
before you design a direct-to-S3 upload. Common drift rule:
`../../import-pipeline/references/cross-track-common.md` → Drift.
