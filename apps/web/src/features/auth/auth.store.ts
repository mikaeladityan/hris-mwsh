// app/src/features/auth/auth.store.ts
import { atom } from "jotai";
import { SUPER_ADMIN_ROLES, WILDCARD_PERMISSION } from "@/shared/permissions";
import type { ResponseActAsStatusDTO } from "@hris/shared/me/act-as/act-as.schema";
import type { AuthTokens, AuthUser } from "./auth.schema";

export const accessTokenAtom = atom<string | null>(null);
export const accessTokenExpiresAtAtom = atom<number | null>(null); // epoch ms
export const currentUserAtom = atom<AuthUser | null>(null);

// The browser holds no token after T18 (ADR 0033 §11, BR2): a signed-in tab is a tab with a user. The token atoms
// below stay only for the legacy `apiFetch` path until T20 removes it; nothing in the auth feature writes them.
export const isAuthenticatedAtom = atom((get) => !!get(currentUserAtom));

// Act-as (ADR 0007). The act-as token lives in memory only, beside the own token (FS02).
// While it is set, `currentUserAtom` holds the target, so <Can>, the sidebar, and route guards
// use the target's permissions (BR6). The own user waits in `actAsOwnUserAtom`.
export type ActAsSessionState = NonNullable<ResponseActAsStatusDTO["session"]>;

export const actAsTokenAtom = atom<string | null>(null);
export const actAsSessionAtom = atom<ActAsSessionState | null>(null);
export const actAsOwnUserAtom = atom<AuthUser | null>(null);
/** Set when an act-as session ends in the web app; the shell reads it to clear the cache and notify. */
export const actAsEndedAtom = atom<{ at: number } | null>(null);
/** True once the reload resume check ran for this session (Q19), so an end never resumes again. */
export const actAsResumeDoneAtom = atom(false);

/**
 * `can_start` of `GET /me/act-as` for the own session, or null while unknown. The sidebar and the
 * `/user` guard read it (BR13, UX only); the shell keeps it current (`useActAsLifecycle`).
 */
export const actAsCanStartAtom = atom<boolean | null>(null);

/** Rises on every end and on logout. A start or resume that began under an older value is stale. */
export const actAsGenerationAtom = atom(0);

/** Id of the account this tab is signed in as: the own user during act-as, else the current user. Null before sign-in. */
export const ownAccountIdAtom = atom((get) =>
  get(actAsTokenAtom) ? (get(actAsOwnUserAtom)?.id ?? null) : (get(currentUserAtom)?.id ?? null),
);

export const isActAsAtom = atom((get) => !!get(actAsTokenAtom));

/** The token that `apiFetch` sends: the act-as token while a session is active, else the own token. */
export const effectiveTokenAtom = atom((get) => get(actAsTokenAtom) ?? get(accessTokenAtom));

/** Permission keys held by the current user (empty when unauthenticated). */
export const permissionsAtom = atom((get) => get(currentUserAtom)?.permissions ?? []);

/** True when the user bypasses every permission check (system position, wildcard perm, or super-admin role). */
export const isSuperAdminAtom = atom((get) => {
  const user = get(currentUserAtom);
  if (!user) return false;
  return (
    user.is_system === true ||
    (user.permissions ?? []).includes(WILDCARD_PERMISSION) ||
    SUPER_ADMIN_ROLES.includes(user.role)
  );
});

/** A copy of the user without the `/me` feature flags: the flag is `false` until a `/me` answer sets it again. */
const withoutFeatures = (user: AuthUser | null): AuthUser | null => {
  if (!user) return null;
  const copy = { ...user };
  delete copy.features;
  return copy;
};

/**
 * Order of the `/me` requests (N6). `meRequestSeqAtom` is the number of the latest request that started (it only rises, so a
 * number never repeats across sessions). `meAppliedSeqAtom` is the number of the last answer that was applied.
 */
const meRequestSeqAtom = atom(0);
const meAppliedSeqAtom = atom(0);

/** What a `/me` request keeps from its start: its number and the session it asked for. */
export type MeTicket = { seq: number; generation: number };

/** Numbers a `/me` request. Call it in the same step as the request starts. */
export const startMeRequestAtom = atom(null, (get, set): MeTicket => {
  const seq = get(meRequestSeqAtom) + 1;
  set(meRequestSeqAtom, seq);
  return { seq, generation: get(actAsGenerationAtom) };
});

