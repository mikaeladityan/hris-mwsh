// Server side of the public account-link redeem (AA-BR7, AA-BR8). No framework import: `auth.functions.ts` builds the
// deps, so the rule has a test with a fake API.
import type { ApiClient } from "@/lib/api.server";
import { ApiClientError } from "@/lib/api-error";
import type { BffResult, Json } from "@/lib/bff-result";
import type { RequestAuthLinkRedeemDTO, ResponseAuthLinkRedeemDTO } from "@/lib/contract-types";

export type RedeemDeps = { api: Pick<ApiClient, "call">; clientIp: string };

/**
 * One call of the public route. It carries no token and opens no session. An answer of the API (404, 422, 429, 503)
 * is a value, so the page keeps the status. Any other failure (a network error, a timeout) is rethrown: the browser
 * then knows only that the send may have won, and shows the unknown-outcome message (AA-AC32).
 */
export async function redeemAccountLink(
  deps: RedeemDeps,
  body: RequestAuthLinkRedeemDTO,
): Promise<BffResult<ResponseAuthLinkRedeemDTO>> {
  try {
    const data = await deps.api.call("/api/auth/link/redeem", "post", { clientIp: deps.clientIp, body });
    return { ok: true, data };
  } catch (error) {
    if (!(error instanceof ApiClientError)) throw error;
    return {
      ok: false,
      status: error.status,
      message: error.message,
      ...(error.body === undefined || error.body === null ? {} : { body: error.body as Json }),
    };
  }
}
