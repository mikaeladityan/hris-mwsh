// The only way the BFF calls the Go API (ADR 0033 §1, §8). Server-only: the filename `.server.ts` keeps it out of the
// browser bundle. The caller names a key of `paths` in `@hris/contract`; a string built from user input never selects
// the target (BR6, X3, AC7).
import { isIP } from "node:net";
import type { paths } from "@hris/contract/api.gen";
import { ApiClientError } from "@/lib/api-error";
import { apiPathAllows, isApiPath, type ApiPath, type HttpMethod } from "@/lib/api-paths";

/** Header names are not fixed by the contract; the Go `BFFCredential` and client-IP middleware read exactly these. */
export const BFF_SECRET_HEADER = "X-BFF-Secret";
export const BFF_CLIENT_IP_HEADER = "X-Client-IP";

const REQUEST_TIMEOUT_MS = 30_000;
const PARAM_PATTERN = /\{([A-Za-z0-9_]+)\}/g;

export class ApiPathError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "ApiPathError";
  }
}

export type MethodsOf<P extends ApiPath> = {
  [M in HttpMethod]: [NonNullable<paths[P][M]>] extends [never] ? never : M;
}[HttpMethod];

type Operation<P extends ApiPath, M extends MethodsOf<P>> = NonNullable<paths[P][M]>;

export type SuccessData<P extends ApiPath, M extends MethodsOf<P>> = SuccessOf<Operation<P, M>>;

type JsonBodyOf<O> = O extends { requestBody?: { content: { "application/json": infer B } } } ? B : never;
type QueryOf<O> = O extends { parameters: { query?: infer Q } } ? Q : never;
type PathParamsOf<O> = O extends { parameters: { path?: infer R } } ? R : never;
type SuccessOf<O> = O extends { responses: infer R }
  ? { [S in keyof R & (200 | 201)]: R[S] extends { content: { "application/json": { data: infer D } } } ? D : never }[keyof R & (200 | 201)]
  : never;

export type CallOptions<P extends ApiPath, M extends MethodsOf<P>> = {
  /** Access token of the session. Omit for a public call (login). */
  accessToken?: string;
  clientIp: string;
  params?: PathParamsOf<Operation<P, M>> extends never ? never : PathParamsOf<Operation<P, M>>;
  query?: QueryOf<Operation<P, M>> extends never ? never : QueryOf<Operation<P, M>>;
  body?: JsonBodyOf<Operation<P, M>>;
  /** A multipart body (a file upload). The wrapper sets no `Content-Type`: `fetch` adds the boundary. Not with `body`. */
  formData?: FormData;
};

export type ApiClientDeps = {
  /** Origin of the Go API, without a trailing slash. */
  apiUrl: string;
  bffSecret: string;
  /** Defaults to the global `fetch`. A test passes a fake. */
  fetch?: (input: string, init?: RequestInit) => Promise<Response>;
};

function fillPath(template: string, params: Record<string, unknown> = {}): string {
  return template.replace(PARAM_PATTERN, (_match, name: string) => {
    const raw = params[name];
    const value = typeof raw === "string" || typeof raw === "number" ? String(raw) : "";
    if (value === "" || value === "." || value === "..") throw new ApiPathError(`Invalid path param ${name}`);
    return encodeURIComponent(value);
  });
}

function toQueryString(query: Record<string, unknown> | undefined): string {
  if (!query) return "";
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === null) continue;
    for (const item of Array.isArray(value) ? value : [value]) search.append(key, String(item));
  }
  const text = search.toString();
  return text ? `?${text}` : "";
}

const errorMessage = (payload: unknown, status: number): string =>
  payload && typeof payload === "object" && "message" in payload && typeof payload.message === "string"
    ? payload.message
    : `API request failed (${status})`;

