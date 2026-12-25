// app/src/features/auth/auth.service.ts
import { ApiClientError } from "@/lib/api-error";
import { unwrapBff } from "@/lib/bff-result";
import { actAsMeFn, linkRedeemFn, loginFn, logoutFn, shellSessionFn } from "./auth.functions";
import type {
  RequestAuthLinkRedeemDTO,
  ResponseAuthLinkRedeemDTO,
  ResponseAuthMeDTO,
  ResponseLoginDTO,
  RequestLoginDTO,
  ResponseLogoutDTO,
} from "./auth.schema";

/**
 * Sign-in through the BFF (ADR 0033 §7). The answer holds the user and no token: the tokens stay in Redis, and the
 * only thing the browser receives is the session cookie. A refused login throws `ApiClientError` for the form.
 */
export async function login(input: RequestLoginDTO): Promise<ResponseLoginDTO> {
  const result = await loginFn({ data: input });
  // `code` is set for a failure of the BFF itself (503 `SESSION_UNAVAILABLE`, SP-BR23): the form can tell it from a wrong password.
  if (!result.ok) throw new ApiClientError(result.status, result.message, result.code ? { code: result.code } : undefined);
  return { user: result.user };
}

/**
 * Set a password with an account link (AA-BR7). The route is public, so no session handler runs: `unwrapBff` would end a
 * session on a 401. A refused call throws `ApiClientError` with its status and body. A lost send rejects with the raw error;
 * the page treats it as an unknown outcome (AA-AC32). The answer holds no token and sets no cookie (AA-BR8).
 */
export async function redeemLink(input: RequestAuthLinkRedeemDTO): Promise<ResponseAuthLinkRedeemDTO> {
  const result = await linkRedeemFn({ data: input });
  if (!result.ok) throw new ApiClientError(result.status, result.message, result.body);
  return result.data;
}

/** The BFF revokes the refresh family, deletes the session, and clears the cookie (ADR 0033 §7). */
export async function logout(pushEndpointHash?: string): Promise<ResponseLogoutDTO> {
  if (pushEndpointHash) await logoutFn({ data: { push_endpoint_hash: pushEndpointHash } });
  else await logoutFn();
  return { ok: true };
}

/**
 * The own account of the session cookie. Throws `ApiClientError` 401 when there is none: "Unauthorized" for a missing or
 * ended session, "Invalid credentials" for an account that is no longer active (see `isInactiveSessionError`).
 */
export async function me(): Promise<ResponseAuthMeDTO> {
  const result = await shellSessionFn();
  if (result.status === "user") return result.me;
  if (result.status === "inactive") throw new ApiClientError(401, "Invalid credentials");
  // The fixed `notice` of the reason that ended the session (SP-BR17). It is an enum value, never server text.
  throw new ApiClientError(401, "Unauthorized", result.notice ? { notice: result.notice } : undefined);
}

/** The account that the open act-as session acts as. The BFF sends the act-as token it holds (ADR 0033 §3). */
export async function meOfActAs(): Promise<ResponseAuthMeDTO> {
  return unwrapBff(await actAsMeFn());
}
