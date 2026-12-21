# File and Document Upload — Frontend

Canonical: QC attachments.
- `apps/web/src/features/qc/attachment/attachment.service.ts` (upload, download, remove)
- `apps/web/src/features/qc/attachment/use.attachment.ts` (`useAttachmentUpload`, `useAttachmentDelete`, `useAttachmentDownload`)
- `apps/web/src/features/qc/attachment/qc-attachment-files.ts` (accept, validate, default title, size format)
- `apps/web/src/features/qc/attachment/components/attachment-{dropzone,upload-dialog,delete-dialog,list}.tsx`
- Tests: `apps/web/src/test/qc/attachment/`

Variant: PO term documents (`features/purchase/po/term-document-files.ts`,
`po.service.ts` → `uploadTermDocument`, `use.po.ts` → `useActionPurchaseOrderTermDocument`,
`components/term-documents/`).

## Service

```ts
export const upload = async (ownerType: OwnerTypeDTO, ownerSlug: string, data: { file: File; title: string; expected_version: number; idempotency_key: string }): Promise<ResponseQCAttachmentDTO> => {
    const formData = new FormData();
    formData.append("file", data.file);
    formData.append("title", data.title.trim().slice(0, TITLE_MAX));
    formData.append("expected_version", String(data.expected_version));
    formData.append("idempotency_key", data.idempotency_key);
    const res = await apiFetch<unknown>(path(ownerType, ownerSlug), { method: "POST", formData });
    return ResponseQCAttachmentSchema.parse(res);
};
```

- `apiFetch(..., { formData })`: never set `Content-Type`; the browser sets the boundary
  (`src/lib/api.ts`).
- Encode every path segment (`encodeURIComponent`).
- A proxy (nginx) may answer 413 with HTML (the production nginx body limit is not verified). Map it to "File terlalu besar untuk diunggah ke
  server. Coba file yang lebih kecil." (`po.service.ts` → `uploadTermDocument`). This is the one
  allowed `.catch` in a service: it rethrows a clearer `ApiClientError` (FD03).

## File helper (`<x>-files.ts`)

```ts
export const X_ACCEPT = X_MIME_TYPES.join(",");                       // from @hris/shared
export function validateXFile(file: File): string | null {            // UX only; the server re-checks
    if (file.size === 0) return "File kosong";
    if (file.size > X_MAX_BYTES) return "Ukuran maksimal 50 MB";
    if (!SUPPORTED.includes(file.type)) return "Format harus PDF, JPEG, PNG, atau WebP";
    return null;
}
export function defaultXTitle(fileName: string): string { /* name without extension, trimmed, max 120 */ }
```

Pure functions, tested first (FQ01). Limits come from `@hris/shared` (FT02).

## Hooks

- Upload and delete go through a mutation hook that owns the `idempotency_key`: one
  `crypto.randomUUID()` per pending action, reused on retry of the same payload, reset after
  success or a payload change (FS10). QC uses `useQCMutation`
  (`features/qc/incoming/qc-mutation.ts`).
- On success, invalidate the owner detail and the owner list keys (FD05). Example map:
  `OWNER_KEYS[ownerType](slug)` in `use.attachment.ts`.
- Download is a mutation that changes no cache. It checks the URL before it returns:
  `https:`, or `http:` only when the page is `http:` (local dev). Else throw
  `ApiClientError(502, "Tautan unduhan lampiran tidak aman.")` (FS03).

## Components

**Dropzone:** `Card` with `onDragOver`, `onDragLeave`, `onDrop`; a `Button` "Pilih file" clicks a
hidden `<input type="file" accept={X_ACCEPT}>`; reset `event.target.value` after each pick. Show
the name and size of the chosen file and an icon button "Hapus file terpilih" (`aria-label`, FU05).
Show the local error with `role="alert"`.

**Upload dialog:** react-hook-form for `title` (and a type `Select` when the feature has one)
(FF01). The file lives in component state, not in the form schema. Submit with
`mutate(..., { onSuccess: close, onError: map })`. Map 400/422 `details` with
`handleApiFormError` to `title`; show other errors (409, 403, 413) as a form message (FF06).
Disable submit while `isPending`; button text "Mengunggah..." (FU04).

**Delete dialog:** `ConfirmDialog variant="destructive"` with a required reason (FF08).

**List and download:** open the tab synchronously in the click, set `tab.opener = null`, then
`tab.location.href = url` on success; `tab.close()` and a toast on error. Popup blocked → toast
"Browser memblokir jendela baru. Izinkan pop-up untuk membuka dokumen."

**Gating:** `<Can perm={write key}>` around "Unggah" and delete; the list shows under the read key
(FS01).

## Tests

| File | Checks |
|---|---|
| `<x>-files.test.ts` | Empty, oversize, wrong MIME, default title |
| `attachment.service.test.ts` | `FormData` fields and path; response parse; 413 message |
| `use.attachment.test.tsx` | Invalidated keys; idempotency key reuse on retry and reset after success; unsafe URL rejected |
| `attachment-dialogs.test.tsx` | Behavior risk only: submit disabled while uploading; field error on `title` |
