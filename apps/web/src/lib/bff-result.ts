// The answer of a BFF server function (ADR 0033 §1). A thrown `Error` loses its class and fields on the way to the
// browser, so a failed API call travels as a value. The service unwraps it with `unwrapBff`, which throws
// `ApiClientError` again and runs the global handlers. Isomorphic: no server import.
import { ACCOUNT_INACTIVE_MESSAGE, ACT_AS_BLOCKED_MESSAGE, ApiClientError } from "./api-error";

export type Json = string | number | boolean | null | Json[] | { [key: string]: Json };

/**
 * The contract data type as it travels from a server function to the browser. An `unknown` field of the contract (the
 * query echo of a list) becomes `Json`, because TanStack Start accepts only serializable types. Every other field keeps
 * its contract type. `Json` is assignable to `unknown`, so a service returns it as the shared DTO without a cast.
 */
export type Wire<T> = unknown extends T
  ? Json
  : T extends readonly (infer U)[]
    ? Wire<U>[]
    : T extends object
      ? { [K in keyof T]: Wire<T[K]> }
      : T;

/** `sessionKept` marks a 401 that is a refused business action, not a dead session (wrong current password). */
export type BffFailure = { ok: false; status: number; message: string; body?: Json; sessionKept?: true };
export type BffResult<T> = { ok: true; data: T } | BffFailure;

/** `body.code` that the BFF sets when the act-as token of the session got a 401 and the BFF ended the act-as state. */
export const ACT_AS_ENDED_CODE = "ACT_AS_ENDED";

/** What the browser does for a failure that concerns the whole session. The auth feature registers them once. */
export type BffHandlers = {
  /** The session is gone on the server (a 401 for the own token). `code` is the reason code of the API, when the answer has one (SP-BR17). */
  onSessionEnded: (code?: string) => void;
  /** The account is not active any more (403 `requireActive`). */
  onAccountInactive: () => void;
  /** An act-as session blocks this action (403 `ACT_AS_BLOCKED`). The session stays. */
  onActAsBlocked: () => void;
  /** The BFF ended the act-as state after a 401 for the act-as token. */
  onActAsEnded: () => void;
  /** The account must change its default password (403 `PASSWORD_CHANGE_REQUIRED`, employee BR23). The session stays. */
  onPasswordChangeRequired?: () => void;
};

const noop = () => undefined;
let handlers: BffHandlers = {
  onSessionEnded: noop,
  onAccountInactive: noop,
  onActAsBlocked: noop,
  onActAsEnded: noop,
};

export function setBffHandlers(next: BffHandlers): void {
  handlers = next;
}

const codeOf = (body: unknown): string | undefined =>
  typeof body === "object" && body !== null && "code" in body && typeof body.code === "string" ? body.code : undefined;

/** Returns `data` of a success, and throws `ApiClientError` for a failure after the global handlers ran. */
export function unwrapBff<T>(result: BffResult<T>): T {
  if (result.ok) return result.data;

  const code = codeOf(result.body);
  let message = result.message;
  if (result.status === 401) {
    if (result.sessionKept) {
      // A refused business action: the session is alive, so no handler runs.
    } else if (code === ACT_AS_ENDED_CODE) handlers.onActAsEnded();
    else handlers.onSessionEnded(code);
  } else if (result.status === 403 && message === ACCOUNT_INACTIVE_MESSAGE) {
    handlers.onAccountInactive();
  } else if (result.status === 403 && code === "ACT_AS_BLOCKED") {
    message = ACT_AS_BLOCKED_MESSAGE;
    handlers.onActAsBlocked();
  } else if (result.status === 403 && code === "PASSWORD_CHANGE_REQUIRED") {
    handlers.onPasswordChangeRequired?.();
  }
  throw new ApiClientError(result.status, message, result.body);
}
