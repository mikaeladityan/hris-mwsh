# Activity Log

**Base Path:** `/api/app/activity-logs`
**Source:** `src/modules/application/activity-log/`
**Tests:** `src/test/activity-log/`
**Prisma Model:** `LoggingActivity` (enum `LogActivities`)
**Status implementasi:** 🚧 Kontrak terkunci, BE belum di-implement — lihat `docs/superpowers/plans/2026-06-19-activity-log-management.md`.

Modul manajemen audit trail di atas tabel `logging_activities` (ditulis oleh `src/lib/activity-logger.ts`). Menyediakan: baca/filter log, pembersihan manual **asinkron** (prune log lama atau purge total via BullMQ worker), dan wipe terjadwal otomatis tiap 6 bulan (`TRUNCATE`).

---

## 1. Scope & Fitur

| Fitur         | Method | Endpoint        | Deskripsi                                                                                                                                               |
| ------------- | ------ | --------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| List log      | GET    | `/`             | List + filter (email, activity, rentang tanggal, search deskripsi) + pagination. Perm `activity_log:read`.                                              |
| Clean (async) | POST   | `/clean`        | Enqueue job pembersihan → **202** `{ jobId }`. Prune `olderThan` (hapus `created_at < now()−days`) atau `all` (purge total). Perm `activity_log:clean`. |
| Clean status  | GET    | `/clean/:jobId` | Poll state job + jumlah `deleted`. Perm `activity_log:clean`.                                                                                           |

**Out of scope:**

- Membuat / mengedit baris log (log append-only, hanya ditulis `activity-logger.ts`).
- Hapus per-baris / soft-delete (tabel tak punya `deleted_at`).
- Export CSV log (YAGNI).
- **Wipe terjadwal 6-bulanan**: internal worker (cron `0 3 1 1,7 *` Asia/Jakarta) — TIDAK ada endpoint, dijalankan `bootstrapActivityLogCleanup()` di `src/worker.ts`.

---

## 2. Arsitektur & Flow

```
route ─▶ controller ─▶ service ─▶ Prisma (logging_activities)
  │           │             ▲
  │           └─ enqueue ─▶ BullMQ queue "activity-log-cleanup" (Redis)
  │                              │
  └─ GET /clean/:jobId ◀── queue.getJob ──┘
                         ▼
              src/queues/activity-log.processor.ts (worker)
                 ├─ "clean": service.pruneActivityLogs ─▶ logActivityFor(actor, CLEAN)
                 └─ "wipe":  service.wipeAllActivityLogs ─▶ logActivityFor(system, CLEAN)
```

Clean bersifat **async**: handler hanya enqueue (non-mutating), delete sesungguhnya + audit `CLEAN` ditulis di worker (mutation site). Lock Redis `SET NX` mencegah dua clean berjalan bersamaan.

```mermaid
sequenceDiagram
    participant FE as Frontend
    participant API as ActivityLogController
    participant Redis as Redis (lock + queue)
    participant W as Worker (processor)
    participant Svc as ActivityLogService
    participant DB as Postgres (logging_activities)

    FE->>API: POST /clean { mode, days? }
    API->>Redis: SET activity-log:clean:lock 1 EX 600 NX
    alt lock gagal (sudah berjalan)
        API-->>FE: 409 Conflict
    else lock didapat
        API->>Redis: queue.add("clean", { ...body, actorEmail }, { jobId })
        API-->>FE: 202 { jobId }
        W->>Svc: pruneActivityLogs(mode, days)
        Svc->>DB: deleteMany(where created_at < cutoff | {})
        DB-->>Svc: { count }
        W->>DB: logActivityFor(actorEmail, CLEAN, "Bersihkan N log...")
        W->>Redis: del lock (on completed/failed)
    end
    FE->>API: GET /clean/:jobId
    API->>Redis: queue.getJob(jobId)
    API-->>FE: 200 { jobId, status, deleted? } | 404
```

---

## 3. DTO / Schema (SSOT)

Verbatim dari `src/modules/application/activity-log/activity-log.schema.ts` (kontrak terkunci):

