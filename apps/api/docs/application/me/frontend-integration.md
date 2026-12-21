# Me — FE Integration Contract

**Scope:** `/api/app/me`
**Status FE:** 🚧 TBD — belum ada file FE

Konvensi global → [`docs/CONVENTIONS.md`](../../CONVENTIONS.md) · [`docs/ERROR_HANDLING.md`](../../ERROR_HANDLING.md) · [`docs/auth/README.md`](../../auth/README.md)

> **Integration-ready gate (§C) status:** semua endpoint 🚧 TBD — belum diimplementasi.

---

## 1. Schema BE (verbatim) + FE Mirror

### 1.1 Shared — AddressSchema

**BE (`me.schema.ts`):**

```ts
export const AddressSchema = z.object({
    id: z.string().guid(),
    label: z.string(),
    street: z.string(),
    city: z.string(),
    province: z.string(),
    postal_code: z.string().nullable(),
    is_default: z.boolean(),
    created_at: z.string(),
    updated_at: z.string(),
});
export type AddressDTO = z.infer<typeof AddressSchema>;
```

**FE mirror (`features/me/me.schema.ts`):**

```ts
import { z } from "zod";

export const AddressSchema = z.object({
    id: z.string().guid(),
    label: z.string(),
    street: z.string(),
    city: z.string(),
    province: z.string(),
    postal_code: z.string().nullable(),
    is_default: z.boolean(),
    created_at: z.date(),
    updated_at: z.date(),
});
export type AddressDTO = z.infer<typeof AddressSchema>;
```

> diff vs BE = empty (hanya `created_at`/`updated_at` pakai `z.date()` di FE untuk konversi ke `Date`).

### 1.2 ResponseMeProfileSchema

**BE:**

```ts
export const ResponseMeProfileSchema = z.object({
    account: z.object({
        id: z.string().guid(),
        email: z.string().email(),
        status: z.enum(["PENDING", "ACTIVE", "SUSPENDED"]),
        role: z.object({
            slug: z.string(),
            name: z.string(), // "<Divisi> · <Posisi>"
            division: z.object({ name: z.string(), slug: z.string() }),
            position: z.object({ name: z.string(), slug: z.string() }),
        }),
        created_at: z.string(),
    }),
    profile: z.object({
        first_name: z.string(),
        last_name: z.string().nullable(),
        photo: z.string().nullable(),
        phone: z.string().nullable(),
        whatsapp: z.string().nullable(),
    }),
});
export type ResponseMeProfileDTO = z.infer<typeof ResponseMeProfileSchema>;
```

**FE mirror:**

```ts
export const ResponseMeProfileSchema = z.object({
    account: z.object({
        id: z.string().guid(),
        email: z.string().email(),
        status: z.enum(["PENDING", "ACTIVE", "SUSPENDED"]),
        role: z.object({
            slug: z.string(),
            name: z.string(), // "<Divisi> · <Posisi>"
            division: z.object({ name: z.string(), slug: z.string() }),
            position: z.object({ name: z.string(), slug: z.string() }),
        }),
        created_at: z.date(),
    }),
    profile: z.object({
        first_name: z.string(),
        last_name: z.string().nullable(),
        photo: z.string().nullable(), // presigned URL (TTL ~1h) atau null
        phone: z.string().nullable(),
        whatsapp: z.string().nullable(),
    }),
});
export type ResponseMeProfileDTO = z.infer<typeof ResponseMeProfileSchema>;
```

> diff vs BE = empty.

### 1.3 Request Schemas (FE form → API)

```ts
// PATCH /api/app/me
export const UpdateProfileSchema = z.object({
    first_name: z.string().min(1).max(100).optional(),
    last_name: z.string().min(1).max(100).nullable().optional(),
    phone: z.string().min(1).max(20).nullable().optional(),
    whatsapp: z.string().min(1).max(20).nullable().optional(),
});
export type UpdateProfileInput = z.input<typeof UpdateProfileSchema>;

// PATCH /api/app/me/password
export const ChangePasswordSchema = z.object({
    current_password: z.string().min(1).max(128),
    new_password: z.string().min(8).max(128),
});
export type ChangePasswordInput = z.input<typeof ChangePasswordSchema>;

// POST /api/app/me/addresses
export const CreateAddressSchema = z.object({
    label: z.string().min(1).max(100),
    street: z.string().min(1).max(255),
    city: z.string().min(1).max(100),
    province: z.string().min(1).max(100),
    postal_code: z.string().min(1).max(10).nullable().optional(),
    is_default: z.boolean().default(false),
});
export type CreateAddressInput = z.input<typeof CreateAddressSchema>;

// PATCH /api/app/me/addresses/:id
export const UpdateAddressSchema = CreateAddressSchema.partial().extend({
    is_default: z.boolean().optional(),
});
export type UpdateAddressInput = z.input<typeof UpdateAddressSchema>;
```

