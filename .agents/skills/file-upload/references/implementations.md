# File and Document Upload — Implementations and Drift

Checked against the code on 2026-10-19.

## Why this skill exists

The same upload pattern runs in at least three features. Each one uses `src/lib/document-file.ts`
and `src/lib/s3.ts` with the same order (checks → S3 → transaction → cleanup → presigned download):

| Feature | Backend | Frontend | Key prefix |
|---|---|---|---|
| QC attachments (incoming, issue) | `qc/attachment/` | `features/qc/attachment/` | `qc-attachments/<type>/<owner id>/` |
| PO payment-term documents | `purchase/po/term-document/` | `features/purchase/po/{term-document-files.ts,components/term-documents/}` | `purchase-term-documents/<po id>/` |
| FG reject attachments | `inventory/fg/stock/reject/` (`uploadAttachment`) | `features/inventory/fg/stock/reject/` | `stock-condition-documents/<document id>/` |
| Profile photo, signature (images) | `me/me.service.ts`, `me/signature/` | `features/me/` | `accounts/<account id>/` (`generateKey`) |

Outlet Sales/BARDAT JSON upload (`outlet/upload/`) is a data import (preview → execute, Redis
session, local atomic file storage). It belongs to `import-pipeline`. It shares only the multipart
boundary helper `GetUploadedJsonFile` and `bodyLimit` with this skill.

## Canonical

| Side | Path | Why |
|---|---|---|
| Backend | `apps/api/src/modules/application/qc/attachment/` | Full set: per-owner permission, `assertDocumentFile`, idempotency with content hash, version check, S3 cleanup, tombstone delete, audit |
| Frontend | `apps/web/src/features/qc/attachment/` | Idempotency key in the hook, safe download URL check, tests for helper, service, hooks, dialogs |

## Drift that affects new work

| Where | Drift | Standard |
|---|---|---|
| PO term document | No `idempotency_key` on upload or delete | QC pattern (S11, T08) for a new feature. Review only for the existing endpoint |
| PO term document | `detectDocumentFile` + own checks: `FILE_TOO_LARGE`, `ValidationError` (422) for bad bytes | `assertDocumentFile`: `DOCUMENT_FILE_TOO_LARGE` 413, `DOCUMENT_FILE_INVALID` 400 |
| PO term document FE (`term-document-list.tsx`) | Sets the presigned URL with no protocol check | Check `https:` as `useAttachmentDownload` does (FS03) |
| `me/me.service.ts` `uploadPhoto` | DB row first, then `putObject` | S3 first, DB second, delete the object on failure (as `signature.service.ts`) |
| `me` photo and signature | sharp conversion runs in the API request | C01: heavy image work belongs in a worker. Accepted today with a small `bodyLimit` (6 MiB photo, 3 MiB signature) and `maxSize` |
| `me` photo | MIME allowlist only; no magic-byte check | Review only: sharp decode rejects non-images. A new upload checks magic bytes before decode (`hasAllowedImageSignature` in `signature.service.ts`) |
| `me` photo | `deleteObject(oldKey).catch(() => {})` drops the error | Log the orphan key as the document features do |
| FE `qc-attachment-files.ts` vs `term-document-files.ts` | Same size, validate, and default-title code twice | A third feature can extract a shared helper in `src/lib/utils/` with tests |
| FE dropzones | Hidden native `<input type="file">` | No shadcn file input exists; keep it hidden behind a `Button` (DS-N03) |

`presignPutUrl` (direct browser upload) exists in `src/lib/s3.ts`, but no feature uses it. Ask
before you design a direct-to-S3 upload. Common drift rule:
`../../import-pipeline/references/cross-track-common.md` → Drift.
