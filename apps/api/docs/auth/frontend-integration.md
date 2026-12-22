# Frontend Integration — Auth (PASETO + Refresh Rotation)

**Module**: `auth`
> **⚠️ REGISTER DIHAPUS (2026-07-15)**: `POST /api/auth/register` beserta seluruh artefak FE-nya (`/register` route, `RegisterPage`, `RegisterForm`, `register()` service, mutation `auth.register`, schema register) **sudah dihapus** — app internal, akun dibuat admin via [Management User](../application/user/frontend-integration.md). Semua referensi register di bawah bersifat historis; abaikan.
**Backend base path**: `/api/auth` (auth & infra di-mount di `/api/auth`, **di luar** namespace core feature `/api/app/[module]`)
**Frontend feature path**: `apps/web/src/features/auth/`
**Frontend route path**: `apps/web/src/app/(auth)/login.tsx`
**Backend doc**: [`./README.md`](./README.md)
**Status FE**: ✅ implemented (login/refresh/logout/me)

Dokumen ini = **kontrak BE → FE end-to-end** untuk modul auth, **mengikuti SOP `frontend-dev-flow`** (TanStack Start + TanStack Query + Vite + Bun). Isi: dependencies & path mirror, Zod schema verbatim + FE mirror, endpoint routing, service functional, `queryOptions` factory, 5-hook split, route entry, Mermaid flow, edge cases. **Tidak** memuat komponen React/JSX/Tailwind — itu domain skill `frontend-ui-design` & `frontend-dev-flow` (Step 6-9). Tidak memuat test pattern — itu domain `frontend-testing`.

---

## 0. Dependencies & konvensi global

**Stack** (dari `app/package.json`):

| Layer            | Tool                                                          |
| :--------------- | :------------------------------------------------------------ |
| Routes           | `@tanstack/react-router` (file-based, `routesDirectory: 'app'`) |
| Data fetching    | `@tanstack/react-query` v5 + `@tanstack/react-router-ssr-query` |
| HTTP client      | Native `fetch` via helper `authFetch` (auth khusus; reuse `ApiClientError` dari `@/lib/api`) |
| State            | `jotai` (atom-based; lihat `@/shared/store.ts`)               |
| Form             | `react-hook-form` + `@hookform/resolvers/zod`                 |
| Schema           | `zod` (sumber tunggal — mirror BE 1:1)                        |
| Path alias       | `@/*` → `./src/*`                                             |
| Build / dev      | Vite 8 + Bun                                                  |

**Konvensi global SOP `frontend-dev-flow`:**

- **Path mirror BE**: `app/src/features/auth/` cermin `api/src/modules/auth/`.
- **File naming leaf-prefix** untuk feature: `auth.schema.ts`, `auth.service.ts`, `auth.queries.ts`, `use.auth.ts`, `auth.store.ts`.
- **Schema sinkron 1:1** dengan BE Zod — kalau BE Zod berubah, FE wajib update di commit yang sama.
- **No `"use client"`, no `next/navigation`** — ini TanStack Start, bukan Next.js. Navigasi pakai `useNavigate`/`Link` dari `@tanstack/react-router`.
- **Env pakai `import.meta.env.VITE_*`** — bukan `process.env.NEXT_PUBLIC_*`.
- **Strict typing** — tidak ada `any`; `unknown` harus di-narrow / di-parse via Zod.
- **No dead code** — variabel/import/param tidak terpakai di-hapus, ESLint clean.
- **QueryKey + queryFn** WAJIB lewat **`queryOptions` factory** (`auth.queries.ts`) — bukan diduplikasi di hook & loader.
- **Komponen ≤ 300 baris**, single-responsibility.

**Catatan auth-spesifik:**

- Endpoint auth ada di `/api/auth/*` (di bawah `/api`, tapi **bukan** `/api/app/[module]` seperti core feature). Auth = infra exception: service-nya pakai native `fetch` via helper `authFetch` (butuh `Authorization: Bearer` per-call & cookie refresh, tanpa `setupCSRFToken`), **bukan** axios `api` client standar `frontend-service`. Tetap reuse `ApiClientError` & envelope `{status:"success", data}` dari `@/lib/api` supaya error shape konsisten.
- **Service functional, bukan class.** Sesuai `frontend-service`: `auth.service.ts` = kumpulan fungsi terekspor (`export const login = async () => {…}`), bukan `class AuthService`. Hook import via `import * as authService from "./auth.service"`.
- **Tidak ada `setupCSRFToken`** di flow auth baru — CSRF middleware sudah dihapus di BE (lihat [`./README.md` §4.2](./README.md)). Defense untuk cookie refresh = `SameSite=Strict` + `Origin` allowlist server-side.

---

## 1. Schema BE verbatim

**Source**: `api/src/modules/auth/auth.schema.ts`.

### 1.1 `RequestRegisterSchema`

> **BREAKING CHANGE**: Field `name` **dihapus**. Sekarang ada `first_name` (wajib) dan `last_name` (opsional). FE form/DTO **wajib diupdate**.