> diff vs BE = empty untuk semua schema di atas.

---

### 1.4 Signature — `@hris/shared/me/signature/signature.schema`

FE mengimpor kontrak langsung (tanpa mirror):

```ts
import { ResponseSignatureSchema, type ResponseSignatureDTO } from "@hris/shared/me/signature/signature.schema";
// { id: uuid, url: presigned GET URL, created_at: Date (zDate) }
// GET mengembalikan `ResponseSignatureSchema.nullable()` — null = belum ada tanda tangan aktif.
```

## 2. Endpoint Table

| #   | Method | Path                                | Body                         | Status sukses | Error utama             |
| --- | ------ | ----------------------------------- | ---------------------------- | ------------- | ----------------------- |
| 1   | GET    | `/api/app/me`                       | —                            | 200           | 401, 403                |
| 2   | PATCH  | `/api/app/me`                       | `UpdateProfileInput` (JSON)  | 200           | 401, 403, 422           |
| 3   | POST   | `/api/app/me/photo`                 | `FormData` field `file`      | 200           | 400, 401, 403, 413, 502 |
| 4   | DELETE | `/api/app/me/photo`                 | —                            | 200           | 401, 403, 502           |
| 5   | PATCH  | `/api/app/me/password`              | `ChangePasswordInput` (JSON) | 200           | 401, 403, 422           |
| 6   | GET    | `/api/app/me/addresses`             | —                            | 200           | 401, 403                |
| 7   | POST   | `/api/app/me/addresses`             | `CreateAddressInput` (JSON)  | 201           | 401, 403, 422           |
| 8   | PATCH  | `/api/app/me/addresses/:id`         | `UpdateAddressInput` (JSON)  | 200           | 401, 403, 404, 422      |
| 9   | DELETE | `/api/app/me/addresses/:id`         | —                            | 200           | 401, 403, 404           |
| 10  | PATCH  | `/api/app/me/addresses/:id/default` | —                            | 200           | 401, 403, 404           |
| 11  | GET    | `/api/app/me/signature`             | —                            | 200 (`ResponseSignatureDTO \| null`) | 401, 403 |
| 12  | POST   | `/api/app/me/signature`             | `FormData` field `file`      | 201 (`ResponseSignatureDTO`) | 401, 403, 409, 413, 422, 500, 502 |
| 13  | DELETE | `/api/app/me/signature`             | —                            | 200 (`{ ok: true }`) | 401, 403, 404 |

Response envelope: `{ status: "success", data: T }`. Error: `{ status: "error", message, code }`.

---

## 3. Service (Full Code)

```ts
// app/src/features/me/me.service.ts
import type {
    ResponseMeProfileDTO,
    ResponseAddressListDTO,
    ResponseAddressItemDTO,
    UpdateProfileInput,
    ChangePasswordInput,
    CreateAddressInput,
    UpdateAddressInput,
} from "./me.schema";

const BASE = "/api/app/me";

async function apiFetch<T>(path: string, opts?: RequestInit): Promise<T> {
    const res = await fetch(path, opts);
    const body = await res.json();
    if (!res.ok) throw body; // { status:"error", message, code }
    return (body as { status: "success"; data: T }).data;
}

// --- Profil ---

export const getProfile = (): Promise<ResponseMeProfileDTO> => apiFetch(BASE);

export const updateProfile = (
    data: UpdateProfileInput,
): Promise<ResponseMeProfileDTO> =>
    apiFetch(BASE, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(data),
    });

export const uploadPhoto = (file: File): Promise<{ photo: string }> => {
    const form = new FormData();
    form.append("file", file);
    return apiFetch(`${BASE}/photo`, { method: "POST", body: form });
};

export const deletePhoto = (): Promise<{ ok: true }> =>
    apiFetch(`${BASE}/photo`, { method: "DELETE" });

export const changePassword = (
    data: ChangePasswordInput,
): Promise<{ ok: true }> =>
    apiFetch(`${BASE}/password`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(data),
    });

// --- Address ---

export const getAddresses = (): Promise<ResponseAddressListDTO> =>
    apiFetch(`${BASE}/addresses`);

export const createAddress = (
    data: CreateAddressInput,
): Promise<ResponseAddressItemDTO> =>
    apiFetch(`${BASE}/addresses`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(data),
    });

export const updateAddress = (
    id: string,
    data: UpdateAddressInput,
): Promise<ResponseAddressItemDTO> =>
    apiFetch(`${BASE}/addresses/${id}`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(data),
    });

export const deleteAddress = (id: string): Promise<{ ok: true }> =>
    apiFetch(`${BASE}/addresses/${id}`, { method: "DELETE" });

export const setDefaultAddress = (
    id: string,
): Promise<ResponseAddressItemDTO> =>
    apiFetch(`${BASE}/addresses/${id}/default`, { method: "PATCH" });
```

