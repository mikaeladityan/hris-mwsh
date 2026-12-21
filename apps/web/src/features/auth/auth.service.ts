// app/src/features/auth/auth.service.ts
import { ApiClientError, apiFetch, type ApiEnvelope } from "@/lib/api";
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

export const login = (input: RequestLoginDTO): Promise<ResponseLoginDTO> =>
  authFetch<ResponseLoginDTO>("/login", { method: "POST", json: input });

/** Web SPA: no args → server uses REFRESH-TOKEN cookie. Mobile: pass refreshToken. */
export const refresh = (input?: RequestRefreshDTO): Promise<ResponseRefreshDTO> =>
  authFetch<ResponseRefreshDTO>("/refresh", { method: "POST", json: input ?? {} });

export const logout = (input?: RequestRefreshDTO): Promise<ResponseLogoutDTO> =>
  authFetch<ResponseLogoutDTO>("/logout", { method: "POST", json: input ?? {} });

export const me = (accessToken: string): Promise<ResponseAuthMeDTO> =>
  authFetch<ResponseAuthMeDTO>("/me", { method: "GET", accessToken });

/**
 * Ends the act-as session of `actAsToken` (its `sid` only; the server accepts an expired token). The token is the
 * explicit Authorization header, so `apiFetch` never refreshes or retries this call. Used by the auth bridge on a 401.
 */
export const endActAsSession = (actAsToken: string): Promise<ResponseActAsSessionEndDTO> =>
  apiFetch<ResponseActAsSessionEndDTO>("/me/act-as/session", {
    method: "DELETE",
    headers: { Authorization: `Bearer ${actAsToken}` },
  });