```ts
export const RequestRegisterSchema = z.object({
    email: z.string().email().max(100),
    password: z.string().min(8).max(128)
        .regex(/[A-Z]/, "Must contain at least one uppercase letter")
        .regex(/[a-z]/, "Must contain at least one lowercase letter")
        .regex(/[0-9]/, "Must contain at least one number")
        .regex(/[^A-Za-z0-9]/, "Must contain at least one special character"),
    first_name: z.string().min(1).max(100),
    last_name: z.string().min(1).max(100).optional(),
});

export type RequestRegisterDTO = z.infer<typeof RequestRegisterSchema>;
```

| Field        | Type     | Required | Default | Constraint            | Catatan                                         |
| :----------- | :------- | :------- | :------ | :-------------------- | :---------------------------------------------- |
| `email`      | `string` | ✅       | —       | `email()`, `max(100)` | Disimpan apa adanya; unique constraint.         |
| `password`   | `string` | ✅       | —       | `min(8)`, `max(128)`  | Hashed argon2id sebelum disimpan.               |
| `first_name` | `string` | ✅       | —       | `min(1)`, `max(100)`  | Nama depan. **Wajib diisi** (breaking change).  |
| `last_name`  | `string` | ❌       | `null`  | `min(1)`, `max(100)`  | Nama belakang, disimpan `null` kalau tidak dikirim. |

### 1.2 `RequestLoginSchema`

```ts
export const RequestLoginSchema = z.object({
    email: z.string().email().max(100),
    password: z.string().min(1).max(128),
});

export type RequestLoginDTO = z.infer<typeof RequestLoginSchema>;
```

| Field      | Type     | Required | Default | Constraint            | Catatan                                                                                       |
| :--------- | :------- | :------- | :------ | :-------------------- | :-------------------------------------------------------------------------------------------- |
| `email`    | `string` | ✅       | —       | `email()`, `max(100)` | —                                                                                             |
| `password` | `string` | ✅       | —       | `min(1)`, `max(128)`  | `min(1)` sengaja longgar — wrong-creds (401) tidak boleh ke-shadow validation error (422).    |

### 1.3 `RequestRefreshSchema`

```ts
export const RequestRefreshSchema = z.object({
    refreshToken: z.string().min(1).optional(),
});

export type RequestRefreshDTO = z.infer<typeof RequestRefreshSchema>;
```

| Field          | Type     | Required | Default | Constraint  | Catatan                                                                                  |
| :------------- | :------- | :------- | :------ | :---------- | :--------------------------------------------------------------------------------------- |
| `refreshToken` | `string` | ❌       | —       | `min(1)`    | Optional di body — server fallback ke cookie. Wajib salah satu (body **atau** cookie).   |

### 1.4 Response envelope & error shape

Sukses (semua endpoint auth):

```ts
type ApiEnvelope<T> = { status: "success"; data: T; query?: unknown };
```

Error:

```ts
type ApiErrorResponse = {
    success: false;
    error: string;     // err.name — mis. "UnauthorizedError", "ValidationError"
    message: string;
    details?: unknown; // Zod issues array (kalau ValidationError)
    requestId: string;
};
```

### 1.5 Response data shapes

```ts
// 201 /api/auth/register
type RegisterResponseData = {
    account: {
        id: string;
        email: string;
        status: "PENDING" | "ACTIVE" | "SUSPENDED";
        created_at: string;
        user: { first_name: string; last_name: string | null };
    };
};

// 200 /api/auth/login  (+Set-Cookie REFRESH-TOKEN)
type LoginResponseData = {
    user: {
        id: string;
        email: string;
        status: "PENDING" | "ACTIVE" | "SUSPENDED";
        role: string;                // Role.slug
        position: { name: string; slug: string }; // master Position dari Role
        division: { name: string; slug: string }; // Division dari Role
        permissions: string[];       // Permission.key[]
        is_system: boolean;          // Role.position.is_system
        profile: { first_name: string; last_name: string | null; photo: string | null };
    };
    accessToken: string;             // "v3.local.<base64url>"
    refreshToken: string;            // "v3.local.<base64url>"
    accessTokenExpiresIn: number;    // detik
    refreshTokenExpiresIn: number;   // detik
};

// 200 /api/auth/refresh
type RefreshResponseData = {
    accessToken: string;
    refreshToken: string;
    accessTokenExpiresIn: number;
    refreshTokenExpiresIn: number;
};

// 200 /api/auth/logout
type LogoutResponseData = { ok: true };

// 200 /api/auth/me
type MeResponseData = {
    account: {
        id: string;
        email: string;
        status: "PENDING" | "ACTIVE" | "SUSPENDED";
        role: string;                // Role.slug
        position: { name: string; slug: string }; // master Position dari Role
        division: { name: string; slug: string }; // Division dari Role
        permissions: string[];       // Permission.key[]
        is_system: boolean;          // Role.position.is_system
        profile: { first_name: string; last_name: string | null; photo: string | null };
        created_at: string;
    };
};
```

---

## 2. FE schema mirror

FE re-declare schema identik dengan BE. Diff vs BE = **empty**. File: `app/src/features/auth/auth.schema.ts` (leaf-prefix naming per SOP).

