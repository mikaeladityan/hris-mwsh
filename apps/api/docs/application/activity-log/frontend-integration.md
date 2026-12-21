# Frontend Integration: Activity Log

**Status:** 🚧 TBD (FE belum diimplementasi; BE kontrak terkunci, impl pending)
**Diff vs BE:** N/A (FE schema belum ada — saat dibuat, diff vs BE wajib = empty)
**Base path:** `/api/app/activity-logs`

Modul read + maintenance: **list audit log** + **pembersihan manual asinkron** (enqueue → poll status). Tidak ada form create/update.

---

## 1. Schema Mirror

FE `activity-log.schema.ts` — mirror 1:1 BE. `created_at` pakai `z.date()`; enum `LogActivities` didefinisikan lokal (bukan dari `@/shared/types` — enum ini khusus modul).

```ts
import { z } from "zod";

export const LOG_ACTIVITIES = [
    "CREATE",
    "UPDATE",
    "DELETE",
    "CLEAN",
    "LOGIN",
    "LOGOUT",
] as const;
export type LogActivity = (typeof LOG_ACTIVITIES)[number];

// ─── Query ────────────────────────────────────────────────────────
export const QueryActivityLogSchema = z.object({
    search: z.string().trim().optional(),
    email: z.string().trim().optional(),
    activity: z.enum(LOG_ACTIVITIES).optional(),
    date_from: z.date().optional(),
    date_to: z.date().optional(),
    page: z.number().int().min(1).default(1).optional(),
    take: z.number().int().min(1).max(100).default(20).optional(),
});
export type QueryActivityLogDTO = z.infer<typeof QueryActivityLogSchema>;

// ─── Response ─────────────────────────────────────────────────────
export const ResponseActivityLogSchema = z.object({
    id: z.number().int(),
    email: z.string(),
    activity: z.enum(LOG_ACTIVITIES),
    description: z.string(),
    created_at: z.date(), // BE z.date(); FE coerce dari string ISO
});
export type ResponseActivityLogDTO = z.infer<typeof ResponseActivityLogSchema>;

// ─── Request (clean) ──────────────────────────────────────────────
export const RequestActivityLogSchema = z.discriminatedUnion("mode", [
    z.object({ mode: z.literal("olderThan"), days: z.number().int().min(1) }),
    z.object({ mode: z.literal("all") }),
]);
export type RequestActivityLogDTO = z.input<typeof RequestActivityLogSchema>;
```

| Field (Response) | BE                            | FE                       | Match                  |
| ---------------- | ----------------------------- | ------------------------ | ---------------------- |
| `id`             | `z.number().int()`            | `z.number().int()`       | ✅                     |
| `email`          | `z.string()`                  | `z.string()`             | ✅                     |
| `activity`       | `z.nativeEnum(LogActivities)` | `z.enum(LOG_ACTIVITIES)` | ✅ (nilai identik)     |
| `description`    | `z.string()`                  | `z.string()`             | ✅                     |
| `created_at`     | `z.date()`                    | `z.date()`               | ✅ (coerce ISO string) |

---

## 2. Endpoints

| Method | Path                                  | Res. Code | Response DTO                                             | Action/Note                                                            |
| ------ | ------------------------------------- | --------- | -------------------------------------------------------- | ---------------------------------------------------------------------- |
| GET    | `/api/app/activity-logs`              | 200       | `{ items: ResponseActivityLogDTO[]; total; page; take }` | List + filter. Perm `activity_log:read`                                |
| POST   | `/api/app/activity-logs/clean`        | 202 / 409 | `{ jobId: string }`                                      | Enqueue clean. 409 jika clean lain berjalan. Perm `activity_log:clean` |
| GET    | `/api/app/activity-logs/clean/:jobId` | 200 / 404 | `{ jobId; status; deleted? }`                            | Poll status job. Perm `activity_log:clean`                             |

`status` ∈ `waiting`/`active`/`completed`/`failed`/`delayed`. `deleted` terisi saat job `clean` `completed`.

---

## 3. Service (`apiFetch`, fungsi terekspor)

```ts
import { apiFetch } from "@/lib/api";
import type {
    QueryActivityLogDTO,
    RequestActivityLogDTO,
    ResponseActivityLogDTO,
} from "./activity-log.schema";

export type ActivityLogListResult = {
    items: ResponseActivityLogDTO[];
    total: number;
    page: number;
    take: number;
};
export type CleanEnqueueResult = { jobId: string };
export type CleanStatusResult = {
    jobId: string;
    status: string;
    deleted?: number;
};

const toParams = (q: QueryActivityLogDTO): string => {
    const p = new URLSearchParams();
    if (q.search) p.set("search", q.search);
    if (q.email) p.set("email", q.email);
    if (q.activity) p.set("activity", q.activity);
    if (q.date_from) p.set("date_from", q.date_from.toISOString());
    if (q.date_to) p.set("date_to", q.date_to.toISOString());
    if (q.page) p.set("page", String(q.page));
    if (q.take) p.set("take", String(q.take));
    return p.toString();
};

export const listActivityLogs = async (
    query: QueryActivityLogDTO,
): Promise<ActivityLogListResult> => {
    const { data } = await apiFetch<{ data: ActivityLogListResult }>(
        `/api/app/activity-logs?${toParams(query)}`,
    );
    return data;
};

export const cleanActivityLogs = async (
    body: RequestActivityLogDTO,
): Promise<CleanEnqueueResult> => {
    const { data } = await apiFetch<{ data: CleanEnqueueResult }>(
        `/api/app/activity-logs/clean`,
        { method: "POST", body: JSON.stringify(body) },
    );
    return data;
};

export const getCleanStatus = async (
    jobId: string,
): Promise<CleanStatusResult> => {
    const { data } = await apiFetch<{ data: CleanStatusResult }>(
        `/api/app/activity-logs/clean/${jobId}`,
    );
    return data;
};
```