> `apiFetch` melempar raw error object — caller tangkap dan gunakan `err.code` / `err.message`. Auth header ditangani oleh cookie/session atau middleware di router — sesuaikan bila project pakai explicit `Authorization` header inject.

---

## 4. Hooks (Full Code)

### Hook 1 — READ: `useProfileQuery`

```ts
// app/src/features/me/hooks/useProfileQuery.ts
import { queryOptions, useQuery } from "@tanstack/react-query";
import { getProfile } from "../me.service";

export const profileQueryOptions = queryOptions({
    queryKey: ["me", "profile"] as const,
    queryFn: getProfile,
    staleTime: 60_000, // 1 menit — presigned URL valid ~1 jam, tapi profil bisa berubah
});

export function useProfileQuery() {
    return useQuery(profileQueryOptions);
}
```

### Hook 2 — WRITE: `useUpdateProfileMutation`

```ts
// app/src/features/me/hooks/useUpdateProfileMutation.ts
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { updateProfile } from "../me.service";
import type { UpdateProfileInput } from "../me.schema";

export function useUpdateProfileMutation() {
    const qc = useQueryClient();
    return useMutation({
        mutationFn: (data: UpdateProfileInput) => updateProfile(data),
        onSuccess: () => {
            qc.invalidateQueries({ queryKey: ["me", "profile"] });
        },
    });
}

export function useUploadPhotoMutation() {
    const qc = useQueryClient();
    return useMutation({
        mutationFn: (file: File) => uploadPhoto(file),
        onSuccess: () => {
            qc.invalidateQueries({ queryKey: ["me", "profile"] });
        },
    });
}

export function useDeletePhotoMutation() {
    const qc = useQueryClient();
    return useMutation({
        mutationFn: deletePhoto,
        onSuccess: () => {
            qc.invalidateQueries({ queryKey: ["me", "profile"] });
        },
    });
}
```

### Hook 3 — ACTION: `useChangePasswordMutation`

```ts
// app/src/features/me/hooks/useChangePasswordMutation.ts
import { useMutation } from "@tanstack/react-query";
import { changePassword } from "../me.service";
import type { ChangePasswordInput } from "../me.schema";

export function useChangePasswordMutation(opts?: { onSuccess?: () => void }) {
    return useMutation({
        mutationFn: (data: ChangePasswordInput) => changePassword(data),
        onSuccess: () => {
            // BE sudah revoke semua refresh token → FE clear session + redirect login
            opts?.onSuccess?.();
        },
    });
}
```

> Setelah sukses, FE **wajib** clear session dan redirect ke `/login`. Access token lama masih valid sampai `exp` (stateless) tapi UX paksa logout.

### Hook 4 — TableState: `useAddressesQuery` (list, no pagination)

```ts
// app/src/features/me/hooks/useAddressesQuery.ts
import { queryOptions, useQuery } from "@tanstack/react-query";
import { getAddresses } from "../me.service";

export const addressesQueryOptions = queryOptions({
    queryKey: ["me", "addresses"] as const,
    queryFn: getAddresses,
});

export function useAddressesQuery() {
    return useQuery(addressesQueryOptions);
}
```

> Tidak ada pagination/search/sort — address list bersifat personal dan biasanya kecil (< 10 item).

### Hook 5 — QueryWrapper: Address mutations

```ts
// app/src/features/me/hooks/useAddressMutations.ts
import { useMutation, useQueryClient } from "@tanstack/react-query";
import {
    createAddress,
    updateAddress,
    deleteAddress,
    setDefaultAddress,
} from "../me.service";
import type { CreateAddressInput, UpdateAddressInput } from "../me.schema";

const ADDRESSES_KEY = ["me", "addresses"] as const;

export function useCreateAddressMutation() {
    const qc = useQueryClient();
    return useMutation({
        mutationFn: (data: CreateAddressInput) => createAddress(data),
        onSuccess: () => qc.invalidateQueries({ queryKey: ADDRESSES_KEY }),
    });
}

export function useUpdateAddressMutation() {
    const qc = useQueryClient();
    return useMutation({
        mutationFn: ({ id, data }: { id: string; data: UpdateAddressInput }) =>
            updateAddress(id, data),
        onSuccess: () => qc.invalidateQueries({ queryKey: ADDRESSES_KEY }),
    });
}

export function useDeleteAddressMutation() {
    const qc = useQueryClient();
    return useMutation({
        mutationFn: (id: string) => deleteAddress(id),
        onSuccess: () => qc.invalidateQueries({ queryKey: ADDRESSES_KEY }),
    });
}

export function useSetDefaultAddressMutation() {
    const qc = useQueryClient();
    return useMutation({
        mutationFn: (id: string) => setDefaultAddress(id),
        onSuccess: () => qc.invalidateQueries({ queryKey: ADDRESSES_KEY }),
    });
}
```

