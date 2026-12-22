# Storage Lib — S3 Upload Foundation

**Source**: `src/lib/s3.ts` + `src/lib/image.ts`
**Tests**: `src/test/lib/s3.test.ts` + `src/test/lib/image.test.ts`
**Error classes**: `StorageError`, `ImageProcessError` di `src/lib/errors.ts`
**Env**: `S3_BUCKET`, `S3_REGION`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `S3_ENDPOINT`, `S3_PRESIGNED_TTL_SEC`
**Runtime dep**: Bun built-in `S3Client`, `sharp ^0.35`
**Compatible**: AWS S3, Cloudflare R2, MinIO (endpoint-configurable)

> Shared lib — tidak ada HTTP endpoint. Dipanggil langsung dari service/controller modul lain.

---

## 1. Scope & Fitur

| Fungsi | File | Keterangan |
|---|---|---|
| `toWebp` | `image.ts` | Compress buffer → WebP via sharp (EXIF rotate, resize, no-upscale) |
| `generateKey` | `s3.ts` | Buat object key berformat `{module}/{entityId}/{uuid}.{ext}` |
| `putObject` | `s3.ts` | Upload buffer ke S3 bucket (private) |
| `deleteObject` | `s3.ts` | Hapus object — idempoten, silent on 404 |
| `presignUrl` | `s3.ts` | Presigned **GET** URL untuk baca object (TTL default 3600s) |
| `presignPutUrl` | `s3.ts` | Presigned **PUT** URL untuk FE upload langsung ke S3 |
| `keyFromUrl` | `s3.ts` | Ekstrak key dari virtual-hosted presigned URL |

### Out of Scope

| Yang tidak dihandle | Keterangan |
|---|---|
| HTTP endpoint multipart upload | Tanggung jawab modul masing-masing (controller/route) |
| Presigned PUT dari browser (multipart S3) | Cukup presigned PUT satu object; multipart >100MB ditambah nanti |
| Chunked/resumable upload (tus.io) | Internal HRIS, koneksi stabil — tidak diperlukan saat ini |
| Image resize variants (thumbnail/medium) | Satu size per upload; caller tentukan `maxSize` |
| CDN invalidation | Tidak ada CDN layer saat ini |
| File size validation | Tanggung jawab caller sebelum memanggil lib |
| Virus scan / content inspection | Out of scope — tambah di layer caller jika diperlukan |

---

## 2. Arsitektur & Flow

```
src/lib/
├── image.ts     ← sharp wrapper
└── s3.ts        ← Bun S3Client wrapper

src/config/
└── env.ts       ← S3_* env vars

src/lib/
└── errors.ts    ← StorageError, ImageProcessError
```

### Flow A — Upload Image (via Backend)

Wajib lewat backend karena sharp jalan di server.

```mermaid
sequenceDiagram
    participant FE as Frontend
    participant BE as Controller/Service
    participant S3

    FE->>BE: POST multipart/form-data (binary image)
    BE->>BE: toWebp(buffer, {maxSize, quality})
    BE->>BE: generateKey("accounts", entityId, "webp")
    BE->>S3: putObject(key, webpBuf, "image/webp")
    BE->>BE: presignUrl(key) → signedGetUrl
    BE->>DB: simpan key (bukan URL)
    BE-->>FE: { avatar_key, avatar_url: signedGetUrl }
```

### Flow B — Upload File Mentah (FE → S3 Direct)

Untuk file tanpa server-side processing (PDF, XLSX). Backend hanya koordinator.

```mermaid
sequenceDiagram
    participant FE as Frontend
    participant BE as Controller/Service
    participant S3

    FE->>BE: POST /api/.../upload/init { contentType, ext }
    BE->>BE: generateKey("documents", entityId, "pdf")
    BE->>BE: presignPutUrl(key, "application/pdf")
    BE->>DB: simpan key (state: pending)
    BE-->>FE: { key, uploadUrl }

    FE->>S3: PUT uploadUrl (file binary, Content-Type: application/pdf)
    S3-->>FE: 200 OK

    FE->>BE: POST /api/.../upload/confirm { key }
    BE->>BE: presignUrl(key) → signedGetUrl
    BE->>DB: update state: ready, simpan key
    BE-->>FE: { file_key, file_url: signedGetUrl }
```

### Layer Map

```
Caller (service/controller)
  ├── image.ts: toWebp()              → sharp → Buffer WebP
  └── s3.ts
       ├── generateKey()              → string key (uuid-based)
       ├── putObject()                → Bun S3Client.file(key).write()
       ├── deleteObject()             → Bun S3Client.file(key).delete()
       ├── presignUrl()               → S3File.presign({ method: "GET" })
       ├── presignPutUrl()            → S3File.presign({ method: "PUT" })
       └── keyFromUrl()              → URL.pathname strip
```

---

## 3. API Contract

### `src/lib/image.ts`

```ts
type ToWebpOptions = {
    maxSize?: number;   // default: 512 — sisi terpanjang (px), aspect preserved
    quality?: number;   // default: 80 — range 1–100
};

export async function toWebp(
    buffer: Buffer,
    opts?: ToWebpOptions,
): Promise<Buffer>
```

