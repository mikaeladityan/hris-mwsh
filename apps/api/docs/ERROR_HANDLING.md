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
| `400` | `BadRequestError` | `BAD_REQUEST` / code domain | Business rule ditolak (mis. stok tidak cukup) |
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

## Item stock import (S7d)

The opening-balance import of item stock (`/warehouse/stock/{fg,rm}/import/*`) raises these codes. The
module docs hold the full rules and the Indonesian texts: [`api.md`](../../../docs/modules/warehouse/item-stock/api.md) → Error cases.
The web maps each case by its code. The status of a failed job never carries a raw error (`failed_reason` is a fixed text).

| HTTP | Code | Trigger |
|---|---|---|
| 400 | `IMPORT_FILE_EMPTY` | The file has a header and no data row, or only blank bytes |
| 400 | `IMPORT_FILE_INVALID` | A record has a cell count that differs from the header (for example an unquoted comma decimal) |
| 400 | `IMPORT_HEADER_INVALID` | The header is not `SKU` and `QTY`, each once, with one comma or semicolon delimiter |
| 400 | `XLSX_NOT_SUPPORTED` | The file starts with the ZIP signature `50 4B 03 04` (an `.xlsx` renamed to `.csv`) or with the legacy `.xls` OLE2 signature `D0 CF 11 E0 A1 B1 1A E1`. Raised by `GetUploadedFile` for every CSV import (ADR 0024 §5 and §8) |
| 400 | `IMPORT_NO_VALID_ROWS` | The execute of a preview with no valid row |
| 400 | `IMPORT_TEMPLATE_TOO_LARGE` | The type has more than 10,000 live items, so no template is built |
| 404 | `IMPORT_NOT_FOUND` | The preview or the status expired, belongs to another user, or has the other item type |
| 409 | `IMPORT_IN_PROGRESS` | Another `import_id` holds the lock of this Warehouse and item type |

A file above 5 MiB, or with more than 10,000 records, answers 413 `PAYLOAD_TOO_LARGE`. A Warehouse that is not a live STANDARD
Warehouse answers 400 `STOCK_LOCATION_INVALID`.

## Purchase PO compatibility notes

- Optimistic-lock failures use `STALE_PURCHASE_ORDER_VERSION`. This is the canonical replacement for the legacy `PURCHASE_PO_STALE_VERSION` string; external clients should accept the canonical code and treat both as HTTP 409 during migration.
- Payment-term unpay intentionally reuses the category-scoped `pay` permission because the permission registry has no separate reversal key. The backend still applies the ordered-state allowlist before mutating.

---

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
