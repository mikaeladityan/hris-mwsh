# File and Document Upload — Backend

No HRIS module stores business documents yet. The first one becomes the canonical example
(`implementations.md`). It has the full set: owner permission per owner type,
`assertDocumentFile`, an active limit, `expected_version`, an idempotency key with a request
hash, S3 cleanup, a tombstone delete, and audit events. Files:
`<module>/<scope>/attachment.{route,controller,service}.ts`.
HRIS upload today: `apps/api/src/modules/application/me/signature/` (image, S3 first, then the DB).

Library helpers (business-agnostic, A08):

| File | Exports | Use |
|---|---|---|
| `src/lib/document-file.ts` | `DOCUMENT_FILE_MAX_BYTES`, `detectDocumentFile(buf, mime)`, `assertDocumentFile(buf, mime, size)` | PDF/PNG/JPEG/WebP by magic bytes; the declared MIME must match |
| `src/lib/s3.ts` | `putObject`, `deleteObject`, `presignUrl`, `presignPutUrl`, `generateKey`, `keyFromUrl` | `Bun.S3Client`; errors become `StorageError` (`S3_UPLOAD_ERROR`, `S3_DELETE_ERROR`) |
| `src/lib/image.ts` | `toWebp(buf, { maxSize, quality })` | sharp: rotate, fit inside, WebP; errors become `ImageProcessError` |
| `src/lib/get.file.ts` | `GetUploadedFile` (CSV), `GetUploadedJsonFile` (JSON), `MAX_FILE_BYTES` 10 MiB | Import uploads: content-length check, MIME allowlist, size check |

## Route

```ts
// 50 MiB file + multipart overhead; the service re-checks the exact file size.
const MAX_MULTIPART_BYTES = DOCUMENT_FILE_MAX_BYTES + 1024 * 1024;

route.post("/:owner_type/:owner_slug",
    requireAnyPerm(...WRITE_KEYS),            // coarse gate before the body is read
    validate("param", ParamOwnerSchema),
    requireOwnerPerm("write"),                // exact key of the owner type
    bodyLimit({ maxSize: MAX_MULTIPART_BYTES, onError: () => { throw new PayloadTooLargeError("Ukuran file maksimal 50 MB", "DOCUMENT_FILE_TOO_LARGE"); } }),
    uploadHandler,
);
route.get("/:owner_type/:owner_slug/:attachment_slug/download", requireAnyPerm(...READ_KEYS), validate("param", …), requireOwnerPerm("read"), downloadHandler);
route.delete("/:owner_type/:owner_slug/:attachment_slug", requireAnyPerm(...WRITE_KEYS), validate("param", …), requireOwnerPerm("write"), validate("json", RemoveSchema), removeHandler);
```

- A single-owner feature uses one `requirePerm(key)`. A feature with several categories may use
  `requireAnyPerm` over the category keys; the service then checks the exact category.
- `bodyLimit` runs before any body parse (S06). The service checks the exact `file.size` again.

## Controller

```ts
// validate() supports json/query/param only; multipart text fields are parsed here with the shared schema.
export const uploadHandler = async (c: Ctx) => {
    const { owner_type, owner_slug } = getValidated<ParamDTO>(c, "param");
    const body = await c.req.parseBody({ all: true });
    const file = body["file"];
    if (Array.isArray(file)) throw new ValidationError("Kirim satu file per unggahan", [{ path: ["file"], message: "Kirim satu file per unggahan" }]);
    if (!(file instanceof File)) throw new ValidationError("File lampiran wajib diisi", [{ path: ["file"], message: "File lampiran wajib diisi" }]);
    const fields = Object.fromEntries(Object.entries(body).filter(([key]) => key !== "file"));
    const parsed = UploadFieldsSchema.safeParse(fields);          // strict: extra fields fail
    if (!parsed.success) throw new ValidationError("Data lampiran tidak valid", parsed.error.issues.map((i) => ({ path: i.path, message: i.message })));
    const { attachment, replayed } = await service.upload(owner_type, owner_slug, parsed.data, file, c.get("user"));
    if (replayed) return sendSuccess(c, attachment, 200);
    await logActivity(c, "UPDATE", `Attachment ${attachment.slug} "${attachment.title}" uploaded to ${owner_type} ${owner_slug}`);
    return sendSuccess(c, attachment, 201);
};
```

