# File and Document Upload — Frontend (BFF)

The browser never calls the Go API (ADR 0033). A file goes from the browser to one BFF server
route. The route forwards only the file to the Go API through `apps/web/src/lib/api.server.ts`.

Implemented today: the profile photo and the signature.

| File | Holds |
|---|---|
| `apps/web/src/app/api/files/avatar.ts`, `signature.ts` | The thin file routes. Each calls `handleFileUpload(fileRouteDeps(), request, "<kind>")` |
| `apps/web/src/features/me/file-route.server.ts` | `FILE_RULES`, `handleFileUpload`: every decision of the route |
| `apps/web/src/features/me/file-route-deps.server.ts` | `fileRouteDeps()`: wires the origin, the session, and the API client |
| `apps/web/src/features/me/file-upload.ts` | `postFile(path, file)`: the browser side |
| `apps/web/src/features/me/signature/` | Service, queries, hook, and card of the signature |
| `apps/web/src/test/me/file-route.server.test.ts`, `file-upload.test.ts` | Tests of the route and the helper |

## The BFF file route

`handleFileUpload` runs these checks in order. A route never forwards a request that failed one.

1. CSRF: `isCsrfAllowed(request, allowedOrigin)` (`apps/web/src/lib/csrf.ts`). Refuse with 403.
   The global middleware in `apps/web/src/start.ts` runs first. This check keeps the route safe alone.
2. Session: `deps.resolveContext()`. A `SessionError` becomes its status (401).
3. Length: no `Content-Length` → 411. A length over `bodyLimitBytes` → 413 `PAYLOAD_TOO_LARGE`, before the body is read.
4. Parse `request.formData()`. A failure → 400.
5. Exactly one `file` field, and it is a `File`. Else 400.
6. `file.size > maxFileBytes` → 413 `IMAGE_TOO_LARGE`.
7. `file.type` not JPEG, PNG, or WebP → 422 `UNSUPPORTED_IMAGE_TYPE`.
8. Build a new `FormData` with only `file`. No other browser field reaches the API.
9. `callAsSession(callDeps, context, rules.apiPath, "post", { formData })`. The wrapper sets no
   `Content-Type`; `fetch` adds the multipart boundary. It adds the Bearer token, the BFF secret, and the client IP.

`FILE_RULES` holds `apiPath`, `bodyLimitBytes`, and `maxFileBytes` per kind. The numbers equal the
Go limits (photo 6 MiB body and 5 MiB file; signature 3 MiB body and 2 MiB file). Change both sides together.
The response is a `BffResult` JSON with `Cache-Control: private, no-store`.

To add a kind:
1. Add the operation to the OpenAPI spec. Add its path and method to `API_PATH_METHODS` in
   `apps/web/src/lib/api-paths.ts`. The type forces one entry per path of the generated contract.
2. Add a `FILE_RULES` entry in `file-route.server.ts` and a `FileRouteData` entry in `file-upload.ts`.
3. Add `apps/web/src/app/api/files/<kind>.ts` with the same shape as `avatar.ts`.

A document feature with other file types or text fields needs its own rules object. Do not widen
`IMAGE_TYPES` for a document route. The BFF forwards a multipart body only to a path that the contract lists.

## Browser helper

```ts
export async function postFile<P extends FileRoutePath>(path: P, file: File): Promise<FileRouteData[P]> {
    const form = new FormData();
    form.append("file", file);
    // No manual Content-Type: `fetch` sets the multipart boundary.
    const response = await fetch(path, { method: "POST", body: form, credentials: "same-origin" });
    ...
}
```

- A BFF answer is a `BffResult`; `unwrapBff` returns `data` or throws `ApiClientError` with the status and the body.
- A proxy or the CSRF check can answer with text or HTML. The helper then throws `ApiClientError`:
  413 gives "Ukuran file terlalu besar"; any other status gives "Upload gagal (<status>)".
- A delete is a normal server function (`createServerFn` with `requireSessionMiddleware` and `bffCall`).
  See `apps/web/src/features/me/signature/signature.functions.ts`.

## Hooks

```ts
const uploadSignature = useMutation<ResponseSignatureDTO, ApiClientError, File>({
    mutationFn: (file) => signatureService.uploadSignature(file),
    onSuccess: () => { /* notify */ queryClient.invalidateQueries({ queryKey: signatureQueries.all }); },
    onError: (err) => setErr({ message: err.message }),
});
```

- Types come from `apps/web/src/lib/contract-types.ts`. No local copy of a wire type (FD01).
- Invalidate the owner keys on success (FD05).
- A presigned URL changes on every refetch. Guard an image `onError` retry by the entity id, not the URL
  (`nextImageErrorAction` in `use.signature.ts`), or a storage outage causes an endless refetch.
- A document upload needs an idempotency key. Use one `crypto.randomUUID()` per pending action.
  Reuse it on a retry of the same payload. Reset it after success or a payload change (FS10).

## Components

- File input: shadcn has no file input. Keep a hidden `<input type="file" accept=...>` behind a
  `Button` (DS-N03). Reset `event.target.value` after each pick. See `signature-card.tsx`.
- Local check before upload (UX only, FF05): size above zero, size within the limit, type in the allowlist.
  Show the message with `role="alert"`.
- The photo and the signature have no dropzone today. A document feature may add a drag-and-drop `Card`
  (`onDragOver`, `onDragLeave`, `onDrop`) with the same hidden input.
- Upload dialog: react-hook-form for text fields. The file lives in component state, not in the form schema.
  Disable submit while `isPending`; button text "Mengunggah..." (FU04). Show a 409 or 413 as a form message.
- Delete: `ConfirmDialog variant="destructive"`; a document delete takes a required reason (FF08).
- Download: open the tab in the click, set `tab.opener = null`, then set `tab.location.href = url`
  after the protocol check (`https:`, or `http:` only when the page is `http:`). On error close the tab
  and show a toast. A blocked pop-up shows "Browser memblokir jendela baru. Izinkan pop-up untuk membuka dokumen." (FS03).
- Gating: `<Can perm={write key}>` around "Unggah" and delete. The list shows under the read key (FS01).

## Tests

| File | Checks |
|---|---|
| `apps/web/src/test/me/file-route.server.test.ts` | 401, 403 (cross-site, no headers, wrong origin), 411, 413 before the body, 413 for the file, 422 type, 400 no file or two files, forward with the session token and client IP, API refusal passes status and body |
| `apps/web/src/test/me/file-upload.test.ts` | `FormData` field, 413 message, non-JSON answer maps to `ApiClientError` |
| `<feature>` hook test | Invalidated keys; idempotency key reuse and reset (document feature) |
| Component test | Behavior risk only: submit disabled while uploading; bad file rejected |

Run: `bun run --cwd apps/web test:logic src/test/<module>`.