```ts
// app/src/features/auth/auth.schema.ts
import { z } from "zod";

// BREAKING CHANGE: name → first_name (required) + last_name (optional)
export const RegisterSchema = z.object({
    email: z.string().email().max(100),
    password: z.string().min(8).max(128)
        .regex(/[A-Z]/, "Must contain at least one uppercase letter")
        .regex(/[a-z]/, "Must contain at least one lowercase letter")
        .regex(/[0-9]/, "Must contain at least one number")
        .regex(/[^A-Za-z0-9]/, "Must contain at least one special character"),
    first_name: z.string().min(1).max(100),
    last_name: z.string().min(1).max(100).optional(),
});

export const LoginSchema = z.object({
    email: z.string().email().max(100),
    password: z.string().min(1).max(128),
});

export const RefreshSchema = z.object({
    refreshToken: z.string().min(1).optional(),
});

export type RegisterInput = z.input<typeof RegisterSchema>;
export type LoginInput    = z.input<typeof LoginSchema>;
export type RefreshInput  = z.input<typeof RefreshSchema>;

export interface AuthProfile {
    first_name: string;
    last_name: string | null;
    photo: string | null;
}

export interface AuthUser {
    id: string;
    email: string;
    status: "PENDING" | "ACTIVE" | "SUSPENDED";
    role: string;           // Role.slug
    permissions: string[];  // Permission.key[]
    profile: AuthProfile;
}

export interface AuthTokens {
    accessToken: string;
    refreshToken: string;
    accessTokenExpiresIn: number;
    refreshTokenExpiresIn: number;
}

export interface RegisterAccount {
    id: string;
    email: string;
    status: "PENDING" | "ACTIVE" | "SUSPENDED";
    created_at: string;
    user: { first_name: string; last_name: string | null };
}

export type LoginData    = { user: AuthUser } & AuthTokens;
export type RegisterData = { account: RegisterAccount };
export type RefreshData  = AuthTokens;
export type LogoutData   = { ok: true };
export type MeData       = { account: AuthUser & { created_at: string } };
```

> **Diff vs BE: empty.** Field/enum/default identik dengan §1.

---

## 3. Routing — endpoint table

Sumber kebenaran tunggal untuk wiring service FE. Path **tanpa** prefix `/api/app` — auth langsung di `${VITE_API_URL}/api/auth/*`.

| #  | Method | Path             | Body type        | Cookie         | Response (status)             | Error utama                                                         |
| :- | :----- | :--------------- | :--------------- | :------------- | :---------------------------- | :------------------------------------------------------------------ |
| 1  | POST   | `/api/auth/register` | `RegisterInput`  | —              | `201 RegisterData`            | `422` Zod, `409` "Email already registered"                                          |
| 2  | POST   | `/api/auth/login`    | `LoginInput`     | sets cookie    | `200 LoginData`               | `422` Zod, `401` "Invalid credentials"                                               |
| 3  | POST   | `/api/auth/refresh`  | `RefreshInput?`  | reads + sets   | `200 RefreshData`             | `422` Zod, `401` reuse/unknown/expired/invalid, `403` Origin (prod) |
| 4  | POST   | `/api/auth/logout`   | `RefreshInput?`  | reads + clears | `200 LogoutData`              | (idempotent — selalu 200)                                            |
| 5  | GET    | `/api/auth/me`       | —                | —              | `200 MeData`                  | `401` "Bearer token required" / "Invalid or expired access token"   |

**Wajib FE:**
- `credentials: "include"` di **semua** request ke `/api/auth/*` (cookie ter-attach).
- Header `Authorization: Bearer <accessToken>` di `/api/auth/me` (dan endpoint protected lainnya nanti).

---

## 4. Service FE — FULL CODE (functional)

Lokasi: `app/src/features/auth/auth.service.ts`. **Fungsi terekspor** (bukan `class`) sesuai `frontend-service`. Memakai native `fetch` via helper `authFetch` (auth = infra exception: bearer per-call + cookie refresh, tanpa CSRF) — base `/api/auth`. Tetap reuse `ApiClientError` dari `@/lib/api` supaya error shape konsisten dengan modul lain.

