// The step-up (recent authentication) rule of the dialogs (SP-BR9, SP-BR13). Isomorphic: no server import.
import { ApiClientError } from "@/lib/api-error";

/** `body.code` of the 403 that a step-up route answers when the 5-minute window is closed. */
export const REAUTH_REQUIRED_CODE = "REAUTH_REQUIRED";

/**
 * True for the 403 `REAUTH_REQUIRED`. The dialog then shows the password field and repeats the call once, after
 * `POST /api/app/me/reauth`. The route has no side effect on this answer.
 */
export function isReauthRequired(error: unknown): boolean {
  if (!(error instanceof ApiClientError) || error.status !== 403) return false;
  const body = error.body;
  return typeof body === "object" && body !== null && "code" in body && body.code === REAUTH_REQUIRED_CODE;
}
