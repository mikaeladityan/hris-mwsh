# Error Handling — HRIS

Sumber kebenaran tunggal untuk error contract BE↔FE. Per-scope doc me-link ke sini — tidak menduplikasi.

---

## Error Response Shape

Semua error dari `AppError`, `HTTPException`, not-found, dan fallback internal:

```json
{
  "success": false,
  "error": "ValidationError",
  "message": "Pesan error yang human-readable",
  "code": "ERROR_CODE_SCREAMING_SNAKE",
  "details": [],
  "requestId": "..."
}
```

Shape dihandle oleh `src/middleware/error.handler.ts`; route not-found di `src/app.ts`. FE parse via:

```ts
type ApiError = { success: false; error: string; message: string; code: string; details?: unknown; requestId?: string };
```

---

## HTTP Status Code Mapping

| HTTP | Class | Code | Trigger umum |
|---|---|---|---|
| `400` | `BadRequestError` | `BAD_REQUEST` / code domain | Business rule ditolak (mis. saldo cuti tidak cukup) |
| `401` | `UnauthorizedError` | `UNAUTHORIZED` | Token expired / invalid / missing |
| `403` | `ForbiddenError` | `FORBIDDEN` | Permission tidak cukup |
| `404` | `NotFoundError` | `NOT_FOUND` | Resource tidak ditemukan |
| `409` | `ConflictError` | `CONFLICT` | State conflict (mis. hide record yang sudah hidden) |
| `422` | `ValidationError` | `VALIDATION_ERROR` | Zod gagal di route validator (`validate`), dengan `details` per field |
| `429` | `TooManyRequestsError` | `TOO_MANY_REQUESTS` | Batas per fitur terlampaui (login, SSO authorize) |
| `429` | `AppError` (middleware `rateLimiter`) | `RATE_LIMIT_EXCEEDED` | Batas request per route terlampaui (`src/middleware/rate.limit.ts`); header `Retry-After`. Kode ini stabil untuk integration API |
| `429` | `AppError` (middleware `rateLimiter`) | `RATE_LIMIT_BLOCKED` | Identitas rate limit (akun, kredensial refresh, atau IP) diblokir sementara setelah terus melewati batas; header `Retry-After` |
| `500` | `AppError` | `IMAGE_PROCESS_ERROR` | sharp gagal memproses buffer |
| `502` | `StorageError` | `S3_UPLOAD_ERROR` | S3 upload gagal (network/auth/quota) |
| `502` | `StorageError` | `S3_DELETE_ERROR` | S3 delete gagal (non-404) |
| `502` | `StorageError` | `S3_PRESIGN_ERROR` | S3 presign URL gagal |

---

## Error Classes (`src/lib/errors.ts`)

```ts
class AppError extends Error {
    statusCode: number;
    code: string;
}

class NotFoundError extends AppError       // 404, NOT_FOUND
class UnauthorizedError extends AppError   // 401, UNAUTHORIZED
class ForbiddenError extends AppError      // 403, FORBIDDEN
class ValidationError extends AppError {   // 422, VALIDATION_ERROR
    details?: unknown;                     // array Zod error
}
class ConflictError extends AppError       // 409, CONFLICT
class TooManyRequestsError extends AppError // 429, TOO_MANY_REQUESTS
class StorageError extends AppError        // 502, code bervariasi
class ImageProcessError extends AppError   // 500, IMAGE_PROCESS_ERROR
```

---

## ValidationError — `details` shape

Saat Zod gagal parse, `details` berisi array isu:

```json
{
  "success": false,
  "error": "ValidationError",
  "message": "Validasi gagal",
  "code": "VALIDATION_ERROR",
  "details": [
    { "path": ["name"], "message": "Required" },
    { "path": ["email"], "message": "Invalid email" }
  ]
}
```

FE: iterasi `details` untuk per-field error message di form.

---

## StorageError — code variants

| Code | Trigger |
|---|---|
| `S3_UPLOAD_ERROR` | `putObject` gagal (network/auth/quota) |
| `S3_DELETE_ERROR` | `deleteObject` gagal (non-404 error) |
| `S3_PRESIGN_ERROR` | `presignUrl` / `presignPutUrl` gagal |
| `STORAGE_ERROR` | Generic fallback |

## Konvensi FE — error handling

```ts
// Contoh pattern di service FE
const res = await fetch(url, opts);
if (!res.ok) {
    const err = await res.json() as ApiError;
    // err.code untuk conditional handling
    // err.message untuk display ke user
    throw err;
}
```

- **401** → trigger refresh flow (lihat [`docs/auth/README.md`](auth/README.md))
- **403** → tampilkan "Akses ditolak", tidak retry
- **400/422** → status route tetap mengikuti kontrak endpoint; keduanya memakai envelope yang sama dan per-field error dari `details`
- **502** → storage error, tampilkan "Upload gagal, coba lagi"
- **5xx** lainnya → generic error toast

---

## Referensi

- [`docs/CONVENTIONS.md`](CONVENTIONS.md) — konvensi response shape & casing
- [`docs/auth/README.md`](auth/README.md) — 401/refresh flow detail
- [`src/lib/errors.ts`](../src/lib/errors.ts) — source of truth error classes