```ts
// app/src/features/auth/auth.service.ts
import { ApiClientError, type ApiEnvelope } from "@/lib/api";
import type {
    LoginData,
    LoginInput,
    LogoutData,
    MeData,
    RefreshData,
    RefreshInput,
    RegisterData,
    RegisterInput,
} from "./auth.schema";

const AUTH_BASE = `${import.meta.env.VITE_API_URL ?? "http://localhost:3000"}/api/auth`;

interface RequestOptions extends Omit<RequestInit, "body"> {
    json?: unknown;
    accessToken?: string;
}

async function authFetch<T>(path: string, options: RequestOptions = {}): Promise<T> {
    const { json, headers, accessToken, ...init } = options;

    const res = await fetch(`${AUTH_BASE}${path}`, {
        ...init,
        credentials: init.credentials ?? "include",
        headers: {
            Accept: "application/json",
            ...(json !== undefined ? { "Content-Type": "application/json" } : {}),
            ...(accessToken ? { Authorization: `Bearer ${accessToken}` } : {}),
            ...headers,
        },
        body: json !== undefined ? JSON.stringify(json) : undefined,
    });

    const payload: unknown = res.status === 204 ? null : await res.json().catch(() => null);

    if (!res.ok) {
        const message =
            payload && typeof payload === "object" && "message" in payload
                ? String((payload as { message: unknown }).message)
                : `Auth request gagal (${res.status})`;
        throw new ApiClientError(res.status, message, payload);
    }

    if (payload && typeof payload === "object" && "data" in payload) {
        return (payload as ApiEnvelope<T>).data;
    }
    return payload as T;
}

export const register = (input: RegisterInput): Promise<RegisterData> =>
    authFetch<RegisterData>("/register", { method: "POST", json: input });

export const login = (input: LoginInput): Promise<LoginData> =>
    authFetch<LoginData>("/login", { method: "POST", json: input });

/**
 * - Tanpa argumen: server pakai cookie REFRESH-TOKEN (web SPA).
 * - Dengan refreshToken di body: mobile native / cookie disabled.
 */
export const refresh = (input?: RefreshInput): Promise<RefreshData> =>
    authFetch<RefreshData>("/refresh", { method: "POST", json: input ?? {} });

export const logout = (input?: RefreshInput): Promise<LogoutData> =>
    authFetch<LogoutData>("/logout", { method: "POST", json: input ?? {} });

export const me = (accessToken: string): Promise<MeData> =>
    authFetch<MeData>("/me", { method: "GET", accessToken });
```

---

## 5. `queryOptions` factory

Per SOP `frontend-dev-flow` Step 3: satu sumber `queryKey` + `queryFn` yang dipakai **loader** (`ensureQueryData`) dan **hook** (`useQuery`). Lokasi: `app/src/features/auth/auth.queries.ts`.

```ts
// app/src/features/auth/auth.queries.ts
import { queryOptions } from "@tanstack/react-query";
import * as authService from "./auth.service";

export const authQueries = {
    /**
     * Current authenticated user. Token suffix di-include ke queryKey supaya
     * setiap rotation otomatis kasih hit cache baru (lama otomatis di-GC).
     */
    me: (accessToken: string | null) =>
        queryOptions({
            queryKey: ["auth.me", accessToken?.slice(-12) ?? null] as const,
            queryFn: () => authService.me(accessToken!),
            enabled: !!accessToken,
            staleTime: 60_000,
            retry: false,
        }),
};
```

---

## 6. Auth store (jotai)

Lokasi: `app/src/features/auth/auth.store.ts`. Reuse pola jotai yang sudah ada di `@/shared/store.ts` (`errorAtom`, `authErrorAtom`). **Tidak simpan `refreshToken`** — itu di httpOnly cookie (web) atau secure storage (mobile native).

```ts
// app/src/features/auth/auth.store.ts
import { atom } from "jotai";
import type { AuthTokens, AuthUser } from "./auth.schema";
// AuthUser sudah include: id, email, status, role, permissions, profile

export const accessTokenAtom = atom<string | null>(null);
export const accessTokenExpiresAtAtom = atom<number | null>(null); // epoch ms
export const currentUserAtom = atom<AuthUser | null>(null);

export const isAuthenticatedAtom = atom((get) => !!get(accessTokenAtom));

/** Set lengkap setelah /api/auth/login. */
export const setSessionAtom = atom(
    null,
    (_get, set, payload: { user: AuthUser; tokens: AuthTokens }) => {
        set(currentUserAtom, payload.user);
        set(accessTokenAtom, payload.tokens.accessToken);
        set(
            accessTokenExpiresAtAtom,
            Date.now() + payload.tokens.accessTokenExpiresIn * 1000,
        );
    },
);

/** Rotate access setelah /api/auth/refresh — user tidak berubah. */
export const setTokensAtom = atom(null, (_get, set, tokens: AuthTokens) => {
    set(accessTokenAtom, tokens.accessToken);
    set(accessTokenExpiresAtAtom, Date.now() + tokens.accessTokenExpiresIn * 1000);
});

/** Clear semua state — dipanggil post-logout / 401 retry gagal. */
export const clearSessionAtom = atom(null, (_get, set) => {
    set(currentUserAtom, null);
    set(accessTokenAtom, null);
    set(accessTokenExpiresAtAtom, null);
});
```

---

## 7. Hooks — 5-split FULL CODE

Per SOP `frontend-dev-flow`: READ / WRITE / ACTION / TableState / Query-wrapper. Lokasi: `app/src/features/auth/use.auth.ts` (single file leaf-prefix, ekspor semua hook).

### 7.1 `useAuth` (READ)

```ts
// app/src/features/auth/use.auth.ts
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useAtomValue, useSetAtom } from "jotai";
import { useNavigate } from "@tanstack/react-router";
import * as authService from "./auth.service";
import { authQueries } from "./auth.queries";
import {
    accessTokenAtom,
    clearSessionAtom,
    currentUserAtom,
    isAuthenticatedAtom,
    setSessionAtom,
    setTokensAtom,
} from "./auth.store";
import type { LoginInput, RegisterInput } from "./auth.schema";

export const useAuth = () => {
    const accessToken = useAtomValue(accessTokenAtom);
    return useQuery(authQueries.me(accessToken));
};
```

