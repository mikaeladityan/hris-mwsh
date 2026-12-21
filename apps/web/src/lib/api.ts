/**
 * API client untuk backend Hono (api/), endpoint core feature di `/api/app/*`.
 *
 * Auth = PASETO v3.local Bearer (TANPA CSRF). Access token diinjeksi via
 * `authBridge` (didaftarkan oleh fitur auth saat startup) supaya file ini
 * tetap bebas dependensi ke `features/`. Pada 401, client mencoba refresh
 * sekali lalu retry; gagal → `onAuthFail` (clear session) + throw.
 *
 * Sukses dibungkus `{ status:"success", data }` (ApiResponse.sendSuccess) dan
 * di-unwrap di sini. Error non-2xx → ApiClientError (cek `res.ok`, jangan
 * andalkan discriminator — lihat api/docs/ERROR_HANDLING.md §1).
 */

import { backendOrigin, forwardedCookieHeader } from './ssr'

const API_PREFIX = import.meta.env.VITE_API_PREFIX ?? '/api/app'

/** Base URL lengkap, di-resolve per-call: absolut di server, relatif ("/api/app") di dev proxy client. */
function apiBase(): string {
  return `${backendOrigin()}${API_PREFIX}`
}

/** Envelope sukses standar backend. */
export interface ApiEnvelope<T> {
  status: 'success'
  data: T
  query?: unknown
}

export class ApiClientError extends Error {
  constructor(
    public readonly status: number,
    message: string,
    public readonly body?: unknown,
  ) {
    super(message)
    this.name = 'ApiClientError'
  }
}

export type ApiOutcomeUnknownReason = 'network' | 'unreadable' | 'identity'

/** An opted-in mutation cannot tell whether the server committed its command. */
export class ApiOutcomeUnknownError extends Error {
  constructor(
    public readonly reason: ApiOutcomeUnknownReason,
    cause: unknown,
  ) {
    super('Mutation outcome is unknown', { cause })
    this.name = 'ApiOutcomeUnknownError'
  }
}

/** Read the `code` field of an API error body (`{ success: false, code, message }`). */
export function apiErrorCode(error: unknown): string | undefined {
  if (!(error instanceof ApiClientError)) return undefined
  const body = error.body
  if (typeof body !== 'object' || body === null || !('code' in body)) return undefined
  return typeof body.code === 'string' ? body.code : undefined
}

/**
 * Jembatan ke fitur auth. Didaftarkan sekali via `setAuthBridge` di startup.
 * `lib/api` TIDAK meng-import `features/auth` — dependensi diinjeksi (approach A).
 */
export interface AuthBridge {
  getToken: () => string | null
  refresh: () => Promise<void>
  onAuthFail: () => void
  /** Backend `requireActive` rejected a non-ACTIVE account (403). Clear session + redirect. */
  onAccountInactive: () => void
  /**
   * True while the token from `getToken` is an act-as token. That token is never refreshed and a
   * 401 is never retried, so a write never repeats under the actor's own identity (DESIGN r1 F1).
   */
  isActAs?: () => boolean
  /** A 401 reached an act-as token: the session is over. End it in the web app. */
  onActAsEnded?: (token: string | null) => void
  /** A 403 `ACT_AS_BLOCKED` (BR7, BR8): show the notice. The session stays. */
  onActAsBlocked?: () => void
  /**
   * Captures the session that sends a request and returns a check that tells whether it still is the live session
   * (a sign-out, a new login, or an act-as start or end moves it). Every bearer request is checked with it after each
   * await, so an answer for a session that is gone is dropped as a 401 instead of being delivered, retried as another
   * account, or used to end the live session.
   */
  captureSession?: () => () => boolean
}

/** Shown for a 403 `ACT_AS_BLOCKED`; it replaces the backend message so every error toast reads the same. */
export const ACT_AS_BLOCKED_MESSAGE = 'Aksi ini tidak tersedia saat act-as'


let authBridge: AuthBridge | null = null
export function setAuthBridge(bridge: AuthBridge): void {
  authBridge = bridge
}

/**
 * Pesan persis dari middleware `requireActive` BE saat account non-ACTIVE (403).
 * Dipakai untuk membedakan dari 403 `requirePerm` ("Permission required: …") yang
 * TIDAK boleh memicu logout. Kedua error sama-sama code "FORBIDDEN", jadi message
 * adalah satu-satunya diskriminator.
 */
const ACCOUNT_INACTIVE_MESSAGE = 'Account is not active'

/** Picu handler inactive bila respons 403 berasal dari `requireActive`. */
function handleInactive(status: number, message: string): void {
  if (status === 403 && message === ACCOUNT_INACTIVE_MESSAGE) {
    authBridge?.onAccountInactive()
  }
}

function isActAsBlocked(status: number, payload: unknown): boolean {
  return (
    status === 403 &&
    typeof payload === 'object' &&
    payload !== null &&
    'code' in payload &&
    payload.code === 'ACT_AS_BLOCKED'
  )
}