export function createApiClient(deps: ApiClientDeps) {
  const doFetch = deps.fetch ?? fetch;
  const apiOrigin = new URL(deps.apiUrl).origin;

  return {
    /**
     * Call one operation of the contract. Throws `ApiPathError` before any network I/O when the path is not a key of
     * `paths`, the method is not defined for it, a param is unsafe, or the final URL leaves the API origin.
     * Throws `ApiClientError` for a non-2xx answer. Returns `data` of the success envelope.
     */
    async call<P extends ApiPath, M extends MethodsOf<P>>(
      path: P,
      method: M,
      options: CallOptions<P, M>,
    ): Promise<SuccessOf<Operation<P, M>>> {
      if (typeof path !== "string" || !isApiPath(path)) throw new ApiPathError("Path is not in the API contract");
      if (!apiPathAllows(path, method)) throw new ApiPathError("Method is not defined for this path");

      const url = new URL(
        `${fillPath(path, options.params as Record<string, unknown> | undefined)}${toQueryString(options.query as Record<string, unknown> | undefined)}`,
        apiOrigin,
      );
      if (url.origin !== apiOrigin) throw new ApiPathError("URL leaves the API origin");

      const hasBody = options.body !== undefined;
      const headers = new Headers({
        Accept: "application/json",
        [BFF_SECRET_HEADER]: deps.bffSecret,
      });
      // Only a valid IP goes to the API (BR7): the API then never reads a spoofed or broken value.
      if (isIP(options.clientIp) !== 0) headers.set(BFF_CLIENT_IP_HEADER, options.clientIp);
      if (options.accessToken) headers.set("Authorization", `Bearer ${options.accessToken}`);
      if (hasBody) headers.set("Content-Type", "application/json");

      const response = await doFetch(url.toString(), {
        method: method.toUpperCase(),
        headers,
        body: hasBody ? JSON.stringify(options.body) : options.formData,
        redirect: "error",
        signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
      });

      const payload: unknown = response.status === 204 ? null : await response.json().catch(() => null);
      if (!response.ok) throw new ApiClientError(response.status, errorMessage(payload, response.status), payload);
      const data = payload && typeof payload === "object" && "data" in payload ? payload.data : payload;
      return data as SuccessOf<Operation<P, M>>;
    },

    // ── Raw response (T25: the CSV downloads of the employee import) ──
    // Same allowlist, same origin check, same credentials as `call()`. The body is not parsed, so a file streams through.
    /**
     * Call one operation and return the `Response` with its body unread. A non-2xx answer throws `ApiClientError`
     * with the JSON error body, like `call()`.
     */
    async callRaw<P extends ApiPath, M extends MethodsOf<P>>(
      path: P,
      method: M,
      options: RawCallOptions<P, M>,
    ): Promise<Response> {
      if (typeof path !== "string" || !isApiPath(path)) throw new ApiPathError("Path is not in the API contract");
      if (!apiPathAllows(path, method)) throw new ApiPathError("Method is not defined for this path");

      const url = new URL(
        `${fillPath(path, options.params as Record<string, unknown> | undefined)}${toQueryString(options.query as Record<string, unknown> | undefined)}`,
        apiOrigin,
      );
      if (url.origin !== apiOrigin) throw new ApiPathError("URL leaves the API origin");

      const headers = new Headers({ Accept: "text/csv, application/json", [BFF_SECRET_HEADER]: deps.bffSecret });
      if (isIP(options.clientIp) !== 0) headers.set(BFF_CLIENT_IP_HEADER, options.clientIp);
      if (options.accessToken) headers.set("Authorization", `Bearer ${options.accessToken}`);

      const response = await doFetch(url.toString(), {
        method: method.toUpperCase(),
        headers,
        redirect: "error",
        signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
      });
      if (response.ok) return response;

      const payload: unknown = await response.json().catch(() => null);
      throw new ApiClientError(response.status, errorMessage(payload, response.status), payload);
    },
  };
}

/** The options of `callRaw`: no request body, because a download sends none. */
export type RawCallOptions<P extends ApiPath, M extends MethodsOf<P>> = Omit<CallOptions<P, M>, "body" | "formData">;

export type ApiClient = ReturnType<typeof createApiClient>;

/**
 * Client IP of a request (ADR 0033 §8, BR7): the socket address, or the last address that a configured trusted proxy
 * added to `X-Forwarded-For`. Without a trusted proxy the header is ignored, so a browser cannot choose its IP.
 */
export function resolveClientIp(input: { socketIp: string | null; forwardedFor: string | null; trustedProxy: boolean }): string {
  if (input.trustedProxy && input.forwardedFor) {
    const last = input.forwardedFor.split(",").at(-1)?.trim();
    if (last && isIP(last) !== 0) return last;
  }
  return input.socketIp ?? "unknown";
}