### 7.2 `useAuthDetail` — N/A (auth tidak punya detail-by-id; `/me` sudah di-cover `useAuth`)

### 7.3 `useFormAuth` (WRITE) — register + login

```ts
export const useFormAuth = () => {
    const qc = useQueryClient();
    const setSession = useSetAtom(setSessionAtom);
    const navigate = useNavigate();

    const register = useMutation<RegisterData, ApiClientError, RegisterInput>({
        mutationKey: ["auth.register"],
        mutationFn: (input) => authService.register(input),
        onSuccess: () => {
            void navigate({ to: "/login" });
        },
    });

    const login = useMutation<LoginData, ApiClientError, LoginInput>({
        mutationKey: ["auth.login"],
        mutationFn: (input) => authService.login(input),
        onSuccess: (data) => {
            setSession({
                user: data.user,
                tokens: {
                    accessToken: data.accessToken,
                    refreshToken: data.refreshToken,
                    accessTokenExpiresIn: data.accessTokenExpiresIn,
                    refreshTokenExpiresIn: data.refreshTokenExpiresIn,
                },
            });
            void qc.invalidateQueries({ queryKey: ["auth.me"], type: "all" });
        },
    });

    return { register, login };
};
```

### 7.4 `useActionAuth` (ACTION) — refresh + logout

```ts
export const useActionAuth = () => {
    const qc = useQueryClient();
    const setTokens = useSetAtom(setTokensAtom);
    const clearSession = useSetAtom(clearSessionAtom);
    const navigate = useNavigate();

    const refresh = useMutation<RefreshData, ApiClientError, void>({
        mutationKey: ["auth.refresh"],
        mutationFn: () => authService.refresh(), // web SPA — cookie-based
        onSuccess: (data) => {
            setTokens(data);
            void qc.invalidateQueries({ queryKey: ["auth.me"], type: "all" });
        },
        onError: () => {
            clearSession();
            void navigate({ to: "/login" });
        },
    });

    const logout = useMutation<LogoutData, ApiClientError, void>({
        mutationKey: ["auth.logout"],
        mutationFn: () => authService.logout(),
        onSettled: () => {
            clearSession();
            qc.removeQueries({ queryKey: ["auth.me"] });
            void navigate({ to: "/login" });
        },
    });

    return { refresh, logout };
};
```

### 7.5 `useAuthTableState` — N/A

Auth tidak punya table view (list of items dengan filter+search+pagination). Skip layer ini sesuai SOP.

### 7.6 `useAuthQuery` (Query-wrapper)

Bundling state ke shape yang siap pakai komponen page. Komponen `<LoginForm/>`, `<Navbar/>`, dll konsumsi hook ini.

```ts
export const useAuthQuery = () => {
    const me = useAuth();
    const userInStore = useAtomValue(currentUserAtom);
    const isAuthenticated = useAtomValue(isAuthenticatedAtom);

    return {
        // /me response sekarang dibungkus dalam {account}, bukan {user}
        user: me.data?.account ?? userInStore ?? null,
        isAuthenticated,
        isLoading: me.isLoading,
        isError: me.isError,
        error: me.error,
    };
};
```

### 7.7 QueryKey + invalidation matrix

| Action            | mutationKey              | Invalidates / removes                              |
| :---------------- | :----------------------- | :------------------------------------------------- |
| Register          | `["auth.register"]`      | — (tidak auto-login; redirect ke `/login`)         |
| Login             | `["auth.login"]`         | `["auth.me"]` (refetch dengan token baru)          |
| Refresh           | `["auth.refresh"]`       | `["auth.me"]`                                      |
| Logout            | `["auth.logout"]`        | `removeQueries(["auth.me"])` + redirect `/login`   |

Per SOP: `invalidateQueries({ type: "all" })` post-mutasi supaya server-state stale di re-fetch.

---

## 8. Route entry (TanStack Router file-based)

Per SOP Step 5: route tipis, `loader` prefetch via `ensureQueryData`, `component` render feature component. Tidak ada business logic di route.

### 8.1 `/login` (public)

```tsx
// app/src/app/(app)/login.tsx
import { createFileRoute, redirect } from "@tanstack/react-router";
import { LoginPage } from "@/features/auth/components"; // implementasi: lihat frontend-ui-design

export const Route = createFileRoute("/(app)/login")({
    beforeLoad: ({ context }) => {
        // Kalau access token sudah ada di store (browser back), bounce ke dashboard
        const queryData = context.queryClient.getQueryData(["auth.me"]);
        if (queryData) throw redirect({ to: "/" });
    },
    component: LoginPage,
});
```

### 8.2 `/register` (public)

```tsx
// app/src/app/(app)/register.tsx
import { createFileRoute } from "@tanstack/react-router";
import { RegisterPage } from "@/features/auth/components";

export const Route = createFileRoute("/(app)/register")({
    component: RegisterPage,
});
```

### 8.3 Authed shell — `beforeLoad` guard di route group

Untuk melindungi semua route under `(app)/__shell/*` (atau group `(authenticated)` saat dibuat), pasang guard di route file group:

