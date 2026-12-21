// Error types of an API answer. Isomorphic: the BFF throws them on the server, and `unwrapBff` throws them in the browser.

export class ApiClientError extends Error {
  constructor(
    public readonly status: number,
    message: string,
    public readonly body?: unknown,
  ) {
    super(message);
    this.name = "ApiClientError";
  }
}

export type ApiOutcomeUnknownReason = "network" | "unreadable" | "identity";

/** An opted-in mutation cannot tell whether the server committed its command. */
export class ApiOutcomeUnknownError extends Error {
  constructor(
    public readonly reason: ApiOutcomeUnknownReason,
    cause: unknown,
  ) {
    super("Mutation outcome is unknown", { cause });
    this.name = "ApiOutcomeUnknownError";
  }
}

/** Read the `code` field of an API error body (`{ success: false, code, message }`). */
export function apiErrorCode(error: unknown): string | undefined {
  if (!(error instanceof ApiClientError)) return undefined;
  const body = error.body;
  if (typeof body !== "object" || body === null || !("code" in body)) return undefined;
  return typeof body.code === "string" ? body.code : undefined;
}

/** Shown for a 403 `ACT_AS_BLOCKED` (BR7, BR8); it replaces the API message so every error toast reads the same. */
export const ACT_AS_BLOCKED_MESSAGE = "Aksi ini tidak tersedia saat act-as";

/** The exact message of the API `requireActive` check. A 403 `requirePerm` has another message and must not end the session. */
export const ACCOUNT_INACTIVE_MESSAGE = "Account is not active";