/** Build the error of a non-2xx response and run the global handlers (inactive account, act-as blocked). */
function buildApiError(status: number, payload: unknown): ApiClientError {
  let message =
    payload && typeof payload === 'object' && 'message' in payload
      ? String((payload as { message: unknown }).message)
      : `Request gagal (${status})`
  handleInactive(status, message)
  if (isActAsBlocked(status, payload)) {
    message = ACT_AS_BLOCKED_MESSAGE
    authBridge?.onActAsBlocked?.()
  }
  return new ApiClientError(status, message, payload)
}

export interface RequestOptions extends Omit<RequestInit, 'body'> {
  /** Body JSON; di-stringify otomatis. Lewati untuk GET/DELETE. */
  json?: unknown
  /** Body FormData; untuk upload file. Jangan gunakan bersama `json`. */
  formData?: FormData
  /** Query params; nilai null/undefined diabaikan. */
  searchParams?: Record<string, string | number | boolean | null | undefined>
  /**
   * Opt-in identity guard. Return false once the identity that asked for this request is gone (the account changed or
   * an act-as session started or ended). A request that gets a 401 then neither refreshes, nor replays with the new
   * token, nor touches the session: it fails with a 401 `ApiClientError`. Callers that omit it keep the standard flow.
   */
  isCurrent?: () => boolean
  /** Convert a lost mutation answer into `ApiOutcomeUnknownError`. */
  throwOnUnknownOutcome?: boolean
}

export const STALE_IDENTITY_MESSAGE = 'Identitas sesi berubah. Muat ulang halaman.'

/**
 * Thrown by the auth bridge when the session of a request ended while its refresh waited or ran. The request fails with a
 * 401 and does not replay or end the session: it belongs to a session that is gone, and the current one is untouched.
 */
export class StaleSessionError extends Error {
  constructor() {
    super(STALE_IDENTITY_MESSAGE)
    this.name = 'StaleSessionError'
  }
}

function buildUrl(path: string, searchParams?: RequestOptions['searchParams']): string {
  const base = apiBase()
  const url = new URL(`${base}${path.startsWith('/') ? path : `/${path}`}`, 'http://_')
  if (searchParams) {
    for (const [key, value] of Object.entries(searchParams)) {
      if (value !== null && value !== undefined) url.searchParams.set(key, String(value))
    }
  }
  // base bisa relatif ("/api/app") di dev proxy client → kembalikan path+query relatif.
  return base.startsWith('http') ? url.toString() : `${url.pathname}${url.search}`
}

function doFetch(
  url: string,
  options: RequestOptions,
  token: string | null,
  cookie: string | null,
): Promise<Response> {
  const {
    json,
    formData,
    searchParams: _ignored,
    isCurrent: _guard,
    throwOnUnknownOutcome: _outcomeGuard,
    headers,
    ...init
  } = options

  // The caller's headers may be a plain object, a Headers, or an array of pairs; keys are case-insensitive.
  const explicitAuthorization = new Headers(headers).get('authorization')
  const callerHeaders: Record<string, string> =
    !headers || Array.isArray(headers) || headers instanceof Headers
      ? Object.fromEntries(new Headers(headers).entries())
      : (headers as Record<string, string>)
  const fetchHeaders: Record<string, string> = {
    Accept: 'application/json',
    ...(token ? { Authorization: `Bearer ${token}` } : {}),
    ...(cookie ? { Cookie: cookie } : {}),
    ...callerHeaders,
  }
  if (explicitAuthorization !== null) {
    // The explicit header is the one sent: drop every case variant, then set the canonical key once.
    for (const key of Object.keys(fetchHeaders)) {
      if (key.toLowerCase() === 'authorization') delete fetchHeaders[key]
    }
    fetchHeaders.Authorization = explicitAuthorization
  }

  if (json !== undefined) {
    fetchHeaders['Content-Type'] = 'application/json'
  }
  // Note: Jika pakai FormData, browser otomatis set Content-Type + boundary.
  // JANGAN set Content-Type manual untuk FormData.

  return fetch(url, {
    ...init,
    credentials: init.credentials ?? 'include',
    headers: fetchHeaders,
    body: json !== undefined ? JSON.stringify(json) : (formData ?? undefined),
  })
}

/**
 * Request bertipe ke backend. Mengembalikan field `data` dari envelope.
 *
 * @example
 * const products = await apiFetch<ProductDTO[]>('/products', { searchParams: { page: 1 } })
 */
function hasAuthorizationHeader(headers: RequestInit['headers']): boolean {
  return new Headers(headers).has('authorization')
}

/** The answer and the check that its session is still the live one. The body read must be checked again before use. */
type AuthedResponse = { res: Response; assertCurrent: () => void }