**Behavior:**
- `.rotate()` sebelum resize — normalisasi orientasi EXIF (foto dari smartphone)
- `fit: "inside"`, `withoutEnlargement: true` — tidak upscale gambar kecil
- Output selalu format WebP
- Throws `ImageProcessError` jika buffer bukan gambar valid atau sharp gagal

---

### `src/lib/s3.ts`

#### `generateKey(module, entityId, ext): string`

```ts
export function generateKey(module: string, entityId: string, ext: string): string
```

Format output: `{module}/{entityId}/{uuid}.{ext}` (leading dot di-strip otomatis)

```ts
generateKey("accounts", "abc123", "webp")
// → "accounts/abc123/550e8400-e29b-41d4-a716-446655440000.webp"

generateKey("documents", "inv001", ".pdf")
// → "documents/inv001/6ba7b810-9dad-11d1-80b4-00c04fd430c8.pdf"
```

---

#### `putObject(key, buf, contentType): Promise<void>`

```ts
export async function putObject(
    key: string,
    buf: Buffer,
    contentType: string,
): Promise<void>
```

Upload buffer ke private S3 bucket. Throws `StorageError("Failed to upload file", "S3_UPLOAD_ERROR")` jika gagal.

---

#### `deleteObject(key): Promise<void>`

```ts
export async function deleteObject(key: string): Promise<void>
```

Hapus object. **Idempoten** — S3 tidak error jika key tidak ada. Throws `StorageError("Failed to delete file", "S3_DELETE_ERROR")` hanya jika error non-404 (network/auth).

---

#### `presignUrl(key, expiresIn?): string` — Presigned GET

```ts
export function presignUrl(
    key: string,
    expiresIn?: number,   // default: env.S3_PRESIGNED_TTL_SEC (3600)
): string
```

Generate URL untuk **membaca** object (private bucket). URL expire setelah `expiresIn` detik.

> **Sync** — bukan async. Bun `S3File.presign()` sinkron.

```ts
const url = presignUrl("accounts/abc123/uuid.webp");
// → "https://bucket.r2.dev/accounts/abc123/uuid.webp?X-Amz-Expires=3600&..."
```

---

#### `presignPutUrl(key, contentType, expiresIn?): string` — Presigned PUT

```ts
export function presignPutUrl(
    key: string,
    contentType: string,
    expiresIn?: number,   // default: env.S3_PRESIGNED_TTL_SEC (3600)
): string
```

Generate URL untuk FE **upload langsung ke S3** tanpa backend sebagai perantara data. FE wajib set `Content-Type` header sesuai `contentType` saat PUT.

> **Sync** — bukan async.

```ts
const uploadUrl = presignPutUrl("documents/inv001/uuid.pdf", "application/pdf");
// FE: fetch(uploadUrl, { method: "PUT", body: file, headers: { "Content-Type": "application/pdf" } })
```

---

#### `keyFromUrl(url): string`

```ts
export function keyFromUrl(url: string): string
```

Ekstrak key dari virtual-hosted presigned URL. Gunakan untuk delete-before-replace saat hanya URL yang tersimpan (legacy data).

```ts
keyFromUrl("https://bucket.r2.dev/accounts/abc/uuid.webp?X-Amz-Signature=...")
// → "accounts/abc/uuid.webp"
```

> **Limitasi:** hanya untuk virtual-hosted URL (`https://bucket.endpoint/key?...`). Path-style URL (`https://endpoint/bucket/key?...`) akan menyertakan nama bucket dalam hasil. Simpan key (bukan URL) di DB untuk menghindari ketergantungan ini.

---

## 4. Error Catalog

| Error Class | HTTP | Code | Trigger |
|---|---|---|---|
| `ImageProcessError` | 500 | `IMAGE_PROCESS_ERROR` | `toWebp` — buffer bukan gambar valid / sharp gagal |
| `StorageError` | 502 | `S3_UPLOAD_ERROR` | `putObject` gagal (network/auth/quota) |
| `StorageError` | 502 | `S3_DELETE_ERROR` | `deleteObject` gagal non-404 |
| `StorageError` | 502 | `S3_PRESIGN_ERROR` | `presignUrl`/`presignPutUrl` gagal |
| `StorageError` | 502 | `STORAGE_ERROR` | Generic fallback |

`deleteObject` pada key yang tidak ada → **silent**, tidak throw.

---

## 5. Env Configuration

| Var | Default | Keterangan |
|---|---|---|
| `S3_BUCKET` | `"hris"` | Nama bucket |
| `S3_REGION` | `"auto"` | Region — `"auto"` untuk R2 |
| `S3_ACCESS_KEY_ID` | `""` | Access key (wajib di production) |
| `S3_SECRET_ACCESS_KEY` | `""` | Secret key (wajib di production) |
| `S3_ENDPOINT` | `""` | Custom endpoint untuk R2/MinIO; kosong = AWS default |
| `S3_PUBLIC_URL` | `"https://cdn.example.com"` | Deprecated — tidak dipakai (bucket private, akses via presign) |
| `S3_PRESIGNED_TTL_SEC` | `3600` | TTL presigned URL dalam detik |