---

## 5. Flow Mermaid

### Update profil

```mermaid
sequenceDiagram
    participant FE as ProfileForm
    participant H as useUpdateProfileMutation
    participant S as me.service
    participant API as BE /api/app/me

    FE->>H: mutate({ first_name, phone, ... })
    H->>S: updateProfile(data)
    S->>API: PATCH /api/app/me (JSON)
    API-->>S: 200 { data: ResponseMeProfileDTO }
    S-->>H: resolved
    H->>H: invalidate ["me","profile"]
    H-->>FE: onSuccess
    FE->>FE: re-render dengan data baru
```

### Upload foto

```mermaid
sequenceDiagram
    participant FE as PhotoUploader
    participant H as useUploadPhotoMutation
    participant S as me.service
    participant API as BE /api/app/me/photo

    FE->>FE: user pilih file (jpeg/png/webp ≤5MB)
    FE->>H: mutate(file)
    H->>S: uploadPhoto(file)
    S->>API: POST /api/app/me/photo (multipart)
    API-->>S: 200 { data: { photo: presignedUrl } }
    S-->>H: resolved
    H->>H: invalidate ["me","profile"]
    H-->>FE: onSuccess (preview foto baru)
```

### Address CRUD

```mermaid
sequenceDiagram
    participant FE as AddressManager
    participant H as useAddressesQuery + useCreateAddressMutation
    participant API as BE /api/app/me/addresses

    FE->>H: useAddressesQuery
    H->>API: GET /api/app/me/addresses

    API-->>H: 200 { data: [...] }
    H-->>FE: data

    FE->>H: useCreateAddressMutation.mutate(data)
    H->>API: POST /api/app/me/addresses (JSON)
    API-->>H: 201 { data: {...} }
    H->>H: invalidate ["me","addresses"]
    H-->>FE: list refresh
```

---

## 6. Edge Cases & Catatan BE

| Case                                    | Perilaku BE                                                                   | Catatan FE                                                                               |
| --------------------------------------- | ----------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| `photo` di profil adalah presigned URL  | URL expire setelah `S3_PRESIGNED_TTL_SEC` (default 3600s)                     | Jangan cache URL lebih dari 1 jam; re-fetch profil untuk URL baru                        |
| Upload foto — foto lama                 | BE delete old key best-effort (non-blocking) — tidak throw kalau gagal delete | Tidak ada aksi FE                                                                        |
| PATCH profil — absent field             | Field tidak diubah di DB                                                      | Kirim hanya field yang berubah; jangan kirim semua field                                 |
| PATCH profil — `null`                   | Field di-clear ke NULL                                                        | Kirim `null` eksplisit untuk hapus nilai                                                 |
| Ganti password — 401                    | `current_password` salah → 401, bukan 422                                     | Handle `err.code === "UNAUTHORIZED"` khusus untuk password error (bukan session expired) |
| Ganti password sukses                   | BE revoke semua refresh token                                                 | FE wajib clear session + redirect login                                                  |
| Address ownership                       | PATCH/DELETE address orang lain → 404 (bukan 403)                             | Tidak bedakan "tidak ada" vs "bukan milik sendiri"                                       |
| Set-default saat belum ada address lain | Boleh — tidak ada constraint minimum address                                  |                                                                                          |
| Address `is_default` saat create        | `is_default: true` unset semua is_default lain dalam tx                       | Dijamin atomic                                                                           |
| Account non-ACTIVE                      | `requireActive` di `app.routes.ts` → 403 `"Account is not active"`            | Tampilkan pesan + redirect logout                                                        |
| Token valid tapi account terhapus       | `requireActive` → 401 `"Account not found"`                                   | FE re-login                                                                              |
| Signature `url` adalah presigned URL    | Expire setelah `S3_PRESIGNED_TTL_SEC`                                         | Re-fetch GET signature untuk URL baru                                                    |
| Upload signature — validasi             | MIME + ≤2 MB + magic bytes PNG/JPEG/WebP; multipart > 3 MB → 413               | Validasi tipe/ukuran di client juga; tampilkan pesan 422/413 dari BE                     |
| Upload signature — riwayat              | Yang lama dinonaktifkan (tidak dihapus); hanya satu aktif                      | Setelah sukses, invalidasi query signature                                               |
| Upload signature paralel                | 409 `SIGNATURE_UPLOAD_CONFLICT`                                               | Tampilkan "coba lagi"; disable tombol saat pending                                       |
| DELETE signature tanpa yang aktif       | 404 `"Tanda tangan tidak ditemukan"`                                          | Sembunyikan tombol hapus saat GET mengembalikan `null`                                   |