```tsx
// app/src/app/(app)/route.tsx (atau sub-route layout authed)
import { createFileRoute, redirect } from "@tanstack/react-router";
import { authQueries } from "@/features/auth/auth.queries";

export const Route = createFileRoute("/(app)")({
    beforeLoad: async ({ context, location }) => {
        // Coba bootstrap session dari refresh cookie kalau access kosong.
        // Detail bootstrap: lihat §10.1.
        // Kalau tidak authenticated → bounce ke /login dengan ?next=...
        const accessToken = /* ambil dari store/atom store kontekstual */;
        if (!accessToken) {
            throw redirect({
                to: "/login",
                search: { next: location.pathname },
            });
        }
        // Prefetch /me supaya komponen yang panggil useAuth langsung dapat data.
        await context.queryClient.ensureQueryData(authQueries.me(accessToken));
    },
});
```

> Jotai atom diakses via `store.get(...)` (jotai vanilla store) dari context router. Pattern: inject `jotaiStore` ke `RouterContext` di `__root.tsx`, lalu `beforeLoad` baca `store.get(accessTokenAtom)`. Implementasi detail di skill `frontend-query-hooks`.

---

## 9. End-to-end flow Mermaid

### 9.1 Register flow

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant F as RegisterPage
    participant H as useFormAuth.register
    participant S as authService.register
    participant N as useNavigate
    participant BE as POST /api/auth/register

    U->>F: submit {email, password, first_name, last_name?}
    F->>F: RegisterSchema.parse (resolver RHF)
    F->>H: mutate(input)
    H->>S: register(input)
    S->>BE: fetch POST /api/auth/register {credentials:"include"}
    alt 201
        BE-->>S: {data:{account}}
        S-->>H: RegisterData
        H->>N: navigate({to:"/login"})
    else 409 Conflict
        BE-->>S: {error,message:"Email already registered"}
        S-->>H: throw ApiClientError(409)
        H-->>F: onError → tampilkan message di form
    else 422 Validation
        BE-->>S: {error,message,details.issues[]}
        H-->>F: map issues ke field errors
    end
```

### 9.2 Login flow

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant F as LoginPage
    participant H as useFormAuth.login
    participant S as authService.login
    participant J as jotai store (setSessionAtom)
    participant QCL as QueryClient
    participant BE as POST /api/auth/login

    U->>F: submit {email,password}
    F->>H: mutate(input)
    H->>S: login(input)
    S->>BE: fetch POST /api/auth/login {credentials:"include"}
    alt 200
        BE-->>S: {data:{user:{id,email,status,role,permissions,profile}, accessToken, refreshToken, ttls}} + Set-Cookie REFRESH-TOKEN
        S-->>H: LoginData
        H->>J: setSession({user, tokens})
        H->>QCL: invalidateQueries(["auth.me"], type:"all")
        H-->>F: redirect /
    else 401
        BE-->>S: {error,message:"Invalid credentials"}
        H-->>F: onError → toast "Email atau password salah"
    end
```

### 9.3 Refresh flow (web SPA — cookie-based)

```mermaid
sequenceDiagram
    autonumber
    participant App as Component / Route loader
    participant H as useActionAuth.refresh
    participant S as authService.refresh
    participant J as jotai store (setTokensAtom)
    participant BE as POST /api/auth/refresh

    Note over App: trigger: 401 retry, atau pre-emptive saat <60s sebelum expiry
    App->>H: mutate()
    H->>S: refresh()  (no args)
    S->>BE: fetch POST /api/auth/refresh {} (cookie auto-attached)
    alt 200 rotation
        BE-->>S: {data:{accessToken,refreshToken,ttls}} + Set-Cookie (new refresh)
        S-->>H: RefreshData
        H->>J: setTokens(...)
    else 401 reuse / expired / unknown
        BE-->>S: {error,message:"Refresh token reuse detected"}
        H->>J: clearSession()
        H->>App: navigate /login
    end
```

### 9.4 Refresh flow (mobile native — body-based)

```mermaid
sequenceDiagram
    autonumber
    participant App as Mobile App
    participant Storage as SecureStorage (Keychain/Keystore)
    participant S as authService.refresh
    participant BE as POST /api/auth/refresh

    App->>Storage: read refreshToken
    Storage-->>App: token | null
    alt token exists
        App->>S: refresh({refreshToken})
        S->>BE: POST /api/auth/refresh {refreshToken}
        BE-->>S: {data:{accessToken,refreshToken,ttls}}
        S-->>App: RefreshData
        App->>Storage: write new refreshToken (rotate)
    else missing
        App->>App: navigate /login
    end
```

### 9.5 Logout flow

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant Btn as LogoutButton
    participant H as useActionAuth.logout
    participant S as authService.logout
    participant J as jotai store (clearSessionAtom)
    participant QCL as QueryClient
    participant BE as POST /api/auth/logout

    U->>Btn: click logout
    Btn->>H: mutate()
    H->>S: logout()
    S->>BE: fetch POST /api/auth/logout {} (cookie auto-attached)
    BE-->>S: {data:{ok:true}} + clear cookie
    H->>J: clearSession()
    H->>QCL: removeQueries(["auth.me"])
    H-->>Btn: navigate /login
