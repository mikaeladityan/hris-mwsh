// The input of a BFF server function that forwards one API operation (ADR 0033 §1). Isomorphic: the service builds it
// in the browser, the server function takes it. The type comes from the locked contract, so a service cannot send a
// field that the operation does not define.
import type { CallOptions, MethodsOf } from "./api.server";
import type { ApiPath } from "./api-paths";

export type ApiInput<P extends ApiPath, M extends MethodsOf<P>> = Pick<CallOptions<P, M>, "params" | "query" | "body">;

/**
 * Validator of a forwarding server function. It keeps only `params`, `query`, and `body`, so the browser cannot add
 * another option (a token kind, a form body). The API checks the values; the wrapper checks the path params.
 */
export const apiInput =
  <P extends ApiPath, M extends MethodsOf<P>>() =>
  (data: ApiInput<P, M>): ApiInput<P, M> => ({ params: data?.params, query: data?.query, body: data?.body }) as ApiInput<P, M>;
