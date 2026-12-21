# File and Document Upload — Implementations and Drift

Checked against the code on 2026-12-21.

## Why this skill exists

Every upload runs the same order: BFF checks → Go checks → put the object → write the row →
clean up on error → presigned download. Target domains (employee documents, contract files,
leave evidence) will add document uploads.

| Feature | Backend | Frontend | Key prefix |
|---|---|---|---|
| Profile photo | `apps/api/internal/modules/me/profile.go` | `apps/web/src/features/me/` | `accounts/<account id>/` |
| Signature | `apps/api/internal/modules/me/signature.go` | `apps/web/src/features/me/signature/` | `signatures/<account id>/` |

A CSV data import (preview, execute) belongs to `import-pipeline`. It shares only the multipart and body-limit rules.

## Canonical

| Side | Path | Why |
|---|---|---|
| Go, image | `apps/api/internal/modules/me/` (`upload.go`, `image.go`, `reencode.go`, `signature.go`) | Magic-byte check before decode, decode budget, put first and row second, cleanup after a failed transaction |
| Go, storage | `apps/api/internal/platform/storage/storage.go` | One S3-compatible client; `deps.Storage` is the interface modules take |
| Go, limits | `apps/api/internal/app/app.go` (`uploadPaths`) | The 1 MiB default body limit and the upload exemption |
| Go, document | none yet; follow `backend.md` → Document pattern | The first document feature becomes the example |
| BFF | `apps/web/src/features/me/file-route.server.ts`, `apps/web/src/app/api/files/` | CSRF, session, length, one file, forward only `file` |
| Browser | `apps/web/src/features/me/file-upload.ts` | Multipart post to the BFF route, `BffResult` unwrap |

## Drift that affects new work

| Where | Drift | Standard |
|---|---|---|
| Limits | The Go limits and the BFF `FILE_RULES` hold the same numbers in two places | Change both together. Test both sides |
| Image work | Decode and encode run inside the request, bounded by the decode budget and two slots | C01: a heavy or batch image job belongs in a River job |
| Delete of the old object | A failure is logged and ignored | Keep it. Log the key. A cleanup job for orphans does not exist |
| Document limits | No document feature exists, so no document limits exist | The first feature defines them in the OpenAPI spec and the module `api.md` |
| FE file input | A hidden native `<input type="file">` behind a `Button` | No shadcn file input exists. Keep it hidden (DS-N03) |
| Direct browser upload | `storage.S3` has no presigned PUT | Ask before you design a direct-to-S3 upload. It bypasses the BFF checks |

Common drift rule: `../../import-pipeline/references/cross-track-common.md` → Drift.