### Contoh `.env` untuk Cloudflare R2

```env
S3_BUCKET=hris
S3_REGION=auto
S3_ACCESS_KEY_ID=your-r2-access-key-id
S3_SECRET_ACCESS_KEY=your-r2-secret-access-key
S3_ENDPOINT=https://<account-id>.r2.cloudflarestorage.com
S3_PRESIGNED_TTL_SEC=3600
```

### Contoh `.env` untuk MinIO (lokal/dev)

```env
S3_BUCKET=hris
S3_REGION=us-east-1
S3_ACCESS_KEY_ID=minioadmin
S3_SECRET_ACCESS_KEY=minioadmin
S3_ENDPOINT=http://localhost:9000
S3_PRESIGNED_TTL_SEC=3600
```

---

## 6. Usage Examples

### Upload Avatar (Image)

```ts
import { toWebp } from "../../lib/image.js";
import { generateKey, putObject, deleteObject, presignUrl } from "../../lib/s3.js";

export async function updateAvatar(
    accountId: string,
    rawBuffer: Buffer,
    oldAvatarKey: string | null,
): Promise<{ avatar_key: string; avatar_url: string }> {
    // Hapus lama dulu (idempoten)
    if (oldAvatarKey) await deleteObject(oldAvatarKey);

    // Compress ke WebP
    const webp = await toWebp(rawBuffer, { maxSize: 512, quality: 80 });

    // Upload
    const key = generateKey("accounts", accountId, "webp");
    await putObject(key, webp, "image/webp");

    // Simpan key di DB, kembalikan signed URL
    return { avatar_key: key, avatar_url: presignUrl(key) };
}
```

### Inisiasi Upload File (Presigned PUT)

```ts
import { generateKey, presignPutUrl, presignUrl } from "../../lib/s3.js";

// Step 1 — BE generate key + upload URL → kembalikan ke FE
export function initiateFileUpload(
    entityId: string,
    ext: string,
    contentType: string,
): { key: string; uploadUrl: string } {
    const key = generateKey("documents", entityId, ext);
    const uploadUrl = presignPutUrl(key, contentType);
    return { key, uploadUrl };
}

// Step 2 — setelah FE upload selesai, BE confirm + simpan key
export async function confirmFileUpload(
    key: string,
): Promise<{ file_url: string }> {
    return { file_url: presignUrl(key) };
}
```

### Generate Fresh Signed URL dari Key (untuk Response)

```ts
import { presignUrl } from "../../lib/s3.js";

// Saat build response dari DB — key tersimpan, URL di-generate fresh
function buildResponse(entity: { avatar_key: string | null }) {
    return {
        ...entity,
        avatar_url: entity.avatar_key ? presignUrl(entity.avatar_key) : null,
    };
}
```

---

## 7. Testing

```bash
# Unit test image lib
bun test src/test/lib/image.test.ts

# Unit test S3 lib (S3Client di-spy via spyOn)
bun test src/test/lib/s3.test.ts

# Semua lib tests
bun test src/test/lib/
```

**Mock strategy:** `s3.test.ts` menggunakan `spyOn(S3Client.prototype, "file")` untuk intercept semua panggilan tanpa hit S3 real. `image.test.ts` menggunakan sharp langsung (tidak di-mock) — buat test buffer in-memory via `sharp({ create: ... })`.

Tidak ada integration test ke real S3 — CI tidak butuh bucket.

---

## 8. Checklist Caller

Saat modul baru mau menggunakan storage lib:

- [ ] Validasi ukuran file **sebelum** panggil `toWebp`/`putObject` (lib tidak validate)
- [ ] Validasi mime type di controller sebelum panggil `toWebp` (jangan terima arbitrary binary sebagai image)
- [ ] Simpan **key** di DB (bukan URL) — URL expire, key tidak
- [ ] Pada update/replace: panggil `deleteObject(oldKey)` dulu sebelum upload baru
- [ ] Pada response: generate `presignUrl(key)` fresh — jangan cache URL di DB
- [ ] Tambahkan `try/catch` di controller untuk `StorageError` dan `ImageProcessError` jika butuh custom message; tanpa catch, error middleware akan handle dengan HTTP 502/500 otomatis

---

## 9. Referensi Silang

- [`docs/CONVENTIONS.md`](../../CONVENTIONS.md) — upload flow convention (section "Upload File & Storage")
- [`docs/ERROR_HANDLING.md`](../../ERROR_HANDLING.md) — StorageError & ImageProcessError mapping
- [`src/lib/s3.ts`](../../../src/lib/s3.ts) — implementasi
- [`src/lib/image.ts`](../../../src/lib/image.ts) — implementasi
- [`src/lib/errors.ts`](../../../src/lib/errors.ts) — error classes
- [`docs/superpowers/specs/2026-06-17-s3-upload-foundation-design.md`](../../superpowers/specs/2026-06-17-s3-upload-foundation-design.md) — design spec