---

## 4. Hooks (5-split)

```ts
import {
    useQuery,
    useMutation,
    useQueryClient,
    queryOptions,
} from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useState } from "react";
import {
    listActivityLogs,
    cleanActivityLogs,
    getCleanStatus,
} from "./activity-log.service";
import type {
    QueryActivityLogDTO,
    RequestActivityLogDTO,
} from "./activity-log.schema";

// ── queryKey factory (single source: loader + hook) ──
export const activityLogKeys = {
    all: ["activity-log"] as const,
    list: (q: QueryActivityLogDTO) =>
        [...activityLogKeys.all, "list", q] as const,
    status: (jobId: string) =>
        [...activityLogKeys.all, "status", jobId] as const,
};

export const activityLogListOptions = (q: QueryActivityLogDTO) =>
    queryOptions({
        queryKey: activityLogKeys.list(q),
        queryFn: () => listActivityLogs(q),
    });

// ── READ ── (route loader: ensureQueryData(activityLogListOptions(search)))
export const useActivityLogs = (q: QueryActivityLogDTO) =>
    useQuery(activityLogListOptions(q));

// ── TABLE STATE ── (filters via TanStack Router useSearch/navigate)
export const useActivityLogTableState = () => {
    const search = useSearch({ from: "/activity-log" }); // route id — sesuaikan
    const navigate = useNavigate({ from: "/activity-log" });
    const setFilter = (patch: Partial<QueryActivityLogDTO>) =>
        navigate({
            search: (prev) => ({ ...prev, ...patch, page: patch.page ?? 1 }),
        });
    return { search, setFilter };
};

// ── ACTION ── enqueue clean → simpan jobId untuk polling
export const useCleanActivityLogs = () => {
    const [jobId, setJobId] = useState<string | null>(null);
    const mutation = useMutation({
        mutationFn: (body: RequestActivityLogDTO) => cleanActivityLogs(body),
        onSuccess: (res) => setJobId(res.jobId),
        // error 409 (sedang berjalan) → tampilkan toast via handleApiFormError di komponen
    });
    return { ...mutation, jobId, resetJob: () => setJobId(null) };
};

// ── ACTION (poll status) ── refetch sampai terminal, lalu invalidate list
export const useCleanStatus = (jobId: string | null) => {
    const qc = useQueryClient();
    return useQuery({
        queryKey: jobId ? activityLogKeys.status(jobId) : activityLogKeys.all,
        queryFn: () => getCleanStatus(jobId as string),
        enabled: !!jobId,
        refetchInterval: (query) => {
            const s = query.state.data?.status;
            if (s === "completed" || s === "failed") {
                qc.invalidateQueries({ queryKey: activityLogKeys.all }); // refresh list setelah delete
                return false; // stop polling
            }
            return 2000; // poll tiap 2 dtk
        },
    });
};

// ── WRITE (form create/update): N/A (modul read + maintenance, tanpa form entitas) ──
// ── QUERY WRAPPER: N/A ──
```

---

## 5. Flow per aksi

```mermaid
flowchart TD
    A[Tabel log + filter useSearch] -->|useActivityLogs| B[GET /activity-logs]
    C[Tombol Clean: pilih olderThan 7/30/custom atau all] -->|useCleanActivityLogs| D[POST /clean]
    D -->|202 jobId| E[useCleanStatus poll /clean/:jobId tiap 2s]
    D -->|409| F[Toast: pembersihan sedang berjalan]
    E -->|completed| G[invalidate list + toast 'N log dihapus']
    E -->|failed| H[Toast gagal]
```

---

## 6. Edge Cases

- **Clean async** — setelah 202, UI **tidak langsung** punya hasil. Tampilkan state "Memproses…" + poll `useCleanStatus`; baru tampilkan `deleted` saat `completed`. Jangan asumsikan sinkron.
- **409 lock** — hanya satu clean berjalan global. Disable tombol Clean saat ada `jobId` aktif; tampilkan toast jika tetap 409.
- **`mode: "all"`** = purge total → wajib konfirmasi dialog destruktif ("Hapus SEMUA log aktivitas?").
- **Preset hari** — UI sediakan 7 / 30 / custom; kirim `{ mode: "olderThan", days }`. Untuk "semua" kirim `{ mode: "all" }`.
- **`take` max 100** — paginasi server-side; jangan minta >100.
- **Tanggal** — kirim `date_from`/`date_to` sebagai ISO (`toISOString()`); tampilkan WIB di tabel (lihat `api/docs/CONVENTIONS.md`).
- **Worker harus jalan** — clean & status bergantung pada worker BullMQ aktif; jika job mandek `waiting` lama, kemungkinan worker mati (info ops, bukan bug FE).

---

## 7. Integration-ready gate (§C)

| Endpoint            | Terdokumentasi | Diff 1:1           | Parse test           | Postman | Status |
| ------------------- | -------------- | ------------------ | -------------------- | ------- | ------ |
| GET `/`             | ✅             | 🚧 (FE schema TBD) | 🚧 (BE impl pending) | ✅      | 🚧 TBD |
| POST `/clean`       | ✅             | 🚧                 | 🚧                   | ✅      | 🚧 TBD |
| GET `/clean/:jobId` | ✅             | 🚧                 | 🚧                   | ✅      | 🚧 TBD |

Naik ke ✅ Ready setelah: BE diimplement (plan dieksekusi) + FE `activity-log.schema.ts` dibuat (diff vs BE = empty) + `ResponseActivityLogSchema.safeParse(response asli)` lolos di `bun test`.