async function requestWithAuth(path: string, options: RequestOptions): Promise<AuthedResponse> {
  const url = buildUrl(path, options.searchParams)
  const cookie = forwardedCookieHeader()

  // A caller-supplied Authorization header (the end call of an act-as session) is used as is: no refresh, no retry.
  const explicitAuth = hasAuthorizationHeader(options.headers)
  // Decide before sending: the token of this request is the one in use now, even if the session ends mid-flight.
  const usedActAsToken = !explicitAuth && (authBridge?.isActAs?.() ?? false)
  const sentToken = authBridge?.getToken() ?? null
  // The session that sends this request (a request with an explicit Authorization header carries its own token).
  const sessionCurrent = explicitAuth ? () => true : (authBridge?.captureSession?.() ?? (() => true))
  let requestSent = false
  // An answer for an identity that is already gone, a success as well as a failure, must not be delivered, retried as
  // another account, or used to refresh or end the current session.
  // A request that itself ends its session (a 401 on an act-as token, or a failed refresh) moves the session on purpose: its
  // own answer is still delivered, so the checks stop once it has done that.
  let endedSession = false
  const assertCurrent = () => {
    if (endedSession) return
    if ((options.isCurrent && !options.isCurrent()) || !sessionCurrent()) {
      const cause = new ApiClientError(401, STALE_IDENTITY_MESSAGE)
      if (options.throwOnUnknownOutcome && requestSent) throw new ApiOutcomeUnknownError('identity', cause)
      throw cause
    }
  }
  const send = async (token: string | null): Promise<Response> => {
    requestSent = true
    try {
      return await doFetch(url, options, token, cookie)
    } catch (cause) {
      if (options.throwOnUnknownOutcome) throw new ApiOutcomeUnknownError('network', cause)
      throw cause
    }
  }

  let res = await send(sentToken)
  assertCurrent()

  // Act-as token: tidak ada refresh, tidak ada retry. 401 mengakhiri sesi act-as; error asli dilempar caller.
  if (res.status === 401 && usedActAsToken) {
    // The token identity lets the bridge ignore a late 401 of a session that already ended.
    authBridge?.onActAsEnded?.(sentToken)
    endedSession = true
    return { res, assertCurrent }
  }

  if (res.status === 401 && explicitAuth) return { res, assertCurrent }

  // 401 → refresh sekali → retry sekali. Gagal total → onAuthFail.
  if (res.status === 401 && authBridge) {
    let refreshed = false
    try {
      await authBridge.refresh()
      refreshed = true
    } catch (err) {
      // Refresh endpoint di-rate-limit (429) ≠ sesi invalid — jangan logout,
      // biarkan caller lihat 429 asli supaya bisa retry/backoff.
      if (err instanceof ApiClientError && err.status === 429) throw err
      // The request's session ended meanwhile: fail it without touching the current session (no replay, no onAuthFail).
      if (err instanceof StaleSessionError) {
        const staleIdentityError = new ApiClientError(401, STALE_IDENTITY_MESSAGE)
        if (options.throwOnUnknownOutcome && requestSent) {
          throw new ApiOutcomeUnknownError('identity', staleIdentityError)
        }
        throw staleIdentityError
      }
      // refresh gagal beneran (401/lainnya) — ditangani di pengecekan status di bawah
    }
    // The identity may change while the refresh runs: the replay would carry the new session's token.
    assertCurrent()
    if (refreshed) {
      res = await send(authBridge.getToken())
      assertCurrent()
    }
    if (res.status === 401) {
      authBridge.onAuthFail()
      endedSession = true
    }
  }

  return { res, assertCurrent }
}

export async function apiFetch<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { res, assertCurrent } = await requestWithAuth(path, options)

  let payload: unknown = null
  if (res.status !== 204) {
    try {
      payload = await res.json()
    } catch (cause) {
      if (options.throwOnUnknownOutcome && res.ok) throw new ApiOutcomeUnknownError('unreadable', cause)
    }
  }
  // The body read is an await too: the session may have been replaced meanwhile. Check before the error handlers (the
  // inactive-account and act-as-blocked side effects) and before data is returned.
  assertCurrent()

  if (!res.ok) throw buildApiError(res.status, payload)

  if (payload && typeof payload === 'object' && 'data' in payload) {
    return (payload as ApiEnvelope<T>).data
  }
  return payload as T
}

/**
 * Varian apiFetch untuk respons non-JSON (mis. export CSV/Excel). Memakai
 * pipeline auth yang sama (Bearer + refresh 401 + cookie), tapi mengembalikan
 * Blob mentah alih-alih meng-unwrap envelope. Error backend dikembalikan
 * sebagai JSON, jadi tetap di-parse jadi ApiClientError saat non-2xx.
 */
export async function apiFetchBlob(path: string, options: RequestOptions = {}): Promise<Blob> {
  const { res, assertCurrent } = await requestWithAuth(path, options)

  if (!res.ok) {
    const payload: unknown = await res.json().catch(() => null)
    assertCurrent()
    throw buildApiError(res.status, payload)
  }

  const blob = await res.blob()
  assertCurrent()
  return blob
}
