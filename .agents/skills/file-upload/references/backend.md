# File and Document Upload — Backend (Go)

Implemented today: the photo and the signature in `apps/api/internal/modules/me/`. A document
upload is `Pattern (no HRIS implementation yet)`. The first one becomes the canonical example
(`implementations.md`). The document pattern adds an owner permission, an idempotency key, and a
tombstone delete on top of the image flow.

## Parts

| File | Holds |
|---|---|
| `apps/api/internal/platform/storage/storage.go` | `S3` client (`Put`, `Delete`, `PresignGet`), `GenerateKey(module, entityID, ext)` |
| `apps/api/internal/platform/deps/deps.go` | `deps.Storage`: the interface a module takes. A test passes a fake |
| `apps/api/internal/modules/me/upload.go` | `imageRules`, `readImage`: multipart read, type, size, content |
| `apps/api/internal/modules/me/image.go` | `imageExt` allowlist, `checkImage` (declared type vs `http.DetectContentType`, header decode) |
| `apps/api/internal/modules/me/reencode.go` | `reencode`: decode, EXIF orientation, fit, encode; the decode budget and slots |
| `apps/api/internal/modules/me/profile.go`, `signature.go` | Limits, `photoRules`, `signatureRules`, the service and handler functions |
| `apps/api/internal/modules/me/routes.go` | The route chain and the `BodyLimit` guards |
| `apps/api/internal/app/app.go` | `defaultBodyLimit` (1 MiB) and `uploadPaths` |

## Route and body limit

```go
photoBody := middleware.BodyLimit(maxPhotoBody, "Ukuran multipart foto melebihi batas")
route("POST /api/app/me/photo", h.uploadPhoto, forbid, photoBody)
```

- `route` builds the chain: `Authenticate`, `RequireActive`, the guards, `Validate`, the handler.
  The 401 and the 403 come before the body is read.
- `BodyLimit` refuses a declared length over the cap. It also fails a body that grows past the cap
  while it streams (S06).
- `app.go` wraps the whole router in `DefaultBodyLimit(1 MiB, ..., uploadPaths...)`. An outer cap
  cannot be raised by an inner one. Add the path of a new upload route to `uploadPaths`, or the
  1 MiB default refuses the file.
- A route with a document owner adds `RequirePerm` (`apps/api/internal/platform/httpx/middleware/perm.go`)
  before the body guard. A `me/` route has no key: it touches only the token account (S01 exception, S05).

## Handler: read and check the file

`readImage(r, rules)` runs in this order:

1. `ParseMultipartForm`. A failure returns the `AppError` of the body limit, or a 422 with `rules.missing`.
2. Take the first header of the field `file`. None → 422.
3. Declared type not in `imageExt` → 422 `rules.badType`.
4. `fh.Size > rules.maxFile` → 413 `IMAGE_TOO_LARGE`.
5. Read at most `maxFile + 1` bytes.
6. `checkImage`: the declared type must equal `http.DetectContentType(data)`. Then read the header
   (`png.DecodeConfig`, `jpeg.DecodeConfig`). A client controls the declared type, never the bytes.
7. `reencode`: stored bytes are a new encoding of the pixels (below).

`defer r.MultipartForm.RemoveAll()` removes temporary files. A new image feature builds an
`imageRules` value with its own limits and messages. A document feature writes a sibling
function that detects PDF, PNG, JPEG, and WebP by magic bytes.

## Re-encode and memory

`reencode` refuses a decompression bomb before it decodes pixels:

- `maxPixels` is 40,000,000.
- `maxDecodedBytes` is 160 MiB: width × height × bytes per pixel of the color model.
- `decodeSlots` allows two decodes at once in the process. A request waits for a slot or ends with its context.

Output: a photo is JPEG at quality 80 on a white background. A signature is PNG with transparency.
The stored object never holds the metadata of the source, such as the GPS location of a phone photo.
Heavy work for a large file belongs in a River job (C01, `backend-jobs`).

