// app/src/features/auth/auth.service.ts
import { ApiClientError, apiFetch, type ApiEnvelope } from "@/lib/api";
import { loginFn, logoutFn, shellSessionFn } from "./auth.functions";
import type { ResponseActAsSessionEndDTO } from "@hris/shared/me/act-as/act-as.schema";
import { backendOrigin, forwardedCookieHeader } from "@/lib/ssr";
import type { ResponseAuthMeDTO } from "@hris/shared/auth/auth.schema";
import type {
  ResponseLoginDTO,
  RequestLoginDTO,
  ResponseLogoutDTO,
  ResponseRefreshDTO,
  RequestRefreshDTO,
} from "./auth.schema";

// Client (dev): VITE_API_URL="" → same-origin "/api/auth" via Vite proxy.
// Server: absolute backend origin (proxy is browser-only). Resolved per-call.
const authBase = () => `${backendOrigin()}/api/auth`;

interface RequestOptions extends Omit<RequestInit, "body"> {
  json?: unknown;
  accessToken?: string;
}

async function authFetch<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { json, headers, accessToken, ...init } = options;
  const cookie = forwardedCookieHeader();

  const res = await fetch(`${authBase()}${path}`, {
    ...init,
    credentials: init.credentials ?? "include",
    headers: {
      Accept: "application/json",
      ...(json !== undefined ? { "Content-Type": "application/json" } : {}),
      ...(accessToken ? { Authorization: `Bearer ${accessToken}` } : {}),
      ...(cookie ? { Cookie: cookie } : {}),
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

/**
 * Sign-in through the BFF (ADR 0033 §7). The answer holds the user and no token: the tokens stay in Redis, and the
 * only thing the browser receives is the session cookie. A refused login throws `ApiClientError` for the form.
 */
export async function login(input: RequestLoginDTO): Promise<ResponseLoginDTO> {
  const result = await loginFn({ data: input });
  if (!result.ok) throw new ApiClientError(result.status, result.message);
  return { user: result.user };
}

/** The BFF revokes the refresh family, deletes the session, and clears the cookie (ADR 0033 §7). */
export async function logout(): Promise<ResponseLogoutDTO> {
  await logoutFn();
  return { ok: true };
}

/**
 * The account of the session cookie. Throws `ApiClientError` 401 when there is none: "Unauthorized" for a missing or
 * ended session, "Invalid credentials" for an account that is no longer active (see `isInactiveSessionError`).
 */
export async function me(): Promise<ResponseAuthMeDTO> {
  const result = await shellSessionFn();
  if (result.status === "user") return result.me;
  throw new ApiClientError(401, result.status === "inactive" ? "Invalid credentials" : "Unauthorized");
}

// ── Legacy until T20 (act-as and `apiFetch` move to server functions): they send a token from the browser. ──

/** Web SPA: no args → server uses REFRESH-TOKEN cookie. Mobile: pass refreshToken. */
export const refresh = (input?: RequestRefreshDTO): Promise<ResponseRefreshDTO> =>
  authFetch<ResponseRefreshDTO>("/refresh", { method: "POST", json: input ?? {} });

/** `/me` of an act-as session: the act-as token is the explicit Bearer. T20 replaces it. */
export const meWithActAsToken = (actAsToken: string): Promise<ResponseAuthMeDTO> =>
  authFetch<ResponseAuthMeDTO>("/me", { method: "GET", accessToken: actAsToken });

/**
 * Ends the act-as session of `actAsToken` (its `sid` only; the server accepts an expired token). The token is the
 * explicit Authorization header, so `apiFetch` never refreshes or retries this call. Used by the auth bridge on a 401.
 */
export const endActAsSession = (actAsToken: string): Promise<ResponseActAsSessionEndDTO> =>
  apiFetch<ResponseActAsSessionEndDTO>("/me/act-as/session", {
    method: "DELETE",
    headers: { Authorization: `Bearer ${actAsToken}` },
  });
