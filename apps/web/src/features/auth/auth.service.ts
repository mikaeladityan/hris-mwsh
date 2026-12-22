// app/src/features/auth/auth.service.ts
import { ApiClientError } from "@/lib/api-error";
import { unwrapBff } from "@/lib/bff-result";
import { actAsMeFn, loginFn, logoutFn, shellSessionFn } from "./auth.functions";
import type {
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
  if (!result.ok) throw new ApiClientError(result.status, result.message);
  return { user: result.user };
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
  throw new ApiClientError(401, result.status === "inactive" ? "Invalid credentials" : "Unauthorized");
}

/** The account that the open act-as session acts as. The BFF sends the act-as token it holds (ADR 0033 §3). */
export async function meOfActAs(): Promise<ResponseAuthMeDTO> {
  return unwrapBff(await actAsMeFn());
}