```

### 9.6 Authed route bootstrap (page reload)

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant R as Route.beforeLoad
    participant J as jotai store
    participant H as authService.refresh
    participant QCL as QueryClient
    participant BE as POST /api/auth/refresh

    Note over U: User reload /dashboard (access token in-memory hilang)
    U->>R: navigate /dashboard
    R->>J: get(accessTokenAtom)
    J-->>R: null
    R->>H: refresh()  (pakai cookie)
    alt cookie valid
        H->>BE: POST /api/auth/refresh
        BE-->>H: {data:{accessToken,...}}
        H->>J: setTokens(...)
        R->>QCL: ensureQueryData(authQueries.me(token))
        R-->>U: render /dashboard
    else cookie missing/expired
        H-->>R: throw 401
        R-->>U: redirect /login?next=/dashboard
    end
```

---

## 10. Edge cases & per-scope quirks

### 10.1 Bootstrap session saat reload

Access token in-memory → hilang saat tab di-reload. Refresh cookie tetap. Pola:

- Di route group authed `__root` atau `(app)/route.tsx`, `beforeLoad` cek `accessTokenAtom`. Kalau null → panggil `authService.refresh()` sekali; sukses → set atom + lanjut. Gagal → redirect `/login`.
- Lihat Mermaid §9.6.

### 10.2 401 mid-flight (access expired di tengah session)

Karena pakai native `fetch` (bukan axios interceptor), pola refresh-on-401 dilakukan di **`onError` queryClient default** atau di setiap `useMutation`. Sketch global handler:

```ts
// app/src/lib/query.ts (atau queryClientFactory)
queryClient.setDefaultOptions({
    queries: {
        retry: (failureCount, error) => {
            if (error instanceof ApiClientError && error.status === 401) {
                // Trigger refresh once; lihat dedup lock di §10.3
                return failureCount < 1;
            }
            return false;
        },
    },
});
```

Untuk mutasi yang gagal 401, panggil `useActionAuth().refresh.mutateAsync()` di `onError` lalu retry — biasanya cukup di-handle level page.

### 10.3 Dedup refresh

10 query parallel yang 401 cuma trigger satu refresh. Pola modul-level:

```ts
// app/src/features/auth/auth.refresh-lock.ts
let inFlight: Promise<RefreshData> | null = null;
export const dedupRefresh = (run: () => Promise<RefreshData>) => {
    if (!inFlight) {
        inFlight = run().finally(() => {
            inFlight = null;
        });
    }
    return inFlight;
};
```

Bungkus `authService.refresh()` di tempat dipanggil agar parallel callers share promise yang sama.

### 10.4 Refresh reuse detection (token theft)

Status 401 dengan `message: "Refresh token reuse detected"`. **Bukan** "session expired biasa". UX:

- Force logout (clear atom + remove `["auth.me"]`).
- Toast spesifik: "Sesi diakhiri karena terdeteksi anomali keamanan. Silakan login ulang."
- (Opsional) kirim event telemetry → backend monitoring.

### 10.5 Two tabs

Access token per-tab (in-memory). Refresh cookie shared (same origin). Tab kedua yang baru di-open:

- `beforeLoad` di authed root trigger bootstrap refresh (§10.1) → auto-login.
- Tab pertama logout → cookie invalid → tab kedua hit endpoint protected → 401 → refresh gagal → clear + redirect `/login`.

### 10.6 Origin mismatch di production

`/api/auth/refresh` di production menolak request tanpa `Origin` di allowlist (`CORS_ORIGINS` server). Browser kirim `Origin` otomatis. Pastikan domain deployment masuk env BE `CORS_ORIGINS`.

### 10.7 Cookie cross-port di dev (Vite 5173 ↔ API 3000)

`SameSite=Strict` + `credentials:"include"` di Chrome bisa menolak cookie saat origin frontend dan backend beda port di localhost. Workaround:

- **Best**: Vite proxy di `vite.config.ts`:
    ```ts
    server: { proxy: { "/auth": "http://localhost:3000" } }
    ```
    Set `VITE_API_URL=""` saat dev → fetch hit same-origin.
- **Alt** (jangan untuk prod): `SameSite=Lax` sementara di BE controller cookie opts.

### 10.8 Mobile native: no cookie jar

Mobile pakai body-based refresh (§9.4). Simpan `refreshToken` di OS secure storage (Keychain/Keystore). FE schema sudah expose `refreshToken` di body — ekspos juga via `authService.refresh({refreshToken})`.

### 10.9 Redirect after login (open-redirect guard)

`/login?next=/dashboard` setelah submit sukses → redirect ke `next`. **Validate path lokal** sebelum navigate (`startsWith("/")` + bukan `//` atau scheme) untuk hindari open-redirect attack.

```ts
const next = searchParams.next;
const safeNext = next && next.startsWith("/") && !next.startsWith("//") ? next : "/";
void navigate({ to: safeNext });
```

### 10.10 Logout idempotency

`POST /api/auth/logout` selalu return 200 walaupun token invalid/missing. FE bisa panggil tanpa pre-check.

### 10.11 Token length

Token v3.local biasanya 200-500 char. Cookie max-size browser ~4KB → satu refresh token aman. Tidak truncate di storage.

### 10.12 Field naming