## Service: store, then write the row

Order for a new object (`uploadPhoto`, `uploadSignature`):

1. Read the current row (and its key).
2. `key := newKey("<module>", ownerID, img.ext)`. `newKey` is `storage.GenerateKey`: random UUID, never the file name.
3. `s.putObject(ctx, key, img)`. A storage failure answers 502 and keeps the old row.
4. Write the row. The signature case runs `DeactivateSignatures` and `InsertSignature` in `db.InTx`.
   A unique violation maps to 409 `SIGNATURE_UPLOAD_CONFLICT`.
5. On a row error: `s.deleteObject(ctx, key)`, then return the error. A row never names a missing object.
   Clean up only after a failed transaction. After the commit the row references the object.
6. After success, the photo flow deletes the old object. A failure here logs a warning
   (`could not delete an object`) and still answers 200. The signature flow keeps the old object,
   because the old row stays as history. Delete uses `context.WithoutCancel`, so a closed request does not skip it.
7. Build the presigned URL after the commit. A presign failure never deletes a committed object.

Rules:
- A check-then-act on the owner row uses one transaction and a locked row, or an atomic update with a guard (D12, D14).
- Two or more writes use `db.InTx` (D03). A single write maps its error through the module `errors.go`.
- Each POST, PUT, PATCH, and DELETE handler writes the activity log through `activity.Writer` (S02).
  The `me` module calls `h.svc.logActivity(ctx, activity.Update, "Uploaded signature")`.

## Download

The image routes return a presigned URL inside the profile or signature response:

```go
url, err := s.storage.PresignGet(ctx, key, s.presign)   // s.presign = S3_PRESIGNED_TTL_SEC
```

- A storage error maps to `S3_PRESIGN_ERROR`.
- A document download checks the owner and the scope before the row lookup, so a caller cannot probe ids (S05).
  A foreign owner gets 404.
- A document response returns `{ url, expires_at }`. A download changes no data: no activity log, no transaction.
- Set a content disposition with RFC 5987 encoding (`filename*=UTF-8''<percent-encoded name>`) when the
  presign call supports it. Keep control characters of the original name out of the header.

## Document pattern (no HRIS implementation yet)

Add these to the image flow:

1. Owner permission per owner type. The service checks the key and the owner scope (S05).
2. An `idempotency_key` (UUID) on the request. Store scope + key + a request hash with a unique index.
   A replay returns the first row. A different payload returns 409 `IDEMPOTENCY_CONFLICT` (S11, T08).
3. Detect the file type by magic bytes. Compare it with the declared type. Use the detected MIME and extension.
4. An active-file limit per owner, checked again inside the transaction.
5. A soft delete with `deleted_at`, `deleted_by`, and a reason. Keep the object for history (D11).
6. A stale `expected_version` returns 409 `STALE_VERSION` (D12).

## Tests

| File | Covers |
|---|---|
| `apps/api/internal/modules/me/photo_test.go` | Store and sign, JPEG and WebP, replace deletes the old object, old-object delete failure still 200, storage failure 502 keeps the old photo, bad file 422 stores nothing, 413 over 5 MiB, body over 6 MiB refused before parsing, 401 |
| `apps/api/internal/modules/me/signature_test.go` | The same for the signature (2 MiB file, 3 MiB body) |
| `apps/api/internal/modules/me/image_test.go` | `checkImage`: type mismatch, corrupt header |
| `apps/api/internal/modules/me/reencode_test.go` | Orientation, fit, metadata dropped, decode budget, concurrency slots |
| `apps/api/internal/app/chain_test.go` | The 1 MiB default and the upload exemption |

A test passes a fake `deps.Storage` and a fixed `newKey`. It builds file bytes from signatures
(PNG header, JPEG header), not from real documents. Run: `bun run --cwd apps/api test`.