```ts
import { z } from "zod";
// LogActivities was a Prisma enum; the Go API names it LogActivity in packages/contract.

// ─── Query (list filters) ─────────────────────────────────────────
export const QueryActivityLogSchema = z.object({
    search: z
        .string({ message: "Pencarian harus berupa teks" })
        .trim()
        .optional(),
    email: z.string({ message: "Email harus berupa teks" }).trim().optional(),
    activity: z
        .nativeEnum(LogActivities, { message: "Aktivitas tidak valid" })
        .optional(),
    date_from: z.date({ message: "Tanggal awal tidak valid" }).optional(),
    date_to: z.date({ message: "Tanggal akhir tidak valid" }).optional(),
    page: z
        .number({ message: "Halaman harus berupa angka" })
        .int()
        .min(1)
        .default(1)
        .optional(),
    take: z
        .number({ message: "Jumlah data harus berupa angka" })
        .int()
        .min(1)
        .max(100)
        .default(20)
        .optional(),
});
export type QueryActivityLogDTO = z.infer<typeof QueryActivityLogSchema>;

// ─── Response (one log row) ───────────────────────────────────────
export const ResponseActivityLogSchema = z.object({
    id: z.number().int(),
    email: z.string(),
    activity: z.nativeEnum(LogActivities),
    description: z.string(),
    created_at: z.date(),
});
export type ResponseActivityLogDTO = z.infer<typeof ResponseActivityLogSchema>;

// ─── Request (clean criteria) ─────────────────────────────────────
export const RequestActivityLogSchema = z.discriminatedUnion("mode", [
    z.object({
        mode: z.literal("olderThan"),
        days: z
            .number({ message: "days harus berupa angka" })
            .int()
            .min(1, "days minimal 1"),
    }),
    z.object({ mode: z.literal("all") }),
]);
export type RequestActivityLogDTO = z.input<typeof RequestActivityLogSchema>;

// ─── Param (status route) ─────────────────────────────────────────
export const ParamActivityLogSchema = z.object({
    jobId: z.string().min(1, "jobId wajib"),
});
export type ParamActivityLogDTO = z.input<typeof ParamActivityLogSchema>;
```

**Query** — DTO via `z.infer` (field coerced harus muncul sebagai tipe parsed; sesuai precedent `master/user`).

| Field       | Tipe             | Keterangan                                                       |
| ----------- | ---------------- | ---------------------------------------------------------------- |
| `search`    | string?          | `contains` insensitive ke `description`                          |
| `email`     | string?          | `contains` insensitive ke `email`                                |
| `activity`  | `LogActivities`? | Filter enum: `CREATE`/`UPDATE`/`DELETE`/`CLEAN`/`LOGIN`/`LOGOUT` |
| `date_from` | Date?            | `created_at >= date_from`                                        |
| `date_to`   | Date?            | `created_at <= date_to`                                          |
| `page`      | number?          | default 1, min 1                                                 |
| `take`      | number?          | default 20, min 1, **max 100**                                   |

**Response** (`items[]`):

| Field         | Tipe            | Keterangan                                                 |
| ------------- | --------------- | ---------------------------------------------------------- |
| `id`          | number (int)    | PK autoincrement                                           |
| `email`       | string          | Aktor yang memicu log (`system@system.local` untuk worker) |
| `activity`    | `LogActivities` | Jenis aktivitas                                            |
| `description` | string          | Maks 255 char (dipotong di writer)                         |
| `created_at`  | Date (ISO 8601) | Waktu kejadian (UTC; tampil WIB di UI)                     |

List response: `{ items: ResponseActivityLogDTO[], total: number, page: number, take: number }`.

**Request** (body `/clean`) — discriminated union `mode`:

| `mode`        | Field           | Efek                                                           |
| ------------- | --------------- | -------------------------------------------------------------- |
| `"olderThan"` | `days` (int ≥1) | Hapus `created_at < now() − days` (preset FE: 7 / 30 / custom) |
| `"all"`       | —               | Purge total (`deleteMany({})`)                                 |

---

## 4. Routing

| Method | Path            | Body / Query                    | Response                                        | Permission           |
| ------ | --------------- | ------------------------------- | ----------------------------------------------- | -------------------- |
| GET    | `/`             | Query `QueryActivityLogSchema`  | **200** `{ items, total, page, take }`          | `activity_log:read`  |
| POST   | `/clean`        | Body `RequestActivityLogSchema` | **202** `{ jobId }` · **409** lock conflict     | `activity_log:clean` |
| GET    | `/clean/:jobId` | Param `ParamActivityLogSchema`  | **200** `{ jobId, status, deleted? }` · **404** | `activity_log:clean` |

