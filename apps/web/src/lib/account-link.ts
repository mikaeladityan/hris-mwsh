// The account link as the browser sees it (AA-BR13). The API answers with the raw token. The BFF builds the link text
// from `APP_ORIGIN` and sends the link, never the token, so the browser holds one value to show and copy.
// Isomorphic and pure: the origin comes from the caller, so a unit test needs no server env.
import type { BffResult } from "./bff-result";
import type { AccountLinkPurposeDTO, ResponseAccountLinkBulkDTO, ResponseAccountLinkIssuedDTO } from "./contract-types";

/** Path of the public page. The token goes in the fragment: no server, proxy, or access log receives it (AA-BR9). */
export const ACCOUNT_LINK_PATH = "/aktivasi";

export function buildAccountLinkText(appOrigin: string, token: string): string {
  return `${appOrigin}${ACCOUNT_LINK_PATH}#t=${token}`;
}

/** Maps the data of a success and passes a failure through. A server function uses it to swap the token for the link. */
export function mapBffData<T, U>(result: BffResult<T>, map: (data: T) => U): BffResult<U> {
  return result.ok ? { ok: true, data: map(result.data) } : result;
}

/** The answer of an issue route for the browser. */
export type AccountLinkIssued = {
  link: string;
  purpose: AccountLinkPurposeDTO;
  expires_at: string;
  whatsapp_number: string | null;
};

/** What the mutation cache may hold of an issue: no link (AA-BR13). */
export type AccountLinkIssuedMeta = Omit<AccountLinkIssued, "link">;

/** Variables of the issue mutation. `keep` receives the link; the cache holds the variables, so `keep` holds no link itself. */
export type AccountLinkIssueVariables<Body> = { body: Body; keep: (issued: AccountLinkIssued) => void };

/** The `mutationFn` of an issue: it hands the link to `keep` and returns the answer without it, so `mutation.state.data` has no link. */
export function tokenFreeIssue<Body>(call: (body: Body) => Promise<AccountLinkIssued>) {
  return async ({ body, keep }: AccountLinkIssueVariables<Body>): Promise<AccountLinkIssuedMeta> => {
    const { link, ...meta } = await call(body);
    keep({ link, ...meta });
    return meta;
  };
}

/** A callback that reaches `receive` once. It drops its reference to `receive` at the first call, so a later call does nothing. */
export function oneShot<T>(receive: (value: T) => void): (value: T) => void {
  let held: ((value: T) => void) | undefined = receive;
  return (value) => {
    const taken = held;
    held = undefined;
    taken?.(value);
  };
}

/**
 * Runs an issue mutation and returns the link to the caller only (AA-BR13). `keep` is a one-shot hand-off: it gives the
 * link to the returned promise and drops its own references to that promise at once. The mutation cache holds `keep`,
 * so it holds no path to the link, also while `onSuccess` still waits and also when a later step of the mutation fails.
 * The promise settles when the link arrives, not when the mutation ends. A mutation that ends first with an error, or
 * with no link, rejects it.
 */
export function issueOnce<Body>(
  mutateAsync: (variables: AccountLinkIssueVariables<Body>) => Promise<unknown>,
  body: Body,
): Promise<AccountLinkIssued> {
  return new Promise<AccountLinkIssued>((resolve, reject) => {
    let deliver: typeof resolve | undefined = resolve;
    let fail: typeof reject | undefined = reject;
    const settle = (): { deliver?: typeof resolve; fail?: typeof reject } => {
      const taken = { deliver, fail };
      deliver = undefined;
      fail = undefined;
      return taken;
    };
    const keep = oneShot<AccountLinkIssued>((issued) => settle().deliver?.(issued));
    mutateAsync({ body, keep }).then(
      () => settle().fail?.(new Error("The issue answer held no link.")),
      (error: unknown) => settle().fail?.(error),
    );
  });
}

export function toIssuedLink(appOrigin: string, issued: ResponseAccountLinkIssuedDTO): AccountLinkIssued {
  return {
    link: buildAccountLinkText(appOrigin, issued.token),
    purpose: issued.purpose,
    expires_at: issued.expires_at,
    whatsapp_number: issued.whatsapp_number,
  };
}

type BulkItem = ResponseAccountLinkBulkDTO["items"][number];

/** A bulk item for the browser: `link` replaces `token` and exists only for a `CREATED` item. */
export type AccountLinkBulkItem = Omit<BulkItem, "token"> & { link?: string };
export type AccountLinkBulkResult = { items: AccountLinkBulkItem[]; counts: ResponseAccountLinkBulkDTO["counts"] };

export function toBulkLinks(appOrigin: string, bulk: ResponseAccountLinkBulkDTO): AccountLinkBulkResult {
  return {
    counts: bulk.counts,
    items: bulk.items.map(({ token, ...item }) => (token === undefined ? item : { ...item, link: buildAccountLinkText(appOrigin, token) })),
  };
}