- H02 names `validate("json")`. Multipart has no `validate` target; parsing the fields with the
  shared schema in the controller is the accepted pattern (review only).
- A replay returns 200 and writes no second activity line.

## Service — upload

Order:

1. `authorizeOwner(type, slug, actor, "write")`: the owner exists, the actor holds the owner key
   and the category read key, the owner state allows attachments (S05). Out of scope → 404.
2. Read the buffer. Compute `request_hash` over owner, title, version, name, MIME, size, and the
   SHA-256 of the content.
3. Replay lookup by `idempotency_key`: same hash → return the first row (`replayed: true`);
   other hash → 409 `IDEMPOTENCY_CONFLICT` (S11).
4. `assertDocumentFile(buffer, file.type, file.size)` → 413 or 400 before any S3 call (S19).
5. Active limit outside the lock (cheap rejection).
6. `key = <prefix>/<owner id>/<randomUUID()>.<detected extension>`; `putObject(key, buffer, detected.mime)`.
7. `prisma.$transaction`: lock the owner (`SELECT … FOR UPDATE` or version row, D14) → replay
   lookup again → `expected_version` check (409 `STALE_VERSION`, D12) → active limit again →
   insert metadata → bump the owner version → audit or history row (D03).
8. On any error after step 6: `deleteObject(key).catch(() => logger.warn("orphan …", { key }))`,
   then rethrow. A Prisma unique error on the idempotency key → look up the concurrent replay.
9. A replay found inside the transaction → delete this request's object; return the first row.

Use the detected MIME and extension, never the declared ones. Cut `original_name` to 255 chars.

## Service — download

```ts
const owner = await authorizeOwner(type, ownerSlug, actor, "read");     // before the lookup: no slug probing
const row = await prisma.x.findFirst({ where: { slug, owner, deleted_at: null }, select: { file_key: true, original_name: true } });
if (!row) throw new NotFoundError("Lampiran tidak ditemukan");
const ttl = env.S3_PRESIGNED_TTL_SEC;
// RFC 5987 encoding keeps quotes, CR/LF and other control characters in original_name out of the header.
const contentDisposition = `inline; filename*=UTF-8''${encodeURIComponent(row.original_name || "lampiran")}`;
return { url: presignUrl(row.file_key, ttl, { contentDisposition }), expires_at: new Date(Date.now() + ttl * 1000) };
```

A download changes no data: no activity log, no transaction.

## Service — delete

- One transaction: lock the owner → find the row → delete replay check
  (`delete_idempotency_key`, `delete_request_hash`) → version check → `deleted_at` already set →
  404 → tombstone update with `deleted_by`, `delete_reason` → version bump → audit or history row.
- Keep the S3 object. The metadata stays for audit; the object follows the retention policy. No bucket retention policy file exists in the repo; it is not verified.

## Images (photo, signature)

`me/me.service.ts` (`uploadPhoto`) and `me/signature/signature.service.ts`:
- MIME allowlist + size check, then `toWebp(buf, { maxSize: 512, quality: 80 })`. sharp rejects
  non-images (`ImageProcessError`).
- Key: `generateKey("accounts", accountId, "webp")`.
- The response holds a presigned URL, not the key.
- See `implementations.md` for the order and C01 drift. A new image feature follows the
  document order (S3 first, then the DB).

## Tests

```ts
const putSpy = spyOn(s3Lib, "putObject").mockImplementation(async () => {});
const deleteSpy = spyOn(s3Lib, "deleteObject").mockImplementation(async () => {});
const presignSpy = spyOn(s3Lib, "presignUrl").mockImplementation((key: string) => `https://s3.test/${key}`);
```

| File | Covers |
|---|---|
| `apps/api/src/test/<module>/<scope>/attachment.service.test.ts` | Upload, replay, conflict, stale version, limit, invalid bytes, cleanup on failure, download scope, tombstone delete |
| `apps/api/src/test/<module>/<scope>/attachment.route.test.ts` | 201/200 replay, 400 two files, 413 body limit, 401, 403 per owner type |
| `apps/api/src/test/me/signature/` | HRIS image upload: magic bytes, S3 first, cleanup on failure |
| `apps/api/src/test/lib/document-file.test.ts` | Magic bytes per type; MIME mismatch; empty file |
| `apps/api/src/test/lib/s3.test.ts` | Key shape and error mapping |

Build test files from bytes (`%PDF-`, PNG signature), not from real documents.