Server pakai `accessToken`/`refreshToken` (camelCase). FE schema mirror identik. Tidak ada snake_case.

---

## 11. Pre-commit checklist (untuk FE engineer saat implement modul ini)

Mengikuti `frontend-dev-flow` §"Checklist Sebelum Commit", subset yang relevan untuk auth:

- [ ] **Feature path mirror BE** — `features/auth/` ↔ `api/src/modules/auth/`; route di `app/src/app/(app)/{login,register}.tsx`.
- [ ] **Schema sinkron BE** — field/constraint/default persis sama dengan `api/src/modules/auth/auth.schema.ts` (lihat §1 & §2 doc ini). **Register**: gunakan `first_name` (required) + `last_name` (optional) — bukan `name`.
- [ ] **File naming leaf-prefix** — `auth.schema.ts`, `auth.service.ts`, `auth.queries.ts`, `use.auth.ts`, `auth.store.ts`.
- [ ] **`queryOptions` factory** — `authQueries.me(token)` satu sumber `queryKey`+`queryFn`; loader (`ensureQueryData`) & hook (`useQuery`) konsumsi yang sama.
- [ ] **Hook split lengkap** — `useAuth` (READ), `useFormAuth` (WRITE), `useActionAuth` (ACTION), `useAuthQuery` (wrapper). `useAuthDetail` & `useAuthTableState` ditandai `N/A` eksplisit.
- [ ] **State pakai jotai** — atom di `auth.store.ts`. Tidak persist `refreshToken` di FE.
- [ ] **Service**: setiap method `try/catch` + `throw ApiClientError`. `credentials:"include"` default.
- [ ] **Navigasi pakai `@tanstack/react-router`** — `useNavigate`, `<Link>`, `redirect()` di `beforeLoad`. Bukan `next/navigation`.
- [ ] **Env**: `import.meta.env.VITE_API_URL`. Bukan `process.env.NEXT_PUBLIC_*`.
- [ ] **No `"use client"`, no Suspense wrapper di route** — pakai `pendingComponent`/`errorComponent` di TanStack Router.
- [ ] **Strict typing** — tidak ada `any`. Generic `useMutation<TData, ApiClientError, TInput>` eksplisit.
- [ ] **DRY** — `queryKey` + `queryFn` tidak diduplikasi (lewat factory).
- [ ] **No dead code** — ESLint clean.
- [ ] **Komponen ≤ 300 baris** — split kalau lebih (lihat `component-refactoring`).
- [ ] **`bun run test` lulus** — Vitest 4 + RTL untuk schema/service/hook (`frontend-testing`).
- [ ] **Self code-review** (`frontend-code-review`).

---

## 12. Cross-link

- **BE scope doc**: [`./README.md`](./README.md)
- **BE source**:
    - Schema: `api/src/modules/auth/auth.schema.ts`
    - Service: `api/src/modules/auth/auth.service.ts`
    - Controller: `api/src/modules/auth/auth.controller.ts`
    - Route: `api/src/modules/auth/auth.route.ts`
    - PASETO wrapper: `api/src/lib/paseto.ts`
- **FE existing utilities** (di-reuse):
    - `app/src/lib/api.ts` — `ApiClientError`, `ApiEnvelope<T>`.
    - `app/src/shared/store.ts` — pola jotai atoms (`errorAtom`, `authErrorAtom`).
    - `app/src/shared/hooks.ts` — `useDebounce`, `useQueryParams`.
- **Konvensi proyek**:
    - [`.claude/skills/frontend-dev-flow/SKILL.md`](../../.claude/skills/frontend-dev-flow/SKILL.md) — SOP canonical (orchestrator).
    - `frontend-schema-dto` / `frontend-service` / `frontend-query-hooks` skill — data layer (schema, service functional, queryOptions, hooks).
    - `frontend-ui-design` skill — Step 6-9 (komponen List/Form/Dialog/Columns; **doc ini tidak cover komponen**).
    - `frontend-testing` skill — Vitest 4 + RTL pattern.
    - `frontend-code-review` skill — review checklist.
    - `module-documentation` skill — generator dokumen ini.
- **Konvensi global (BE)**: [`../../api/docs/AUTH.md`](../../api/docs/AUTH.md), [`ERROR_HANDLING.md`](../../api/docs/ERROR_HANDLING.md), [`CONVENTIONS.md`](../../api/docs/CONVENTIONS.md), [`DATABASE.md`](../../api/docs/DATABASE.md).
- Postman collection: belum ada untuk HRIS. Buat saat dibutuhkan.
- **External**:
    - [TanStack Query — Mutations](https://tanstack.com/query/v5/docs/framework/react/guides/mutations)
    - [TanStack Router — File-based routing](https://tanstack.com/router/v1/docs/framework/react/guide/file-based-routing)
    - [jotai — Atoms](https://jotai.org/docs/core/atom)
    - [React Hook Form + Zod resolver](https://react-hook-form.com/get-started#SchemaValidation)
    - [OWASP — JWT Cheat Sheet (Refresh Token Rotation)](https://cheatsheetseries.owasp.org/cheatsheets/JSON_Web_Token_for_Java_Cheat_Sheet.html#refresh-tokens)