Status code `status` (string job state BullMQ): `waiting` / `active` / `completed` / `failed` / `delayed`. `deleted` hanya terisi saat `returnvalue` job punya `{ deleted: number }` (job `clean` yang sudah `completed`).

Response envelope mengikuti `sendSuccess` → `{ "data": ... }` (lihat `api/docs/CONVENTIONS.md`).

---

## 5. Database / Index

```prisma
enum LogActivities {
  CREATE
  UPDATE
  DELETE
  CLEAN
  LOGIN
  LOGOUT
}

model LoggingActivity {
  id          Int           @id @default(autoincrement())
  email       String
  activity    LogActivities
  description String        @db.VarChar(255)
  created_at  DateTime      @default(now())

  @@index([email, activity])
  @@index([created_at])
  @@index([activity, created_at]) // ditambah modul ini: filter activity + order created_at
  @@map("logging_activities")
}
```

Migration: `add_activity_log_activity_created_at_idx`. `[created_at]` melayani rentang tanggal + order; `[activity, created_at]` melayani filter `activity` (existing `[email, activity]` email-leftmost). `email`/`description` `contains` = sequential scan, acceptable di volume HRIS (YAGNI GIN trigram).

---

## 6. Error Catalog

| HTTP | Message                                                          | Trigger                                                                         |
| ---- | ---------------------------------------------------------------- | ------------------------------------------------------------------------------- |
| 401  | Unauthorized                                                     | Token tidak valid / absen                                                       |
| 403  | Permission required: `activity_log:read` \| `activity_log:clean` | Permission kurang                                                               |
| 409  | Pembersihan log sedang berjalan                                  | Lock `activity-log:clean:lock` masih dipegang job lain (`ConflictError`)        |
| 404  | Job pembersihan tidak ditemukan                                  | `jobId` tak ada di queue (`NotFoundError`)                                      |
| 422  | (pesan field Zod)                                                | Body/query/param gagal validasi (mis. `take>100`, `days<1`, `mode` tak dikenal) |

Tidak ada 500 manual. Kegagalan job muncul lewat `GET /clean/:jobId` → `status: "failed"`.

---

## 7. Testing

```bash
bun test src/test/activity-log/schema.test.ts      # Zod parse (defaults, coerce, enum, discriminated union)
bun test src/test/activity-log/service.test.ts     # list filter/paginate, prune olderThan/all, wipe (real DB)
bun test src/test/activity-log/processor.test.ts   # clean/wipe job → delete + CLEAN audit (real DB)
bun test src/test/activity-log/route.test.ts       # 401/403/422/202/409/404/200 (queue di-mock, Redis real)
bun test src/test/activity-log/                     # seluruh suite
```

Harness: real test DB + Redis (`src/test/setup.ts`), token via `encryptAccess`, akun seed `TEST_SUPERADMIN_ID` (all perms) / `TEST_STAFF_ID` (no perms). Route test **mock module queue** agar tak buka koneksi BullMQ live.

---

## 8. Checklist tambah fitur

- [x] Schema & DTO (kontrak terkunci)
- [ ] Service (`listActivityLogs` / `pruneActivityLogs` / `wipeAllActivityLogs`)
- [ ] Database migration (`@@index([activity, created_at])`)
- [ ] Queue + Worker processor + cron (`src/queues/activity-log.{queue,processor}.ts`, register di `src/worker.ts`)
- [ ] Controller & Route + mount `app.routes.ts`
- [ ] Permissions `ACTIVITY_LOG` di `src/lib/permissions.ts`
- [ ] TDD (`bun test src/test/activity-log/`)
- [x] Postman
- [x] Documentation

---

## 9. Referensi Silang

- Spec: `docs/superpowers/specs/2026-06-19-activity-log-management-design.md`
- Plan: `docs/superpowers/plans/2026-06-19-activity-log-management.md`
- `api/docs/CONVENTIONS.md` · `api/docs/ERROR_HANDLING.md`
- Frontend kontrak: [`frontend-integration.md`](./frontend-integration.md)
- Analog cron/worker: `api/docs/application/master/exchange-rate/README.md`