/**
 * Applies a `/me` answer to the current user and returns whether it was applied. The answer is dropped when its session was
 * replaced meanwhile, and when a newer answer was applied already.
 * `replaceUser` hydrates the whole user (the shell bootstrap); otherwise only `features` change (a refetch).
 */
export const applyMeAnswerAtom = atom(
  null,
  (get, set, payload: { ticket: MeTicket; account: AuthUser; replaceUser: boolean }): boolean => {
    const { ticket, account, replaceUser } = payload;
    if (ticket.generation !== get(actAsGenerationAtom)) return false;
    if (ticket.seq <= get(meAppliedSeqAtom)) return false;
    set(meAppliedSeqAtom, ticket.seq);
    const current = get(currentUserAtom);
    set(currentUserAtom, replaceUser || !current ? account : { ...current, features: account.features });
    return true;
  },
);

/** Set full session after /api/auth/login. */
export const setSessionAtom = atom(
  null,
  (get, set, payload: { user: AuthUser; tokens?: AuthTokens }) => {
    // A new login starts a new session: the generation moves, so a request or refresh of the previous session is stale.
    set(actAsGenerationAtom, get(actAsGenerationAtom) + 1);
    // The act-as state of the previous session ends with it, in the same update that installs the new session: otherwise
    // the effective token (`actAsToken ?? accessToken`) would stay the act-as token of the old session after the login.
    set(actAsTokenAtom, null);
    set(actAsSessionAtom, null);
    set(actAsOwnUserAtom, null);
    set(actAsResumeDoneAtom, false);
    set(actAsCanStartAtom, null);
    // The login payload carries no feature flags: the flag stays false until /me answers.
    set(currentUserAtom, withoutFeatures(payload.user));
    // Sign-in through the BFF passes no tokens. `tokens` stays optional for the legacy transport tests until T20.
    set(accessTokenAtom, payload.tokens?.accessToken ?? null);
    set(accessTokenExpiresAtAtom, payload.tokens ? Date.now() + payload.tokens.accessTokenExpiresIn * 1000 : null);
  },
);

/** Rotate access token after /api/auth/refresh — user unchanged. */
export const setTokensAtom = atom(null, (_get, set, tokens: AuthTokens) => {
  set(accessTokenAtom, tokens.accessToken);
  set(accessTokenExpiresAtAtom, Date.now() + tokens.accessTokenExpiresIn * 1000);
});

/** Start (or resume) act-as: show the target's user and keep the own user for the restore. */
export const beginActAsAtom = atom(
  null,
  (get, set, payload: { user: AuthUser; token: string; session: ActAsSessionState }) => {
    // Starting an act-as session is a change of session identity (login, logout and act-as end move it too): the generation
    // moves, so a request, a refresh or a decision of the previous session is stale.
    set(actAsGenerationAtom, get(actAsGenerationAtom) + 1);
    set(actAsOwnUserAtom, get(actAsOwnUserAtom) ?? get(currentUserAtom));
    set(actAsTokenAtom, payload.token);
    set(actAsSessionAtom, payload.session);
    set(currentUserAtom, payload.user);
  },
);

/** End act-as in the web app: drop the act-as token and restore the own user. Does nothing without a session. */
export const endActAsAtom = atom(null, (get, set) => {
  if (!get(actAsTokenAtom)) return;
  set(actAsGenerationAtom, get(actAsGenerationAtom) + 1);
  // The own flag may be older than the mode now: it is false until the shell reads /me with the own token again.
  set(currentUserAtom, withoutFeatures(get(actAsOwnUserAtom)));
  set(actAsTokenAtom, null);
  set(actAsSessionAtom, null);
  set(actAsOwnUserAtom, null);
  set(actAsEndedAtom, { at: Date.now() });
});

/** Clear all session state — post-logout / failed 401 retry. */
export const clearSessionAtom = atom(null, (get, set) => {
  set(actAsGenerationAtom, get(actAsGenerationAtom) + 1);
  set(currentUserAtom, null);
  set(accessTokenAtom, null);
  set(accessTokenExpiresAtAtom, null);
  set(actAsTokenAtom, null);
  set(actAsSessionAtom, null);
  set(actAsOwnUserAtom, null);
  set(actAsResumeDoneAtom, false);
  set(actAsCanStartAtom, null);
});
